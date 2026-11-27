package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

type bookRewardWriteCase struct {
	name, field string
	plan        func(legacy.Text) (userVisitWritePlan, error)
	write       func(*WAPUserBLL, context.Context, legacy.Text) (int64, error)
	pending     error
}

var bookRewardWriteCases = []bookRewardWriteCase{
	{"top", "book_top", planWAPBookTopWrite, (*WAPUserBLL).UpdateWAPBookTopSQL, ErrWAPBookTopWritePending},
	{"good", "book_good", planWAPBookGoodWrite, (*WAPUserBLL).UpdateWAPBookGoodSQL, ErrWAPBookGoodWritePending},
}

func TestWAPBookTopGoodWriteOriginalPlansAndSeparatedScopes(t *testing.T) {
	for _, tc := range bookRewardWriteCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, state := range []string{"0", "1"} {
				source := "update wap_bbs set " + tc.field + "=" + state + ",whylock='a''b' where userid=1000 and id=101"
				plan, err := tc.plan(legacy.TextFromString(source))
				if err != nil || plan.insert || !reflect.DeepEqual(plan.args, []any{state, "a'b", "1000", "101"}) || !strings.Contains(plan.query, "SET `"+tc.field+"`=") || strings.Contains(plan.query, "classid") {
					t.Fatal(plan, err)
				}
			}
			for _, amounts := range [][2]string{{"5", "7"}, {"-5", "7"}, {"5", "-7"}, {"0", "0"}, {"9223372036854775807", "-9223372036854775808"}} {
				plan, err := tc.plan(legacy.TextFromString("update [user] set money=money+" + amounts[0] + ",expR=expR+" + amounts[1] + " where userid=99"))
				if err != nil || !reflect.DeepEqual(plan.args, []any{amounts[0], amounts[1], "99"}) || strings.Contains(plan.query, "siteid") {
					t.Fatal("signed reward/author predicate", plan, err)
				}
			}
			flag := legacy.TextFromString("update [fcount] set SubMoneyFlag='oldBBSTOP101,BBSGOOD101,' where fip='ABC::1  ' and fuserid=1000 and userid=23")
			plan, err := tc.plan(flag)
			want, e := planFcountPasswordFlagWrite(flag)
			if err != nil || e != nil || !reflect.DeepEqual(plan, want) {
				t.Fatal("flag full replacement/comparison", plan, err, e)
			}
			for _, source := range bookLockWriteSources[1:] {
				plan, err := tc.plan(legacy.TextFromString(source))
				want, e := planWAPBookLockWrite(legacy.TextFromString(source))
				if err != nil || e != nil || !reflect.DeepEqual(plan, want) {
					t.Fatal("notification/log/defaults", plan, err, e)
				}
			}
			other := "book_good"
			if tc.field == other {
				other = "book_top"
			}
			for _, source := range []string{
				"update wap_bbs set " + tc.field + "=2,whylock='r' where userid=1000 and id=101",
				"update wap_bbs set " + other + "=1,whylock='r' where userid=1000 and id=101",
				"update wap_bbs set islock=1,whylock='r' where userid=1000 and id=101",
				"update wap_bbs set " + tc.field + "=0,whylock=N'r' where userid=1000 and id=101",
				"update wap_bbs set " + tc.field + "=0,whylock='r' where id=101",
				"update [user] set money=(money+5),expR=expR+7 where userid=99",
				"update [user] set money=money+9223372036854775808,expR=expR+7 where userid=99",
				"update [user] set money=money+5,expR=expR+7 where userid=99 and siteid=1000",
				"update [user] set money=money+5,expR=expR+7 where userid=99;delete from user",
				"update [fcount] set SubMoneyFlag=SubMoneyFlag+'BBSTOP101,' where fip='::1' and fuserid=1000 and userid=23",
				visitInsertLogOriginal, visitInsertFcountOriginal,
			} {
				if _, err := tc.plan(legacy.TextFromString(source)); !errors.Is(err, tc.pending) {
					t.Fatal(source, err)
				}
			}
			for _, value := range []legacy.Text{legacy.TextFromString("\u4e2d\u6587\x00"), {0xd800}, {0xd83d, 0xde00}} {
				source := append(legacy.TextFromString("update wap_bbs set "+tc.field+"=1,whylock='"), value...)
				source = append(source, legacy.TextFromString("' where userid=1000 and id=101")...)
				plan, err := tc.plan(source)
				want, e := legacy.ClassSQLText(value, 0)
				if err != nil || e != nil || plan.args[1] != want {
					t.Fatal("non-N CP936 boundary", plan, err, e)
				}
			}
		})
	}
	for _, planner := range []func(legacy.Text) (userVisitWritePlan, error){planWAPBookLockWrite, planWAPBookEndWrite, planWAPBookDownWrite} {
		for _, source := range []string{"update wap_bbs set book_top=1,whylock='r' where userid=1000 and id=101", "update [user] set money=money+5,expR=expR+7 where userid=99", "update fcount set SubMoneyFlag='BBSTOP101,' where fip='::1' and fuserid=1000 and userid=23"} {
			if _, err := planner(legacy.TextFromString(source)); err == nil {
				t.Fatal("prior management scope widened", source)
			}
		}
	}
}

