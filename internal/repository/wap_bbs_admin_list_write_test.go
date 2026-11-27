package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

var bbsAdminListWriteSources = []string{
	"update wap_bbs set book_top=2 where userid=1000 and id=101",
	"update wap_bbs set book_good=-1 where userid=1000 and id=101",
	"update wap_bbs set ischeck=1  where id=101 and userid=1000",
	"update wap_bbs set ischeck=1  where ischeck <>1 and userid=1000",
}

func TestWAPBBSAdminListWriteOriginalPlans(t *testing.T) {
	queries := []string{
		"UPDATE `wap_bbs` SET `book_top`=CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))",
		"UPDATE `wap_bbs` SET `book_good`=CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))",
		"UPDATE `wap_bbs` SET `ischeck`=CAST(? AS DECIMAL(38,0)) WHERE `id`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))",
		"UPDATE `wap_bbs` SET `ischeck`=CAST(? AS DECIMAL(38,0)) WHERE `ischeck`<>CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))",
	}
	args := [][]any{{"2", "1000", "101"}, {"-1", "1000", "101"}, {"1", "101", "1000"}, {"1", "1", "1000"}}
	for i, source := range bbsAdminListWriteSources {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			p, err := planWAPBBSAdminListWrite(legacy.TextFromString(source))
			if err != nil || p.table != "wap_bbs" || p.insert || p.query != queries[i] || !reflect.DeepEqual(p.args, args[i]) {
				t.Fatal(p, err)
			}
		})
	}
	for _, state := range []string{"0", "2", "-1", "9223372036854775807", "-9223372036854775808"} {
		t.Run("state-"+state, func(t *testing.T) {
			p, err := planWAPBBSAdminListWrite(legacy.TextFromString("update wap_bbs set book_top=" + state + " where userid=+001000 and id=-9223372036854775808"))
			if err != nil || !reflect.DeepEqual(p.args, []any{state, "+001000", "-9223372036854775808"}) {
				t.Fatal("must not restrict state to front-end 0/1 or round literals", p, err)
			}
		})
	}
	// The second parsed state is a separate expression; do not deduplicate it.
	p, err := planWAPBBSAdminListWrite(legacy.TextFromString("update wap_bbs set ischeck=1 where ischeck <>2 and userid=1000"))
	if err != nil || !reflect.DeepEqual(p.args, []any{"1", "2", "1000"}) || strings.Contains(p.query, "classid") {
		t.Fatal("all-site audit narrowed or second state replaced", p, err)
	}
}

func TestWAPBBSAdminListWriteScopesStaySeparate(t *testing.T) {
	for i, source := range []string{
		"update wap_bbs set book_top=1,whylock='r' where userid=1000 and id=101",
		"update wap_bbs set book_good=1 where id=101 and userid=1000",
		"update wap_bbs set islock=1 where userid=1000 and id=101",
		"update wap_bbs set book_top=1 where id=101",
		"update wap_bbs set ischeck=1 where userid=1000",
		"update wap_bbs set ischeck=1 where ischeck=1 and userid=1000",
		"update wap_bbs set ischeck=1 where ischeck<>1 and userid=1000 and classid=2",
		"update wap_bbs set book_top=9223372036854775808 where userid=1000 and id=101",
		"update wap_bbs set book_top=1.5 where userid=1000 and id=101",
		"update wap_bbs set book_top='1' where userid=1000 and id=101",
		"update wap_bbs set book_top=1 where userid=1000 and id=101;delete from wap_bbs",
		"update user set money=money+5,expR=expR+7 where userid=99",
		"delete from wap_bbs where userid=1000 and id=101",
		"insert into wap_bbs(id) values(101)",
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if _, err := planWAPBBSAdminListWrite(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBBSAdminListWritePending) {
				t.Fatal(source, err)
			}
		})
	}
	for _, planner := range []func(legacy.Text) (userVisitWritePlan, error){planWAPBookTopWrite, planWAPBookGoodWrite, planWAPBookLockWrite, planWAPBookEndWrite, planWAPBookDownWrite} {
		for _, source := range bbsAdminListWriteSources {
			if _, err := planner(legacy.TextFromString(source)); err == nil {
				t.Fatal("existing front-end grammar widened", source)
			}
		}
	}
}

