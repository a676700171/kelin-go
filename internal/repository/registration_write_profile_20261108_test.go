package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

// Full C7 source-before DDL, file SHA256
// 1B67DCBB64C690EBF1BF0339355A9BDADA31D0761ACCACE6E78DAF435651833A.
// Keep this fixture local to the new test; no runtime dependency on .tools.
const registrationProfileFriendsDDL20261108 = "CREATE TABLE `wap_friends` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `frienduserid` bigint DEFAULT NULL,\n" +
	"  `friendusername` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `friendnickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `rank` int DEFAULT '0',\n" +
	"  `addtime` datetime(3) DEFAULT NULL,\n" +
	"  `friendtype` int DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  UNIQUE KEY `PK_wap_friends` (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_userid` (`userid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const registrationProfileSessionSQL20261108 = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"

func registrationProfileDDL20261108(t *testing.T, table string) string {
	t.Helper()
	if table == "wap_friends" {
		return registrationProfileFriendsDDL20261108
	}
	paths := map[string]string{
		"user":        "testdata/online_visit_user_20261107.sql",
		"wap_message": "testdata/online_reply_wap_message_20261108.sql",
	}
	path, ok := paths[table]
	if !ok {
		t.Fatal("unknown registration fixture table", table)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(raw), "\n")
}

func registrationProfileAllocatorDDL20261108(ddl, allocator string) string {
	index := strings.LastIndex(ddl, ") ENGINE=InnoDB ")
	if index < 0 {
		return ddl
	}
	tail := regexp.MustCompile(`AUTO_INCREMENT=[0-9]+ `).ReplaceAllString(ddl[index:], "")
	if allocator != "" {
		tail = strings.Replace(tail, "ENGINE=InnoDB ", "ENGINE=InnoDB AUTO_INCREMENT="+allocator+" ", 1)
	}
	return ddl[:index] + tail
}

