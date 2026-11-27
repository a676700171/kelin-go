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

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookEndDownWriteSeparatedPlans(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		plan        func(legacy.Text) (userVisitWritePlan, error)
		pending     error
	}{{"end", "islock", planWAPBookEndWrite, ErrWAPBookEndWritePending}, {"down", "isdown", planWAPBookDownWrite, ErrWAPBookDownWritePending}} {
		t.Run(tc.name, func(t *testing.T) {
			for _, state := range []string{"0", "2"} {
				source := "UPDATE [WAP_BBS] SET [" + strings.ToUpper(tc.field) + "]=" + state + ",[WHYLOCK]='a''b' WHERE [USERID]=-1 AND [ID]=9223372036854775807"
				plan, err := tc.plan(legacy.TextFromString(source))
				if err != nil || !reflect.DeepEqual(plan.args, []any{state, "a'b", "-1", "9223372036854775807"}) || plan.insert || !strings.Contains(plan.query, "SET `"+tc.field+"`=") || strings.Contains(plan.query, "classid") {
					t.Fatal(plan, err)
				}
			}
			for _, source := range bookLockWriteSources[1:] {
				plan, err := tc.plan(legacy.TextFromString(source))
				original, e := planWAPBookLockWrite(legacy.TextFromString(source))
				if err != nil || e != nil || !reflect.DeepEqual(plan, original) {
					t.Fatal("notification/default clocks/log changed", plan, err, e)
				}
			}
			for _, value := range []legacy.Text{legacy.TextFromString("\u4e2d\u6587\x00"), {0xd800}, {0xd83d, 0xde00}} {
				source := append(legacy.TextFromString("update wap_bbs set "+tc.field+"=2,whylock='"), value...)
				source = append(source, legacy.TextFromString("' where userid=1000 and id=101")...)
				plan, err := tc.plan(source)
				want, e := legacy.ClassSQLText(value, 0)
				if err != nil || e != nil || plan.args[1] != want {
					t.Fatal("non-N CP936 boundary", plan, err, e)
				}
			}
			other := "islock"
			if tc.field == other {
				other = "isdown"
			}
			for _, source := range []string{
				"update wap_bbs set " + tc.field + "=1,whylock='r' where userid=1000 and id=101",
				"update wap_bbs set " + other + "=2,whylock='r' where userid=1000 and id=101",
				"update wap_bbs set whylock='r'," + tc.field + "=0 where userid=1000 and id=101",
				"update wap_bbs set " + tc.field + "=0,whylock='r' where id=101",
				"update wap_bbs set " + tc.field + "=0,whylock='r' where userid=1000 and id=101 and classid=1",
				"update wap_bbs set " + tc.field + "=0,whylock='r' where userid=1000 and id=101;delete from user",
				"update wap_bbs set " + tc.field + "=0,whylock=N'r' where userid=1000 and id=101",
				visitInsertLogOriginal, visitInsertFcountOriginal,
			} {
				if _, err := tc.plan(legacy.TextFromString(source)); !errors.Is(err, tc.pending) {
					t.Fatal(source, err)
				}
			}
		})
	}
	if _, err := planWAPBookLockWrite(legacy.TextFromString("update wap_bbs set islock=2,whylock='r' where userid=1000 and id=101")); !errors.Is(err, ErrWAPBookLockWritePending) {
		t.Fatal("old lock scope widened", err)
	}
	if _, err := planWAPVisitInsert(legacy.TextFromString(bookLockWriteSources[2])); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("old Visit scope widened", err)
	}
}

func TestWAPBookEndDownWriteSavedIndependentCommands(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		plan        func(legacy.Text) (userVisitWritePlan, error)
		write       func(*WAPUserBLL, context.Context, legacy.Text) (int64, error)
		pending     error
	}{{"end", "islock", planWAPBookEndWrite, (*WAPUserBLL).UpdateWAPBookEndSQL, ErrWAPBookEndWritePending}, {"down", "isdown", planWAPBookDownWrite, (*WAPUserBLL).UpdateWAPBookDownSQL, ErrWAPBookDownWritePending}} {
		t.Run(tc.name, func(t *testing.T) {
			sources := append([]string{"update wap_bbs set " + tc.field + "=2,whylock='reason' where userid=1000 and id=101"}, bookLockWriteSources[1:]...)
			for fail := 0; fail <= len(sources); fail++ {
				connection, mock := userVisitWriteTestConnection(t)
				decoy, unused := userVisitReadTestConnection(t)
				connection.Users.DB = decoy.CommandDB
				bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
				cause, completed := errors.New("later command failed"), 0
				for i, source := range sources {
					plan, err := tc.plan(legacy.TextFromString(source))
					if err != nil {
						t.Fatal(err)
					}
					expectBookLockGuard(t, mock, plan.table)
					args := make([]driver.Value, len(plan.args))
					for j, a := range plan.args {
						args[j] = a
					}
					exec := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...)
					if fail == i+1 {
						exec.WillReturnError(cause)
					} else {
						exec.WillReturnResult(driver.RowsAffected(0))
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
					t.Fatal("saved owner changed", err)
				}
			}
			for _, count := range []int64{0, 1, 2, math.MaxInt32, math.MaxInt32 + 1, -1} {
				connection, mock := userVisitWriteTestConnection(t)
				plan, _ := tc.plan(legacy.TextFromString(sources[0]))
				expectBookLockGuard(t, mock, plan.table)
				mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("2", "reason", "1000", "101").WillReturnResult(driver.RowsAffected(count))
				n, err := tc.write(&WAPUserBLL{dal: &wapUserDAL{connection: connection}}, context.Background(), legacy.TextFromString(sources[0]))
				if count >= 0 && count <= math.MaxInt32 {
					if n != count || err != nil {
						t.Fatal(n, err)
					}
				} else if !errors.Is(err, tc.pending) {
					t.Fatal("unproved Int32 row count", err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
