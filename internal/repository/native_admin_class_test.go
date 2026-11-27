package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminClassExplicitDateInsertDDLHasNoGlobalRelaxation(t *testing.T) {
	for _, ddl := range []string{toGroupViewQueryDDL(t, "class"), groupViewCapturedClassDDL} {
		if !nativeAdminClassExplicitDateInsertDDLProven(ddl) {
			t.Fatal("explicit-date INSERT rejected the captured complete class schema")
		}
	}
	if wapIndexEditClassDDLProven(groupViewCapturedClassDDL) {
		t.Fatal("global class writer metadata was relaxed")
	}
	for _, change := range [][2]string{
		{"`creatdate` datetime DEFAULT NULL", "`creatdate` datetime NOT NULL"},
		{"`total` bigint NOT NULL DEFAULT '0'", "`total` bigint NOT NULL DEFAULT '1'"},
		{"`classname` varchar(50)", "`classname` varchar(49)"},
		{"PRIMARY KEY (`classid`)", "KEY (`classid`)"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPRESSED"},
	} {
		mutated := strings.Replace(groupViewCapturedClassDDL, change[0], change[1], 1)
		if mutated == groupViewCapturedClassDDL || nativeAdminClassExplicitDateInsertDDLProven(mutated) {
			t.Fatal("unqualified INSERT schema/default change accepted", change)
		}
	}
}

func TestNativeAdminClassInsertLeaseExactDateIdentityAndFailureBoundary(t *testing.T) {
	for _, branch := range []string{"success", "exec", "identity", "zero"} {
		t.Run(branch, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			mock.ExpectQuery(regexp.QuoteMeta("SELECT CURRENT_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"clock"}).AddRow("2026-11-19 12:00:00"))
			input := AddClassInput{ParentID: 7, SiteID: 1000, TypeID: 4, IsModel: 10, IsHidden: 0,
				Name: "literal'name", AdminUsername: "manager", Password: "", RowRemark: "[br]", NeedMoney: "", SubMoney: "", AllowUser: ""}
			exec := mock.ExpectExec(regexp.QuoteMeta(addClassInsert)).WithArgs(int64(7), int64(1000), "literal'name", int64(4), "NetImages/no.gif", "manager", int64(10), int64(0), "", "[br]", "", "", "", "2026-11-19 12:00:00")
			switch branch {
			case "exec":
				exec.WillReturnError(errors.New("original INSERT failed"))
			case "identity":
				exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("identity unavailable after commit")))
			case "zero":
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
			default:
				exec.WillReturnResult(sqlmock.NewResult(91, 1))
			}
			out, err := nativeAdminClassInsertOnLease(context.Background(), conn, input)
			if !out.InsertStarted || !out.RetryForbidden || out.RankStarted || out.RankCompleted ||
				out.InsertCommitted != (branch != "exec") || (err == nil) != (branch == "success") ||
				branch == "success" && out.ClassID != 91 {
				t.Fatal("INSERT/identity prefix was retried or relabeled", out, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminClassExplicitDateInsertRetainsTriggerGate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", groupViewCapturedClassDDL))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `owned_mock`.* TO 'fixture'@'localhost'"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	if err := guardWAPWriteTableMetadata(context.Background(), conn, "class", nativeAdminClassExplicitDateInsertDDLProven, "owned_mock"); err == nil {
		t.Fatal("explicit-date INSERT admitted a trigger-bearing class table")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