func TestRegistrationWriteProfileDDL20261108(t *testing.T) {
	for _, table := range []string{"user", "wap_message", "wap_friends"} {
		t.Run(table, func(t *testing.T) {
			ddl := registrationProfileDDL20261108(t, table)
			want := map[string]string{
				"user":        "F341A7D6FDA66110AC7BD054CD3FDC02686AAD24934A624CCEDD8C5801EDFF6D",
				"wap_message": "6FC3FB8FDD6BD4E8789BE9F3E980A9B610C33376E988CFD73A30DC4A73252674",
				"wap_friends": "35F07E42DB12C0B8897444AD2AA6C7BBE2722187D7D64C6F16040182993DFB02",
			}[table]
			if got := fmt.Sprintf("%X", sha256.Sum256([]byte(registrationProfileAllocatorDDL20261108(ddl, "0")))); got != want {
				t.Fatalf("complete independent DDL fingerprint: got %s want %s", got, want)
			}
			for _, allocator := range []string{"original", "", "1", "777", "9223372036854775807"} {
				t.Run("allocator_"+allocator, func(t *testing.T) {
					value := ddl
					if allocator != "original" {
						value = registrationProfileAllocatorDDL20261108(ddl, allocator)
					}
					if !registrationInsertDDLProven(table, value) {
						t.Fatal("original/identity-only full DDL rejected")
					}
				})
			}
			mutations := []struct{ name, from, to string }{
				{"single_type", "bigint", "bigint unsigned"},
				{"single_nullability", "DEFAULT NULL", "NOT NULL"},
				{"single_default", "DEFAULT '0'", "DEFAULT '1'"},
				{"extra_column", " (\n", " (\n  `extra` bigint DEFAULT NULL,\n"},
				{"engine", "ENGINE=InnoDB", "ENGINE=MyISAM"},
				{"row_format", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
				{"collation", "COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"},
				{"temporary", "CREATE TABLE", "CREATE TEMPORARY TABLE"},
				{"renamed_table", "CREATE TABLE `" + table + "`", "CREATE TABLE `other`"},
				{"index", "KEY `PK_", "KEY `changed_"},
				{"trailing_newline", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=DYNAMIC\n"},
			}
			for _, mutation := range mutations {
				t.Run(mutation.name, func(t *testing.T) {
					changed := strings.Replace(ddl, mutation.from, mutation.to, 1)
					if changed == ddl || registrationInsertDDLProven(table, changed) {
						t.Fatal("full DDL mutation missing or accepted")
					}
				})
			}
		})
	}
	for _, item := range []struct{ table, name, from, to string }{
		{"user", "username_width", "`username` varchar(50)", "`username` varchar(20)"},
		{"user", "regtime_default", "`RegTime` datetime DEFAULT NULL", "`RegTime` datetime DEFAULT CURRENT_TIMESTAMP"},
		{"user", "login_clock_precision", "`LastLoginTime` datetime", "`LastLoginTime` datetime(3)"},
		{"user", "username_uniqueness", "UNIQUE KEY `PK_username`", "KEY `PK_username`"},
		{"wap_message", "message_clock_precision", "`addtime` datetime", "`addtime` datetime(3)"},
		{"wap_message", "isnew_default", "`isnew` smallint DEFAULT '1'", "`isnew` smallint DEFAULT '0'"},
		{"wap_message", "recipient_index", "KEY `PK_touserid` (`touserid`)", "KEY `PK_touserid` (`userid`)"},
		{"wap_friends", "friends_clock_precision", "`addtime` datetime(3)", "`addtime` datetime"},
		{"wap_friends", "friends_clock_default", "`addtime` datetime(3) DEFAULT NULL", "`addtime` datetime(3) DEFAULT CURRENT_TIMESTAMP(3)"},
		{"wap_friends", "friends_identity_index", "UNIQUE KEY `PK_wap_friends`", "KEY `PK_wap_friends`"},
	} {
		t.Run(item.table+"_"+item.name, func(t *testing.T) {
			ddl := registrationProfileDDL20261108(t, item.table)
			changed := strings.Replace(ddl, item.from, item.to, 1)
			if changed == ddl || registrationInsertDDLProven(item.table, changed) {
				t.Fatal("table-specific full DDL mutation accepted")
			}
		})
	}
	for _, table := range []string{"", "USER", "wap_bbs", "user_regcode"} {
		t.Run("unknown_"+table, func(t *testing.T) {
			if registrationInsertDDLProven(table, registrationProfileDDL20261108(t, "user")) || registrationInsertDDLProven(table, "") {
				t.Fatal("unknown DDL table admitted")
			}
		})
	}
	for _, table := range []string{"user", "wap_message", "wap_friends"} {
		t.Run("wrong_DDL_"+table, func(t *testing.T) {
			other := map[string]string{"user": "wap_message", "wap_message": "wap_friends", "wap_friends": "user"}[table]
			if registrationInsertDDLProven(table, registrationProfileDDL20261108(t, other)) || registrationInsertDDLProven(table, "") {
				t.Fatal("wrong table/empty DDL admitted")
			}
		})
	}
}

func registrationProfileConnection20261108(t *testing.T) (*sql.Conn, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return conn, mock
}

type registrationProfileGuardFixture20261108 struct {
	session    []driver.Value
	showTable  string
	ddl        string
	grant      string
	triggers   driver.Value
	identity   []driver.Value
	allocator  driver.Value
	packet     driver.Value
	failStage  int
	failure    error
	emptyStage int
}

func registrationProfileFixture20261108(t *testing.T, table string) registrationProfileGuardFixture20261108 {
	t.Helper()
	return registrationProfileGuardFixture20261108{
		session:   []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "2026-11-08 12:34:56.123456", "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"},
		showTable: table, ddl: registrationProfileDDL20261108(t, table),
		grant:    "GRANT INSERT, TRIGGER ON `owned`.`" + table + "` TO `fixture`@`localhost`",
		triggers: int64(0), identity: []driver.Value{int64(1), int64(1)},
		allocator: int64(1), packet: int64(67108864), failStage: -1, emptyStage: -1,
	}
}

// Stages are exactly session, DDL, grants, triggers, identity, refresh,
// allocator and packet. No expectation after an intended rejection is added.
func registrationProfileGuardQueries20261108(table string) []string {
	return []string{
		registrationProfileSessionSQL20261108,
		"SHOW CREATE TABLE `" + table + "`",
		"SHOW GRANTS",
		"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'",
		"SELECT @@session.auto_increment_increment,@@session.auto_increment_offset",
		"SET SESSION information_schema_stats_expiry=0",
		"SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='" + table + "' AND TABLE_TYPE='BASE TABLE'",
		"SELECT @@session.max_allowed_packet",
	}
}

func registrationProfileExpectGuard20261108(t *testing.T, mock sqlmock.Sqlmock, table string, fixture registrationProfileGuardFixture20261108, last int) {
	t.Helper()
	queries := registrationProfileGuardQueries20261108(table)
	columns := [][]string{
		{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "roles"},
		{"table", "ddl"}, {"grant"}, {"triggers"}, {"increment", "offset"}, nil, {"allocator"}, {"packet"},
	}
	values := [][]driver.Value{
		fixture.session, {fixture.showTable, fixture.ddl}, {fixture.grant}, {fixture.triggers}, fixture.identity, nil, {fixture.allocator}, {fixture.packet},
	}
	for stage := 0; stage <= last; stage++ {
		if stage == 5 {
			expectation := mock.ExpectExec(queries[stage])
			if fixture.failStage == stage {
				expectation.WillReturnError(fixture.failure)
			} else {
				expectation.WillReturnResult(sqlmock.NewResult(0, 0))
			}
			continue
		}
		expectation := mock.ExpectQuery(queries[stage])
		if fixture.failStage == stage {
			expectation.WillReturnError(fixture.failure)
			continue
		}
		rows := sqlmock.NewRows(columns[stage])
		if fixture.emptyStage != stage {
			rows.AddRow(values[stage]...)
		}
		expectation.WillReturnRows(rows).RowsWillBeClosed()
	}
}

func TestRegistrationWriteProfileSession20261108(t *testing.T) {
	for _, table := range []string{"user", "wap_message", "wap_friends"} {
		t.Run(table, func(t *testing.T) {
			for _, item := range []struct {
				name    string
				index   int
				value   driver.Value
				allowed bool
			}{
				{"strict_trans", 0, "STRICT_TRANS_TABLES", true},
				{"strict_all", 0, "STRICT_ALL_TABLES", true},
				{"strict_in_list", 0, "NO_ENGINE_SUBSTITUTION,STRICT_ALL_TABLES,NO_ZERO_DATE", true},
				{"missing_strict", 0, "NO_ENGINE_SUBSTITUTION", false},
				{"strict_substring", 0, "XSTRICT_TRANS_TABLES", false},
				{"strict_lowercase", 0, "strict_all_tables", false},
				{"strict_leading_space", 0, " STRICT_ALL_TABLES", false},
				{"zone_system", 1, "SYSTEM", false},
				{"zone_utc", 1, "+00:00", false},
				{"zone_named", 1, "Asia/Shanghai", false},
				{"autocommit_zero", 2, int64(0), false},
				{"autocommit_two", 2, int64(2), false},
				{"client_charset", 4, "utf8mb3", false},
				{"connection_charset", 5, "latin1", false},
				{"results_charset", 6, "binary", false},
				{"empty_catalog", 7, "", false},
				{"active_role", 8, "`role`@`localhost`", false},
				{"empty_role", 8, "", false},
				{"lowercase_none", 8, "none", false},
				{"malformed_clock_outside_range", 3, "not-a-clock", false},
			} {
				t.Run(item.name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					fixture.session[item.index] = item.value
					last := 0
					if item.allowed {
						last = 7
					}
					registrationProfileExpectGuard20261108(t, mock, table, fixture, last)
					err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table, query: "INSERT fixture", args: []any{int64(1), "a'b"}})
					if item.allowed && err != nil || !item.allowed && !errors.Is(err, ErrRegistrationWritePending) {
						t.Fatal("session profile outcome", err)
					}
				})
			}
			lower, before, last, upper := "1900-01-01 00:00:00.000000", "1899-12-31 23:59:59.999999", "2079-06-05 23:59:59.999999", "2079-06-06 00:00:00.000000"
			if table == "wap_friends" {
				lower, before, last, upper = "1753-01-01 00:00:00.000000", "1752-12-31 23:59:59.999999", "9999-12-30 23:59:59.999999", "9999-12-31 00:00:00.000000"
			}
			for _, item := range []struct {
				name, clock string
				allowed     bool
			}{
				{"clock_lower_inclusive", lower, true}, {"clock_before_lower", before, false},
				{"clock_last_profile_day", last, true}, {"clock_upper_exclusive", upper, false},
			} {
				t.Run(item.name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					fixture.session[3] = item.clock
					stage := 0
					if item.allowed {
						stage = 7
					}
					registrationProfileExpectGuard20261108(t, mock, table, fixture, stage)
					err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table})
					if item.allowed && err != nil || !item.allowed && !errors.Is(err, ErrRegistrationWritePending) {
						t.Fatal("clock profile outcome", err)
					}
				})
			}
		})
	}
}

