package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeOwnerRenameTestInput() NativeAdminOwnerRenameInput {
	return NativeAdminOwnerRenameInput{SiteID: 1000, UserID: 1000, Role: "00", DeploymentVersion: "2", OldUsername: "OLD ", NewUsername: "new"}
}

func TestNativeAdminOwnerRenamePlanPreservesOriginalNewNameDomain(t *testing.T) {
	for _, name := range []string{"", " ", "new", "\u4e2d\u6587", " a b ", "x<&>"} {
		input := nativeOwnerRenameTestInput()
		input.NewUsername = name
		key, err := nativeAdminOwnerRenamePlan(input)
		if err != nil || key != "old" {
			t.Fatal("registration-style validation narrowed original rename", name, key, err)
		}
	}
	for _, scenario := range []string{"site", "user", "role", "version0", "version1", "version-missing", "invalid-new"} {
		input := nativeOwnerRenameTestInput()
		switch scenario {
		case "site":
			input.SiteID = 1001
		case "user":
			input.UserID = 1001
		case "role":
			input.Role = "01"
		case "version0":
			input.DeploymentVersion = "0"
		case "version1":
			input.DeploymentVersion = "1"
		case "version-missing":
			input.DeploymentVersion = ""
		case "invalid-new":
			input.NewUsername = string([]byte{0xff})
		}
		if _, err := nativeAdminOwnerRenamePlan(input); err == nil {
			t.Fatal("scope or text not admitted", scenario)
		}
	}
}

func TestNativeAdminOwnerRenameConstructorRejectsUnqualifiedPools(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, pool := range []NativeAdminDirectPool{{}, {ReadDB: db, CommandDB: db}, {ReadDB: db}} {
		if _, err := NewNativeAdminOwnerRenameRepository(pool); err == nil {
			t.Fatal("unqualified pool enabled rename")
		}
	}
	var store *NativeAdminOwnerRenameRepository
	result, err := store.RenameNativeAdminOwner(context.Background(), nativeOwnerRenameTestInput())
	if err == nil || result.Attempted || result.Complete {
		t.Fatal("nil store executed rename", result, err)
	}
}

func nativeOwnerRenameTestConn(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = conn.Close()
		_ = db.Close()
	})
	return conn, mock
}

func nativeOwnerRenameExpectOwner(mock sqlmock.Sqlmock, name string) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `siteid`,`LockUser`,`managerlvl`,`username` FROM `user` WHERE `userid`=?")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"siteid", "LockUser", "managerlvl", "username"}).AddRow(1000, 0, "00", name))
}

func nativeOwnerRenameTargetSQL(table, id, name string) string {
	return "SELECT `" + id + "`,`" + name + "` FROM `" + table + "` WHERE " + vcountVisitStoredKeySQL("`"+name+"`") + "=CAST(? AS BINARY) ORDER BY `" + id + "`"
}

func nativeOwnerRenameExpectWrite(t *testing.T, mock sqlmock.Sqlmock, table, id, name, owner string, ids []int64, failure string) {
	t.Helper()
	query, args, err := nativeAdminOwnerRenameWriteSQL(table, name, "old", "new", owner)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(query, "t.`siteid`") || strings.Contains(query, "t.`userid`=?") {
		t.Fatal("global source target predicate became site/user-scoped")
	}
	expected := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectUsersTestArgs(args)...)
	if failure == "write" {
		expected.WillReturnError(errors.New("private transport uncertainty"))
		return
	}
	if failure == "matched" {
		expected.WillReturnResult(sqlmock.NewResult(0, int64(len(ids)+1)))
		return
	}
	expected.WillReturnResult(sqlmock.NewResult(0, int64(len(ids))))
	for _, target := range ids {
		rows := sqlmock.NewRows([]string{name})
		if failure == "readback" {
			rows.AddRow("changed")
		} else {
			rows.AddRow("new")
		}
		mock.ExpectQuery(regexp.QuoteMeta("SELECT CAST(`" + name + "` AS BINARY) FROM `" + table + "` WHERE `" + id + "`=?")).WithArgs(target).WillReturnRows(rows)
		if failure == "readback" {
			return
		}
	}
	nativeOwnerRenameExpectOwner(mock, "new")
}

