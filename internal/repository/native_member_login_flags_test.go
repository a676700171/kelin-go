package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeMemberLoginFlagsTestStore(t *testing.T) (NativeMemberLoginFlagsRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeMemberLoginFlagsRepository{Runtime: &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}, nil
	}}}, mock
}

func expectNativeMemberLoginFlagsGuard(t *testing.T, mock sqlmock.Sqlmock, fixture string) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	session := "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"
	mock.ExpectQuery(regexp.QuoteMeta(session)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "2026-11-15 13:35:00.000000", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `fcount`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("fcount", ddl))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT INSERT, UPDATE, TRIGGER ON `kelin`.`fcount` TO `kelin`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='fcount'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeMemberLoginFlagsTestCells(userID int64, flag driver.Value) []driver.Value {
	return []driver.Value{int64(19), "2026", "11", "1", "15", "13", "2001:db8::1 ", "Chrome", "NT", "/login", "2026-11-15 13:35:00", "46", int64(1000), "owner", userID, "member", int64(7), "action", flag, nil}
}

func nativeMemberLoginFlagsTestRows(cells ...[]driver.Value) *sqlmock.Rows {
	rows := sqlmock.NewRows(nativeMemberLoginFlagColumns)
	for _, row := range cells {
		rows.AddRow(row...)
	}
	return rows
}

func expectNativeMemberLoginFlagsRead(mock sqlmock.Sqlmock, userID int64, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberLoginFlagReadSQL)).WithArgs(int64(1000), userID).WillReturnRows(rows)
}

func nativeMemberLoginFlagsTestCASArgs(userID int64, next string, cells []driver.Value) []driver.Value {
	args := []driver.Value{next, int64(1000), userID, "2001:db8::1"}
	for _, cell := range cells {
		if cell == nil {
			args = append(args, nil)
		} else {
			args = append(args, fmt.Sprint(cell))
		}
	}
	return args
}

func TestNativeMemberLoginFlagsReadAllowsAnonymousAndPreservesRealEmptyStates(t *testing.T) {
	for _, fixture := range []string{"mysql_wap_fcount_write_ddl.txt", "online_visit_fcount_20261107.sql"} {
		for _, scenario := range []string{"missing", "null", "empty", "flag", "other-ip", "null-ip"} {
			t.Run(fixture+"/"+scenario, func(t *testing.T) {
				store, mock := nativeMemberLoginFlagsTestStore(t)
				expectNativeMemberLoginFlagsGuard(t, mock, fixture)
				cells := nativeMemberLoginFlagsTestCells(0, "CPASS,~,~,ADMPASS,")
				want := ""
				switch scenario {
				case "null":
					cells[18] = nil
				case "empty":
					cells[18] = ""
				case "flag":
					want = "CPASS,~,~,ADMPASS,"
				case "other-ip":
					cells[6] = "2001:db8::2"
				case "null-ip":
					cells[6] = nil
				}
				rows := nativeMemberLoginFlagsTestRows(cells)
				if scenario == "missing" {
					rows = nativeMemberLoginFlagsTestRows()
				}
				expectNativeMemberLoginFlagsRead(mock, 0, rows)
				flag, err := store.ReadMemberLoginFlag(context.Background(), 1000, 0, "2001:DB8::1 ")
				if err != nil || flag == nil || flag.String() != want {
					t.Fatalf("flag=%v err=%v", flag, err)
				}
			})
		}
	}
}