func TestRegistrationWriteProfileMetadata20261108(t *testing.T) {
	for _, table := range []string{"user", "wap_message", "wap_friends"} {
		t.Run(table, func(t *testing.T) {
			for _, item := range []struct {
				name   string
				stage  int
				change func(*registrationProfileGuardFixture20261108)
				want   error
			}{
				{"wrong_show_table", 1, func(f *registrationProfileGuardFixture20261108) { f.showTable = "other" }, ErrRegistrationWritePending},
				{"changed_full_DDL", 1, func(f *registrationProfileGuardFixture20261108) { f.ddl += "\n" }, ErrRegistrationWritePending},
				{"temporary_DDL", 1, func(f *registrationProfileGuardFixture20261108) {
					f.ddl = strings.Replace(f.ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1)
				}, ErrRegistrationWritePending},
				{"missing_insert", 2, func(f *registrationProfileGuardFixture20261108) {
					f.grant = "GRANT TRIGGER ON *.* TO `fixture`@`localhost`"
				}, ErrRegistrationWritePending},
				{"missing_trigger_visibility", 2, func(f *registrationProfileGuardFixture20261108) {
					f.grant = "GRANT INSERT ON *.* TO `fixture`@`localhost`"
				}, ErrRegistrationWritePending},
				{"one_trigger", 3, func(f *registrationProfileGuardFixture20261108) { f.triggers = int64(1) }, ErrRegistrationWritePending},
				{"negative_trigger_count", 3, func(f *registrationProfileGuardFixture20261108) { f.triggers = int64(-1) }, ErrRegistrationWritePending},
				{"identity_increment", 4, func(f *registrationProfileGuardFixture20261108) { f.identity[0] = int64(2) }, auth.ErrWAPUserVisitDALPending},
				{"identity_offset", 4, func(f *registrationProfileGuardFixture20261108) { f.identity[1] = int64(2) }, auth.ErrWAPUserVisitDALPending},
				{"identity_increment_zero", 4, func(f *registrationProfileGuardFixture20261108) { f.identity[0] = int64(0) }, auth.ErrWAPUserVisitDALPending},
				{"identity_offset_zero", 4, func(f *registrationProfileGuardFixture20261108) { f.identity[1] = int64(0) }, auth.ErrWAPUserVisitDALPending},
				{"identity_increment_negative", 4, func(f *registrationProfileGuardFixture20261108) { f.identity[0] = int64(-1) }, auth.ErrWAPUserVisitDALPending},
				{"identity_offset_negative", 4, func(f *registrationProfileGuardFixture20261108) { f.identity[1] = int64(-1) }, auth.ErrWAPUserVisitDALPending},
				{"allocator_NULL", 6, func(f *registrationProfileGuardFixture20261108) { f.allocator = nil }, ErrRegistrationWritePending},
				{"allocator_zero", 6, func(f *registrationProfileGuardFixture20261108) { f.allocator = int64(0) }, ErrRegistrationWritePending},
				{"allocator_negative", 6, func(f *registrationProfileGuardFixture20261108) { f.allocator = int64(-1) }, ErrRegistrationWritePending},
				{"allocator_exhausted", 6, func(f *registrationProfileGuardFixture20261108) { f.allocator = int64(math.MaxInt64) }, ErrRegistrationWritePending},
			} {
				t.Run(item.name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					item.change(&fixture)
					registrationProfileExpectGuard20261108(t, mock, table, fixture, item.stage)
					if err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table}); !errors.Is(err, item.want) {
						t.Fatal("metadata rejection boundary", err)
					}
				})
			}
			for _, allocator := range []int64{1, 777, math.MaxInt64 - 1} {
				t.Run(fmt.Sprintf("allocator_live_%d", allocator), func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					fixture.allocator = allocator
					registrationProfileExpectGuard20261108(t, mock, table, fixture, 7)
					if err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table}); err != nil {
						t.Fatal("live allocator rejected", err)
					}
				})
			}
			for stage, name := range []string{"session", "DDL", "grants", "triggers", "identity", "refresh", "allocator", "packet"} {
				t.Run("error_"+name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					failure := errors.New("registration profile " + name + " failure")
					fixture.failStage, fixture.failure = stage, failure
					registrationProfileExpectGuard20261108(t, mock, table, fixture, stage)
					if err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table}); !errors.Is(err, failure) {
						t.Fatal("metadata error not preserved", err)
					}
				})
				if stage == 2 || stage == 5 {
					continue
				}
				t.Run("no_row_"+name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					fixture.emptyStage = stage
					registrationProfileExpectGuard20261108(t, mock, table, fixture, stage)
					if err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table}); !errors.Is(err, sql.ErrNoRows) {
						t.Fatal("missing metadata row not preserved", err)
					}
				})
			}
		})
	}
	for _, table := range []string{"", "USER", "wap_bbs", "user`;DROP TABLE user;--"} {
		t.Run("table_scope_"+table, func(t *testing.T) {
			conn, _ := registrationProfileConnection20261108(t)
			if err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table}); !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatal("invalid table reached SQL", err)
			}
		})
	}
	if err := guardRegistrationInsert(context.Background(), nil, registrationWritePlan{table: "user"}); !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("nil insert connection accepted", err)
	}
}

