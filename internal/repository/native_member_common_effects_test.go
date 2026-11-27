package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeCommonRepoMock(t *testing.T) (NativeMemberCommonEffectsRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeMemberCommonEffectsRepository{DB: db, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{"server", "owned", "actor@host"}}, mock
}
func nativeCommonRepoGuard(t *testing.T, mock sqlmock.Sqlmock, table string) {
	t.Helper()
	nativeOnlineBinding(mock, "server")
	if table != "class" {
		nativeOnlineTable(t, mock, table)
	} else {
		raw, err := os.ReadFile("testdata/wap_index_edit_class_ddl.txt")
		if err != nil {
			t.Fatal(err)
		}
		ddl := strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		if !wapIndexEditClassDDLProven(ddl) {
			t.Fatal("class witness not accepted")
		}
		mock.ExpectQuery("SHOW CREATE TABLE `class`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("class", ddl))
		mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `actor`@`host`"))
		mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)").WithArgs(table, table).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}
func TestNativeMemberCommonMedalCASAndUnrelatedFieldReadback(t *testing.T) {
	for _, variant := range []string{"success", "null", "conflict", "unrelated-drift", "exec-fail"} {
		t.Run(variant, func(t *testing.T) {
			r, mock := nativeCommonRepoMock(t)
			nativeCommonRepoGuard(t, mock, "user")
			before := driver.Value("old")
			expectedBefore := "old"
			var oldArg any = "old"
			if variant == "null" {
				before = nil
				expectedBefore = ""
				oldArg = nil
			}
			read := "SELECT * FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 2"
			mock.ExpectQuery(read).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"userid", "siteid", "moneyname", "money", "other"}).AddRow(1001, 1000, before, 50, "keep"))
			write := mock.ExpectExec("UPDATE `user` SET `moneyname`=? WHERE `siteid`=? AND `userid`=? AND BINARY `moneyname` <=> BINARY ?").WithArgs("old|gold", int64(1000), int64(1001), oldArg)
			if variant == "exec-fail" {
				write.WillReturnError(errors.New("controlled"))
			} else {
				affected := int64(1)
				if variant == "conflict" {
					affected = 0
				}
				write.WillReturnResult(sqlmock.NewResult(0, affected))
				if variant != "conflict" {
					other := "keep"
					if variant == "unrelated-drift" {
						other = "changed"
					}
					mock.ExpectQuery(read).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"userid", "siteid", "moneyname", "money", "other"}).AddRow(1001, 1000, "old|gold", 50, other))
				}
			}
			out, err := r.ApplyMedal(context.Background(), r.Binding, 1000, 1001, legacy.TextFromString(expectedBefore), legacy.TextFromString("old|gold"), "money-medal")
			ok := variant == "success" || variant == "null"
			if (err == nil) != ok || out.Confirmed != ok || !out.Attempted {
				t.Fatalf("out=%+v err=%v", out, err)
			}
		})
	}
}
func TestNativeMemberCommonClassNULLPreservedAndIncremented(t *testing.T) {
	for _, null := range []bool{false, true} {
		r, mock := nativeCommonRepoMock(t)
		nativeCommonRepoGuard(t, mock, "class")
		var before, after driver.Value = int64(4), int64(5)
		if null {
			before, after = nil, nil
		}
		read := "SELECT * FROM `class` WHERE `userid`=? AND `classid`=? LIMIT 2"
		mock.ExpectQuery(read).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"userid", "classid", "hits", "other"}).AddRow(1000, 7, before, "keep"))
		affected := int64(1)
		if null {
			affected = 0
		}
		mock.ExpectExec("UPDATE `class` SET `hits`=`hits`+1 WHERE `userid`=? AND `classid`=?").WithArgs(int64(1000), int64(7)).WillReturnResult(sqlmock.NewResult(0, affected))
		mock.ExpectQuery(read).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"userid", "classid", "hits", "other"}).AddRow(1000, 7, after, "keep"))
		out, err := r.IncrementClass(context.Background(), r.Binding, 1000, 7)
		if err != nil || !out.Confirmed {
			t.Fatalf("NULL=%v out=%+v err=%v", null, out, err)
		}
	}
}
func TestNativeMemberCommonDeleteUsesServerMinuteClockAndSiteScope(t *testing.T) {
	r, mock := nativeCommonRepoMock(t)
	nativeCommonRepoGuard(t, mock, "fcount")
	parameters, err := legacy.PrepareWAPDelOnlineParameters(legacy.TextFromString("1000"), legacy.TextFromString("20"), legacy.WAPDelOnlineSQLZeroEqual)
	if err != nil {
		t.Fatal(err)
	}
	clock := "2026-11-15 12:00:29.999999"
	mock.ExpectQuery("SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')").WillReturnRows(sqlmock.NewRows([]string{"clock"}).AddRow(clock))
	query := strings.ReplaceAll(wapDelOnlineSQL(true), "CURRENT_TIMESTAMP(6)", "CAST(? AS DATETIME(6))")
	read := "SELECT * FROM `fcount` WHERE " + strings.TrimPrefix(query, "DELETE FROM `fcount` WHERE ") + " ORDER BY `fid`"
	mock.ExpectQuery(read).WithArgs(clock, clock, clock, int64(*parameters.IntervalMinutes), *parameters.SiteID).WillReturnRows(sqlmock.NewRows([]string{"fid", "fuserid", "ftime"}).AddRow(7, 1000, "2026-11-15 11:00:00"))
	mock.ExpectExec(query).WithArgs(clock, clock, clock, int64(*parameters.IntervalMinutes), *parameters.SiteID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(read).WithArgs(clock, clock, clock, int64(*parameters.IntervalMinutes), *parameters.SiteID).WillReturnRows(sqlmock.NewRows([]string{"fid", "fuserid", "ftime"}))
	out, err := r.DeleteOnline(context.Background(), r.Binding, parameters)
	if err != nil || !out.Confirmed || out.Affected != 1 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}
func TestNativeMemberCommonBindingDriftStopsBeforeWrite(t *testing.T) {
	r, mock := nativeCommonRepoMock(t)
	nativeOnlineBinding(mock, "wrong-server")
	out, err := r.IncrementClass(context.Background(), r.Binding, 1000, 7)
	if err == nil || out.Attempted {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}
