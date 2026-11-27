package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func adminTipWriteSources() []legacy.Text {
	return []legacy.Text{
		legacy.TextFromString("update [user] set siteuptip='raw' where userid=1000"),
		legacy.TextFromString("update [class] set introduce='raw' where classid=7 and userid=1000"),
		nil, {0xd800},
		legacy.TextFromString("select introduce as topdata from [class] where classid=7 and userid=1000"),
	}
}

func TestAdminLayoutTipWriteMissingSavedPoolNeverFallsBack(t *testing.T) {
	opens := 0
	fallback := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		opens++
		return nil, errors.New("forbidden layout Users.DB fallback")
	})
	for _, owner := range []*WAPBLLConnection{nil, {}, {Users: Users{DB: fallback}}} {
		for _, source := range adminTipWriteSources() {
			if count, err := owner.ExecLayoutTip(context.Background(), source); count != 0 || !errors.Is(err, ErrAdminLayoutTipStoragePending) || opens != 0 {
				t.Fatal("layout missing saved pool became success or Users fallback", count, err, opens)
			}
		}
	}
}

func TestAdminLayoutTipWriteOriginalOpenBeforePlanMatchedAndTimeout(t *testing.T) {
	openFailure := errors.New("layout controlled original Open failure")
	opens := 0
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, deadline := ctx.Deadline(); deadline {
			t.Fatal("layout command timeout was installed before original Open")
		}
		return nil, openFailure
	})
	owner := &WAPBLLConnection{CommandDB: pool}
	for _, source := range adminTipWriteSources() {
		if count, err := owner.ExecLayoutTip(context.Background(), source); count != 0 || !errors.Is(err, openFailure) {
			t.Fatal("layout plan/matched admission preempted original Open", count, err)
		}
	}
	if opens != len(adminTipWriteSources()) {
		t.Fatal("each layout command must Open independently", opens)
	}
}

func TestAdminLayoutTipWriteUnmarkedAndInvalidPlanOpenAndDisposeWithoutSQL(t *testing.T) {
	for index, source := range adminTipWriteSources() {
		t.Run(string(rune('0'+index)), func(t *testing.T) {
			var events []string
			pool := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
				events = append(events, "open")
				return &orderWriteProbeConn{t: t, events: &events}, nil
			})
			if database.LegacyCommandUsesMatchedRows(pool) {
				t.Fatal("unit pool fabricated MySQL matched-row provenance")
			}
			owner := &WAPBLLConnection{CommandDB: pool}
			count, err := owner.ExecLayoutTip(context.Background(), source)
			if count != 0 || !errors.Is(err, ErrAdminLayoutTipStoragePending) || !reflect.DeepEqual(events, []string{"open", "close"}) {
				t.Fatal("layout unmarked/invalid command reached SQL or changed lifecycle", count, err, events)
			}
		})
	}
}

func TestAdminLayoutTipWriteClosedNativeMarkedAndUnmarkedPools(t *testing.T) {
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "layout_unit_no_connection", Username: "unit", PasswordEnv: "KELIN_LAYOUT_WRITE_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	for _, matched := range []bool{false, true} {
		var pool *sql.DB
		var err error
		if matched {
			pool, err = database.OpenLegacyCommandPool(cfg)
		} else {
			pool, err = database.Open(cfg)
		}
		if err != nil || database.LegacyCommandUsesMatchedRows(pool) != matched {
			t.Fatal("layout native lazy pool provenance differs", matched, err)
		}
		// Real production connector, closed before Conn/Ping: zero network and no marker injection.
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
		owner := &WAPBLLConnection{CommandDB: pool}
		for _, source := range adminTipWriteSources() {
			if count, err := owner.ExecLayoutTip(context.Background(), source); count != 0 || err == nil || err.Error() != "sql: database is closed" {
				t.Fatal("layout closed Open lost precedence over parser/admission", matched, count, err)
			}
		}
	}
}

func TestAdminLayoutTipWriteUsesSnapshotOfSavedPool(t *testing.T) {
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "layout_unit_no_connection", Username: "unit", PasswordEnv: "KELIN_LAYOUT_SNAPSHOT_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	later, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := later.Close(); err != nil {
		t.Fatal(err)
	}
	owner := &WAPBLLConnection{}
	var events []string
	saved := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		events = append(events, "open")
		owner.CommandDB = later
		return &orderWriteProbeConn{t: t, events: &events}, nil
	})
	owner.CommandDB = saved
	count, err := owner.ExecLayoutTip(context.Background(), adminTipWriteSources()[1])
	if count != 0 || !errors.Is(err, ErrAdminLayoutTipStoragePending) || !reflect.DeepEqual(events, []string{"open", "close"}) {
		t.Fatal("layout refreshed saved pool/matched proof during Open", count, err, events)
	}
}