func TestNativeMemberLoginFlagsReadRejectsAmbiguousOrMalformedStorage(t *testing.T) {
	for _, scenario := range []string{"duplicate", "unknown-ip", "invalid-utf8", "wrong-user", "missing-id", "projection", "row-error"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeMemberLoginFlagsTestStore(t)
			expectNativeMemberLoginFlagsGuard(t, mock, "mysql_wap_fcount_write_ddl.txt")
			cells := nativeMemberLoginFlagsTestCells(0, "~,")
			rows := nativeMemberLoginFlagsTestRows(cells)
			switch scenario {
			case "duplicate":
				duplicate := slices.Clone(cells)
				duplicate[0], duplicate[6] = int64(20), "2001:DB8::1"
				rows = nativeMemberLoginFlagsTestRows(cells, duplicate)
			case "unknown-ip":
				cells[6] = "2001:db8::1%zone"
				rows = nativeMemberLoginFlagsTestRows(cells)
			case "invalid-utf8":
				cells[18] = string([]byte{0xff})
				rows = nativeMemberLoginFlagsTestRows(cells)
			case "wrong-user":
				cells[14] = int64(1)
				rows = nativeMemberLoginFlagsTestRows(cells)
			case "missing-id":
				cells[0] = nil
				rows = nativeMemberLoginFlagsTestRows(cells)
			case "projection":
				rows = sqlmock.NewRows([]string{"SubMoneyFlag"}).AddRow("~,")
			case "row-error":
				rows.RowError(0, errors.New("read interrupted"))
			}
			expectNativeMemberLoginFlagsRead(mock, 0, rows)
			flag, err := store.ReadMemberLoginFlag(context.Background(), 1000, 0, "2001:DB8::1 ")
			if err == nil || flag != nil {
				t.Fatalf("flag=%v err=%v", flag, err)
			}
		})
	}
}

func TestNativeMemberLoginFlagsCASPreservesNullAndOpaqueMarkersWithoutSQLSyntax(t *testing.T) {
	for _, old := range []driver.Value{nil, "", "CPASS,~,~,ADMPASS,", "quoted'汉字,CPASS,", strings.Repeat("x", 7998), strings.Repeat("x", 8001), strings.Repeat("中", 4001), strings.Repeat("CPASS12,", 2000)} {
		store, mock := nativeMemberLoginFlagsTestStore(t)
		expectNativeMemberLoginFlagsGuard(t, mock, "mysql_wap_fcount_write_ddl.txt")
		text := ""
		if old != nil {
			text = old.(string)
		}
		cells := nativeMemberLoginFlagsTestCells(0, old)
		expectNativeMemberLoginFlagsRead(mock, 0, nativeMemberLoginFlagsTestRows(cells))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(1048576))
		mock.ExpectExec(regexp.QuoteMeta(nativeMemberLoginFlagCASSQL)).WithArgs(nativeMemberLoginFlagsTestCASArgs(0, text+"~,", cells)...).WillReturnResult(sqlmock.NewResult(0, 1))
		fresh := slices.Clone(cells)
		fresh[18] = text + "~,"
		expectNativeMemberLoginFlagsRead(mock, 0, nativeMemberLoginFlagsTestRows(fresh))
		before := legacy.TextFromString(text)
		next := legacy.TextFromString(text + "~,")
		confirmed, err := store.CompareAndWriteMemberLoginFlag(context.Background(), 1000, 0, "2001:DB8::1 ", before, next)
		if err != nil || !confirmed || before.String() != text || next.String() != text+"~," {
			t.Fatalf("confirmed=%v err=%v", confirmed, err)
		}
	}
	if strings.Contains(nativeMemberLoginFlagCASSQL, "INSERT") || strings.Contains(strings.Split(nativeMemberLoginFlagCASSQL, " WHERE ")[0], "ftime") || strings.Count(nativeMemberLoginFlagCASSQL, "?") != 24 {
		t.Fatal("CAS inserts fake rows, refreshes time, or lacks complete row bindings")
	}
	for _, column := range nativeMemberLoginFlagColumns {
		if !strings.Contains(nativeMemberLoginFlagCASSQL, "`"+column+"`") {
			t.Fatalf("CAS does not protect %s", column)
		}
	}
}

