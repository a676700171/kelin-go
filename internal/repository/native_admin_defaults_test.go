package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func nativeDefaultsDirectTestRepository(t *testing.T) (NativeAdminDefaultsRepository, sqlmock.Sqlmock) {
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
	return NativeAdminDefaultsRepository{DB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}, mock
}

func expectNativeDefaultsDirectForeignKeys(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsForeignKeySQL)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func expectNativeDefaultsDirectGuard(t *testing.T, mock sqlmock.Sqlmock, layout bool) {
	t.Helper()
	expectNativeAdminDirectBinding(mock)
	expectNativeDefaultsGuard(t, mock, layout)
	expectNativeDefaultsDirectForeignKeys(mock)
}

func TestNativeAdminDefaultsDirectInvalidAndAmbiguousBeforeLease(t *testing.T) {
	opens, resolves := 0, 0
	db := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		opens++
		return nil, errors.New("invalid defaults input must not open")
	})
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	for _, scenario := range []string{"nil_context", "nil_db", "zero_timeout", "negative_timeout", "server", "schema", "actor", "runtime", "instance", "runtime_missing_db", "unqualified_command"} {
		t.Run(scenario, func(t *testing.T) {
			r := NativeAdminDefaultsRepository{DB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
			ctx := context.Background()
			switch scenario {
			case "nil_context":
				ctx = nil
			case "nil_db":
				r.DB = nil
			case "zero_timeout":
				r.Timeout = 0
			case "negative_timeout":
				r.Timeout = -time.Second
			case "server":
				r.Binding.ServerUUID = ""
			case "schema":
				r.Binding.Schema = ""
			case "actor":
				r.Binding.Actor = ""
			case "runtime":
				r.Runtime = runtime
			case "instance":
				r.Instance = legacy.TextFromString("forbidden-fallback")
			case "runtime_missing_db":
				r.DB, r.Runtime = nil, runtime
			}
			if scenario != "unqualified_command" {
				if _, err := r.Read(ctx, 1000); err == nil {
					t.Fatal("invalid direct read admitted")
				}
			}
			result, err := r.Save(ctx, 1000, strings.Repeat("a", 64), auth.NativeAdminDefaultsInput{})
			if err == nil || result.State != NativeAdminDefaultsNotWritten || result.WriteAttempted || opens != 0 || resolves != 0 {
				t.Fatal("invalid direct input fell back or reached command", err, result.State, opens, resolves)
			}
		})
	}
}

func TestNativeAdminDefaultsDirectReadExactWitnessesAndProtocols(t *testing.T) {
	for _, layout := range []bool{false, true} {
		for _, protocol := range []string{"33", "67"} {
			t.Run(fmt.Sprintf("layout_%t_protocol_%s", layout, protocol), func(t *testing.T) {
				r, mock := nativeDefaultsDirectTestRepository(t)
				owner := nativeDefaultsTestOwner(t, layout)
				if protocol == "33" {
					owner.cells[nativeDefaultsVersionColumn].String = strings.Repeat("0|", 32) + "original-33-tail"
				}
				expectNativeDefaultsDirectGuard(t, mock, layout)
				expectNativeDefaultsRead(mock, owner.columns, owner)
				view, err := r.Read(context.Background(), 1000)
				if err != nil || !view.Supported || view.Protocol != protocol || view.Version.String() != owner.cells[nativeDefaultsVersionColumn].String {
					t.Fatal("direct complete projection/protocol was altered", err)
				}
				if protocol == "33" && view.Params[33] != nil {
					t.Fatal("33 silently expanded")
				}
				if len(owner.columns) != map[bool]int{false: 66, true: 71}[layout] {
					t.Fatal("incomplete owner witness")
				}
			})
		}
	}
}

