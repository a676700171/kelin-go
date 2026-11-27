package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeAdminOperationTestStore(t *testing.T) (NativeAdminOperationRepository, sqlmock.Sqlmock) {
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
	key := nativeAdminOperationTestKey()
	return NativeAdminOperationRepository{
		Runtime: &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
			return &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}, nil
		}},
		VisitInput: &NativeAdminOperationVisitInput{Key: key, Nickname: legacy.TextFromString("member"), Owner: legacy.TextFromString("owner"), LevelRegular: legacy.TextFromString(strings.Repeat("0|", 10) + "3"), ClassID: 7, UserAgent: "Mock NT 10.0", Referer: legacy.TextFromString("/admin/sms_close.html")},
		Now:        func() time.Time { return time.Date(2026, 11, 15, 13, 35, 0, 0, legacy.Shanghai()) },
	}, mock
}

func nativeAdminOperationTestKey() auth.NativeAdminOperationKey {
	return auth.NativeAdminOperationKey{SiteID: 1000, UserID: 1001, IP: "2001:DB8::1 "}
}

func nativeAdminOperationTestDDL(t *testing.T, table string) string {
	t.Helper()
	name := map[string]string{"fcount": "mysql_wap_fcount_write_ddl.txt", "user": "mysql_wap_user_write_ddl.txt", "vcount": "mysql_wap_vcount_visit_write_ddl.txt"}[table]
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

func expectNativeAdminOperationGuard(t *testing.T, mock sqlmock.Sqlmock, table string) {
	t.Helper()
	session := "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"
	mock.ExpectQuery(regexp.QuoteMeta(session)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "2026-11-15 13:35:00.000000", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow(table, nativeAdminOperationTestDDL(t, table)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT INSERT, UPDATE, TRIGGER ON `kelin`.`" + table + "` TO `kelin`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeAdminOperationTestRows(flag driver.Value, duplicate bool) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"fid", "fip", "SubMoneyFlag", "nickname", "classid", "classname"}).AddRow(19, "2001:db8::1 ", flag, "member", 7, "action")
	if duplicate {
		rows.AddRow(20, "2001:DB8::1", flag, "member", 7, "action")
	}
	return rows
}

func expectNativeAdminOperationRead(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminOperationReadSQL)).WithArgs(int64(1000), int64(1001)).WillReturnRows(rows)
}

func TestNativeAdminOperationReadActualFlagAndIPScope(t *testing.T) {
	for _, scenario := range []string{"flag", "null", "missing", "duplicate", "unknown-ip"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeAdminOperationTestStore(t)
			expectNativeAdminOperationGuard(t, mock, "fcount")
			rows := nativeAdminOperationTestRows("CPASS,ADMPASS,", false)
			switch scenario {
			case "null":
				rows = nativeAdminOperationTestRows(nil, false)
			case "missing":
				rows = sqlmock.NewRows([]string{"fid", "fip", "SubMoneyFlag", "nickname", "classid", "classname"})
			case "duplicate":
				rows = nativeAdminOperationTestRows("CPASS,", true)
			case "unknown-ip":
				rows = sqlmock.NewRows([]string{"fid", "fip", "SubMoneyFlag", "nickname", "classid", "classname"}).AddRow(19, "2001:db8::1%zone", "ADMPASS,", nil, nil, nil)
			}
			expectNativeAdminOperationRead(mock, rows)
			flag, err := store.ReadAdminOperationFlag(context.Background(), nativeAdminOperationTestKey())
			if scenario == "duplicate" || scenario == "unknown-ip" {
				if err == nil || flag != nil {
					t.Fatal(flag, err)
				}
				return
			}
			want := "CPASS,ADMPASS,"
			if scenario != "flag" {
				want = ""
			}
			if err != nil || flag == nil || flag.String() != want {
				t.Fatal(flag, err)
			}
		})
	}
}

