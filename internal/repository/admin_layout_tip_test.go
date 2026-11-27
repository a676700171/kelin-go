package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const adminTipSessionSQL = "SELECT @@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"
const adminTipTriggerSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'"

type adminTipPlannerCase struct {
	source, query, table string
	args                 []any
	write                bool
}

func adminTipPlannerCases() []adminTipPlannerCase {
	var result []adminTipPlannerCase
	for _, target := range []struct{ table, column string }{
		{"user", "siteuptip"}, {"user", "sitedowntip"}, {"class", "introduce"}, {"class", "sitedowntip"},
	} {
		sourceWhere := " where userid=1000"
		queryWhere := " WHERE `userid`=CAST(? AS DECIMAL(38,0))"
		args := []any{"1000"}
		if target.table == "class" {
			sourceWhere = " where classid=-7 and userid=1000"
			queryWhere = " WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
			args = []any{"-7", "1000"}
		}
		result = append(result, adminTipPlannerCase{
			source: "select " + target.column + " as topdata from [" + target.table + "]" + sourceWhere,
			query:  "SELECT `" + target.column + "` AS `topdata` FROM `" + target.table + "`" + queryWhere,
			table:  target.table, args: args,
		})
		result = append(result, adminTipPlannerCase{
			source: "update [" + target.table + "] set " + target.column + "='a''b&[br]'" + sourceWhere,
			query:  "UPDATE `" + target.table + "` SET `" + target.column + "`=?" + queryWhere,
			table:  target.table, args: append([]any{"a'b&[br]"}, args...), write: true,
		})
	}
	return result
}

func TestAdminLayoutTipPlannerEightOriginalShapes(t *testing.T) {
	for n, c := range adminTipPlannerCases() {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			plan, err := planAdminLayoutTip(legacy.TextFromString(c.source))
			if err != nil || plan.query != c.query || plan.table != c.table || plan.write != c.write || !reflect.DeepEqual(plan.args, c.args) {
				t.Fatalf("plan=%+v err=%v want=%+v", plan, err, c)
			}
		})
	}
	for _, value := range []string{"0", "-9223372036854775808", "9223372036854775807"} {
		plan, err := planAdminLayoutTip(legacy.TextFromString("select introduce as topdata from [class] where classid=" + value + " and userid=" + value))
		if err != nil || !reflect.DeepEqual(plan.args, []any{value, value}) {
			t.Fatal("canonical SQL BIGINT text was changed", plan, err)
		}
	}
}

