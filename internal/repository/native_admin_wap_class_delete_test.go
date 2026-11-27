package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminWAPClassDeleteIsExactlyScopedSingleStatement(t *testing.T) {
	for _, branch := range []string{"matched", "zero", "result-unreadable", "execution-error", "root-zero"} {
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
			in := NativeAdminWAPClassDeleteInput{SiteID: 1000, ClassID: 71}
			if branch == "root-zero" {
				in.ClassID = 0
			}
			exec := mock.ExpectExec(regexp.QuoteMeta(nativeAdminWAPClassDeleteSQL)).WithArgs(in.ClassID, in.SiteID)
			switch branch {
			case "zero", "root-zero":
				exec.WillReturnResult(sqlmock.NewResult(0, 0))
			case "result-unreadable":
				exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("must not read result")))
			case "execution-error":
				exec.WillReturnError(errors.New("actual delete failure"))
			default:
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
			}
			out, err := nativeAdminWAPClassDeleteOnLease(context.Background(), conn, in)
			if !out.Started || !out.RetryForbidden || out.Completed != (branch != "execution-error") || (err != nil) != (branch == "execution-error") {
				t.Fatal("original single DELETE/ignored rowcount changed", out, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("extra child/content/transaction/retry query occurred", err)
			}
		})
	}
	for _, forbidden := range []string{"childid", "wap_bbs", "wap_album", ";", "RETURNING", "LIMIT", "ORDER BY"} {
		if strings.Contains(nativeAdminWAPClassDeleteSQL, forbidden) {
			t.Fatal("DELETE added non-original recursive/content semantics", forbidden)
		}
	}
}

func TestNativeAdminWAPClassDeleteRequiresCompleteLocalDDLAndTriggerAbsence(t *testing.T) {
	if !nativeAdminWAPClassDeleteDDLProven(groupViewCapturedClassDDL) || wapIndexEditClassDDLProven(groupViewCapturedClassDDL) {
		t.Fatal("DELETE either relaxed global defaults or lost existing-row witness")
	}
	for _, change := range [][2]string{
		{"PRIMARY KEY (`classid`)", "KEY (`classid`)"},
		{"`classname` varchar(50)", "`classname` varchar(49)"},
		{"`creatdate` datetime DEFAULT NULL", "`creatdate` timestamp DEFAULT NULL"},
	} {
		changed := strings.Replace(groupViewCapturedClassDDL, change[0], change[1], 1)
		if changed == groupViewCapturedClassDDL || nativeAdminWAPClassDeleteDDLProven(changed) {
			t.Fatal("unproven physical class DDL accepted", change)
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
	if err := guardWAPWriteTableMetadata(context.Background(), conn, "class", nativeAdminWAPClassDeleteDDLProven, "owned_mock"); err == nil {
		t.Fatal("class trigger could perform non-original content cleanup")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminWAPClassDeleteRejectsIncomingPhysicalCleanup(t *testing.T) {
	for _, branch := range []string{"no-cascade", "cascade", "metadata-error", "table-only-select", "partial-revoke", "escaped-schema"} {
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
			grants := sqlmock.NewRows([]string{"grant"})
			switch branch {
			case "table-only-select":
				grants.AddRow("GRANT SELECT ON `owned_mock`.`class` TO 'fixture'@'localhost'")
			case "partial-revoke":
				grants.AddRow("GRANT SELECT ON *.* TO 'fixture'@'localhost'").AddRow("REVOKE SELECT ON `owned_mock`.`content` FROM 'fixture'@'localhost'")
			case "escaped-schema":
				grants.AddRow("GRANT SELECT ON `owned\\_mock`.* TO 'fixture'@'localhost'")
			default:
				grants.AddRow("GRANT SELECT, INSERT, DELETE ON `owned_mock`.* TO 'fixture'@'localhost'")
			}
			mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(grants)
			if branch == "escaped-schema" {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
			}
			if branch != "table-only-select" && branch != "partial-revoke" {
				query := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminWAPClassDeleteReferencesSQL))
				if branch == "metadata-error" {
					query.WillReturnError(errors.New("metadata unavailable"))
				} else {
					count := 0
					if branch == "cascade" {
						count = 1
					}
					query.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
				}
			}
			err = guardNativeAdminWAPClassDeleteReferences(context.Background(), conn, "owned_mock")
			if (err == nil) != (branch == "no-cascade" || branch == "escaped-schema") {
				t.Fatal("physical cleanup/metadata visibility guard changed", branch, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
