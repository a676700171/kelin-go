package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookChangeWriteNarrowQuotedTargetAndLog(t *testing.T) {
	for _, target := range []string{"0", "0012", "+12", "-1", "9223372036854775807", "-9223372036854775808"} {
		source := "update wap_bbs set book_classid='" + target + "',whylock='a''b' where userid=1000 and id=101"
		plan, err := planWAPBookChangeWrite(legacy.TextFromString(source))
		if err != nil || plan.table != "wap_bbs" || plan.insert || !reflect.DeepEqual(plan.args, []any{target, "a'b", "1000", "101"}) || strings.Contains(plan.query, "islock") {
			t.Fatal(plan, err)
		}
		if _, err := planWAPBookLockWrite(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBookLockWritePending) {
			t.Fatal("old lock scope widened", err)
		}
	}
	for _, target := range []string{"", "+", " 12", "12 ", "1.0", "1e2", "9223372036854775808", "abc", "\x00"} {
		source := "update wap_bbs set book_classid='" + target + "',whylock='r' where userid=1000 and id=101"
		if _, err := planWAPBookChangeWrite(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBookChangeWritePending) {
			t.Fatal("unproven native target conversion accepted", target, err)
		}
	}
	for _, source := range []string{
		"update wap_bbs set book_classid=12,whylock='r' where userid=1000 and id=101",
		"update wap_bbs set book_classid=N'12',whylock='r' where userid=1000 and id=101",
		"update wap_bbs set book_classid='12',whylock='r' where id=101",
		"update wap_bbs set book_classid='12',whylock='r' where userid=1000 and id=101 and book_classid=1",
		"update wap_bbs set book_classid='12',whylock='r' where userid=1000 and id=101;delete from user",
		bookLockWriteSources[0], bookLockWriteSources[1], visitInsertLogOriginal,
	} {
		if _, err := planWAPBookChangeWrite(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBookChangeWritePending) {
			t.Fatal(source, err)
		}
	}
	plan, err := planWAPBookChangeWrite(legacy.TextFromString(bookLockWriteSources[2]))
	if err != nil || plan.table != "wap_log" || !plan.insert {
		t.Fatal(plan, err)
	}
	if _, err := planWAPVisitInsert(legacy.TextFromString(bookLockWriteSources[2])); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("ordinary Visit log scope widened", err)
	}
}

func TestWAPBookChangeWriteSavedIndependentZeroMatch(t *testing.T) {
	sources := []string{"update wap_bbs set book_classid='12',whylock='reason' where userid=1000 and id=101", bookLockWriteSources[2]}
	for fail := 0; fail <= 2; fail++ {
		connection, mock := userVisitWriteTestConnection(t)
		decoy, unused := userVisitReadTestConnection(t)
		connection.Users.DB = decoy.CommandDB
		b := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		completed, failure := 0, errors.New("later original command error")
		for i, source := range sources {
			plan, err := planWAPBookChangeWrite(legacy.TextFromString(source))
			if err != nil {
				t.Fatal(err)
			}
			expectBookLockGuard(t, mock, plan.table)
			args := make([]driver.Value, len(plan.args))
			for j, arg := range plan.args {
				args[j] = arg
			}
			exec := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...)
			if fail == i+1 {
				exec.WillReturnError(failure)
			} else {
				exec.WillReturnResult(driver.RowsAffected(0))
			}
			n, err := b.UpdateWAPBookChangeSQL(context.Background(), legacy.TextFromString(source))
			if fail == i+1 {
				if !errors.Is(err, failure) {
					t.Fatal(err)
				}
				break
			}
			if n != 0 || err != nil {
				t.Fatal(n, err)
			}
			completed++
		}
		want := 2
		if fail > 0 {
			want = fail - 1
		}
		if completed != want {
			t.Fatal(completed, want)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal("saved command owner changed", err)
		}
	}
}