func TestAdminLayoutTipPlannerOriginalCP936UTF16Literals(t *testing.T) {
	// Reuse captured SQL Server UTF-16 expectations, not the adapter under test
	// as the expected-value generator. Escaping is only SQL literal framing.
	raw, err := os.ReadFile("../legacy/testdata/sql_semantics_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "C0FAE4DEEF97C42B312B6EBA9D10EBA263A3AAA8250F28DC4C0053590C08D548" {
		t.Fatal("original SQL CP936 evidence changed")
	}
	var fixture struct {
		Pairs []struct {
			ID      string
			Input   legacy.Text `json:"right_utf16"`
			Varchar legacy.Text `json:"varchar_utf16"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Pairs) != 54 {
		t.Fatal("incomplete original SQL CP936 evidence", err)
	}
	for _, c := range fixture.Pairs {
		for _, shape := range adminTipPlannerCases() {
			if !shape.write {
				continue
			}
			t.Run(c.ID+"/"+shape.table+"/"+shape.query, func(t *testing.T) {
				start, end, ok := strings.Cut(shape.source, "='a''b&[br]' where ")
				if !ok {
					t.Fatal("original planner literal frame missing")
				}
				source := append(legacy.TextFromString(start+"='"), c.Input.Replace("'", "''")...)
				source = append(source, legacy.TextFromString("' where "+end)...)
				want := append([]any{c.Varchar.String()}, shape.args[1:]...)
				plan, err := planAdminLayoutTip(source)
				if err != nil || plan.query != shape.query || !reflect.DeepEqual(plan.args, want) {
					t.Fatal("raw UTF16/non-N CP936 conversion or original predicates changed", plan.args, want, err)
				}
			})
		}
	}
	long := strings.Repeat("x ", 6000) + "  "
	for _, shape := range adminTipPlannerCases() {
		if !shape.write {
			continue
		}
		source := strings.Replace(shape.source, "'a''b&[br]'", "'"+long+"'", 1)
		plan, err := planAdminLayoutTip(legacy.TextFromString(source))
		if err != nil || !reflect.DeepEqual(plan.args, append([]any{long}, shape.args[1:]...)) {
			t.Fatal("longtext/trailing spaces were truncated", shape.table, err)
		}
	}
}

func TestAdminLayoutTipPlannerRejectedDomainStaysPending(t *testing.T) {
	read := "select siteuptip as topdata from [user] where userid=1000"
	write := "update [user] set siteuptip='raw' where userid=1000"
	inputs := []legacy.Text{nil, {}, {0xd800}}
	for _, source := range []string{
		"SELECT 1", "delete from [user] where userid=1000", "insert into [user] values(1)",
		read + ";SELECT 1", read + " -- ignored", read + " /* ignored */", read + " LIMIT 1",
		strings.Replace(read, "select", "[select]", 1), strings.Replace(read, "as", "[as]", 1), strings.Replace(read, "where", "[where]", 1),
		strings.Replace(read, "siteuptip", "username", 1), strings.Replace(read, "topdata", "other", 1),
		strings.Replace(read, "[user]", "[fcount]", 1), strings.Replace(read, "[user]", "dbo.[user]", 1),
		"select introduce as topdata from [user] where userid=1000",
		"select siteuptip as topdata from [class] where classid=7 and userid=1000",
		"select introduce as topdata from [class] where userid=1000 and classid=7",
		"select introduce as topdata from [class] where classid=7",
		"select introduce as topdata from [class] where classid=7 or userid=1000",
		write + " and classid=7", strings.Replace(write, "'raw'", "N'raw'", 1),
		strings.Replace(write, "'raw'", "NULL", 1), strings.Replace(write, "'raw'", "?", 1),
		strings.Replace(write, "'raw'", "'a'b'", 1), strings.Replace(write, "'raw'", "'unterminated", 1),
		strings.Replace(write, "'raw'", "'raw',sitedowntip='extra'", 1),
		strings.Replace(write, "'raw'", "'a'+'b'", 1),
	} {
		inputs = append(inputs, legacy.TextFromString(source))
	}
	for _, number := range []string{"00", "-0", "+1", "01", "1.0", "1e3", "9223372036854775808", "-9223372036854775809", "NULL", "'1000'", "1000+1", "(1000)", "1000\x00"} {
		inputs = append(inputs, legacy.TextFromString(strings.Replace(read, "1000", number, 1)))
	}
	for n, source := range inputs {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			_, err := planAdminLayoutTip(source)
			if !errors.Is(err, ErrAdminLayoutTipStoragePending) || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal("unsupported SQL fabricated a changed command or CLR error", source, err)
			}
		})
	}
}

func TestAdminLayoutTipQueryNULLBlankAndAllRowsFromSavedPool(t *testing.T) {
	for _, c := range adminTipPlannerCases() {
		if c.write {
			continue
		}
		for _, rows := range [][]driver.Value{{}, {nil}, {""}, {nil, "", "raw\x00<&", []byte("last ")}} {
			t.Run(c.table+"/"+c.source+fmt.Sprint(len(rows)), func(t *testing.T) {
				connection, mock := userVisitReadTestConnection(t)
				decoy, _ := userVisitReadTestConnection(t)
				connection.Users.DB = decoy.CommandDB
				values := sqlmock.NewRows([]string{"topdata"})
				want := []sql.NullString{}
				for _, row := range rows {
					values.AddRow(row)
					var cell sql.NullString
					if err := cell.Scan(row); err != nil {
						t.Fatal(err)
					}
					want = append(want, cell)
				}
				args := make([]driver.Value, len(c.args))
				for n, arg := range c.args {
					args[n] = arg
				}
				mock.ExpectQuery(regexp.QuoteMeta(c.query)).WithArgs(args...).WillReturnRows(values).RowsWillBeClosed()
				got, err := connection.QueryLayoutTip(context.Background(), legacy.TextFromString(c.source))
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatal("query collapsed SQL NULL/empty or discarded later rows", got, want, err)
				}
			})
		}
	}
}

func TestAdminLayoutTipQueryProviderFailuresReturnNoPartialRows(t *testing.T) {
	source := "select siteuptip as topdata from [user] where userid=1000"
	plan, err := planAdminLayoutTip(legacy.TextFromString(source))
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"query", "scan", "next", "close"} {
		t.Run(phase, func(t *testing.T) {
			connection, mock := userVisitReadTestConnection(t)
			failure := errors.New("controlled " + phase)
			expect := mock.ExpectQuery(regexp.QuoteMeta(plan.query)).WithArgs("1000")
			switch phase {
			case "query":
				expect.WillReturnError(failure)
			case "scan":
				expect.WillReturnRows(sqlmock.NewRows([]string{"topdata", "extra"}).AddRow("first", "extra")).RowsWillBeClosed()
			case "next":
				expect.WillReturnRows(sqlmock.NewRows([]string{"topdata"}).AddRow("first").AddRow("second").RowError(1, failure)).RowsWillBeClosed()
			case "close":
				expect.WillReturnRows(sqlmock.NewRows([]string{"topdata"}).AddRow("first").CloseError(failure)).RowsWillBeClosed()
			}
			got, err := connection.QueryLayoutTip(context.Background(), legacy.TextFromString(source))
			if got != nil || err == nil || phase != "scan" && !errors.Is(err, failure) {
				t.Fatal("provider failure fabricated partial success", got, err)
			}
		})
	}
}

func TestAdminLayoutTipQueryAndExecuteDoNotCrossModesOrInventFoundRows(t *testing.T) {
	connection, _ := userVisitReadTestConnection(t)
	for _, receiver := range []*WAPBLLConnection{nil, {}, connection} {
		if got, err := receiver.QueryLayoutTip(context.Background(), legacy.TextFromString("update [user] set siteuptip='raw' where userid=1000")); got != nil || !errors.Is(err, ErrAdminLayoutTipStoragePending) {
			t.Fatal("query accepted UPDATE/missing pool", got, err)
		}
		// sqlmock has no MySQL CLIENT_FOUND_ROWS handshake. Do not claim that
		// its unrelated Visit fixture flag proves this production pool registry.
		if got, err := receiver.ExecLayoutTip(context.Background(), legacy.TextFromString("update [user] set siteuptip='raw' where userid=1000")); got != 0 || !errors.Is(err, ErrAdminLayoutTipStoragePending) {
			t.Fatal("unproven matched-row pool was admitted", got, err)
		}
	}
}

func adminTipWitnessDDL(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	if !userVisitWriteDDLProven(ddl) {
		t.Fatal("existing full user DDL witness changed")
	}
	return ddl
}

func adminTipGuardConnection(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	connection, mock := userVisitReadTestConnection(t)
	conn, err := connection.CommandDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, mock
}

func adminTipExpectSession(mock sqlmock.Sqlmock, auto int, client, connection, results, catalog, role string) {
	mock.ExpectQuery(regexp.QuoteMeta(adminTipSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"auto", "client", "connection", "results", "catalog", "role"}).AddRow(auto, client, connection, results, catalog, role))
}

func adminTipExpectDDL(mock sqlmock.Sqlmock, observedTable, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(observedTable, ddl))
}

func adminTipExpectGrants(mock sqlmock.Sqlmock, grants ...string) {
	rows := sqlmock.NewRows([]string{"Grants"})
	for _, grant := range grants {
		rows.AddRow(grant)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(rows).RowsWillBeClosed()
}

func TestAdminLayoutTipUserGuardFullMetadataAndExistingTriggerVisibility(t *testing.T) {
	ddl := adminTipWitnessDDL(t)
	for n, grants := range [][]string{
		{"GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"},
		{"GRANT SELECT ON `kelin`.* TO `fixture`@`localhost`", "GRANT TRIGGER ON `kelin`.* TO `fixture`@`localhost`"},
		{"GRANT SELECT, TRIGGER ON *.* TO `fixture`@`localhost`"},
		{"GRANT ALL PRIVILEGES ON `kelin`.`user` TO `fixture`@`localhost`"},
	} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			conn, mock := adminTipGuardConnection(t)
			adminTipExpectSession(mock, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE")
			adminTipExpectDDL(mock, "user", ddl)
			adminTipExpectGrants(mock, grants...)
			mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
			if err := guardAdminLayoutTipUserWrite(context.Background(), conn); err != nil {
				t.Fatal("full witnessed metadata/visible zero triggers rejected", err)
			}
		})
	}
}

func TestAdminLayoutTipUserGuardSessionProfilesStayPending(t *testing.T) {
	for _, c := range []struct {
		name                                        string
		auto                                        int
		client, connection, results, catalog, roles string
	}{
		{"autocommit", 0, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"},
		{"client", 1, "latin1", "utf8mb4", "utf8mb4", "kelin", "NONE"},
		{"connection", 1, "utf8mb4", "utf8mb3", "utf8mb4", "kelin", "NONE"},
		{"results", 1, "utf8mb4", "utf8mb4", "latin1", "kelin", "NONE"},
		{"roles", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "`role`@`localhost`"},
		{"catalog", 1, "utf8mb4", "utf8mb4", "utf8mb4", "", "NONE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			conn, mock := adminTipGuardConnection(t)
			adminTipExpectSession(mock, c.auto, c.client, c.connection, c.results, c.catalog, c.roles)
			err := guardAdminLayoutTipUserWrite(context.Background(), conn)
			if !errors.Is(err, ErrAdminLayoutTipStoragePending) && !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unproved session profile admitted or changed error", err)
			}
		})
	}
}

func TestAdminLayoutTipUserGuardChangedDDLInvisibleOrExistingTriggersRefuse(t *testing.T) {
	ddl := adminTipWitnessDDL(t)
	for _, phase := range []string{"table", "ddl", "missing-grant", "wrong-table-grant", "wrong-catalog-grant", "revoke", "triggers"} {
		t.Run(phase, func(t *testing.T) {
			conn, mock := adminTipGuardConnection(t)
			adminTipExpectSession(mock, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE")
			table, observedDDL := "user", ddl
			if phase == "table" {
				table = "other"
			}
			if phase == "ddl" {
				observedDDL = strings.Replace(ddl, "ENGINE=InnoDB", "ENGINE=MyISAM", 1)
				if observedDDL == ddl {
					t.Fatal("DDL fixture not actually changed")
				}
			}
			adminTipExpectDDL(mock, table, observedDDL)
			if phase != "table" && phase != "ddl" {
				grant := "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"
				switch phase {
				case "missing-grant":
					grant = "GRANT SELECT, UPDATE ON `kelin`.`user` TO `fixture`@`localhost`"
				case "wrong-table-grant":
					grant = "GRANT TRIGGER ON `kelin`.`class` TO `fixture`@`localhost`"
				case "wrong-catalog-grant":
					grant = "GRANT TRIGGER ON `other`.* TO `fixture`@`localhost`"
				case "revoke":
					grant = "REVOKE TRIGGER ON `kelin`.* FROM `fixture`@`localhost`"
				}
				adminTipExpectGrants(mock, grant)
				if phase == "triggers" {
					mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(1))
				}
			}
			if err := guardAdminLayoutTipUserWrite(context.Background(), conn); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unproved metadata/trigger behavior admitted", err)
			}
		})
	}
}

func TestAdminLayoutTipUserGuardProviderFailureIsNotAuthorization(t *testing.T) {
	ddl := adminTipWitnessDDL(t)
	for _, phase := range []string{"session", "ddl", "grants", "grants-next", "trigger"} {
		t.Run(phase, func(t *testing.T) {
			conn, mock := adminTipGuardConnection(t)
			failure := errors.New("controlled metadata failure: " + phase)
			if phase == "session" {
				mock.ExpectQuery(regexp.QuoteMeta(adminTipSessionSQL)).WillReturnError(failure)
			} else {
				adminTipExpectSession(mock, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE")
				if phase == "ddl" {
					mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnError(failure)
				} else {
					adminTipExpectDDL(mock, "user", ddl)
					if phase == "grants" {
						mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnError(failure)
					} else if phase == "grants-next" {
						mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON *.* TO `fixture`@`localhost`").AddRow("next").RowError(1, failure)).RowsWillBeClosed()
					} else {
						adminTipExpectGrants(mock, "GRANT TRIGGER ON *.* TO `fixture`@`localhost`")
						mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnError(failure)
					}
				}
			}
			if err := guardAdminLayoutTipUserWrite(context.Background(), conn); !errors.Is(err, failure) {
				t.Fatal("provider metadata failure lost or granted access", err)
			}
		})
	}
}