func TestRegistrationWriteProfileMetadataScan20261108(t *testing.T) {
	for _, table := range []string{"user", "wap_message", "wap_friends"} {
		t.Run(table, func(t *testing.T) {
			for _, item := range []struct {
				name  string
				stage int
				index int
				value driver.Value
			}{
				{"NULL_mode", 0, 0, nil}, {"NULL_zone", 0, 1, nil},
				{"NULL_autocommit", 0, 2, nil}, {"NULL_clock", 0, 3, nil},
				{"NULL_client", 0, 4, nil}, {"NULL_connection", 0, 5, nil},
				{"NULL_results", 0, 6, nil}, {"NULL_catalog", 0, 7, nil},
				{"NULL_roles", 0, 8, nil}, {"invalid_autocommit", 0, 2, "bad"},
				{"NULL_show_table", 1, 0, nil}, {"NULL_DDL", 1, 1, nil},
				{"NULL_triggers", 3, 0, nil}, {"invalid_triggers", 3, 0, "bad"},
				{"NULL_increment", 4, 0, nil}, {"NULL_offset", 4, 1, nil},
				{"invalid_increment", 4, 0, "bad"}, {"invalid_offset", 4, 1, "bad"},
				{"invalid_allocator", 6, 0, "bad"}, {"overflow_allocator", 6, 0, "9223372036854775808"},
			} {
				t.Run(item.name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					registrationProfileExpectGuard20261108(t, mock, table, fixture, item.stage-1)
					var values []driver.Value
					switch item.stage {
					case 0:
						values = fixture.session
					case 1:
						values = []driver.Value{fixture.showTable, fixture.ddl}
					case 3:
						values = []driver.Value{fixture.triggers}
					case 4:
						values = fixture.identity
					case 6:
						values = []driver.Value{fixture.allocator}
					default:
						t.Fatal("unknown scan fixture stage")
					}
					values[item.index] = item.value
					columns := make([]string, len(values))
					for i := range columns {
						columns[i] = fmt.Sprintf("value%d", i)
					}
					mock.ExpectQuery(registrationProfileGuardQueries20261108(table)[item.stage]).
						WillReturnRows(sqlmock.NewRows(columns).AddRow(values...)).RowsWillBeClosed()
					if err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table}); err == nil || !strings.Contains(err.Error(), "Scan error") {
						t.Fatal("unreadable profile metadata did not fail at Scan", err)
					}
				})
			}
		})
	}
}