func TestNativeAdminDefaultsDirectUnknownMetadataStopsBeforeOwner(t *testing.T) {
	for _, scenario := range []string{"binding", "packet_equal", "version_type", "owner_key", "column_order", "unknown_ddl", "ddl_query", "grant_visibility", "unknown_grants", "trigger", "trigger_visibility", "outgoing_fk", "incoming_fk", "fk_visibility", "negative_fk"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsDirectTestRepository(t)
			if scenario == "binding" {
				profile := nativeAdminDirectTestProfile()
				profile[1] = "other-schema"
				mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(profile...))
			} else {
				expectNativeAdminDirectBinding(mock)
				packet := int64(64 << 20)
				if scenario == "packet_equal" {
					packet = 4096
				}
				expectNativeDefaultsSession(mock, "STRICT_TRANS_TABLES", packet)
				if scenario != "packet_equal" {
					ddl := nativeDefaultsTestDDL(t, true)
					switch scenario {
					case "version_type":
						ddl = strings.Replace(ddl, "`version` longtext", "`version` text", 1)
					case "owner_key":
						ddl = strings.Replace(ddl, "PRIMARY KEY", "UNIQUE KEY", 1)
					case "column_order":
						lines := strings.Split(ddl, "\n")
						lines[1], lines[2] = lines[2], lines[1]
						ddl = strings.Join(lines, "\n")
					case "unknown_ddl":
						ddl += " unknown metadata"
					}
					d := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`"))
					if scenario == "ddl_query" {
						d.WillReturnError(errors.New("DDL visibility unavailable"))
					} else {
						d.WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", ddl))
					}
					if !slices.Contains([]string{"version_type", "owner_key", "column_order", "unknown_ddl", "ddl_query"}, scenario) {
						g := mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS"))
						if scenario == "grant_visibility" {
							g.WillReturnError(errors.New("grant visibility unavailable"))
						} else if scenario == "unknown_grants" {
							g.WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("unrecognized grant metadata"))
						} else {
							g.WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
							tr := mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'"))
							if scenario == "trigger_visibility" {
								tr.WillReturnError(errors.New("trigger visibility unavailable"))
							} else {
								count := 0
								if scenario == "trigger" {
									count = 1
								}
								tr.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
								if count == 0 {
									fk := mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsForeignKeySQL))
									if scenario == "fk_visibility" {
										fk.WillReturnError(errors.New("FK visibility unavailable"))
									} else {
										count := 1
										if scenario == "negative_fk" {
											count = -1
										}
										fk.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
									}
								}
							}
						}
					}
				}
			}
			if view, err := r.Read(context.Background(), 1000); err == nil || view.Supported {
				t.Fatal("unknown direct metadata reached the owner read", err)
			}
		})
	}
}

// These leases are deliberately read-admitted sqlmock fixtures. They exercise
// the private post-command-admission state machine, not MySQL handshake proof.
func nativeDefaultsDirectDetachedLease(t *testing.T, r NativeAdminDefaultsRepository, mock sqlmock.Sqlmock, layout bool) (*sql.Conn, context.Context, []string) {
	t.Helper()
	if database.LegacyCommandUsesMatchedRows(r.DB) {
		t.Fatal("mock must not fabricate actual command capability")
	}
	expectNativeDefaultsDirectGuard(t, mock, layout)
	conn, ctx, cancel, columns, err := r.open(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(); cancel() })
	return conn, ctx, columns
}

func TestNativeAdminDefaultsDirectDetachedLeaseServer64AuditAndVisit(t *testing.T) {
	for _, scenario := range []string{"unchanged", "save", "visit_progress", "stale_version", "stale_audit", "stale_scope"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsDirectTestRepository(t)
			conn, ctx, columns := nativeDefaultsDirectDetachedLease(t, r, mock, true)
			owner := nativeDefaultsTestOwner(t, true)
			fields := strings.Split(owner.cells[nativeDefaultsVersionColumn].String, "|")
			fields[64] = "server\U0001f600\x00\nopaque"
			owner.cells[nativeDefaultsVersionColumn].String = strings.Join(fields, "|")
			owner.cells[nativeDefaultsAuditColumn].String = "1"
			owner = nativeDefaultsTestExpected(t, owner, nativeDefaultsTestInput(t, owner))
			revision := nativeDefaultsRevision(1000, owner)
			input := nativeDefaultsTestInput(t, owner)
			input.Params[64] = legacy.TextFromString("forged-client-slot64")
			input.ForceAudit = false
			if scenario != "unchanged" {
				input.Params[10] = legacy.TextFromString("changed-native-setting")
			}
			switch scenario {
			case "visit_progress":
				owner.cells[23].String = "19"
			case "stale_version":
				owner.cells[nativeDefaultsVersionColumn].String += "changed"
			case "stale_audit":
				owner.cells[nativeDefaultsAuditColumn].String = "0"
			case "stale_scope":
				revision = nativeDefaultsRevision(1001, owner)
			}
			expectNativeDefaultsRead(mock, columns, owner)
			if scenario == "save" || scenario == "visit_progress" {
				fresh := nativeDefaultsTestExpected(t, owner, input)
				expectNativeDefaultsDirectGuard(t, mock, true)
				expectNativeDefaultsUpdate(mock, owner, fresh).WillReturnResult(sqlmock.NewResult(0, 1))
				expectNativeDefaultsRead(mock, columns, fresh)
			}
			result, err := r.saveOnLease(ctx, conn, columns, 1000, revision, input)
			switch scenario {
			case "unchanged":
				if err != nil || result.State != NativeAdminDefaultsUnchanged || result.WriteAttempted {
					t.Fatal("unchanged direct lease wrote", err)
				}
			case "save", "visit_progress":
				if err != nil || result.State != NativeAdminDefaultsSaved || !result.WriteAttempted || !result.Defaults.ForceAudit || result.Defaults.Params[64].String() != fields[64] {
					t.Fatal("direct exact server slot/audit/Visit contract changed", err)
				}
			default:
				if !errors.Is(err, ErrNativeAdminDefaultsConflict) || result.State != NativeAdminDefaultsConflict || result.WriteAttempted {
					t.Fatal("stale business revision reached DML", err)
				}
			}
			if input.Params[64].String() != "forged-client-slot64" || input.ForceAudit {
				t.Fatal("caller input was mutated")
			}
		})
	}
}

func TestNativeAdminDefaultsDirectDetachedLeaseGuardRecheckStopsDML(t *testing.T) {
	for _, scenario := range []string{"binding", "layout_drift", "unknown_ddl", "packet_equal", "packet_short", "trigger", "fk", "grants", "fk_error"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsDirectTestRepository(t)
			conn, ctx, columns := nativeDefaultsDirectDetachedLease(t, r, mock, true)
			owner := nativeDefaultsTestOwner(t, true)
			owner.cells[30] = sql.NullString{String: strings.Repeat("large CAS field ", 4096), Valid: true}
			input := nativeDefaultsTestInput(t, owner)
			input.Params[10] = legacy.TextFromString("changed-native-setting")
			fresh := nativeDefaultsTestExpected(t, owner, input)
			_, _, budget := nativeDefaultsUpdate(owner, fresh.cells[nativeDefaultsVersionColumn].String)
			expectNativeDefaultsRead(mock, columns, owner)
			if scenario == "binding" {
				mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(errors.New("binding changed before DML"))
			} else {
				expectNativeAdminDirectBinding(mock)
				packet := int64(64 << 20)
				if scenario == "packet_equal" {
					packet = budget
				}
				if scenario == "packet_short" {
					packet = budget - 1
				}
				expectNativeDefaultsSession(mock, "STRICT_TRANS_TABLES", packet)
				if scenario != "packet_equal" && scenario != "packet_short" {
					ddl := nativeDefaultsTestDDL(t, true)
					if scenario == "layout_drift" {
						ddl = nativeDefaultsTestDDL(t, false)
					}
					if scenario == "unknown_ddl" {
						ddl += "unapproved"
					}
					mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", ddl))
					if scenario != "layout_drift" && scenario != "unknown_ddl" {
						g := mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS"))
						if scenario == "grants" {
							g.WillReturnError(errors.New("grant visibility lost before DML"))
						} else {
							g.WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
							trigger := 0
							if scenario == "trigger" {
								trigger = 1
							}
							mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(trigger))
							if trigger == 0 {
								fk := mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsForeignKeySQL))
								if scenario == "fk_error" {
									fk.WillReturnError(errors.New("FK visibility lost"))
								} else {
									fk.WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
								}
							}
						}
					}
				}
			}
			result, err := r.saveOnLease(ctx, conn, columns, 1000, nativeDefaultsRevision(1000, owner), input)
			if err == nil || result.State != NativeAdminDefaultsNotWritten || result.WriteAttempted {
				t.Fatal("second guard drift reached DML", err)
			}
		})
	}
}

func TestNativeAdminDefaultsDirectDetachedLeaseCommandAndReadbackFailures(t *testing.T) {
	for _, scenario := range []string{"exec", "affected_error", "zero", "two", "missing", "duplicate", "read_error", "row_error", "projection", "unrelated_drift", "wrong_version"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsDirectTestRepository(t)
			conn, ctx, columns := nativeDefaultsDirectDetachedLease(t, r, mock, false)
			owner := nativeDefaultsTestOwner(t, false)
			input := nativeDefaultsTestInput(t, owner)
			input.Params[10] = legacy.TextFromString("changed-native-setting")
			fresh := nativeDefaultsTestExpected(t, owner, input)
			expectNativeDefaultsRead(mock, columns, owner)
			expectNativeDefaultsDirectGuard(t, mock, false)
			write := expectNativeDefaultsUpdate(mock, owner, fresh)
			switch scenario {
			case "exec":
				write.WillReturnError(errors.New("ambiguous executed command"))
			case "affected_error":
				write.WillReturnResult(sqlmock.NewErrorResult(errors.New("affected unavailable")))
			case "zero":
				write.WillReturnResult(sqlmock.NewResult(0, 0))
			case "two":
				write.WillReturnResult(sqlmock.NewResult(0, 2))
			default:
				write.WillReturnResult(sqlmock.NewResult(0, 1))
				switch scenario {
				case "missing":
					expectNativeDefaultsRead(mock, columns)
				case "duplicate":
					expectNativeDefaultsRead(mock, columns, fresh, cloneNativeDefaultsTestOwner(fresh))
				case "read_error":
					mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(columns))).WithArgs(int64(1000), int64(1000)).WillReturnError(errors.New("readback unavailable"))
				case "row_error":
					mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(columns))).WithArgs(int64(1000), int64(1000)).WillReturnRows(nativeDefaultsTestRows(columns, fresh).RowError(0, errors.New("readback row failed")))
				case "projection":
					mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(columns))).WithArgs(int64(1000), int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"version"}))
				case "unrelated_drift":
					fresh.cells[23].String = "19"
					expectNativeDefaultsRead(mock, columns, fresh)
				case "wrong_version":
					fresh.cells[nativeDefaultsVersionColumn] = owner.cells[nativeDefaultsVersionColumn]
					expectNativeDefaultsRead(mock, columns, fresh)
				}
			}
			result, err := r.saveOnLease(ctx, conn, columns, 1000, nativeDefaultsRevision(1000, owner), input)
			if !result.WriteAttempted || err == nil {
				t.Fatal("write/read failure became success", scenario)
			}
			if scenario == "zero" {
				if result.State != NativeAdminDefaultsConflict || !errors.Is(err, ErrNativeAdminDefaultsConflict) {
					t.Fatal("zero CAS was not conflict", err)
				}
			} else if result.State != NativeAdminDefaultsUnconfirmed || !errors.Is(err, ErrNativeAdminDefaultsUnconfirmed) {
				t.Fatal("ambiguous command/readback became confirmed", err)
			}
		})
	}
}

func TestNativeAdminDefaultsDirectCleanupFailureClassification(t *testing.T) {
	closeErr, priorErr := errors.New("lease cleanup failed"), errors.New("prior operation failed")
	for _, state := range []NativeAdminDefaultsSaveState{NativeAdminDefaultsNotWritten, NativeAdminDefaultsUnchanged, NativeAdminDefaultsConflict, NativeAdminDefaultsSaved, NativeAdminDefaultsUnconfirmed} {
		for _, attempted := range []bool{false, true} {
			result, err := nativeDefaultsCleanupFailure(NativeAdminDefaultsSaveResult{State: state, WriteAttempted: attempted}, priorErr, closeErr)
			if !errors.Is(err, closeErr) || !errors.Is(err, priorErr) || result.WriteAttempted != attempted {
				t.Fatal("cleanup failure lost original evidence")
			}
			if attempted {
				if result.State != NativeAdminDefaultsUnconfirmed || !errors.Is(err, ErrNativeAdminDefaultsUnconfirmed) {
					t.Fatal("post-command cleanup became saved/not-written")
				}
			} else if result.State != state {
				t.Fatal("pre-command cleanup invented a write")
			}
		}
	}
}

func TestNativeAdminDefaultsDirectDetachedLease33DoesNotExpand(t *testing.T) {
	r, mock := nativeDefaultsDirectTestRepository(t)
	conn, ctx, columns := nativeDefaultsDirectDetachedLease(t, r, mock, true)
	owner := nativeDefaultsTestOwner(t, true)
	var oldInput auth.NativeAdminDefaults33Input
	for i := range oldInput.Params {
		oldInput.Params[i] = legacy.Text{}
	}
	oldNormalized, err := auth.NormalizeNativeAdminDefaults33(oldInput)
	if err != nil {
		t.Fatal(err)
	}
	owner.cells[nativeDefaultsVersionColumn] = sql.NullString{String: oldNormalized.Version.String(), Valid: true}
	var input auth.NativeAdminDefaultsInput
	copy(input.Params[:33], oldNormalized.Params[:])
	input.Params[10] = legacy.TextFromString("changed-33-setting")
	copy(oldInput.Params[:], input.Params[:33])
	newNormalized, err := auth.NormalizeNativeAdminDefaults33(oldInput)
	if err != nil {
		t.Fatal(err)
	}
	fresh := cloneNativeDefaultsTestOwner(owner)
	fresh.cells[nativeDefaultsVersionColumn] = sql.NullString{String: newNormalized.Version.String(), Valid: true}
	expectNativeDefaultsRead(mock, columns, owner)
	expectNativeDefaultsDirectGuard(t, mock, true)
	expectNativeDefaultsUpdate(mock, owner, fresh).WillReturnResult(sqlmock.NewResult(0, 1))
	expectNativeDefaultsRead(mock, columns, fresh)
	result, err := r.saveOnLease(ctx, conn, columns, 1000, nativeDefaultsRevision(1000, owner), input)
	if err != nil || result.State != NativeAdminDefaultsSaved || !result.WriteAttempted || result.Defaults.Protocol != "33" || result.Defaults.Params[33] != nil || len(strings.Split(result.Defaults.Version.String(), "|")) != 33 {
		t.Fatal("direct 33 protocol expanded or invented trailing values", err)
	}
	if input.Params[64] != nil {
		t.Fatal("33 input acquired a server slot")
	}
}

func TestNativeAdminDefaultsDirectDetachedLeaseUnsupportedProtocolNoDML(t *testing.T) {
	for _, scenario := range []string{"32", "68", "null", "unicode", "length"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsDirectTestRepository(t)
			conn, ctx, columns := nativeDefaultsDirectDetachedLease(t, r, mock, true)
			owner := nativeDefaultsTestOwner(t, true)
			switch scenario {
			case "32":
				owner.cells[nativeDefaultsVersionColumn].String = strings.Repeat("0|", 31) + "tail"
			case "68":
				owner.cells[nativeDefaultsVersionColumn].String += "|unknown-tail"
			case "null":
				owner.cells[nativeDefaultsVersionColumn] = sql.NullString{}
			case "unicode":
				owner.cells[nativeDefaultsVersionColumn].String += string([]byte{0xff})
			case "length":
				owner.cells[nativeDefaultsVersionColumn].String += strings.Repeat("x", 4001)
			}
			expectNativeDefaultsRead(mock, columns, owner)
			result, err := r.saveOnLease(ctx, conn, columns, 1000, nativeDefaultsRevision(1000, owner), auth.NativeAdminDefaultsInput{})
			if !errors.Is(err, auth.ErrNativeAdminDefaultsUnsupported) || result.State != NativeAdminDefaultsNotWritten || result.WriteAttempted || result.Defaults.Supported {
				t.Fatal("unsupported direct protocol reached normalization/DML", err)
			}
		})
	}
}

func nativeDefaultsTestRepository(t *testing.T) (NativeAdminDefaultsRepository, sqlmock.Sqlmock) {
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
	return NativeAdminDefaultsRepository{
		Runtime: &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
			return &WAPBLLConnection{CommandDB: db}, nil
		}}, Instance: legacy.TextFromString("native-defaults-test"),
	}, mock
}

func nativeDefaultsTestDDL(t *testing.T, layout bool) string {
	t.Helper()
	path := "testdata/mysql_wap_user_write_ddl.txt"
	if layout {
		path = "testdata/admin_site_settings_runtime_user_ddl.txt"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ddl := string(data)
	if !layout {
		ddl = strings.TrimRight(ddl, "\r\n")
	}
	if !adminSiteSettingsDDLProven(ddl) {
		t.Fatal("test DDL does not match the complete production guard")
	}
	return ddl
}

func expectNativeDefaultsSession(mock sqlmock.Sqlmock, mode string, packet int64) {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(mode, "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", packet))
}

func expectNativeDefaultsGuard(t *testing.T, mock sqlmock.Sqlmock, layout bool) {
	t.Helper()
	expectNativeDefaultsSession(mock, "STRICT_TRANS_TABLES", 64<<20)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", nativeDefaultsTestDDL(t, layout)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func nativeDefaultsTestOwner(t *testing.T, layout bool) *nativeDefaultsOwner {
	t.Helper()
	columns := nativeDefaultsOwnerColumns
	if layout {
		columns = nativeDefaultsLayoutColumns
	}
	owner := &nativeDefaultsOwner{columns: slices.Clone(columns), cells: make([]sql.NullString, len(columns))}
	set := func(column int, value string) { owner.cells[column] = sql.NullString{String: value, Valid: true} }
	set(0, "1000")
	set(1, "1000")
	set(3, "owner")
	set(4, "private-password")
	set(20, "2026-11-15 01:02:03")
	set(22, "2026-11-15 01:02:03")
	set(23, "18")
	set(45, "private-mail-user")
	set(46, "private-mail-pass")
	set(51, "private-sid")
	set(56, "2026-11-15 01:02:03.123")
	set(58, "20")
	set(61, "19.1234")
	set(nativeDefaultsAuditColumn, "0")
	var input auth.NativeAdminDefaultsInput
	for i := range input.Params {
		input.Params[i] = legacy.Text{}
	}
	input.Params[64] = legacy.TextFromString("server-par64\U0001f600")
	normalized, err := auth.NormalizeNativeAdminDefaults(input)
	if err != nil {
		t.Fatal(err)
	}
	set(nativeDefaultsVersionColumn, normalized.Version.String())
	return owner
}

func cloneNativeDefaultsTestOwner(owner *nativeDefaultsOwner) *nativeDefaultsOwner {
	return &nativeDefaultsOwner{columns: slices.Clone(owner.columns), cells: slices.Clone(owner.cells)}
}

func nativeDefaultsTestRows(columns []string, records ...*nativeDefaultsOwner) *sqlmock.Rows {
	rows := sqlmock.NewRows(columns)
	for _, record := range records {
		values := make([]driver.Value, len(record.cells))
		for i, cell := range record.cells {
			if cell.Valid {
				values[i] = []byte(cell.String)
			}
		}
		rows.AddRow(values...)
	}
	return rows
}

func expectNativeDefaultsRead(mock sqlmock.Sqlmock, columns []string, records ...*nativeDefaultsOwner) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(columns))).WithArgs(int64(1000), int64(1000)).WillReturnRows(nativeDefaultsTestRows(columns, records...))
}

func nativeDefaultsTestInput(t *testing.T, owner *nativeDefaultsOwner) auth.NativeAdminDefaultsInput {
	t.Helper()
	view, err := nativeDefaultsView(1000, owner)
	if err != nil {
		t.Fatal(err)
	}
	return auth.NativeAdminDefaultsInput{Params: view.Params, ForceAudit: view.ForceAudit}
}

func nativeDefaultsTestExpected(t *testing.T, owner *nativeDefaultsOwner, input auth.NativeAdminDefaultsInput) *nativeDefaultsOwner {
	t.Helper()
	input.Params[64] = legacy.TextFromString(strings.Split(owner.cells[nativeDefaultsVersionColumn].String, "|")[64])
	input.ForceAudit = owner.cells[nativeDefaultsAuditColumn].Valid && owner.cells[nativeDefaultsAuditColumn].String == "1"
	normalized, err := auth.NormalizeNativeAdminDefaults(input)
	if err != nil {
		t.Fatal(err)
	}
	fresh := cloneNativeDefaultsTestOwner(owner)
	fresh.cells[nativeDefaultsVersionColumn] = sql.NullString{String: normalized.Version.String(), Valid: true}
	return fresh
}

func expectNativeDefaultsUpdate(mock sqlmock.Sqlmock, old, fresh *nativeDefaultsOwner) *sqlmock.ExpectedExec {
	query, args, _ := nativeDefaultsUpdate(old, fresh.cells[nativeDefaultsVersionColumn].String)
	values := make([]driver.Value, len(args))
	for i := range args {
		values[i] = args[i]
	}
	return mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(values...)
}

func TestNativeAdminDefaultsCompleteProjectionAndOnlyVersionSET(t *testing.T) {
	for _, layout := range []bool{false, true} {
		ddl := nativeDefaultsTestDDL(t, layout)
		columns := nativeDefaultsSchemaColumns(ddl)
		var actual []string
		for _, match := range regexp.MustCompile("(?m)^  `([^`]+)` ").FindAllStringSubmatch(ddl, -1) {
			actual = append(actual, match[1])
		}
		if !slices.Equal(columns, actual) || columns[nativeDefaultsVersionColumn] != "version" || columns[nativeDefaultsAuditColumn] != "isCheck" {
			t.Fatal("projection omitted or reordered a complete owner column", columns, actual)
		}
		owner := nativeDefaultsTestOwner(t, layout)
		query, args, packet := nativeDefaultsUpdate(owner, "new Unicode \U0001f600")
		set, _, ok := strings.Cut(query, " WHERE ")
		if !ok || set != "UPDATE `user` SET `version`=?" || len(args) != len(columns)+3 || packet <= int64(len(query)) {
			t.Fatal("write broadened SET or omitted scope/CAS")
		}
		if strings.Count(query, " <=> BINARY ?") != len(columns) || !strings.Contains(query, "WHERE `userid`=? AND `siteid`=?") {
			t.Fatal("write is not complete null-safe byte-exact CAS")
		}
	}
}

func TestNativeAdminDefaultsReadExact67AndUnsupportedStorage(t *testing.T) {
	for _, scenario := range []string{"unicode", "old33", "tail68", "null", "invalid_utf8", "too_long", "audit_null", "invalid_audit", "absent", "duplicate", "wrong_site", "wrong_owner", "projection"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsTestRepository(t)
			owner := nativeDefaultsTestOwner(t, true)
			expectNativeDefaultsGuard(t, mock, true)
			switch scenario {
			case "old33":
				owner.cells[nativeDefaultsVersionColumn].String = strings.Repeat("0|", 32) + "code"
			case "tail68":
				owner.cells[nativeDefaultsVersionColumn].String += "|unknown"
			case "null":
				owner.cells[nativeDefaultsVersionColumn] = sql.NullString{}
			case "invalid_utf8":
				owner.cells[nativeDefaultsVersionColumn].String += string([]byte{0xff})
			case "too_long":
				owner.cells[nativeDefaultsVersionColumn].String += strings.Repeat("x", 4001)
			case "audit_null":
				owner.cells[nativeDefaultsAuditColumn] = sql.NullString{}
			case "invalid_audit":
				owner.cells[nativeDefaultsAuditColumn].String = "32768"
			case "wrong_site":
				owner.cells[1].String = "1001"
			case "wrong_owner":
				owner.cells[0].String = "1001"
			}
			switch scenario {
			case "absent":
				expectNativeDefaultsRead(mock, owner.columns)
			case "duplicate":
				expectNativeDefaultsRead(mock, owner.columns, owner, cloneNativeDefaultsTestOwner(owner))
			case "projection":
				mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(owner.columns))).WithArgs(int64(1000), int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"version"}))
			default:
				expectNativeDefaultsRead(mock, owner.columns, owner)
			}
			view, err := r.Read(context.Background(), 1000)
			switch scenario {
			case "old33":
				if err != nil || !view.Supported || view.Protocol != "33" || view.Params[32].String() != "code" || view.Params[33] != nil {
					t.Fatal("known 33-field protocol was not preserved", err)
				}
			case "unicode", "audit_null":
				if err != nil || !view.Supported || view.Protocol != "67" || view.Params[64].String() != "server-par64\U0001f600" || view.Version.String() != owner.cells[nativeDefaultsVersionColumn].String {
					t.Fatal("lossless 67-field read failed", err)
				}
				data, err := json.Marshal(view)
				if err != nil || strings.Contains(string(data), "private-") {
					t.Fatal("sanitized view leaked private owner fields", err)
				}
			case "absent", "duplicate", "wrong_site", "wrong_owner":
				if !errors.Is(err, ErrNativeAdminDefaultsConflict) || view.Supported {
					t.Fatal("ambiguous owner was accepted", err)
				}
			default:
				if !errors.Is(err, auth.ErrNativeAdminDefaultsUnsupported) || view.Supported {
					t.Fatal("unsupported stored protocol was accepted", err)
				}
			}
		})
	}
}