func TestNativeMemberLoginFlagsCASNeverConfirmsMissingStaleOrUncertainResults(t *testing.T) {
	for _, scenario := range []string{"missing", "stale", "duplicate", "zero", "multiple", "affected-error", "exec-error", "read-error", "changed-flag", "changed-time", "changed-nick", "changed-ip", "changed-null", "replaced-id", "new-duplicate"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeMemberLoginFlagsTestStore(t)
			expectNativeMemberLoginFlagsGuard(t, mock, "mysql_wap_fcount_write_ddl.txt")
			cells := nativeMemberLoginFlagsTestCells(0, "CPASS,")
			if scenario == "changed-null" {
				cells[9] = nil
			}
			rows := nativeMemberLoginFlagsTestRows(cells)
			switch scenario {
			case "missing":
				rows = nativeMemberLoginFlagsTestRows()
			case "stale":
				cells[18] = "CPASS,~,"
				rows = nativeMemberLoginFlagsTestRows(cells)
			case "duplicate":
				rows = nativeMemberLoginFlagsTestRows(cells, slices.Clone(cells))
			}
			expectNativeMemberLoginFlagsRead(mock, 0, rows)
			beforeWrite := scenario == "missing" || scenario == "stale" || scenario == "duplicate"
			if !beforeWrite {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(65536))
				write := mock.ExpectExec(regexp.QuoteMeta(nativeMemberLoginFlagCASSQL)).WithArgs(nativeMemberLoginFlagsTestCASArgs(0, "CPASS,~,", cells)...)
				switch scenario {
				case "zero":
					write.WillReturnResult(sqlmock.NewResult(0, 0))
				case "multiple":
					write.WillReturnResult(sqlmock.NewResult(0, 2))
				case "affected-error":
					write.WillReturnResult(sqlmock.NewErrorResult(errors.New("affected unknown")))
				case "exec-error":
					write.WillReturnError(errors.New("write failed"))
				default:
					write.WillReturnResult(sqlmock.NewResult(0, 1))
					if scenario == "read-error" {
						mock.ExpectQuery(regexp.QuoteMeta(nativeMemberLoginFlagReadSQL)).WithArgs(int64(1000), int64(0)).WillReturnError(errors.New("read failed"))
					} else {
						fresh := slices.Clone(cells)
						fresh[18] = "CPASS,~,"
						switch scenario {
						case "changed-flag":
							fresh[18] = "CPASS,~,ADMPASS,"
						case "changed-time":
							fresh[10] = "2026-11-15 13:35:01"
						case "changed-nick":
							fresh[15] = "changed nickname"
						case "changed-ip":
							fresh[6] = "2001:DB8::1"
						case "changed-null":
							fresh[9] = ""
						case "replaced-id":
							fresh[0] = int64(20)
						}
						rows := nativeMemberLoginFlagsTestRows(fresh)
						if scenario == "new-duplicate" {
							rows = nativeMemberLoginFlagsTestRows(fresh, slices.Clone(fresh))
						}
						expectNativeMemberLoginFlagsRead(mock, 0, rows)
					}
				}
			}
			confirmed, err := store.CompareAndWriteMemberLoginFlag(context.Background(), 1000, 0, "2001:DB8::1 ", legacy.TextFromString("CPASS,"), legacy.TextFromString("CPASS,~,"))
			if err == nil || confirmed || beforeWrite && !errors.Is(err, ErrNativeMemberLoginFlagsConflict) || !beforeWrite && !errors.Is(err, ErrNativeMemberLoginFlagsUnconfirmed) {
				t.Fatalf("confirmed=%v err=%v", confirmed, err)
			}
		})
	}
}

