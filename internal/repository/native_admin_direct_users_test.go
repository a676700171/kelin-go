package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeDirectUsersTestRepository(t *testing.T) (NativeAdminDirectUsersRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeAdminDirectUsersRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second,
		Binding: NativeMemberCommonEffectsBinding{ServerUUID: "users-server", Schema: "kelin", Actor: "fixture@localhost"}}}, mock
}

func nativeDirectUsersTestDDL(t *testing.T, table string, layout bool) string {
	t.Helper()
	if table == "wap2_smalltype" && layout {
		return nativeAdminDirectUsersIdentity500DDL
	}
	file := map[string]string{"user": "mysql_wap_user_write_ddl.txt", "class": "wap_link_return_current_class_ddl.txt", "wap2_smalltype": "captured_wap_small_type_mysql_ddl.txt"}[table]
	if table == "user" && layout {
		file = "admin_site_settings_runtime_user_ddl.txt"
	}
	data, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

func nativeDirectUsersTestSchema(mock sqlmock.Sqlmock, table, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow(table, ddl))
}

func nativeDirectUsersTestBinding(mock sqlmock.Sqlmock, server string) {
	if server == "" {
		server = "users-server"
	}
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).
		AddRow(server, "kelin", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func nativeDirectUsersTestArgs(args []any) []driver.Value {
	result := make([]driver.Value, len(args))
	for i := range args {
		result[i] = args[i]
	}
	return result
}

func nativeDirectUsersTestCount(mock sqlmock.Sqlmock, where string, args []any, total any) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) AS `total` FROM `user` u WHERE " + where)).WithArgs(nativeDirectUsersTestArgs(args)...).
		WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(total))
}

func nativeDirectUsersTestRow(id int64) []driver.Value {
	return []driver.Value{id, int64(7), "user", "<name>", "02", int64(0), int64(1), "3.1250", "100", "4", nil,
		"2026-11-16 10:20:30", "5", "0", "2027-11-16 10:20:30.007", "9007199254740993", "2020-02-29 13:14:15"}
}

func nativeDirectUsersTestList(mock sqlmock.Sqlmock, s AdminUserSearch, where, sort string, args []any, page int, values ...[]driver.Value) *sqlmock.ExpectedQuery {
	rows := sqlmock.NewRows(nativeAdminDirectUserListColumns)
	for _, value := range values {
		rows.AddRow(value...)
	}
	listArgs := append(slices.Clone(args), s.PageSize, int64(page-1)*int64(s.PageSize))
	return mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersListSQL(where, sort, s.Ascending))).WithArgs(nativeDirectUsersTestArgs(listArgs)...).WillReturnRows(rows)
}

func nativeDirectUsersTestStart(mock sqlmock.Sqlmock, ddl string) {
	nativeDirectUsersTestBinding(mock, "")
	nativeDirectUsersTestSchema(mock, "user", ddl)
}

func nativeDirectUsersTestEnd(mock sqlmock.Sqlmock, ddl string) {
	nativeDirectUsersTestBinding(mock, "")
	nativeDirectUsersTestSchema(mock, "user", ddl)
}

func TestNativeAdminDirectUsersFullSchemasCountClampAndExactBank(t *testing.T) {
	for _, layout := range []bool{false, true} {
		t.Run(map[bool]string{false: "original", true: "current"}[layout], func(t *testing.T) {
			r, mock := nativeDirectUsersTestRepository(t)
			ddl := nativeDirectUsersTestDDL(t, "user", layout)
			s := AdminUserSearch{SiteID: 7, Page: 999, PageSize: 15}
			where, args, _ := adminUserSearchSQL(s, nil)
			nativeDirectUsersTestStart(mock, ddl)
			nativeDirectUsersTestCount(mock, where, args, 31)
			nativeDirectUsersTestList(mock, s, where, "userid", args, 3, nativeDirectUsersTestRow(72))
			nativeDirectUsersTestCount(mock, where, args, 31)
			nativeDirectUsersTestEnd(mock, ddl)
			users, total, page, err := r.AdminManagedUsers(context.Background(), s)
			if err != nil || len(users) != 1 || total != 31 || page != 3 || users[0].Values["myBankMoney"] != "9007199254740993" || users[0].Values["RMB"] != "3.1250" || users[0].Values["endTime"] != "2027-11-16 10:20:30" || users[0].Values["RegTime"] != "2020-02-29 13:14:15" {
				t.Fatalf("users=%v total=%d page=%d err=%v", users, total, page, err)
			}
			if _, present := users[0].Values["mobile"]; present {
				t.Fatal("optional NULL was converted to a present empty string")
			}
		})
	}
}