func TestNativeAdminDefaultsRevisionBindsFullVersionScopeAuditButNotVisit(t *testing.T) {
	owner := nativeDefaultsTestOwner(t, true)
	base := nativeDefaultsRevision(1000, owner)
	for i := range owner.cells {
		changed := cloneNativeDefaultsTestOwner(owner)
		changed.cells[i] = sql.NullString{String: owner.cells[i].String + "x", Valid: true}
		business := i == 0 || i == 1 || i == nativeDefaultsVersionColumn || i == nativeDefaultsAuditColumn
		if (nativeDefaultsRevision(1000, changed) != base) != business {
			t.Fatalf("revision binding incorrect for column %s", owner.columns[i])
		}
	}
	for _, column := range []int{nativeDefaultsVersionColumn, nativeDefaultsAuditColumn} {
		changed := cloneNativeDefaultsTestOwner(owner)
		changed.cells[column] = sql.NullString{}
		empty := cloneNativeDefaultsTestOwner(owner)
		empty.cells[column] = sql.NullString{Valid: true}
		if nativeDefaultsRevision(1000, changed) == nativeDefaultsRevision(1000, empty) {
			t.Fatal("NULL revision became an empty stored value")
		}
		changed.cells[column] = sql.NullString{String: string([]byte{0xff}), Valid: true}
		empty.cells[column] = sql.NullString{String: string([]byte{0xfe}), Valid: true}
		if nativeDefaultsRevision(1000, changed) == nativeDefaultsRevision(1000, empty) {
			t.Fatal("invalid raw bytes collided through lossy JSON/Unicode conversion")
		}
	}
	if nativeDefaultsRevision(1001, owner) == base {
		t.Fatal("revision omitted authenticated site")
	}
}