func TestRegistrationWriteProfilePacket20261108(t *testing.T) {
	for _, table := range []string{"user", "wap_message", "wap_friends"} {
		t.Run(table, func(t *testing.T) {
			plan := registrationWritePlan{table: table, query: "INSERT fixture", args: []any{int64(1), "a'b\\c", "\xe4\xb8\xad"}}
			// Independent byte bound: query + slack + integer + two expanded strings.
			bound := int64(len(plan.query) + 1024 + 32 + len("a'b\\c")*2 + 16 + 3*2 + 16)
			for _, item := range []struct {
				name      string
				packet    driver.Value
				allowed   bool
				scanError bool
			}{
				{"above_exact_bound", bound + 1, true, false},
				{"equal_exact_bound", bound, false, false},
				{"below_exact_bound", bound - 1, false, false},
				{"zero_packet", int64(0), false, false},
				{"NULL_packet", nil, false, true},
				{"negative_packet", int64(-1), false, true},
				{"noninteger_packet", "bad", false, true},
			} {
				t.Run(item.name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					fixture.packet = item.packet
					registrationProfileExpectGuard20261108(t, mock, table, fixture, 7)
					before := append([]any(nil), plan.args...)
					err := guardRegistrationInsert(context.Background(), conn, plan)
					if item.scanError {
						if err == nil || !strings.Contains(err.Error(), "Scan error") {
							t.Fatal("packet scan error absent", err)
						}
					} else if item.allowed && err != nil || !item.allowed && !errors.Is(err, ErrRegistrationWritePending) {
						t.Fatal("packet byte/strict inequality boundary", err)
					}
					if !reflect.DeepEqual(before, plan.args) {
						t.Fatal("profile changed actual transport parameters")
					}
				})
			}
			for _, item := range []struct {
				name  string
				value any
			}{
				{"nil", nil}, {"int", int(1)}, {"uint64", uint64(1)}, {"bytes", []byte("x")},
				{"float", float64(1)}, {"bool", true},
			} {
				t.Run("unsupported_argument_"+item.name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					fixture := registrationProfileFixture20261108(t, table)
					registrationProfileExpectGuard20261108(t, mock, table, fixture, 7)
					if err := guardRegistrationInsert(context.Background(), conn, registrationWritePlan{table: table, args: []any{item.value}}); !errors.Is(err, ErrRegistrationWritePending) {
						t.Fatal("unsupported transport type admitted", err)
					}
				})
			}
		})
	}
}