func TestNativeAdminDirectUsersInputAndSortRejectedBeforeLease(t *testing.T) {
	cases := []AdminUserSearch{
		{SiteID: 0, Page: 1, PageSize: 15}, {SiteID: 7, Page: 0, PageSize: 15}, {SiteID: 7, Page: 1, PageSize: 0},
		{SiteID: 7, Page: 1, PageSize: 15, Sort: "userid;DROP TABLE user"}, {SiteID: 7, Page: 1, PageSize: 15, Role: "invented"},
		{SiteID: 7, Page: 1, PageSize: 15, State: "2"}, {SiteID: 7, Page: 1, PageSize: 15, Username: string([]byte{0xff})},
	}
	for i, s := range cases {
		r, _ := nativeDirectUsersTestRepository(t)
		rows, total, page, err := r.AdminManagedUsers(context.Background(), s)
		if rows != nil || total != 0 || page != 0 || !errors.Is(err, ErrNativeAdminDirectUsersInvalid) {
			t.Fatalf("case %d rows=%v total=%d page=%d err=%v", i, rows, total, page, err)
		}
	}
	for _, sort := range []string{"", "userid", "mybankmoney", "myBankMoney", "LastLoginTime", "RMB"} {
		if _, err := nativeAdminDirectUsersSort(AdminUserSearch{SiteID: 7, Page: 1, PageSize: 15, Sort: sort}); err != nil {
			t.Fatalf("allowed sort %q: %v", sort, err)
		}
	}
}

func TestNativeAdminDirectUsersBindingAndCompleteDDLBeforeData(t *testing.T) {
	t.Run("binding", func(t *testing.T) {
		r, mock := nativeDirectUsersTestRepository(t)
		nativeDirectUsersTestBinding(mock, "other-server")
		rows, _, _, err := r.AdminManagedUsers(context.Background(), AdminUserSearch{SiteID: 7, Page: 1, PageSize: 15})
		if rows != nil || !errors.Is(err, ErrNativeAdminDirectPool) {
			t.Fatalf("rows=%v err=%v", rows, err)
		}
	})
	t.Run("complete-schema", func(t *testing.T) {
		r, mock := nativeDirectUsersTestRepository(t)
		ddl := strings.Replace(nativeDirectUsersTestDDL(t, "user", true), "`myBankMoney` bigint NOT NULL", "`myBankMoney` int NOT NULL", 1)
		nativeDirectUsersTestStart(mock, ddl)
		rows, _, _, err := r.AdminManagedUsers(context.Background(), AdminUserSearch{SiteID: 7, Page: 1, PageSize: 15})
		if rows != nil || !errors.Is(err, ErrNativeAdminDirectUsers) {
			t.Fatalf("rows=%v err=%v", rows, err)
		}
	})
}