func TestNativeAdminDefaultsUnicodeServerPar64ForceAuditAndVisitProgress(t *testing.T) {
	for _, scenario := range []string{"legacy_schema", "layout", "audit", "visit_progress", "4000_units"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsTestRepository(t)
			layout := scenario != "legacy_schema"
			owner := nativeDefaultsTestOwner(t, layout)
			if scenario == "audit" {
				owner.cells[nativeDefaultsAuditColumn].String = "1"
			}
			revision := nativeDefaultsRevision(1000, owner)
			input := nativeDefaultsTestInput(t, owner)
			input.Params[10] = legacy.TextFromString("\u7edf\u4e00\U0001f600'\x00|Unicode")
			input.Params[64] = legacy.TextFromString("forged-client-par64")
			input.Params[30], input.ForceAudit = legacy.TextFromString("0"), false
			if scenario == "visit_progress" {
				owner.cells[22].String = "2026-11-15 01:05:00"
				owner.cells[23].String = "78"
				owner.cells[58].String = "30"
				if revision != nativeDefaultsRevision(1000, owner) {
					t.Fatal("legal pre-save Visit invalidated a Version/audit revision")
				}
			}
			if scenario == "4000_units" {
				baseline := nativeDefaultsTestExpected(t, owner, input)
				input.Params[32] = legacy.TextFromString(strings.Repeat("x", 4000-len(legacy.TextFromString(baseline.cells[nativeDefaultsVersionColumn].String))))
			}
			fresh := nativeDefaultsTestExpected(t, owner, input)
			expectNativeDefaultsGuard(t, mock, layout)
			expectNativeDefaultsRead(mock, owner.columns, owner)
			expectNativeDefaultsGuard(t, mock, layout)
			expectNativeDefaultsUpdate(mock, owner, fresh).WillReturnResult(sqlmock.NewResult(0, 1))
			expectNativeDefaultsRead(mock, fresh.columns, fresh)
			result, err := r.Save(context.Background(), 1000, revision, input)
			if err != nil || result.State != NativeAdminDefaultsSaved || !result.WriteAttempted || !result.Defaults.Supported {
				t.Fatal("native Unicode save not confirmed", result.State, err)
			}
			if result.Defaults.Params[64].String() != "server-par64\U0001f600" || input.Params[64].String() != "forged-client-par64" {
				t.Fatal("server-only par64 changed or caller input mutated")
			}
			if result.Defaults.Params[10].String() != "\u7edf\u4e00\U0001f600'\x00\uff5cUnicode" || result.Defaults.Params[30].String() != owner.cells[nativeDefaultsAuditColumn].String {
				t.Fatal("Unicode/non-N conversion or forced audit regressed")
			}
			if scenario == "4000_units" && len(result.Defaults.Version) != 4000 {
				t.Fatal("exact 4000-unit boundary was not preserved")
			}
		})
	}
}