func TestNativeAdminOwnerRenameTargetsRejectNullDuplicateAndUnsupportedComparison(t *testing.T) {
	for _, scenario := range []string{"null", "duplicate", "unsupported", "wrong-key", "ok"} {
		t.Run(scenario, func(t *testing.T) {
			conn, mock := nativeOwnerRenameTestConn(t)
			rows := sqlmock.NewRows([]string{"userid", "username"})
			switch scenario {
			case "null":
				rows.AddRow(1000, nil)
			case "duplicate":
				rows.AddRow(1000, "old").AddRow(1000, "OLD")
			case "unsupported":
				rows.AddRow(1000, "\u4e2d")
			case "wrong-key":
				rows.AddRow(1000, "other")
			case "ok":
				rows.AddRow(1000, "\uff2fLD").AddRow(71, "old ")
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeOwnerRenameTargetSQL("user", "userid", "username"))).WithArgs("old").WillReturnRows(rows).RowsWillBeClosed()
			targets, err := nativeAdminOwnerRenameTargets(context.Background(), conn, "user", "userid", "username", "old")
			if scenario == "ok" {
				if err != nil || len(targets) != 2 {
					t.Fatal(targets, err)
				}
			} else if err == nil {
				t.Fatal("ambiguous/unproved match admitted", scenario)
			}
		})
	}
}

func TestNativeAdminOwnerRenameWriteRequiresMatchedCountAndExactReadback(t *testing.T) {
	for _, failure := range []string{"write", "matched", "readback", ""} {
		t.Run(failure, func(t *testing.T) {
			conn, mock := nativeOwnerRenameTestConn(t)
			nativeOwnerRenameExpectWrite(t, mock, "user", "userid", "username", "OLD ", []int64{1000, 71}, failure)
			matched, err := nativeAdminOwnerRenameWrite(context.Background(), conn, "user", "userid", "username", "old", "new", "OLD ", []nativeAdminOwnerRenameTarget{{id: 1000, name: "OLD "}, {id: 71, name: "old"}})
			if failure == "" {
				if err != nil || matched != 2 {
					t.Fatal(matched, err)
				}
			} else if err == nil {
				t.Fatal("uncertain rename looked complete", failure)
			}
		})
	}
}

func TestNativeAdminOwnerRenameTwoCommandsPreserveConfirmedPrefixWithoutRetry(t *testing.T) {
	for _, scenario := range []string{"ok", "counter-read", "counter-write", "counter-readback"} {
		t.Run(scenario, func(t *testing.T) {
			conn, mock := nativeOwnerRenameTestConn(t)
			expectNativeAdminOperationGuard(t, mock, "user")
			expectNativeAdminOperationGuard(t, mock, "vcount")
			nativeOwnerRenameExpectOwner(mock, "OLD ")
			mock.ExpectQuery(regexp.QuoteMeta(nativeOwnerRenameTargetSQL("user", "userid", "username"))).WithArgs("old").WillReturnRows(sqlmock.NewRows([]string{"userid", "username"}).AddRow(1000, "OLD ").AddRow(71, "old")).RowsWillBeClosed()
			expectNativeAdminDirectBinding(mock)
			nativeOwnerRenameExpectWrite(t, mock, "user", "userid", "username", "OLD ", []int64{1000, 71}, "")
			counter := mock.ExpectQuery(regexp.QuoteMeta(nativeOwnerRenameTargetSQL("vcount", "vid", "vuser"))).WithArgs("old")
			if scenario == "counter-read" {
				counter.WillReturnError(errors.New("private counter read failure"))
			} else {
				counter.WillReturnRows(sqlmock.NewRows([]string{"vid", "vuser"}).AddRow(9, "old")).RowsWillBeClosed()
				expectNativeAdminDirectBinding(mock)
				failure := ""
				if scenario == "counter-write" {
					failure = "write"
				}
				if scenario == "counter-readback" {
					failure = "readback"
				}
				nativeOwnerRenameExpectWrite(t, mock, "vcount", "vid", "vuser", "new", []int64{9}, failure)
			}
			store := NativeAdminOwnerRenameRepository{Pool: NativeAdminDirectPool{Binding: nativeAdminDirectTestBinding()}}
			result, err := store.renameOnLease(context.Background(), conn, nativeOwnerRenameTestInput(), "old")
			if scenario == "ok" {
				if err != nil || !result.Attempted || !result.Complete || result.ConfirmedCommands != 2 || result.UserMatched != 2 || result.CounterMatched != 1 {
					t.Fatal(result, err)
				}
			} else if err == nil || !result.Attempted || result.Complete || result.ConfirmedCommands != 1 || result.UserMatched != 2 {
				t.Fatal("first confirmed global command was lost or fake complete issued", result, err)
			}
		})
	}
}