func TestRegistrationWriteProfileGrants20261108(t *testing.T) {
	for _, table := range []string{"user", "wap_message", "wap_friends"} {
		t.Run(table, func(t *testing.T) {
			grant := func(permissions, scope string) string {
				return "GRANT " + permissions + " ON " + scope + " TO `fixture`@`localhost`"
			}
			direct := "`a_b`.*"
			exact := "`a_b`.`" + table + "`"
			escaped := "`a\\_b`.*"
			for _, item := range []struct {
				name, catalog string
				grants        []string
				partial       bool
				partialValue  int64
				allowed       bool
			}{
				{"direct_database", "a_b", []string{grant("INSERT, TRIGGER", direct)}, false, 0, true},
				{"exact_table", "a_b", []string{grant("INSERT, TRIGGER", exact)}, false, 0, true},
				{"global", "a_b", []string{grant("INSERT, TRIGGER", "*.*")}, false, 0, true},
				{"all_privileges", "a_b", []string{grant("ALL PRIVILEGES", exact)}, false, 0, true},
				{"split_direct_same_scope", "a_b", []string{grant("INSERT", exact), grant("TRIGGER", direct)}, false, 0, true},
				{"escaped_database", "a_b", []string{grant("INSERT, TRIGGER", escaped)}, true, 0, true},
				{"split_escaped_direct", "a_b", []string{grant("INSERT", escaped), grant("TRIGGER", exact)}, true, 0, true},
				{"partial_revokes_one", "a_b", []string{grant("INSERT, TRIGGER", escaped)}, true, 1, false},
				{"partial_revokes_two", "a_b", []string{grant("INSERT, TRIGGER", escaped)}, true, 2, false},
				{"direct_supersedes_escaped", "a_b", []string{grant("INSERT, TRIGGER", escaped), grant("INSERT, TRIGGER", exact)}, false, 0, true},
				{"escaped_specials", "a_b%c\\d`e", []string{grant("INSERT, TRIGGER", "`a\\_b\\%c\\\\d``e`.*")}, true, 0, true},
				{"raw_backslash_database", "a\\b", []string{grant("INSERT, TRIGGER", "`a\\b`.*")}, false, 0, false},
				{"raw_backslash_insert_not_spliced", "a\\b", []string{grant("INSERT", "`a\\b`.*"), grant("TRIGGER", "`a\\b`.`"+table+"`")}, false, 0, false},
				{"raw_backslash_trigger_not_spliced", "a\\b", []string{grant("TRIGGER", "`a\\b`.*"), grant("INSERT", "`a\\b`.`"+table+"`")}, false, 0, false},
				{"missing_double_backslash_escape", "a_b%c\\d`e", []string{grant("INSERT, TRIGGER", "`a\\_b\\%c\\d``e`.*")}, false, 0, false},
				{"backslash_catalog_global", "a\\b", []string{grant("INSERT, TRIGGER", "*.*")}, false, 0, true},
				{"backslash_catalog_exact_table", "a\\b", []string{grant("INSERT, TRIGGER", "`a\\b`.`"+table+"`")}, false, 0, true},
				{"double_backslash_escaped_database", "a\\b", []string{grant("INSERT, TRIGGER", "`a\\\\b`.*")}, true, 0, true},
				{"double_backslash_partial_revokes_one", "a\\b", []string{grant("INSERT, TRIGGER", "`a\\\\b`.*")}, true, 1, false},
				{"escaped_specials_partial_revokes_one", "a_b%c\\d`e", []string{grant("INSERT, TRIGGER", "`a\\_b\\%c\\\\d``e`.*")}, true, 1, false},
				{"backtick_direct", "a`b", []string{grant("INSERT, TRIGGER", "`a``b`.`"+table+"`")}, false, 0, true},
				{"wrong_catalog", "other", []string{grant("INSERT, TRIGGER", escaped)}, false, 0, false},
				{"wrong_table", "a_b", []string{grant("INSERT, TRIGGER", "`a_b`.`other`")}, false, 0, false},
				{"no_cross_scope_splice", "a_b", []string{grant("INSERT", exact), grant("TRIGGER", "`other`.*")}, false, 0, false},
				{"no_cross_scope_reverse", "a_b", []string{grant("TRIGGER", escaped), grant("INSERT", "`other`.*")}, false, 0, false},
				{"escaped_table_not_database", "a_b", []string{grant("INSERT, TRIGGER", "`a\\_b`.`"+table+"`")}, false, 0, false},
				{"incomplete_special_escape", "a_b%c", []string{grant("INSERT, TRIGGER", "`a\\_b%c`.*")}, false, 0, false},
				{"insert_column_privilege", "a_b", []string{grant("INSERT (`siteid`), TRIGGER", exact)}, false, 0, false},
				{"select_not_insert", "a_b", []string{grant("SELECT, TRIGGER", exact)}, false, 0, false},
				{"insert_no_trigger", "a_b", []string{grant("INSERT", exact)}, false, 0, false},
				{"role_only", "a_b", []string{"GRANT `writer`@`localhost` TO `fixture`@`localhost`"}, false, 0, false},
				{"revoke_after_match", "a_b", []string{grant("INSERT, TRIGGER", escaped), "REVOKE INSERT ON `a_b`.`" + table + "` FROM `fixture`@`localhost`"}, false, 0, false},
				{"revoke_before_match", "a_b", []string{"REVOKE INSERT ON `other`.* FROM `fixture`@`localhost`", grant("ALL PRIVILEGES", "*.*")}, false, 0, false},
				{"revoke_after_global", "a_b", []string{grant("ALL PRIVILEGES", "*.*"), "REVOKE INSERT ON `other`.* FROM `fixture`@`localhost`"}, false, 0, false},
				{"missing_TO", "a_b", []string{"GRANT INSERT, TRIGGER ON " + exact}, false, 0, false},
				{"not_GRANT", "a_b", []string{"SELECT INSERT, TRIGGER ON " + exact + " TO `fixture`@`localhost`"}, false, 0, false},
				{"no_grants", "a_b", nil, false, 0, false},
			} {
				t.Run(item.name, func(t *testing.T) {
					conn, mock := registrationProfileConnection20261108(t)
					rows := sqlmock.NewRows([]string{"grant"})
					for _, value := range item.grants {
						rows.AddRow(value)
					}
					mock.ExpectQuery("SHOW GRANTS").WillReturnRows(rows).RowsWillBeClosed()
					if item.partial {
						mock.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(item.partialValue)).RowsWillBeClosed()
					}
					err := checkRegistrationInsertPrivileges(context.Background(), conn, item.catalog, table)
					if item.allowed && err != nil || !item.allowed && !errors.Is(err, ErrRegistrationWritePending) {
						t.Fatal("registration INSERT/TRIGGER scope outcome", err)
					}
				})
			}
		})
	}
}