func TestNativeAdminDefaultsNoWriteForStaleBusinessRevision(t *testing.T) {
	for _, column := range []int{nativeDefaultsVersionColumn, nativeDefaultsAuditColumn} {
		t.Run(nativeDefaultsOwnerColumns[column], func(t *testing.T) {
			r, mock := nativeDefaultsTestRepository(t)
			owner := nativeDefaultsTestOwner(t, true)
			revision := nativeDefaultsRevision(1000, owner)
			input := nativeDefaultsTestInput(t, owner)
			if column == nativeDefaultsAuditColumn {
				owner.cells[column].String = "1"
			} else {
				owner.cells[column].String = strings.Replace(owner.cells[column].String, "server-par64", "changed-par64", 1)
			}
			expectNativeDefaultsGuard(t, mock, true)
			expectNativeDefaultsRead(mock, owner.columns, owner)
			result, err := r.Save(context.Background(), 1000, revision, input)
			if result.State != NativeAdminDefaultsConflict || result.WriteAttempted || !errors.Is(err, ErrNativeAdminDefaultsConflict) {
				t.Fatal("stale full Version or owner audit was overwritten", result.State, err)
			}
		})
	}
}

func TestNativeAdminDefaultsUnchangedAndInvalidInputsNeverWrite(t *testing.T) {
	for _, scenario := range []string{"unchanged", "missing", "surrogate", "too_long", "protocol_changed", "null64_client", "invalid_revision", "invalid_site"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsTestRepository(t)
			owner := nativeDefaultsTestOwner(t, true)
			input := nativeDefaultsTestInput(t, owner)
			revision, siteID := nativeDefaultsRevision(1000, owner), int64(1000)
			switch scenario {
			case "missing":
				input.Params[10] = nil
			case "surrogate":
				input.Params[10] = legacy.Text{0xd800}
			case "too_long":
				input.Params[32] = legacy.TextFromString(strings.Repeat("x", 4001))
			case "protocol_changed":
				owner.cells[nativeDefaultsVersionColumn].String = strings.Repeat("0|", 32) + "code"
			case "null64_client":
				input.Params[64] = nil
			case "invalid_revision":
				revision = ""
			case "invalid_site":
				siteID = 0
			}
			if scenario != "invalid_revision" && scenario != "invalid_site" {
				expectNativeDefaultsGuard(t, mock, true)
				expectNativeDefaultsRead(mock, owner.columns, owner)
			}
			result, err := r.Save(context.Background(), siteID, revision, input)
			if result.WriteAttempted {
				t.Fatal("invalid/unchanged save attempted an UPDATE")
			}
			if scenario == "unchanged" || scenario == "null64_client" {
				if err != nil || result.State != NativeAdminDefaultsUnchanged {
					t.Fatal("unchanged save or server-supplied par64 failed", result.State, err)
				}
			} else if scenario == "protocol_changed" {
				if !errors.Is(err, ErrNativeAdminDefaultsConflict) || result.State != NativeAdminDefaultsConflict {
					t.Fatal("protocol revision change was not rejected", result.State, err)
				}
			} else if err == nil || result.State != NativeAdminDefaultsNotWritten {
				t.Fatal("invalid request did not stay not_written", result.State, err)
			}
		})
	}
}