func TestNativeAdminDirectUsersOriginalFilterSQLAndTrustedSuperScope(t *testing.T) {
	id, identity, days := int64(72), int64(4), int64(-1)
	s := AdminUserSearch{SiteID: 7, Super: true, Role: "03", State: "1", UserID: &id, Identity: &identity, ExpiredDays: &days, RemainingDays: &days,
		Username: "name", Nickname: "a%_b", Email: "x'@mail", Mobile: "13800138000", QQ: "12%_3"}
	where, args, err := adminUserSearchSQL(s, nil)
	want := "1=1 AND u.managerlvl=? AND u.siteid=? AND u.LockUser=? AND u.userid=? AND u.SessionTimeout=? AND (u.username=? OR u.username=?) AND u.nickname LIKE ? AND u.email=? AND u.mobile=? AND u.aihao LIKE ? AND DATEDIFF(CURRENT_DATE,u.endTime)=? AND DATEDIFF(u.endTime,CURRENT_DATE)=?"
	if err != nil || where != want || !slices.Equal(args, []any{"03", int64(7), "1", int64(72), int64(4), "name", "7name", "%a%_b%", "x'@mail", "13800138000", "%12%_3", int64(-1), int64(-1)}) {
		t.Fatalf("where=%q args=%v err=%v", where, args, err)
	}
	for _, role := range []string{"", "00", "00_01"} {
		where, _, err = adminUserSearchSQL(AdminUserSearch{SiteID: 7, Super: true, Role: role}, nil)
		if err != nil || strings.Contains(where, "u.siteid") {
			t.Fatalf("trusted super role=%q where=%q err=%v", role, where, err)
		}
	}
}

func TestNativeAdminDirectUsersDecodeRejectsForeignNullAndMalformed(t *testing.T) {
	base := nativeDirectUsersTestRow(72)
	cases := []struct {
		index int
		value driver.Value
	}{{0, "0"}, {1, "8"}, {3, nil}, {7, "1e3"}, {9, "9223372036854775808"}, {11, "2026-02-30 10:20:30"}, {15, nil}, {2, string([]byte{0xff})}}
	for _, tc := range cases {
		values := slices.Clone(base)
		values[tc.index] = tc.value
		cells := make([]sql.NullString, len(values))
		for i, value := range values {
			if value != nil {
				if err := cells[i].Scan(value); err != nil {
					t.Fatal(err)
				}
			}
		}
		if _, err := nativeAdminDirectUsersDecode(cells, AdminUserSearch{SiteID: 7}, nil); err == nil {
			t.Fatalf("index %d value=%v accepted", tc.index, tc.value)
		}
	}
}

func TestNativeAdminDirectUsersBankAndDateOrdering(t *testing.T) {
	for _, tc := range []struct {
		left, right, column string
		want                int
	}{
		{"9007199254740993", "9007199254740992", "myBankMoney", 1}, {"-1.0000", "0.0000", "RMB", -1},
		{"2026-11-16 10:20:30.001", "2026-11-16 10:20:30.002", "endTime", -1}, {"name ", "name", "username", 0},
	} {
		order, err := nativeAdminDirectUsersCompare(sql.NullString{String: tc.left, Valid: true}, sql.NullString{String: tc.right, Valid: true}, tc.column)
		if err != nil || order != tc.want {
			t.Fatalf("%+v order=%d err=%v", tc, order, err)
		}
	}
	query := nativeAdminDirectUsersListSQL("1=1", "myBankMoney", false)
	if !strings.Contains(query, "ORDER BY u.`myBankMoney` DESC,u.`userid` DESC LIMIT ? OFFSET ?") || strings.Contains(query, "password") || strings.Contains(query, "SELECT *") {
		t.Fatalf("unsafe/latest-bank query: %s", query)
	}
}