func TestNativeAdminOperationAppendCASPreservesOtherAndDuplicateMarkers(t *testing.T) {
	for _, old := range []string{"", "CPASS,ADMPASS,", strings.Repeat("CPASS,", 1400), "remark'\u6c49\u5b57,CPASS,"} {
		store, mock := nativeAdminOperationTestStore(t)
		expectNativeAdminOperationGuard(t, mock, "fcount")
		mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(65536))
		var oldCell driver.Value = old
		if old == "" {
			oldCell = nil
		}
		expectNativeAdminOperationRead(mock, nativeAdminOperationTestRows(oldCell, false))
		want, err := legacy.ClassSQLText(legacy.TextFromString(old+"ADMPASS,"), 0)
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectExec(regexp.QuoteMeta(nativeAdminOperationAppendSQL)).WithArgs(want, int64(1000), int64(1001), "2001:db8::1", oldCell).WillReturnResult(sqlmock.NewResult(0, 1))
		expectNativeAdminOperationRead(mock, nativeAdminOperationTestRows(want, false))
		confirmed, err := store.AppendAdminOperationApproval(context.Background(), nativeAdminOperationTestKey(), legacy.TextFromString(old))
		if err != nil || !confirmed {
			t.Fatal(confirmed, err)
		}
		if strings.Contains(strings.Split(nativeAdminOperationAppendSQL, " WHERE ")[0], "ftime") {
			t.Fatal("approval refreshed visit time")
		}
	}
}

func TestNativeAdminOperationAppendNeverGrantsOnConflictsOrUnknownWrites(t *testing.T) {
	for _, scenario := range []string{"stale", "duplicate", "zero", "affected-error", "exec-error", "read-error", "read-changed", "new-duplicate", "replaced-id"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeAdminOperationTestStore(t)
			expectNativeAdminOperationGuard(t, mock, "fcount")
			mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(65536))
			current := "CPASS,"
			if scenario == "stale" {
				current = "CPASS,new-charge,"
			}
			expectNativeAdminOperationRead(mock, nativeAdminOperationTestRows(current, scenario == "duplicate"))
			failure := errors.New("controlled operation write/read failure")
			if scenario != "stale" && scenario != "duplicate" {
				exec := mock.ExpectExec(regexp.QuoteMeta(nativeAdminOperationAppendSQL))
				switch scenario {
				case "zero":
					exec.WillReturnResult(sqlmock.NewResult(0, 0))
				case "affected-error":
					exec.WillReturnResult(sqlmock.NewErrorResult(failure))
				case "exec-error":
					exec.WillReturnError(failure)
				default:
					exec.WillReturnResult(sqlmock.NewResult(0, 1))
					if scenario == "read-error" {
						mock.ExpectQuery(regexp.QuoteMeta(nativeAdminOperationReadSQL)).WithArgs(int64(1000), int64(1001)).WillReturnError(failure)
					} else {
						rows := nativeAdminOperationTestRows("CPASS,ADMPASS,", scenario == "new-duplicate")
						if scenario == "read-changed" {
							rows = nativeAdminOperationTestRows("CPASS,ADMPASS,new-charge,", false)
						}
						if scenario == "replaced-id" {
							rows = sqlmock.NewRows([]string{"fid", "fip", "SubMoneyFlag", "nickname", "classid", "classname"}).AddRow(21, "2001:db8::1 ", "CPASS,ADMPASS,", nil, nil, nil)
						}
						expectNativeAdminOperationRead(mock, rows)
					}
				}
			}
			confirmed, err := store.AppendAdminOperationApproval(context.Background(), nativeAdminOperationTestKey(), legacy.TextFromString("CPASS,"))
			if confirmed || err == nil {
				t.Fatal("unconfirmed database state granted approval", confirmed, err)
			}
			if scenario != "stale" && scenario != "duplicate" && !errors.Is(err, auth.ErrNativeAdminOperationUnconfirmed) {
				t.Fatal("write ambiguity lost", err)
			}
		})
	}
}

func TestNativeAdminOperationRequiresRealVisitInputAndMatchedRows(t *testing.T) {
	store, _ := nativeAdminOperationTestStore(t)
	store.VisitInput = nil
	err := store.VisitAdminOperation(context.Background(), nativeAdminOperationTestKey())
	var visit *NativeAdminOperationVisitError
	if !errors.Is(err, ErrNativeAdminOperationStoragePending) || !errors.As(err, &visit) || visit.ConfirmedCommands != 0 || visit.Stage != "input" {
		t.Fatal("missing Visit became a no-op", err)
	}
	store, _ = nativeAdminOperationTestStore(t)
	store.Runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{}, nil }
	if _, err := store.AppendAdminOperationApproval(context.Background(), nativeAdminOperationTestKey(), legacy.Text{}); !errors.Is(err, ErrNativeAdminOperationStoragePending) {
		t.Fatal(err)
	}
}