func TestNativeAdminDefaults33UsesOriginalRulesEncodingAndNoExpansion(t *testing.T) {
	r, mock := nativeDefaultsTestRepository(t)
	owner := nativeDefaultsTestOwner(t, true)
	owner.cells[nativeDefaultsVersionColumn].String = strings.Repeat("0|", 32) + "original-code"
	owner.cells[nativeDefaultsAuditColumn].String = "1"
	revision := nativeDefaultsRevision(1000, owner)
	var input auth.NativeAdminDefaultsInput
	var oldInput auth.NativeAdminDefaults33Input
	for i, value := range strings.Split(owner.cells[nativeDefaultsVersionColumn].String, "|") {
		oldInput.Params[i] = legacy.TextFromString(value)
	}
	oldInput.Params[5], oldInput.Params[8], oldInput.Params[29] = legacy.TextFromString("10001"), legacy.TextFromString("not-a-number"), legacy.TextFromString("旧设置\U0001f600")
	oldInput.ForceAudit = true
	normalized, err := auth.NormalizeNativeAdminDefaults33(oldInput)
	if err != nil {
		t.Fatal(err)
	}
	copy(input.Params[:33], oldInput.Params[:])
	input.Params[64] = legacy.TextFromString("must-not-expand-old-protocol")
	fresh := cloneNativeDefaultsTestOwner(owner)
	fresh.cells[nativeDefaultsVersionColumn].String = normalized.Version.String()
	expectNativeDefaultsGuard(t, mock, true)
	expectNativeDefaultsRead(mock, owner.columns, owner)
	expectNativeDefaultsGuard(t, mock, true)
	expectNativeDefaultsUpdate(mock, owner, fresh).WillReturnResult(sqlmock.NewResult(0, 1))
	expectNativeDefaultsRead(mock, fresh.columns, fresh)
	saved, err := r.Save(context.Background(), 1000, revision, input)
	if err != nil || saved.State != NativeAdminDefaultsSaved || saved.Defaults.Protocol != "33" || !saved.Defaults.Supported {
		t.Fatal(saved.State, err)
	}
	if saved.Defaults.Params[5].String() != "10000" || saved.Defaults.Params[8].String() != "50" || saved.Defaults.Params[30].String() != "1" || strings.Contains(saved.Defaults.Version.String(), "\U0001f600") || len(strings.Split(saved.Defaults.Version.String(), "|")) != 33 || saved.Defaults.Params[64] != nil {
		t.Fatal("old protocol was expanded, re-encoded as Unicode, or normalized with new rules")
	}
}