func TestAdminLayoutTipWriteSignedInt32ResultAndProviderFailure(t *testing.T) {
	for _, want := range []int64{math.MinInt32, -1, 0, 1, math.MaxInt32} {
		if count, err := adminLayoutTipRowsAffected(orderWriteResult{count: want}); err != nil || count != want {
			t.Fatal("layout original signed Int32 result was interpreted", count, want, err)
		}
	}
	for _, value := range []int64{math.MinInt64, math.MinInt32 - 1, math.MaxInt32 + 1, math.MaxInt64} {
		if count, err := adminLayoutTipRowsAffected(orderWriteResult{count: value}); count != 0 || !errors.Is(err, ErrAdminLayoutTipStoragePending) {
			t.Fatal("layout unrepresentable Int32 result became success", count, err)
		}
	}
	failure := errors.New("layout actual RowsAffected failure")
	if count, err := adminLayoutTipRowsAffected(orderWriteResult{count: 1, err: failure}); count != 0 || !errors.Is(err, failure) {
		t.Fatal("layout RowsAffected error was replaced", count, err)
	}
}

const adminTipClassSessionSQL = "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"

func TestAdminLayoutTipWriteDispatchRetainsOriginalUserAdmission(t *testing.T) {
	conn, mock := adminTipGuardConnection(t)
	adminTipExpectSession(mock, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE")
	adminTipExpectDDL(mock, "user", adminTipWitnessDDL(t))
	adminTipExpectGrants(mock, "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta(adminTipTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
	if err := guardAdminLayoutTipWrite(context.Background(), conn, "user"); err != nil {
		t.Fatal("layout user branch stopped using its existing session/DDL guard", err)
	}
}

func TestAdminLayoutTipWriteDispatchReachesProvenClassMetadataWithoutUserFallback(t *testing.T) {
	raw, err := os.ReadFile("testdata/wap_index_edit_class_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	if !wapIndexEditClassDDLProven(ddl) {
		t.Fatal("existing full class DDL witness changed")
	}
	for _, phase := range []string{"complete", "session", "non-strict", "ddl", "altered-ddl", "grants", "invisible-trigger", "trigger", "existing-trigger"} {
		t.Run(phase, func(t *testing.T) {
			conn, mock := adminTipGuardConnection(t)
			failure := errors.New("layout class metadata sentinel " + phase)
			providerFailure := phase == "session" || phase == "ddl" || phase == "grants" || phase == "trigger"
			if phase == "session" {
				mock.ExpectQuery(regexp.QuoteMeta(adminTipClassSessionSQL)).WillReturnError(failure)
			} else {
				mode := "STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION"
				if phase == "non-strict" {
					mode = "NO_ENGINE_SUBSTITUTION"
				}
				mock.ExpectQuery(regexp.QuoteMeta(adminTipClassSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow(mode, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
				if phase != "non-strict" {
					expect := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `class`"))
					if phase == "ddl" {
						expect.WillReturnError(failure)
					} else {
						observed := ddl
						if phase == "altered-ddl" {
							observed = strings.Replace(ddl, "`introduce` longtext", "`introduce` text", 1)
							if observed == ddl {
								t.Fatal("class changed DDL fixture was not changed")
							}
						}
						expect.WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("class", observed))
						if phase != "altered-ddl" {
							if phase == "grants" {
								mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnError(failure)
							} else {
								grant := "GRANT TRIGGER ON `kelin`.`class` TO `fixture`@`localhost`"
								if phase == "invisible-trigger" {
									grant = "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"
								}
								adminTipExpectGrants(mock, grant)
								if phase != "invisible-trigger" {
									expect := mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'"))
									if phase == "trigger" {
										expect.WillReturnError(failure)
									} else {
										count := 0
										if phase == "existing-trigger" {
											count = 1
										}
										expect.WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(count))
									}
								}
							}
						}
					}
				}
			}
			// This is the exact dispatcher used after matched-row proof by ExecLayoutTip.
			// It does not fabricate that proof or claim a sqlmock UPDATE was native MySQL.
			err := guardAdminLayoutTipWrite(context.Background(), conn, "class")
			if phase == "complete" && err != nil || providerFailure && !errors.Is(err, failure) || phase == "non-strict" && !errors.Is(err, auth.ErrWapIndexEditPending) || (phase == "altered-ddl" || phase == "invisible-trigger" || phase == "existing-trigger") && !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("layout exact class admission path lost behavior/provider error", phase, err)
			}
		})
	}
	conn, _ := adminTipGuardConnection(t)
	if err := guardAdminLayoutTipWrite(context.Background(), conn, "fcount"); !errors.Is(err, ErrAdminLayoutTipStoragePending) {
		t.Fatal("layout dispatcher broadened beyond original user/class tables", err)
	}
}