func TestNativeAdminDirectUsersBadRowsCountAndOrderClearEntirePage(t *testing.T) {
	for _, scenario := range []string{"foreign", "duplicate", "order", "short", "overlimit", "rows-error", "count-drift"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectUsersTestRepository(t)
			ddl := nativeDirectUsersTestDDL(t, "user", true)
			s := AdminUserSearch{SiteID: 7, Page: 1, PageSize: 2}
			where, args, _ := adminUserSearchSQL(s, nil)
			nativeDirectUsersTestStart(mock, ddl)
			nativeDirectUsersTestCount(mock, where, args, 2)
			values := [][]driver.Value{nativeDirectUsersTestRow(73), nativeDirectUsersTestRow(72)}
			switch scenario {
			case "foreign":
				values[1][1] = int64(8)
			case "duplicate":
				values[1][0] = int64(73)
			case "order":
				values[0], values[1] = values[1], values[0]
			case "short":
				values = values[:1]
			case "overlimit":
				values = append(values, nativeDirectUsersTestRow(71))
			}
			if scenario == "rows-error" {
				rows := sqlmock.NewRows(nativeAdminDirectUserListColumns).AddRow(values[0]...).AddRow(values[1]...).RowError(1, errors.New("fixture row error"))
				mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersListSQL(where, "userid", false))).WithArgs(int64(7), 2, int64(0)).WillReturnRows(rows)
			} else {
				nativeDirectUsersTestList(mock, s, where, "userid", args, 1, values...)
			}
			if scenario == "count-drift" {
				nativeDirectUsersTestCount(mock, where, args, 3)
			}
			users, total, page, err := r.AdminManagedUsers(context.Background(), s)
			if err == nil || users != nil || total != 0 || page != 0 {
				t.Fatalf("users=%v total=%d page=%d err=%v", users, total, page, err)
			}
		})
	}
}

func TestNativeAdminDirectUsersCalendarAndPostReadGuards(t *testing.T) {
	for _, scenario := range []string{"midnight", "binding", "schema"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectUsersTestRepository(t)
			ddl := nativeDirectUsersTestDDL(t, "user", true)
			days := int64(0)
			s := AdminUserSearch{SiteID: 7, Page: 1, PageSize: 15, ExpiredDays: &days}
			where, args, _ := adminUserSearchSQL(s, nil)
			nativeDirectUsersTestStart(mock, ddl)
			mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersDateSQL)).WillReturnRows(sqlmock.NewRows([]string{"today"}).AddRow("2026-11-16"))
			nativeDirectUsersTestCount(mock, where, args, 0)
			nativeDirectUsersTestList(mock, s, where, "userid", args, 1)
			nativeDirectUsersTestCount(mock, where, args, 0)
			after := "2026-11-16"
			if scenario == "midnight" {
				after = "2026-11-17"
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersDateSQL)).WillReturnRows(sqlmock.NewRows([]string{"today"}).AddRow(after))
			if scenario == "binding" {
				nativeDirectUsersTestBinding(mock, "other-server")
			} else if scenario == "schema" {
				nativeDirectUsersTestBinding(mock, "")
				nativeDirectUsersTestSchema(mock, "user", strings.Replace(ddl, "`mobile` varchar(15)", "`mobile` varchar(16)", 1))
			}
			users, total, page, err := r.AdminManagedUsers(context.Background(), s)
			if err == nil || users != nil || total != 0 || page != 0 {
				t.Fatalf("users=%v total=%d page=%d err=%v", users, total, page, err)
			}
		})
	}
}