func TestNativeAdminDefaultsCASAndCompleteReadbackFailures(t *testing.T) {
	for _, scenario := range []string{"exec_error", "rows_error", "zero_rows", "two_rows", "read_error", "wrong_version", "other_field", "visit_race", "audit_race", "null_race", "absent", "duplicate"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsTestRepository(t)
			owner := nativeDefaultsTestOwner(t, true)
			input := nativeDefaultsTestInput(t, owner)
			input.Params[10] = legacy.TextFromString("changed")
			fresh := nativeDefaultsTestExpected(t, owner, input)
			expectNativeDefaultsGuard(t, mock, true)
			expectNativeDefaultsRead(mock, owner.columns, owner)
			expectNativeDefaultsGuard(t, mock, true)
			write := expectNativeDefaultsUpdate(mock, owner, fresh)
			switch scenario {
			case "exec_error":
				write.WillReturnError(errors.New("connection lost after send"))
			case "rows_error":
				write.WillReturnResult(sqlmock.NewErrorResult(errors.New("row count unavailable")))
			case "zero_rows":
				write.WillReturnResult(sqlmock.NewResult(0, 0))
			case "two_rows":
				write.WillReturnResult(sqlmock.NewResult(0, 2))
			default:
				write.WillReturnResult(sqlmock.NewResult(0, 1))
				switch scenario {
				case "read_error":
					mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(owner.columns))).WithArgs(int64(1000), int64(1000)).WillReturnError(errors.New("readback unavailable"))
				case "absent":
					expectNativeDefaultsRead(mock, fresh.columns)
				case "duplicate":
					expectNativeDefaultsRead(mock, fresh.columns, fresh, cloneNativeDefaultsTestOwner(fresh))
				default:
					switch scenario {
					case "wrong_version":
						fresh.cells[nativeDefaultsVersionColumn] = owner.cells[nativeDefaultsVersionColumn]
					case "other_field":
						fresh.cells[4].String = "changed-private-password"
					case "visit_race":
						fresh.cells[23].String = "79"
					case "audit_race":
						fresh.cells[nativeDefaultsAuditColumn].String = "1"
					case "null_race":
						fresh.cells[2] = sql.NullString{Valid: true}
					}
					expectNativeDefaultsRead(mock, fresh.columns, fresh)
				}
			}
			result, err := r.Save(context.Background(), 1000, nativeDefaultsRevision(1000, owner), input)
			if !result.WriteAttempted || err == nil {
				t.Fatal("failed/ambiguous write was reported as confirmed", result.State, err)
			}
			if scenario == "zero_rows" {
				if result.State != NativeAdminDefaultsConflict || !errors.Is(err, ErrNativeAdminDefaultsConflict) {
					t.Fatal("zero-row CAS was not a conflict", result.State, err)
				}
			} else if result.State != NativeAdminDefaultsUnconfirmed || !errors.Is(err, ErrNativeAdminDefaultsUnconfirmed) {
				t.Fatal("potential commit was not marked unconfirmed", result.State, err)
			}
		})
	}
}