func TestNativeMemberLoginFlagsRejectsInputBeforeProviderAndKeepsBusinessAppend(t *testing.T) {
	for _, tc := range []struct {
		site, user int64
		ip         string
	}{
		{0, 0, "127.0.0.1"}, {1000, -1, "127.0.0.1"}, {1000, 0, "2001:db8::1%zone"}, {1000, 0, strings.Repeat("a", 201)}, {1000, 0, string([]byte{0xff})},
	} {
		if flag, err := (NativeMemberLoginFlagsRepository{}).ReadMemberLoginFlag(context.Background(), tc.site, tc.user, tc.ip); flag != nil || !errors.Is(err, ErrNativeMemberLoginFlagsInput) {
			t.Fatalf("flag=%v err=%v", flag, err)
		}
	}
	for _, tc := range []struct{ old, next legacy.Text }{
		{nil, legacy.TextFromString("~,")}, {legacy.Text{}, nil},
		{legacy.TextFromString("CPASS,"), legacy.TextFromString("~,")},
		{legacy.TextFromString("CPASS,"), legacy.TextFromString("CPASS,~,~,")},
		{legacy.Text{0xd800}, legacy.Text{0xd800, '~', ','}},
		{legacy.TextFromString("😀"), legacy.TextFromString("😀~,")},
	} {
		if confirmed, err := (NativeMemberLoginFlagsRepository{}).CompareAndWriteMemberLoginFlag(context.Background(), 1000, 0, "127.0.0.1", tc.old, tc.next); confirmed || !errors.Is(err, ErrNativeMemberLoginFlagsInput) {
			t.Fatalf("confirmed=%v err=%v", confirmed, err)
		}
	}
	if key, err := nativeMemberLoginFlagKey(1000, 0, "2001:DB8::1 "); err != nil || key != "2001:db8::1" {
		t.Fatalf("anonymous key=%q err=%v", key, err)
	}
	if value, err := nativeMemberLoginFlagAppend(legacy.Text{0}, legacy.Text{0, '~', ','}); err != nil || value != "\x00~," {
		t.Fatalf("NUL or marker sequence changed: %q %v", value, err)
	}
}

func TestNativeMemberLoginFlagsUnavailableProvidersNeverExecuteSQL(t *testing.T) {
	for _, scenario := range []string{"no-runtime", "no-resolver", "resolver-error", "nil-connection", "no-command-db", "no-matched-rows"} {
		t.Run(scenario, func(t *testing.T) {
			store, _ := nativeMemberLoginFlagsTestStore(t)
			sentinel := errors.New("provider unavailable")
			switch scenario {
			case "no-runtime":
				store.Runtime = nil
			case "no-resolver":
				store.Runtime.Resolve = nil
			case "resolver-error":
				store.Runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, sentinel }
			case "nil-connection":
				store.Runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, nil }
			case "no-command-db":
				store.Runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{}, nil }
			case "no-matched-rows":
				resolve := store.Runtime.Resolve
				store.Runtime.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
					conn, err := resolve(instance)
					conn.userVisitWriteFoundRows = false
					return conn, err
				}
			}
			confirmed, err := store.CompareAndWriteMemberLoginFlag(context.Background(), 1000, 0, "127.0.0.1", legacy.Text{}, legacy.TextFromString("~,"))
			if confirmed || err == nil || scenario == "resolver-error" && !errors.Is(err, sentinel) || scenario != "resolver-error" && !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
				t.Fatalf("confirmed=%v err=%v", confirmed, err)
			}
			if scenario != "no-matched-rows" {
				flag, err := store.ReadMemberLoginFlag(context.Background(), 1000, 0, "127.0.0.1")
				if flag != nil || err == nil {
					t.Fatalf("flag=%v err=%v", flag, err)
				}
			}
		})
	}
}