func TestRegistrationWriteProfileGrantErrors20261108(t *testing.T) {
	failure := errors.New("registration grant metadata failure")
	matching := "GRANT INSERT, TRIGGER ON `a\\_b`.* TO `fixture`@`localhost`"
	for _, item := range []struct {
		name      string
		setup     func(sqlmock.Sqlmock)
		want      error
		scanError bool
	}{
		{"query", func(m sqlmock.Sqlmock) { m.ExpectQuery("SHOW GRANTS").WillReturnError(failure) }, failure, false},
		{"stream_after_match", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching).AddRow("ignored").RowError(1, failure)).RowsWillBeClosed()
		}, failure, false},
		{"close", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).CloseError(failure)).RowsWillBeClosed()
		}, failure, false},
		{"grant_NULL", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(nil)).RowsWillBeClosed()
		}, nil, true},
		{"partial_query", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery("SELECT @@global.partial_revokes").WillReturnError(failure)
		}, failure, false},
		{"partial_no_row", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial"})).RowsWillBeClosed()
		}, sql.ErrNoRows, false},
		{"partial_NULL", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(nil)).RowsWillBeClosed()
		}, nil, true},
		{"partial_invalid", func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(matching)).RowsWillBeClosed()
			m.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow("bad")).RowsWillBeClosed()
		}, nil, true},
	} {
		t.Run(item.name, func(t *testing.T) {
			conn, mock := registrationProfileConnection20261108(t)
			item.setup(mock)
			err := checkRegistrationInsertPrivileges(context.Background(), conn, "a_b", "user")
			if item.scanError {
				if err == nil || !strings.Contains(err.Error(), "Scan error") {
					t.Fatal("grant scan error absent", err)
				}
			} else if !errors.Is(err, item.want) {
				t.Fatal("grant metadata error not preserved", err)
			}
		})
	}
	for _, item := range []struct{ name, catalog, table string }{
		{"empty_catalog", "", "user"}, {"empty_table", "a_b", ""}, {"wrong_table", "a_b", "wap_bbs"},
	} {
		t.Run(item.name, func(t *testing.T) {
			conn, _ := registrationProfileConnection20261108(t)
			if err := checkRegistrationInsertPrivileges(context.Background(), conn, item.catalog, item.table); !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatal("invalid privilege scope reached SQL", err)
			}
		})
	}
	if err := checkRegistrationInsertPrivileges(context.Background(), nil, "a_b", "user"); !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("nil privilege connection accepted", err)
	}
}