func TestNativeAdminDirectUsersClassAdminLatestNumericFilterAndDrift(t *testing.T) {
	for _, drift := range []bool{false, true} {
		r, mock := nativeDirectUsersTestRepository(t)
		userDDL, classDDL := nativeDirectUsersTestDDL(t, "user", true), nativeDirectUsersTestDDL(t, "class", false)
		s := AdminUserSearch{SiteID: 7, Role: "classadmin", Page: 1, PageSize: 15}
		where, args, _ := adminUserSearchSQL(s, []int64{0, 72})
		nativeDirectUsersTestStart(mock, userDDL)
		nativeDirectUsersTestSchema(mock, "class", classDDL)
		mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersClassSQL)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(nativeAdminDirectUsersClassColumns).AddRow(91, 7, " +00072 |ignored|72|0|"))
		nativeDirectUsersTestCount(mock, where, args, 1)
		nativeDirectUsersTestList(mock, s, where, "userid", args, 1, nativeDirectUsersTestRow(72))
		nativeDirectUsersTestCount(mock, where, args, 1)
		nativeDirectUsersTestSchema(mock, "class", classDDL)
		after := " +00072 |ignored|72|0|"
		if drift {
			after = "73|0|"
		}
		mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersClassSQL)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(nativeAdminDirectUsersClassColumns).AddRow(91, 7, after))
		if !drift {
			nativeDirectUsersTestEnd(mock, userDDL)
		}
		users, total, page, err := r.AdminManagedUsers(context.Background(), s)
		if drift {
			if users != nil || total != 0 || page != 0 || !errors.Is(err, ErrNativeAdminDirectUsersConflict) {
				t.Fatalf("drift users=%v total=%d page=%d err=%v", users, total, page, err)
			}
		} else if err != nil || len(users) != 1 || total != 1 || page != 1 {
			t.Fatalf("users=%v total=%d page=%d err=%v", users, total, page, err)
		}
	}
}

func nativeDirectUsersTestIdentities(mock sqlmock.Sqlmock, rows ...[]driver.Value) {
	data := sqlmock.NewRows(nativeAdminDirectUserIdentityColumns)
	for _, row := range rows {
		data.AddRow(row...)
	}
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserIdentitySQL)).WithArgs(int64(7)).WillReturnRows(data)
}

func TestNativeAdminDirectUsersIdentitiesQualifiedMappedTableAndRawPlainName(t *testing.T) {
	r, mock := nativeDirectUsersTestRepository(t)
	userDDL, cardDDL := nativeDirectUsersTestDDL(t, "user", true), nativeDirectUsersTestDDL(t, "wap2_smalltype", false)
	nativeDirectUsersTestStart(mock, userDDL)
	nativeDirectUsersTestSchema(mock, "wap2_smalltype", cardDDL)
	values := []driver.Value{4, 7, "<b>stored-name</b>", "card"}
	nativeDirectUsersTestIdentities(mock, values)
	nativeDirectUsersTestIdentities(mock, values)
	nativeDirectUsersTestEnd(mock, userDDL)
	nativeDirectUsersTestSchema(mock, "wap2_smalltype", cardDDL)
	identities, err := r.AdminUserIdentities(context.Background(), 7)
	if err != nil || !slices.Equal(identities, []AdminUserIdentity{{ID: 4, Name: "<b>stored-name</b>"}}) {
		t.Fatalf("identities=%v err=%v", identities, err)
	}
}

func TestNativeAdminDirectUsersIdentityFailureNeverReturnsPartial(t *testing.T) {
	for _, scenario := range []string{"foreign", "null-name", "noncard", "name-width", "card-width", "duplicate", "drift", "DDL"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectUsersTestRepository(t)
			userDDL, cardDDL := nativeDirectUsersTestDDL(t, "user", true), nativeDirectUsersTestDDL(t, "wap2_smalltype", false)
			nativeDirectUsersTestStart(mock, userDDL)
			if scenario == "DDL" {
				nativeDirectUsersTestSchema(mock, "wap2_smalltype", strings.Replace(cardDDL, "varchar(200)", "varchar(201)", 1))
			} else {
				nativeDirectUsersTestSchema(mock, "wap2_smalltype", cardDDL)
				values := []driver.Value{4, 7, "name", "card"}
				switch scenario {
				case "foreign":
					values[1] = 8
				case "null-name":
					values[2] = nil
				case "noncard":
					values[3] = "other"
				case "name-width":
					values[2] = strings.Repeat("x", 201)
				case "card-width":
					values[3] = "card" + strings.Repeat(" ", 47)
				}
				if scenario == "duplicate" {
					nativeDirectUsersTestIdentities(mock, values, values)
				} else {
					nativeDirectUsersTestIdentities(mock, values)
				}
				if scenario == "drift" {
					nativeDirectUsersTestIdentities(mock, []driver.Value{4, 7, "changed", "card"})
				}
			}
			identities, err := r.AdminUserIdentities(context.Background(), 7)
			if identities != nil || err == nil {
				t.Fatalf("identities=%v err=%v", identities, err)
			}
		})
	}
}