func TestWAPBookTopGoodWriteIndependentSavedCommands(t *testing.T) {
	for _, tc := range bookRewardWriteCases {
		t.Run(tc.name, func(t *testing.T) {
			sources := []string{
				"update wap_bbs set " + tc.field + "=1,whylock='reason' where userid=1000 and id=101",
				"update [user] set money=money+-5,expR=expR+7 where userid=99",
				bookLockWriteSources[1], bookLockWriteSources[2],
				"update [fcount] set SubMoneyFlag='oldBBSTOP101,' where fip='::1' and fuserid=1000 and userid=23",
			}
			for fail := 0; fail <= len(sources); fail++ {
				conn, mock := userVisitWriteTestConnection(t)
				decoy, unused := userVisitReadTestConnection(t)
				conn.Users.DB = decoy.CommandDB
				bll := &WAPUserBLL{dal: &wapUserDAL{connection: conn}}
				cause, completed := errors.New("later independent reward command failed"), 0
				for i, source := range sources {
					plan, err := tc.plan(legacy.TextFromString(source))
					if err != nil {
						t.Fatal(err)
					}
					switch plan.table {
					case "user":
						expectUserVisitWriteGuard(t, mock)
					case "fcount":
						expectFcountVisitWriteGuard(t, mock)
					default:
						expectBookLockGuard(t, mock, plan.table)
					}
					values := make([]driver.Value, len(plan.args))
					for j, a := range plan.args {
						values[j] = a
					}
					expect := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(values...)
					if fail == i+1 {
						expect.WillReturnError(cause)
					} else {
						expect.WillReturnResult(driver.RowsAffected(0))
					}
					n, err := tc.write(bll, context.Background(), legacy.TextFromString(source))
					if fail == i+1 {
						if !errors.Is(err, cause) {
							t.Fatal(err)
						}
						break
					}
					if err != nil || n != 0 {
						t.Fatal(n, err)
					}
					completed++
				}
				want := len(sources)
				if fail != 0 {
					want = fail - 1
				}
				if completed != want {
					t.Fatal(completed, want)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
				if err := unused.ExpectationsWereMet(); err != nil {
					t.Fatal("saved receiver changed", err)
				}
			}
			for _, count := range []int64{0, 1, 2, math.MaxInt32, math.MaxInt32 + 1, -1} {
				conn, mock := userVisitWriteTestConnection(t)
				plan, _ := tc.plan(legacy.TextFromString(sources[0]))
				expectBookLockGuard(t, mock, plan.table)
				mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("1", "reason", "1000", "101").WillReturnResult(driver.RowsAffected(count))
				n, err := tc.write(&WAPUserBLL{dal: &wapUserDAL{connection: conn}}, context.Background(), legacy.TextFromString(sources[0]))
				if count >= 0 && count <= math.MaxInt32 {
					if err != nil || n != count {
						t.Fatal(n, err)
					}
				} else if !errors.Is(err, tc.pending) {
					t.Fatal(n, err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			}
			conn, mock := userVisitWriteTestConnection(t)
			plan, _ := tc.plan(legacy.TextFromString(sources[2]))
			expectBookLockGuard(t, mock, plan.table)
			mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("1000", "23", "member", "title", "content", "99", "0").WillReturnError(&mysql.MySQLError{Number: 1406, Message: "Data too long"})
			if _, err := tc.write(&WAPUserBLL{dal: &wapUserDAL{connection: conn}}, context.Background(), legacy.TextFromString(sources[2])); !errors.Is(err, tc.pending) {
				t.Fatal("failed INSERT identity accepted", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
