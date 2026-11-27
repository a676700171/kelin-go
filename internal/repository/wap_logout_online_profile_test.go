package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func logoutNewOnlineDDL(t *testing.T, table string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "online_visit_"+table+"_20261107.sql"))
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSuffix(string(raw), "\n")
	expected := map[string]string{
		"user":   "FD901532F31B99709B0755831077F72654A6162A58989CB2CD300BBA2D21E454",
		"fcount": "8885E16B9DECF2D7FB497747648D435AAC82B693DAE407B4A9AE749A5FB445B7",
	}[table]
	if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != expected {
		t.Fatal("complete saved online schema changed", table)
	}
	return ddl
}

func TestWAPLogoutOnlineNewFullProfiles(t *testing.T) {
	for _, table := range []string{"user", "fcount"} {
		ddl := logoutNewOnlineDDL(t, table)
		prove := logoutCommandDDLProven(table)
		if prove == nil || !prove(ddl) {
			t.Fatal("complete independently observed online DDL rejected", table)
		}
		for _, mutation := range []string{
			strings.Replace(ddl, "bigint", "int", 1),
			strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1),
			strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
			strings.Replace(ddl, "DEFAULT '0'", "DEFAULT '1'", 1),
			ddl + "\n",
		} {
			if mutation == ddl || prove(mutation) {
				t.Fatal("unknown type/collation/row/default mutation admitted", table)
			}
		}
	}
}

func TestWAPLogoutOnlineNewScopeIsolation(t *testing.T) {
	for _, table := range []string{"vcount", "wap_log", "wap2_style", "unknown"} {
		if logoutCommandDDLProven(table) != nil {
			t.Fatal("non-logout table admitted", table)
		}
	}
	if userVisitWriteDDLProven(logoutNewOnlineDDL(t, "user")) || fcountVisitWriteDDLProven(logoutNewOnlineDDL(t, "fcount")) {
		t.Fatal("shared write guard widened")
	}
}

func TestWAPLogoutOnlineNewOriginalCommandBoundary(t *testing.T) {
	for _, source := range []string{
		"delete from fcount where userid=1000",
		"update [user] set SidTimeOut=null where userid=1000",
	} {
		plan, err := planWAPLogoutWriteCandidate(legacy.TextFromString(source))
		if err != nil || logoutCommandDDLProven(plan.table) == nil || len(plan.args) != 1 {
			t.Fatal("original logout command not scoped", err)
		}
	}
	for _, source := range []string{
		"delete from fcount",
		"delete from fcount where userid=1000 or userid=1001",
		"update [user] set money=0 where userid=1000",
		"update [user] set SidTimeOut=null where siteid=1000",
		"delete from fcount where userid=1000; delete from fcount",
	} {
		if _, err := planWAPLogoutWriteCandidate(legacy.TextFromString(source)); err == nil {
			t.Fatal("expanded logout grammar admitted", source)
		}
	}
}

func logoutNewGuard(mock sqlmock.Sqlmock, table, ddl string, triggers int) {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin_wapq", "NONE", 65536))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, ddl))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin_wapq`.`" + table + "` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(triggers))
}

func TestWAPLogoutOnlineNewGuardedWrites(t *testing.T) {
	for _, table := range []string{"user", "fcount"} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/fail=%t", table, fail), func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				owner := &WAPBLLConnection{CommandDB: db}
				logoutNewGuard(mock, table, logoutNewOnlineDDL(t, table), 0)
				source, query := "delete from fcount where userid=1000", "DELETE FROM `fcount` WHERE `userid`=CAST(? AS DECIMAL(38,0))"
				if table == "user" {
					source, query = "update [user] set SidTimeOut=null where userid=1000", "UPDATE `user` SET `SidTimeOut`=NULL WHERE `userid`=CAST(? AS DECIMAL(38,0))"
				}
				failure := errors.New("independent logout SQL failure")
				exec := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs("1000")
				if fail {
					exec.WillReturnError(failure)
				} else {
					// Original void execution ignores both zero matches and counts.
					exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("result must not be inspected")))
				}
				err = owner.ExecuteWAPLogoutNonQueryCandidate(context.Background(), 1, legacy.TextFromString(source))
				if fail && !errors.Is(err, failure) || !fail && err != nil {
					t.Fatal("original void execution/error behavior changed", err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestWAPLogoutOnlineNewRefuseTriggerAndSession(t *testing.T) {
	for _, kind := range []string{"trigger", "session"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if kind == "trigger" {
				logoutNewGuard(mock, "fcount", logoutNewOnlineDDL(t, "fcount"), 1)
			} else {
				mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin_wapq", "NONE", 65536))
			}
			owner := &WAPBLLConnection{CommandDB: db}
			if err := owner.ExecuteWAPLogoutNonQueryCandidate(context.Background(), 1, legacy.TextFromString("delete from fcount where userid=1000")); !errors.Is(err, auth.ErrWAPLogoutPending) {
				t.Fatal("unsafe trigger/session admitted", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