func TestNativeAdminDirectUsersIdentityCompleteCurrent500Witness(t *testing.T) {
	const witnessedSHA = "0C516B315EE2063B646E04E991308FC6D4561BEAA2F8810C28D5B7801FAAECB3"
	if got := fmt.Sprintf("%X", sha256.Sum256([]byte(nativeAdminDirectUsersIdentity500DDL))); got != witnessedSHA {
		t.Fatalf("complete normalized live witness SHA=%s", got)
	}
	for _, tc := range []struct {
		name, ddl string
		width     int
	}{
		{"old-200", nativeDirectUsersTestDDL(t, "wap2_smalltype", false), 200},
		{"current-500", nativeAdminDirectUsersIdentity500DDL, 500},
		{"current-counter", strings.Replace(nativeAdminDirectUsersIdentity500DDL, "AUTO_INCREMENT=0", "AUTO_INCREMENT=107", 1), 500},
		{"current-crlf", strings.ReplaceAll(nativeAdminDirectUsersIdentity500DDL, "\n", "\r\n"), 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout, proven := nativeAdminDirectUsersIdentityDDL(tc.ddl)
			if !proven || layout.nameCharacters != tc.width {
				t.Fatalf("layout=%+v proven=%t", layout, proven)
			}
		})
	}
	for _, tc := range []struct{ name, old, new string }{
		{"width-501", "varchar(500)", "varchar(501)"},
		{"missing-field", "  `maker` bigint NOT NULL,\n", ""},
		{"nullable-name", "varchar(500) COLLATE utf8mb4_bin NOT NULL", "varchar(500) COLLATE utf8mb4_bin DEFAULT NULL"},
		{"wrong-type", "`rank` bigint", "`rank` int"},
		{"wrong-primary-key", "PRIMARY KEY (`id`)", "PRIMARY KEY (`siteid`)"},
		{"wrong-case", "`wap2_smalltype`", "`Wap2_SmallType`"},
		{"missing-row-format", " ROW_FORMAT=DYNAMIC", ""},
		{"wrong-row-format", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"wrong-charset", "CHARSET=utf8mb4", "CHARSET=utf8"},
		{"wrong-collation", "COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ddl := strings.Replace(nativeAdminDirectUsersIdentity500DDL, tc.old, tc.new, 1)
			if ddl == nativeAdminDirectUsersIdentity500DDL {
				t.Fatal("DDL mutation was ineffective")
			}
			if layout, proven := nativeAdminDirectUsersIdentityDDL(ddl); proven || layout != (nativeAdminDirectUsersIdentityLayout{}) {
				t.Fatalf("unsupported complete DDL admitted: %+v", layout)
			}
		})
	}
}