func TestNativeAdminOperationOnlineVisitFiveFieldsAndOriginalTiming(t *testing.T) {
	for _, elapsed := range []int64{0, 5, 31} {
		store, mock := nativeAdminOperationTestStore(t)
		expectNativeAdminOperationGuard(t, mock, "fcount")
		expectNativeAdminOperationRead(mock, nativeAdminOperationTestRows("CPASS,ADMPASS,", false))
		action := "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!"
		mock.ExpectExec(regexp.QuoteMeta(nativeAdminOperationVisitSQL)).WithArgs(int64(1001), "member", int64(7), action, int64(1000), int64(1001), "2001:db8::1").WillReturnResult(sqlmock.NewResult(0, 1))
		expectNativeAdminOperationGuard(t, mock, "user")
		query := "SELECT TIMESTAMPDIFF(MINUTE,DATE_FORMAT(`LastLoginTime`,'%Y-%m-%d %H:%i:00')," + visitMinuteClockSQL("CURRENT_TIMESTAMP(6)") + ") FROM `user` WHERE `siteid`=? AND `userid`=?"
		mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(elapsed))
		if elapsed == 5 {
			mock.ExpectExec(regexp.QuoteMeta(nativeAdminOperationOnlineUserSQL)).WithArgs(int64(300), int64(15), int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
		}
		if err := store.VisitAdminOperation(context.Background(), nativeAdminOperationTestKey()); err != nil {
			t.Fatal(elapsed, err)
		}
		if strings.Contains(strings.Split(nativeAdminOperationVisitSQL, " WHERE ")[0], "SubMoneyFlag") || strings.Contains(nativeAdminOperationOnlineUserSQL, "AND `siteid`") {
			t.Fatal("Visit flag or original userid-only update scope changed")
		}
	}
}