func TestNativeAdminDefaultsGuardRejectsUnknownDDLAndPacket(t *testing.T) {
	for _, scenario := range []string{"read_unknown_ddl", "save_schema_drift", "strict", "packet"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDefaultsTestRepository(t)
			owner := nativeDefaultsTestOwner(t, true)
			input := nativeDefaultsTestInput(t, owner)
			input.Params[10] = legacy.TextFromString("changed")
			if scenario == "save_schema_drift" || scenario == "packet" {
				expectNativeDefaultsGuard(t, mock, true)
				expectNativeDefaultsRead(mock, owner.columns, owner)
			}
			switch scenario {
			case "strict":
				expectNativeDefaultsSession(mock, "", 64<<20)
			case "packet":
				expectNativeDefaultsSession(mock, "STRICT_TRANS_TABLES", 4096)
			default:
				expectNativeDefaultsSession(mock, "STRICT_TRANS_TABLES", 64<<20)
				ddl := strings.Replace(nativeDefaultsTestDDL(t, true), "`username` varchar(50)", "`username` varchar(51)", 1)
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", ddl))
			}
			if scenario == "read_unknown_ddl" {
				view, err := r.Read(context.Background(), 1000)
				if err == nil || view.Supported {
					t.Fatal("unknown full DDL was accepted")
				}
			} else {
				result, err := r.Save(context.Background(), 1000, nativeDefaultsRevision(1000, owner), input)
				if err == nil || result.WriteAttempted || result.State != NativeAdminDefaultsNotWritten {
					t.Fatal("guard failure reached UPDATE", result.State, err)
				}
			}
		})
	}
}