func TestWAPBBSAdminListWriteCandidateSavedIndependentCommands(t *testing.T) {
	for fail := 0; fail <= len(bbsAdminListWriteSources); fail++ {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			connection, mock := userVisitWriteTestConnection(t)
			decoy, unused := userVisitReadTestConnection(t)
			connection.Users.DB = decoy.CommandDB
			bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
			cause, completed := errors.New("independent update failure"), 0
			for i, source := range bbsAdminListWriteSources {
				p, err := planWAPBBSAdminListWrite(legacy.TextFromString(source))
				if err != nil {
					t.Fatal(err)
				}
				expectBookLockGuard(t, mock, p.table)
				args := make([]driver.Value, len(p.args))
				for j, value := range p.args {
					args[j] = value
				}
				e := mock.ExpectExec(regexp.QuoteMeta(p.query)).WithArgs(args...)
				if fail == i+1 {
					e.WillReturnError(cause)
				} else {
					e.WillReturnResult(driver.RowsAffected(i))
				}
				n, err := bll.UpdateWAPBBSAdminListSQLCandidate(context.Background(), legacy.TextFromString(source))
				if fail == i+1 {
					if !errors.Is(err, cause) {
						t.Fatal(err)
					}
					break
				}
				if err != nil || n != int64(i) {
					t.Fatal(n, err)
				}
				completed++
			}
			want := len(bbsAdminListWriteSources)
			if fail != 0 {
				want = fail - 1
			}
			if completed != want {
				t.Fatal(completed, want)
			}
			for _, m := range []sqlmock.Sqlmock{mock, unused} {
				if err := m.ExpectationsWereMet(); err != nil {
					t.Fatal("saved connection or independent command order", err)
				}
			}
		})
	}
}

func TestWAPBBSAdminListWriteCandidateCountAndGuard(t *testing.T) {
	for _, count := range []int64{0, 1, 2, math.MaxInt32, math.MaxInt32 + 1, -1} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			connection, mock := userVisitWriteTestConnection(t)
			p, _ := planWAPBBSAdminListWrite(legacy.TextFromString(bbsAdminListWriteSources[3]))
			expectBookLockGuard(t, mock, p.table)
			mock.ExpectExec(regexp.QuoteMeta(p.query)).WithArgs("1", "1", "1000").WillReturnResult(driver.RowsAffected(count))
			bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
			n, err := bll.UpdateWAPBBSAdminListSQLCandidate(context.Background(), legacy.TextFromString(bbsAdminListWriteSources[3]))
			if count >= 0 && count <= math.MaxInt32 {
				if err != nil || n != count {
					t.Fatal(n, err)
				}
			} else if !errors.Is(err, ErrWAPBBSAdminListWritePending) {
				t.Fatal("original ExecuteQuery Int32 count boundary", n, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	connection, mock := userVisitWriteTestConnection(t)
	connection.userVisitWriteFoundRows = false
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	if _, err := bll.UpdateWAPBBSAdminListSQLCandidate(context.Background(), legacy.TextFromString(bbsAdminListWriteSources[0])); !errors.Is(err, ErrWAPBBSAdminListWritePending) {
		t.Fatal("unproved found rows allowed", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSAdminListWriteNormalRemainsPending(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	for _, source := range bbsAdminListWriteSources {
		if _, err := bll.UpdateWAPBBSAdminListSQL(context.Background(), legacy.TextFromString(source)); !errors.Is(err, ErrWAPBBSAdminListWritePending) {
			t.Fatal("unverified normal command enabled", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("normal path touched storage", err)
	}
	for _, bll := range []*WAPUserBLL{nil, {dal: (*wapUserDAL)(nil)}} {
		if _, err := bll.UpdateWAPBBSAdminListSQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("nil saved receiver changed", err)
		}
	}
}