func expectNativeAdminOperationNewVisit(t *testing.T, store NativeAdminOperationRepository, mock sqlmock.Sqlmock) {
	t.Helper()
	key := nativeAdminOperationTestKey()
	expectNativeAdminOperationGuard(t, mock, "fcount")
	expectNativeAdminOperationRead(mock, sqlmock.NewRows([]string{"fid", "fip", "SubMoneyFlag", "nickname", "classid", "classname"}))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
	now := store.Now()
	action := "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!"
	mock.ExpectExec(regexp.QuoteMeta(nativeAdminOperationInsertSQL)).WithArgs("owner", "2026", "11", "15", "1", strconv.Itoa(legacy.VisitWeek(now)), "13", "Mock NT 10.0", "Windows XP/2000/NT...", "/admin/sms_close.html", key.IP, int64(1001), "member", action, int64(1000), int64(7), int64(1000), int64(1001), "2001:db8::1").WillReturnResult(sqlmock.NewResult(201, 1))
	expectNativeAdminOperationRead(mock, sqlmock.NewRows([]string{"fid", "fip", "SubMoneyFlag", "nickname", "classid", "classname"}).AddRow(201, key.IP, nil, "member", 7, action))
	expectNativeAdminOperationGuard(t, mock, "user")
	mock.ExpectExec(regexp.QuoteMeta(nativeAdminOperationNewUserSQL)).WithArgs(key.IP, int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
	expectNativeAdminOperationGuard(t, mock, "vcount")
}

func TestNativeAdminOperationNewVisitRealCounterAndPartialFailure(t *testing.T) {
	for _, scenario := range []string{"counter", "missing-counter", "duplicate-counter"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeAdminOperationTestStore(t)
			expectNativeAdminOperationNewVisit(t, store, mock)
			columns := []string{"vid", "vuser", "vdate", "vmonth", "vyear", "vweeknum", "vip", "vtoday", "vnowmonth", "vtotal"}
			rows := sqlmock.NewRows(columns)
			if scenario != "missing-counter" {
				rows.AddRow(1, "owner", "2026-11-15 00:00:00", "11", "2026", strconv.Itoa(legacy.VisitWeek(store.Now())), nativeAdminOperationTestKey().IP, 2, 3, 10)
			}
			if scenario == "duplicate-counter" {
				rows.AddRow(2, "OWNER ", "2026-11-15 00:00:00", "11", "2026", "46", "", 0, 0, 0)
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeAdminOperationCounterReadSQL)).WillReturnRows(rows)
			if scenario == "counter" {
				mock.ExpectExec("^UPDATE `vcount` AS `v` JOIN").WithArgs("owner").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			err := store.VisitAdminOperation(context.Background(), nativeAdminOperationTestKey())
			if scenario == "counter" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var visit *NativeAdminOperationVisitError
			if !errors.As(err, &visit) || visit.ConfirmedCommands != 2 || visit.Stage != "new-visit counter guard/read/update" {
				t.Fatal("prior fcount/user effects were concealed", err)
			}
			if scenario == "missing-counter" && !errors.Is(err, legacy.ErrWAPVisitNullCounter) || scenario == "duplicate-counter" && !errors.Is(err, ErrNativeAdminOperationStorageConflict) {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminOperationCounterProjectionAndOriginalStorageDomain(t *testing.T) {
	for _, scenario := range []string{"projection", "owner-width", "identity-null", "identity-noncanonical", "date-empty", "date-seconds", "date-range", "month-width", "invalid-text", "count-empty", "count-noncanonical", "null-defaults"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeAdminOperationTestStore(t)
			expectNativeAdminOperationNewVisit(t, store, mock)
			columns := []string{"vid", "vuser", "vdate", "vmonth", "vyear", "vweeknum", "vip", "vtoday", "vnowmonth", "vtotal"}
			values := []driver.Value{int64(1), "owner", "2026-11-15 00:00:00", "11", "2026", strconv.Itoa(legacy.VisitWeek(store.Now())), nativeAdminOperationTestKey().IP, int64(2), int64(3), int64(10)}
			switch scenario {
			case "projection":
				columns[0] = "wrong_vid"
			case "owner-width":
				values[1] = "owner" + strings.Repeat(" ", 46)
			case "identity-null":
				values[0] = nil
			case "identity-noncanonical":
				values[0] = "01"
			case "date-empty":
				values[2] = ""
			case "date-seconds":
				values[2] = "2026-11-15 00:00:01"
			case "date-range":
				values[2] = "1899-11-15 00:00:00"
			case "month-width":
				values[3] = strings.Repeat("1", 11)
			case "invalid-text":
				values[6] = string([]byte{0xff})
			case "count-empty":
				values[7] = ""
			case "count-noncanonical":
				values[8] = "03"
			case "null-defaults":
				for i := 2; i < len(values); i++ {
					values[i] = nil
				}
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeAdminOperationCounterReadSQL)).WillReturnRows(sqlmock.NewRows(columns).AddRow(values...))
			if scenario == "null-defaults" {
				mock.ExpectExec("^UPDATE `vcount` AS `v` JOIN").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			err := store.VisitAdminOperation(context.Background(), nativeAdminOperationTestKey())
			if scenario == "null-defaults" {
				if err != nil {
					t.Fatal("NULL counter fields lost original model defaults", err)
				}
				return
			}
			var visit *NativeAdminOperationVisitError
			if !errors.As(err, &visit) || visit.ConfirmedCommands != 2 || visit.Stage != "new-visit counter guard/read/update" {
				t.Fatal("invalid counter storage was accepted or prior writes were concealed", err)
			}
		})
	}
}

func TestNativeAdminOperationCompleteExistingSchemaWitnesses(t *testing.T) {
	for _, table := range []string{"fcount", "user", "vcount"} {
		proven := visitCommandDDLProven(userVisitWritePlan{table: table})
		ddl := nativeAdminOperationTestDDL(t, table)
		if proven == nil || !proven(ddl) || proven(strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1)) {
			t.Fatal("complete witness or schema drift", table)
		}
	}
	data, err := os.ReadFile("testdata/online_visit_fcount_20261107.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !visitCommandDDLProven(userVisitWritePlan{table: "fcount"})(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))) {
		t.Fatal("existing complete online fcount witness rejected")
	}
}