func TestNativeAdminDirectUsersIdentityWidthBoundToAcceptedCompleteSchema(t *testing.T) {
	for _, tc := range []struct {
		name  string
		live  bool
		value driver.Value
		valid bool
	}{
		{"old-200", false, strings.Repeat("x", 200), true},
		{"old-201", false, strings.Repeat("x", 201), false},
		{"current-201", true, strings.Repeat("x", 201), true},
		{"current-500", true, strings.Repeat("x", 500), true},
		{"current-501", true, strings.Repeat("x", 501), false},
		{"current-unicode-500", true, strings.Repeat("\U0001f600", 500), true},
		{"current-unicode-501", true, strings.Repeat("\U0001f600", 501), false},
		{"current-invalid-utf8", true, string([]byte{0xff}), false},
		{"current-null", true, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := nativeDirectUsersTestRepository(t)
			userDDL, cardDDL := nativeDirectUsersTestDDL(t, "user", true), nativeDirectUsersTestDDL(t, "wap2_smalltype", tc.live)
			nativeDirectUsersTestStart(mock, userDDL)
			nativeDirectUsersTestSchema(mock, "wap2_smalltype", cardDDL)
			values := []driver.Value{4, 7, tc.value, "card"}
			nativeDirectUsersTestIdentities(mock, values)
			if tc.valid {
				nativeDirectUsersTestIdentities(mock, values)
				nativeDirectUsersTestEnd(mock, userDDL)
				nativeDirectUsersTestSchema(mock, "wap2_smalltype", cardDDL)
			}
			identities, err := r.AdminUserIdentities(context.Background(), 7)
			if tc.valid {
				if err != nil || len(identities) != 1 || identities[0].Name != tc.value {
					t.Fatalf("accepted schema/name domain failed: identities=%v err=%v", identities, err)
				}
			} else if identities != nil || err == nil {
				t.Fatalf("unsupported name returned identities=%v err=%v", identities, err)
			}
		})
	}
}

func TestNativeAdminDirectUsersIdentityAcceptedSchemaDriftClearsResult(t *testing.T) {
	for _, initialLive := range []bool{false, true} {
		t.Run(map[bool]string{false: "200-to-500", true: "500-to-200"}[initialLive], func(t *testing.T) {
			r, mock := nativeDirectUsersTestRepository(t)
			userDDL := nativeDirectUsersTestDDL(t, "user", true)
			nativeDirectUsersTestStart(mock, userDDL)
			nativeDirectUsersTestSchema(mock, "wap2_smalltype", nativeDirectUsersTestDDL(t, "wap2_smalltype", initialLive))
			values := []driver.Value{4, 7, "unchanged-name", "card"}
			nativeDirectUsersTestIdentities(mock, values)
			nativeDirectUsersTestIdentities(mock, values)
			nativeDirectUsersTestEnd(mock, userDDL)
			nativeDirectUsersTestSchema(mock, "wap2_smalltype", nativeDirectUsersTestDDL(t, "wap2_smalltype", !initialLive))
			identities, err := r.AdminUserIdentities(context.Background(), 7)
			if identities != nil || !errors.Is(err, ErrNativeAdminDirectUsersConflict) {
				t.Fatalf("accepted-layout drift returned identities=%v err=%v", identities, err)
			}
		})
	}
}

func TestNativeAdminDirectUsersOriginalCountCellErrorsAndZeroSuccess(t *testing.T) {
	for _, count := range []any{-1, "2147483648", nil, "01"} {
		r, mock := nativeDirectUsersTestRepository(t)
		ddl := nativeDirectUsersTestDDL(t, "user", true)
		s := AdminUserSearch{SiteID: 7, Page: 1, PageSize: 15}
		where, args, _ := adminUserSearchSQL(s, nil)
		nativeDirectUsersTestStart(mock, ddl)
		nativeDirectUsersTestCount(mock, where, args, count)
		users, total, page, err := r.AdminManagedUsers(context.Background(), s)
		if err == nil || users != nil || total != 0 || page != 0 {
			t.Fatalf("count=%v users=%v total=%d page=%d err=%v", count, users, total, page, err)
		}
	}
	r, mock := nativeDirectUsersTestRepository(t)
	ddl := nativeDirectUsersTestDDL(t, "user", true)
	s := AdminUserSearch{SiteID: 7, Page: 99, PageSize: 15}
	where, args, _ := adminUserSearchSQL(s, nil)
	nativeDirectUsersTestStart(mock, ddl)
	nativeDirectUsersTestCount(mock, where, args, 0)
	nativeDirectUsersTestList(mock, s, where, "userid", args, 1)
	nativeDirectUsersTestCount(mock, where, args, 0)
	nativeDirectUsersTestEnd(mock, ddl)
	users, total, page, err := r.AdminManagedUsers(context.Background(), s)
	if err != nil || users == nil || len(users) != 0 || total != 0 || page != 1 {
		t.Fatalf("users=%v total=%d page=%d err=%v", users, total, page, err)
	}
}