type registrationProfileOrderConnector20261108 struct {
	closed bool
	events []string
}
type registrationProfileOrderConn20261108 struct {
	state *registrationProfileOrderConnector20261108
}
type registrationProfileOrderRows20261108 struct {
	value   driver.Value
	done    bool
	onClose func()
}

func (s *registrationProfileOrderConnector20261108) Connect(context.Context) (driver.Conn, error) {
	return &registrationProfileOrderConn20261108{state: s}, nil
}
func (s *registrationProfileOrderConnector20261108) Driver() driver.Driver { return s }
func (s *registrationProfileOrderConnector20261108) Open(string) (driver.Conn, error) {
	return s.Connect(context.Background())
}
func (*registrationProfileOrderConn20261108) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected registration profile prepare")
}
func (*registrationProfileOrderConn20261108) Close() error { return nil }
func (*registrationProfileOrderConn20261108) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected registration profile transaction")
}
func (c *registrationProfileOrderConn20261108) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) != 0 {
		return nil, errors.New("unexpected registration metadata arguments")
	}
	c.state.events = append(c.state.events, query)
	switch query {
	case "SHOW GRANTS":
		return &registrationProfileOrderRows20261108{value: "GRANT INSERT, TRIGGER ON `a\\_b`.* TO `fixture`@`localhost`", onClose: func() {
			c.state.closed = true
			c.state.events = append(c.state.events, "grants_close")
		}}, nil
	case "SELECT @@global.partial_revokes":
		if !c.state.closed {
			return nil, errors.New("partial_revokes with grants stream open")
		}
		return &registrationProfileOrderRows20261108{value: int64(0)}, nil
	default:
		return nil, errors.New("unexpected registration metadata SQL: " + query)
	}
}
func (*registrationProfileOrderRows20261108) Columns() []string { return []string{"value"} }
func (r *registrationProfileOrderRows20261108) Close() error {
	if r.onClose != nil {
		r.onClose()
	}
	return nil
}
func (r *registrationProfileOrderRows20261108) Next(values []driver.Value) error {
	if r.done {
		return io.EOF
	}
	values[0], r.done = r.value, true
	return nil
}

func TestRegistrationWriteProfileGrantStreamOrder20261108(t *testing.T) {
	state := &registrationProfileOrderConnector20261108{}
	db := sql.OpenDB(state)
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := checkRegistrationInsertPrivileges(context.Background(), conn, "a_b", "user"); err != nil {
		t.Fatal("grant stream close/order", err)
	}
	want := []string{"SHOW GRANTS", "grants_close", "SELECT @@global.partial_revokes"}
	if !state.closed || !reflect.DeepEqual(state.events, want) {
		t.Fatal("grants must close before the held connection reads partial_revokes", state.events)
	}
}