func TestNativeMemberLoginFlagsGuardsFailBeforeReadingOrWritingFlags(t *testing.T) {
	for _, write := range []bool{false, true} {
		for _, scenario := range []string{"session-error", "non-strict", "wrong-zone", "no-autocommit", "wrong-charset", "roles", "ddl", "grants", "trigger"} {
			t.Run(fmt.Sprintf("write=%t/%s", write, scenario), func(t *testing.T) {
				store, mock := nativeMemberLoginFlagsTestStore(t)
				mode, zone, client, roles, auto := "STRICT_ALL_TABLES", "+08:00", "utf8mb4", "NONE", 1
				switch scenario {
				case "non-strict":
					mode = "NO_ENGINE_SUBSTITUTION"
				case "wrong-zone":
					zone = "+00:00"
				case "no-autocommit":
					auto = 0
				case "wrong-charset":
					client = "latin1"
				case "roles":
					roles = "role_with_unknown_grants"
				}
				session := "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"
				expected := mock.ExpectQuery(regexp.QuoteMeta(session))
				if scenario == "session-error" {
					expected.WillReturnError(errors.New("session evidence unavailable"))
				} else {
					expected.WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "roles"}).AddRow(mode, zone, auto, "2026-11-15 13:35:00.000000", client, "utf8mb4", "utf8mb4", "kelin", roles))
				}
				if scenario == "ddl" || scenario == "grants" || scenario == "trigger" {
					data, err := os.ReadFile("testdata/mysql_wap_fcount_write_ddl.txt")
					if err != nil {
						t.Fatal(err)
					}
					ddl := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
					if scenario == "ddl" {
						ddl = strings.ReplaceAll(ddl, "InnoDB", "MyISAM")
					}
					mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `fcount`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("fcount", ddl))
					if scenario != "ddl" {
						grant := "GRANT TRIGGER ON `kelin`.`fcount` TO `kelin`@`localhost`"
						if scenario == "grants" {
							grant = "GRANT SELECT ON `kelin`.`fcount` TO `kelin`@`localhost`"
						}
						mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant))
						if scenario == "trigger" {
							mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='fcount'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
						}
					}
				}
				if write {
					confirmed, err := store.CompareAndWriteMemberLoginFlag(context.Background(), 1000, 0, "127.0.0.1", legacy.Text{}, legacy.TextFromString("~,"))
					if confirmed || !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
						t.Fatalf("confirmed=%v err=%v", confirmed, err)
					}
				} else {
					flag, err := store.ReadMemberLoginFlag(context.Background(), 1000, 0, "127.0.0.1")
					if flag != nil || !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
						t.Fatalf("flag=%v err=%v", flag, err)
					}
				}
			})
		}
	}
}

func TestNativeMemberLoginFlagsCompletePacketBudgetFailsBeforeExec(t *testing.T) {
	for _, scenario := range []string{"low-budget", "packet-query-error", "large-metadata"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeMemberLoginFlagsTestStore(t)
			expectNativeMemberLoginFlagsGuard(t, mock, "mysql_wap_fcount_write_ddl.txt")
			cells := nativeMemberLoginFlagsTestCells(0, "CPASS,")
			if scenario == "large-metadata" {
				cells[9] = strings.Repeat("'\\", 40000)
			}
			expectNativeMemberLoginFlagsRead(mock, 0, nativeMemberLoginFlagsTestRows(cells))
			query := mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet"))
			if scenario == "packet-query-error" {
				query.WillReturnError(errors.New("packet evidence unavailable"))
			} else {
				packet := 4096
				if scenario == "large-metadata" {
					packet = 65536
				}
				query.WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(packet))
			}
			confirmed, err := store.CompareAndWriteMemberLoginFlag(context.Background(), 1000, 0, "2001:DB8::1 ", legacy.TextFromString("CPASS,"), legacy.TextFromString("CPASS,~,"))
			if confirmed || err == nil || scenario != "packet-query-error" && !errors.Is(err, ErrNativeMemberLoginFlagsPending) {
				t.Fatalf("confirmed=%v err=%v", confirmed, err)
			}
		})
	}
}

func TestNativeMemberLoginFlagsReadErrorsNeverBecomeEmptySuccess(t *testing.T) {
	for _, scenario := range []string{"query-error", "close-error"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeMemberLoginFlagsTestStore(t)
			expectNativeMemberLoginFlagsGuard(t, mock, "mysql_wap_fcount_write_ddl.txt")
			if scenario == "query-error" {
				mock.ExpectQuery(regexp.QuoteMeta(nativeMemberLoginFlagReadSQL)).WithArgs(int64(1000), int64(0)).WillReturnError(errors.New("read unavailable"))
			} else {
				rows := nativeMemberLoginFlagsTestRows().CloseError(errors.New("result close unavailable"))
				expectNativeMemberLoginFlagsRead(mock, 0, rows)
			}
			flag, err := store.ReadMemberLoginFlag(context.Background(), 1000, 0, "2001:DB8::1 ")
			if flag != nil || err == nil {
				t.Fatalf("flag=%v err=%v", flag, err)
			}
		})
	}
}