func TestNativeAdminDirectUsersCountAndListProjectionCannotDrift(t *testing.T) {
	for _, scenario := range []string{"count-columns", "count-duplicate", "list-columns"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeDirectUsersTestRepository(t)
			ddl := nativeDirectUsersTestDDL(t, "user", true)
			s := AdminUserSearch{SiteID: 7, Page: 1, PageSize: 15}
			where, args, _ := adminUserSearchSQL(s, nil)
			nativeDirectUsersTestStart(mock, ddl)
			countSQL := "SELECT COUNT(*) AS `total` FROM `user` u WHERE " + where
			switch scenario {
			case "count-columns":
				mock.ExpectQuery(regexp.QuoteMeta(countSQL)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"invented"}).AddRow(1))
			case "count-duplicate":
				mock.ExpectQuery(regexp.QuoteMeta(countSQL)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(1).AddRow(1))
			case "list-columns":
				nativeDirectUsersTestCount(mock, where, args, 1)
				columns := slices.Clone(nativeAdminDirectUserListColumns)
				columns[15] = "password"
				mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersListSQL(where, "userid", false))).WithArgs(int64(7), 15, int64(0)).WillReturnRows(sqlmock.NewRows(columns).AddRow(nativeDirectUsersTestRow(72)...))
			}
			users, total, page, err := r.AdminManagedUsers(context.Background(), s)
			if err == nil || users != nil || total != 0 || page != 0 {
				t.Fatalf("users=%v total=%d page=%d err=%v", users, total, page, err)
			}
		})
	}
}

func TestNativeAdminDirectUsersIdentityInputAndClassForeignScope(t *testing.T) {
	r, _ := nativeDirectUsersTestRepository(t)
	for _, siteID := range []int64{0, -1} {
		identities, err := r.AdminUserIdentities(context.Background(), siteID)
		if identities != nil || !errors.Is(err, ErrNativeAdminDirectUsersInvalid) {
			t.Fatalf("identities=%v err=%v", identities, err)
		}
	}
	r, mock := nativeDirectUsersTestRepository(t)
	userDDL, classDDL := nativeDirectUsersTestDDL(t, "user", true), nativeDirectUsersTestDDL(t, "class", false)
	nativeDirectUsersTestStart(mock, userDDL)
	nativeDirectUsersTestSchema(mock, "class", classDDL)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUsersClassSQL)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows(nativeAdminDirectUsersClassColumns).AddRow(91, 8, "72|"))
	users, total, page, err := r.AdminManagedUsers(context.Background(), AdminUserSearch{SiteID: 7, Role: "classadmin", Page: 1, PageSize: 15})
	if err == nil || users != nil || total != 0 || page != 0 {
		t.Fatalf("users=%v total=%d page=%d err=%v", users, total, page, err)
	}
}

func TestNativeAdminDirectUsersAdmittedVarcharCharacterWidths(t *testing.T) {
	for _, length := range []int{16, 17} {
		values := nativeDirectUsersTestRow(72)
		values[3] = strings.Repeat("\U0001f600", length)
		cells := make([]sql.NullString, len(values))
		for i, value := range values {
			if err := cells[i].Scan(value); err != nil {
				t.Fatal(err)
			}
		}
		user, err := nativeAdminDirectUsersDecode(cells, AdminUserSearch{SiteID: 7}, nil)
		if length == 16 {
			if err != nil || user.Values["nickname"] != values[3] {
				t.Fatalf("valid mapped VARCHAR text rejected: %v", err)
			}
		} else if err == nil {
			t.Fatal("VARCHAR(16) accepted 17 characters")
		}
	}
}
