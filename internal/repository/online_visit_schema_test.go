package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func onlineVisitSchema(t *testing.T, table string) string {
	t.Helper()
	expected := map[string]string{
		"user":    "FD901532F31B99709B0755831077F72654A6162A58989CB2CD300BBA2D21E454",
		"fcount":  "8885E16B9DECF2D7FB497747648D435AAC82B693DAE407B4A9AE749A5FB445B7",
		"vcount":  "99959A72FCAD535FC12D52C8DA212C8A0EF6BEB98E7538BF2ABC717B44F49B4B",
		"wap_log": "B29190BE11D78F941CEED87DBF6C6AA9CE8F2019DB1ADB90DCC0DED86BF9B52E",
	}[table]
	raw, err := os.ReadFile(filepath.Join("testdata", "online_visit_"+table+"_20261107.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// The checked-in text adds one final LF; the saved SHOW value had none.
	ddl := strings.TrimSuffix(string(raw), "\n")
	if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != expected {
		t.Fatal("saved complete online schema changed")
	}
	return ddl
}

func TestOnlineVisitSchemaExact(t *testing.T) {
	for _, table := range []string{"user", "fcount", "vcount", "wap_log"} {
		t.Run(table, func(t *testing.T) {
			ddl := onlineVisitSchema(t, table)
			if !onlineVisitDDLProven(table, ddl) {
				t.Fatal("actual complete SHOW CREATE rejected")
			}
			for _, counter := range []string{"1", "1078", "9223372036854775807"} {
				changed := userVisitWriteAutoIncrement.ReplaceAllString(ddl, "AUTO_INCREMENT="+counter)
				if !onlineVisitDDLProven(table, changed) {
					t.Fatal("legitimate next-identity counter rejected")
				}
			}
			withoutCounter := userVisitWriteAutoIncrement.ReplaceAllString(ddl, "")
			withoutCounter = strings.Replace(withoutCounter, "ENGINE=InnoDB  DEFAULT", "ENGINE=InnoDB DEFAULT", 1)
			if !onlineVisitDDLProven(table, withoutCounter) {
				t.Fatal("omitted initial identity counter rejected")
			}
			for _, changed := range []string{
				strings.Replace(ddl, "CREATE TABLE `"+table+"`", "CREATE TABLE `other`", 1),
				strings.Replace(ddl, "varchar(", "varbinary(", 1),
				strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1),
				strings.Replace(ddl, "DEFAULT '0'", "DEFAULT '1'", 1),
				strings.Replace(ddl, "bigint", "int", 1),
				strings.Replace(ddl, "NOT NULL AUTO_INCREMENT", "NOT NULL", 1),
				strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
				strings.Replace(ddl, "  `HangBiaoShi` int DEFAULT NULL,\n", "", 1),
				strings.Replace(ddl, "KEY `", "KEY `changed_", 1),
				ddl + "\n",
			} {
				if changed == ddl || onlineVisitDDLProven(table, changed) {
					t.Fatal("schema/default/index mutation was ignored")
				}
			}
		})
	}
	if onlineVisitDDLProven("other", "") {
		t.Fatal("unknown table admitted")
	}
}

func TestOnlineVisitCommandScope(t *testing.T) {
	for _, table := range []string{"user", "fcount", "vcount", "wap_log"} {
		ddl := onlineVisitSchema(t, table)
		if !visitCommandDDLProven(userVisitWritePlan{table: table})(ddl) {
			t.Fatal("ordinary Visit command not admitted", table)
		}
	}
	userDDL := onlineVisitSchema(t, "user")
	charge, err := planWAPChargeMoneyWrite(legacy.TextFromString("update [user] set money=money-1 where siteid=1000 and userid=1001"))
	if err != nil || !charge.chargeMoney || visitCommandDDLProven(charge)(userDDL) {
		t.Fatal("financial plan accidentally gained online-schema acceptance", err)
	}
	if userVisitWriteDDLProven(userDDL) || fcountVisitWriteDDLProven(onlineVisitSchema(t, "fcount")) ||
		vcountVisitWriteDDLProven(onlineVisitSchema(t, "vcount")) || wapLogVisitWriteDDLProven(onlineVisitSchema(t, "wap_log")) {
		t.Fatal("old shared write guards were widened")
	}
	if visitCommandDDLProven(userVisitWritePlan{table: "unknown"}) != nil {
		t.Fatal("unknown command admitted")
	}
}

func TestOnlineVisitLoginSIDGuard(t *testing.T) {
	for _, triggers := range []int{0, 1} {
		t.Run(fmt.Sprint(triggers), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := NewWAPBLLRuntime(Users{DB: db, Timeout: time.Second}, nil)
			owner, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			adminTipExpectSession(mock, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin_runtime_work_abc", "NONE")
			adminTipExpectDDL(mock, "user", onlineVisitSchema(t, "user"))
			adminTipExpectGrants(mock, "GRANT UPDATE, TRIGGER ON `kelin\\_runtime\\_work\\_abc`.* TO `actor`@`127.0.0.1`")
			mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
			mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(triggers))
			if triggers == 0 {
				mock.ExpectExec(regexp.QuoteMeta(setSID)).WithArgs("0123456789ABCDEF", int64(1000), int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
			}
			err = owner.SetLoginSID(context.Background(), 1000, 1001, legacy.TextFromString("0123456789ABCDEF"))
			if (err == nil) != (triggers == 0) {
				t.Fatal("SID update/trigger guard differs", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOnlineVisitSavedCommandDispatch(t *testing.T) {
	sources := []legacy.Text{
		legacy.TextFromString(userVisitWriteOnline), legacy.TextFromString(fcountVisitWriteOriginal),
		legacy.TextFromString(visitInsertFcountOriginal), legacy.TextFromString(visitInsertLogOriginal),
	}
	for _, fixture := range readVcountVisitWriteOriginalCases(t) {
		if fixture.Native && fixture.Exception == nil {
			sources = append(sources, fixture.LogicalSQL.Replace("{table}", "vcount"))
			break
		}
	}
	if len(sources) != 5 {
		t.Fatal("native vcount statement fixture missing")
	}
	for i, source := range sources {
		for _, triggers := range []int{0, 1} {
			t.Run(fmt.Sprintf("%d/triggers_%d", i, triggers), func(t *testing.T) {
				plan, err := planWAPVisitWrite(source)
				if err != nil {
					t.Fatal(err)
				}
				connection, mock := userVisitWriteTestConnection(t)
				mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(sqlmock.NewRows(
					[]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).
					AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "2026-11-07 12:00:00.123456", "utf8mb4", "utf8mb4", "utf8mb4", "kelin_runtime_work_abc", "NONE"))
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + plan.table + "`")).WillReturnRows(
					sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(plan.table, onlineVisitSchema(t, plan.table)))
				adminTipExpectGrants(mock, "GRANT INSERT, UPDATE, TRIGGER ON `kelin\\_runtime\\_work\\_abc`.* TO `actor`@`127.0.0.1`")
				mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
				mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + plan.table + "'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(triggers))
				if triggers == 0 {
					if plan.insert {
						expectVisitInsertIdentityGuard(mock, 1, 1)
					}
					args := make([]driver.Value, len(plan.args))
					for i := range args {
						args[i] = plan.args[i]
					}
					mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(sqlmock.NewResult(10, 1))
				}
				affected, err := connection.ExecuteWAPUserVisitQuery(context.Background(), source)
				if (err == nil) != (triggers == 0) || triggers == 0 && affected != 1 || triggers != 0 && affected != 0 {
					t.Fatal("saved Visit command/trigger boundary differs", affected, err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
