package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func onlineBBSViewSchema(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/online_wap_bbs_stage_c.sql")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "178C15AC1971315C44B2CFB79EF0E03CB99594CAB04A27D718A9E60731C9A223" {
		t.Fatal("complete online SHOW CREATE evidence changed")
	}
	return string(raw)
}

func TestOnlineBBSViewSchemaExact(t *testing.T) {
	ddl := onlineBBSViewSchema(t)
	if !onlineBBSViewDDLProven(ddl) || wapBBSXiNuHanDDLProven(ddl) {
		t.Fatal("online schema missing or old shared predicate widened")
	}
	for _, next := range []string{"1", "575", "9223372036854775807"} {
		if !onlineBBSViewDDLProven(strings.Replace(ddl, "AUTO_INCREMENT=574", "AUTO_INCREMENT="+next, 1)) {
			t.Fatal("changing next-identity counter rejected", next)
		}
	}
	if !onlineBBSViewDDLProven(strings.Replace(ddl, " AUTO_INCREMENT=574", "", 1)) {
		t.Fatal("omitted initial identity counter rejected")
	}
	for _, mutation := range [][2]string{
		{"CREATE TABLE `wap_bbs`", "CREATE TABLE `other`"},
		{"`book_click` bigint DEFAULT '0'", "`book_click` bigint unsigned DEFAULT '0'"},
		{"`book_click` bigint DEFAULT '0'", "`book_click` bigint NOT NULL DEFAULT '0'"},
		{"`book_click` bigint DEFAULT '0'", "`book_click` int DEFAULT '0'"},
		{"`book_click` bigint DEFAULT '0'", "`book_click` bigint DEFAULT '1'"},
		{"`userid` bigint", "`userid` bigint unsigned"},
		{"NOT NULL AUTO_INCREMENT", "NOT NULL"},
		{"UNIQUE KEY `PK_id`", "KEY `PK_id`"},
		{"(`userid`,`book_classid`)", "(`book_classid`,`userid`)"},
		{"  `MarkSixWin` int DEFAULT NULL,\n", ""},
		{"`myGetMoney` bigint NOT NULL DEFAULT '0'", "`myGetMoney` bigint NOT NULL DEFAULT '1'"},
		{"varchar(200)", "varchar(201)"},
		{"utf8mb4_bin", "utf8mb4_general_ci"},
		{"`reDate` datetime(3) DEFAULT NULL", "`reDate` datetime(3) DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
	} {
		changed := strings.Replace(ddl, mutation[0], mutation[1], 1)
		if changed == ddl || onlineBBSViewDDLProven(changed) {
			t.Fatal("schema mutation ignored", mutation[0])
		}
	}
	if onlineBBSViewDDLProven(ddl+"\n") || onlineBBSViewDDLProven("") {
		t.Fatal("non-witnessed DDL accepted")
	}
}

func TestOnlineBBSViewOriginalCommandScope(t *testing.T) {
	ddl := onlineBBSViewSchema(t)
	old, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"0", "1", "2", "+1", "-1", "3", "00", " 0"} {
		err := runWAPBBSXiNuHan(legacy.TextFromString("1000"), legacy.TextFromString("503"), legacy.TextFromString(typ), nil, func(command wapBBSXiNuHanCommand) (int64, error) {
			proven := wapBBSXiNuHanCommandDDLProven(command)
			if proven(ddl) != (typ == "0") || !proven(string(old)) {
				t.Fatal("counter scope or original schema changed", typ)
			}
			return 0, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if wapBBSXiNuHanCommandDDLProven(wapBBSXiNuHanCommand{Column: "book_click", Operator: "-"})(ddl) {
		t.Fatal("unreached decrement admitted")
	}
}

func expectOnlineBBSViewSession(mock sqlmock.Sqlmock, mode string) {
	mock.ExpectQuery("SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").
		WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).
			AddRow(mode, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin_runtime_work_scope", "NONE"))
}

func expectOnlineBBSViewDDL(mock sqlmock.Sqlmock, ddl string) {
	mock.ExpectQuery("SHOW CREATE TABLE `wap_bbs`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbs", ddl))
}

func TestOnlineBBSViewSharedGuardStillClosed(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	expectOnlineBBSViewSession(mock, "STRICT_TRANS_TABLES")
	expectOnlineBBSViewDDL(mock, onlineBBSViewSchema(t))
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := guardWAPBBSXiNuHan(context.Background(), conn); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("shared reply/lock/end/down entry gained online write permission", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOnlineBBSViewSavedExecutionGuards(t *testing.T) {
	for _, name := range []string{"success", "null-parameter", "zero-affected", "overflow", "ddl", "strict", "trigger", "partial-revokes", "missing-trigger-visibility", "other-counter", "found-rows"} {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			c := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: name != "found-rows"}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return c, nil }}
			owner, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("saved-online-view"))
			if err != nil {
				t.Fatal(err)
			}
			reachesWrite := name == "success" || name == "null-parameter" || name == "zero-affected" || name == "overflow"
			if name != "found-rows" {
				mode := "STRICT_TRANS_TABLES"
				if name == "strict" {
					mode = ""
				}
				expectOnlineBBSViewSession(mock, mode)
				if name != "strict" {
					ddl := onlineBBSViewSchema(t)
					if name == "ddl" {
						ddl = strings.Replace(ddl, "`book_click` bigint", "`book_click` int", 1)
					}
					expectOnlineBBSViewDDL(mock, ddl)
					if name != "ddl" && name != "other-counter" {
						grant := "GRANT SELECT, UPDATE, TRIGGER ON `kelin\\_runtime\\_work\\_scope`.* TO `actor`@`127.0.0.1`"
						if name == "missing-trigger-visibility" {
							grant = "GRANT SELECT, UPDATE ON `kelin\\_runtime\\_work\\_scope`.* TO `actor`@`127.0.0.1`"
						}
						mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant)).RowsWillBeClosed()
						if name != "missing-trigger-visibility" {
							partial := 0
							if name == "partial-revokes" {
								partial = 1
							}
							mock.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(partial))
							if partial == 0 {
								triggers := 0
								if name == "trigger" {
									triggers = 1
								}
								mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'").
									WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(triggers))
							}
						}
					}
				}
			}
			site, typ := legacy.TextFromString(" +01000 "), legacy.TextFromString("0")
			if name == "null-parameter" {
				site = nil
			}
			if name == "other-counter" {
				typ = legacy.TextFromString("1")
			}
			if reachesWrite {
				exec := mock.ExpectExec("UPDATE `wap_bbs` SET `book_click`=`book_click` + 1  WHERE `userid`=? AND `id`=?")
				if site == nil {
					exec.WithArgs(nil, int64(503))
				} else {
					exec.WithArgs(int64(1000), int64(503))
				}
				if name == "overflow" {
					exec.WillReturnError(&mysql.MySQLError{Number: 1690})
				} else {
					affected := int64(1)
					if name != "success" {
						affected = 0
					}
					exec.WillReturnResult(sqlmock.NewResult(0, affected))
				}
			}
			err = owner.UpdateXiNuHan(site, legacy.TextFromString("00503"), typ)
			if name == "overflow" {
				var original *WAPBBSListSQLError
				if !errors.As(err, &original) || original.Number != 8115 {
					t.Fatal("original overflow mapping changed", err)
				}
			} else if reachesWrite {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("unproven write did not stay pending", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
