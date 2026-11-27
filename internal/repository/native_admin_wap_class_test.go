package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminWAPClassModifyExactTenColumnsNoScalarOrMatchedOne(t *testing.T) {
	for _, branch := range []string{"matched", "zero", "result-unreadable", "execution-error"} {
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
			in := NativeAdminWAPClassModifyInput{SiteID: 1000, ClassID: 71, Name: " literal'name ", TypeID: 9,
				AdminUsername: "3|4", IsModel: 10, IsHidden: 1, Password: "pwd", NeedMoney: "2", SubMoney: "1", AllowUser: "5|6", Rank: -2}
			exec := mock.ExpectExec(regexp.QuoteMeta(nativeAdminWAPClassModifySQL)).WithArgs(in.Name, int64(9), "3|4", int64(10), int64(1), "pwd", "2", "1", "5|6", int64(-2), int64(1000), int64(71))
			switch branch {
			case "execution-error":
				exec.WillReturnError(errors.New("update failed"))
			case "result-unreadable":
				exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("must not read scalar or rowcount")))
			case "zero":
				exec.WillReturnResult(sqlmock.NewResult(0, 0))
			default:
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
			}
			out, err := nativeAdminWAPClassModifyOnLease(context.Background(), conn, in)
			if !out.Started || !out.RetryForbidden || out.Completed != (branch != "execution-error") || (err != nil) != (branch == "execution-error") {
				t.Fatal("original UPDATE execution/ignored result changed", out, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, forbidden := range []string{"creatdate", "childid", "siterowremark", "@@IDENTITY", "RETURNING"} {
		if strings.Contains(nativeAdminWAPClassModifySQL, forbidden) {
			t.Fatal("added non-original modification", forbidden)
		}
	}
}

func TestNativeAdminWAPClassModifyLocalDDLAndTriggerGuard(t *testing.T) {
	if !nativeAdminWAPClassModifyDDLProven(groupViewCapturedClassDDL) || wapIndexEditClassDDLProven(groupViewCapturedClassDDL) {
		t.Fatal("existing UPDATE did not keep a scoped complete schema witness")
	}
	for _, change := range [][2]string{
		{"`creatdate` datetime DEFAULT NULL", "`creatdate` timestamp DEFAULT NULL"},
		{"`total` bigint NOT NULL DEFAULT '0'", "`total` bigint NOT NULL DEFAULT '1'"},
		{"`classname` varchar(50)", "`classname` varchar(49)"},
		{"PRIMARY KEY (`classid`)", "KEY (`classid`)"},
	} {
		mutated := strings.Replace(groupViewCapturedClassDDL, change[0], change[1], 1)
		if mutated == groupViewCapturedClassDDL || nativeAdminWAPClassModifyDDLProven(mutated) {
			t.Fatal("unqualified metadata accepted", change)
		}
	}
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
	if err := guardWAPWriteTableMetadata(context.Background(), conn, "class", nativeAdminWAPClassModifyDDLProven, "owned_mock"); err == nil {
		t.Fatal("trigger-bearing class table admitted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminWAPAllowlistOriginalTopOneNullEmptyMissing(t *testing.T) {
	for _, branch := range []string{"missing", "null", "empty", "literal", "failure"} {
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
			query := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminWAPClassAllowlistSQL)).WithArgs(int64(1000))
			rows := sqlmock.NewRows([]string{"systype"})
			switch branch {
			case "null":
				rows.AddRow(nil)
			case "empty":
				rows.AddRow("")
			case "literal":
				rows.AddRow(",4,09,AbC,")
			case "failure":
				query.WillReturnError(errors.New("original allowlist read failed"))
			}
			if branch != "failure" {
				query.WillReturnRows(rows)
			}
			value, err := nativeAdminWAPModuleAllowlistOnLease(context.Background(), conn, 1000)
			if (err != nil) != (branch == "failure") || branch == "literal" && value != ",4,09,AbC," || branch != "literal" && value != "" {
				t.Fatal("allowlist scalar semantics changed", value, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminWAPModulesOriginalThreePropertiesNullListAndRankOnlyOrder(t *testing.T) {
	for _, branch := range []string{"empty", "rows", "null-id", "bad-id", "failure"} {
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
			query := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminWAPClassModulesSQL))
			rows := sqlmock.NewRows([]string{"typeid", "typename", "typepath"})
			switch branch {
			case "rows":
				rows.AddRow("9", "raw<&name", "bbs/index.aspx").AddRow("4", nil, nil)
			case "null-id":
				rows.AddRow(nil, "null id", "")
			case "bad-id":
				rows.AddRow("9.1", "bad id", "")
			case "failure":
				query.WillReturnError(errors.New("original list read failed"))
			}
			if branch != "failure" {
				query.WillReturnRows(rows)
			}
			out, err := nativeAdminWAPModulesOnLease(context.Background(), conn)
			if (err != nil) != (branch == "null-id" || branch == "bad-id" || branch == "failure") {
				t.Fatal("original module projection parse changed", out, err)
			}
			if branch == "empty" && out != nil {
				t.Fatal("original no-row null list became empty")
			}
			if branch == "rows" && (len(out) != 2 || out[0].TypeID != 9 || out[0].Name != "raw<&name" || out[0].Path != "bbs/index.aspx" || out[1].TypeID != 4 || out[1].Name != "" || out[1].Path != "") {
				t.Fatal("rank-only order/raw/null text changed", out)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
