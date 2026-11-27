package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMemberIdentityTestStore(t *testing.T) (NativeMemberIdentityRepository, sqlmock.Sqlmock) {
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
	return NativeMemberIdentityRepository{ReadDB: db, Timeout: time.Second}, mock
}

func nativeMemberIdentityTestDDL(t *testing.T, fixture string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

func expectNativeMemberIdentityGuard(t *testing.T, mock sqlmock.Sqlmock, fixture string) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberIdentityCharsetSQL)).WillReturnRows(sqlmock.NewRows([]string{"client", "connection", "results"}).AddRow("utf8mb4", "utf8mb4", "utf8mb4"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("user", nativeMemberIdentityTestDDL(t, fixture)))
}

func nativeMemberIdentityTestRows(cells ...[]driver.Value) *sqlmock.Rows {
	rows := sqlmock.NewRows(nativeMemberIdentityColumns)
	for _, row := range cells {
		rows.AddRow(row...)
	}
	return rows
}

func expectNativeMemberIdentityRead(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberIdentitySQL)).WithArgs(int64(1000), int64(7)).WillReturnRows(rows)
}

func TestNativeMemberIdentityReadsOnlyRealScopedSixColumnRecord(t *testing.T) {
	for _, fixture := range []string{"mysql_wap_user_write_ddl.txt", "online_visit_user_20261107.sql", "admin_site_settings_runtime_user_ddl.txt"} {
		t.Run(fixture, func(t *testing.T) {
			store, mock := nativeMemberIdentityTestStore(t)
			expectNativeMemberIdentityGuard(t, mock, fixture)
			expectNativeMemberIdentityRead(mock, nativeMemberIdentityTestRows([]driver.Value{int64(7), int64(1000), "quoted'password", "02", int64(2), "aBc123"}))
			member, err := store.LoadNativeMemberIdentity(context.Background(), 1000, 7)
			if err != nil || member == nil || member.SiteID != 1000 || member.UserID != 7 || member.LockUser != 2 ||
				member.Password.String() != "quoted'password" || member.ManagerLevel.String() != "02" || member.SIDTimeOut.String() != "aBc123" {
				t.Fatalf("record fields not preserved; err=%v", err)
			}
		})
	}
	if strings.Count(nativeMemberIdentitySQL, "?") != 2 || strings.Contains(nativeMemberIdentitySQL, "LIMIT") || strings.Contains(nativeMemberIdentitySQL, "*") {
		t.Fatal("identity lookup must remain parameterized, complete and duplicate-observing")
	}
}

func TestNativeMemberIdentityMapsDBNullStringsAndPreservesLockValue(t *testing.T) {
	for _, lock := range []int64{-32768, -1, 0, 1, 2, 32767} {
		store, mock := nativeMemberIdentityTestStore(t)
		expectNativeMemberIdentityGuard(t, mock, "mysql_wap_user_write_ddl.txt")
		expectNativeMemberIdentityRead(mock, nativeMemberIdentityTestRows([]driver.Value{int64(7), int64(1000), nil, nil, lock, nil}))
		member, err := store.LoadNativeMemberIdentity(context.Background(), 1000, 7)
		if err != nil || member == nil || member.LockUser != lock || member.Password == nil || member.ManagerLevel == nil || member.SIDTimeOut == nil ||
			len(member.Password) != 0 || len(member.ManagerLevel) != 0 || len(member.SIDTimeOut) != 0 {
			t.Fatalf("DBNull/LockUser mapping changed; err=%v", err)
		}
	}
}

func TestNativeMemberIdentityPreservesUnicodeBytesAndOwnsBuffers(t *testing.T) {
	store, mock := nativeMemberIdentityTestStore(t)
	expectNativeMemberIdentityGuard(t, mock, "mysql_wap_user_write_ddl.txt")
	password, level, sid := []byte("汉字'\x00"), []byte("01"), []byte("aBc")
	expectNativeMemberIdentityRead(mock, nativeMemberIdentityTestRows([]driver.Value{int64(7), int64(1000), password, level, int64(0), sid}))
	member, err := store.LoadNativeMemberIdentity(context.Background(), 1000, 7)
	if err != nil || member == nil || member.Password.String() != "汉字'\x00" {
		t.Fatalf("Unicode parameter data changed; err=%v", err)
	}
	password[0], level[0], sid[0] = 'x', 'x', 'x'
	if member.Password.String() != "汉字'\x00" || member.ManagerLevel.String() != "01" || member.SIDTimeOut.String() != "aBc" {
		t.Fatal("record aliases driver byte buffers")
	}
}

func TestNativeMemberIdentityMissingRequiresActualCompleteQuery(t *testing.T) {
	store, mock := nativeMemberIdentityTestStore(t)
	expectNativeMemberIdentityGuard(t, mock, "mysql_wap_user_write_ddl.txt")
	expectNativeMemberIdentityRead(mock, nativeMemberIdentityTestRows())
	member, err := store.LoadNativeMemberIdentity(context.Background(), 1000, 7)
	if err != nil || member != nil {
		t.Fatalf("missing query result changed; err=%v", err)
	}
}

func TestNativeMemberIdentityRejectsIncompleteAmbiguousOrMalformedRows(t *testing.T) {
	for _, scenario := range []string{"duplicate", "wrong-user", "wrong-site", "null-user", "null-site", "null-lock", "lock-low", "lock-high", "invalid-lock", "numeric-string-cell", "invalid-utf8", "projection", "row-error", "close-error", "query-error"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeMemberIdentityTestStore(t)
			expectNativeMemberIdentityGuard(t, mock, "mysql_wap_user_write_ddl.txt")
			cells := []driver.Value{int64(7), int64(1000), "pass", "02", int64(0), "SID"}
			rows := nativeMemberIdentityTestRows(cells)
			switch scenario {
			case "duplicate":
				rows = nativeMemberIdentityTestRows(cells, slices.Clone(cells))
			case "wrong-user":
				cells[0] = int64(8)
			case "wrong-site":
				cells[1] = int64(1001)
			case "null-user":
				cells[0] = nil
			case "null-site":
				cells[1] = nil
			case "null-lock":
				cells[4] = nil
			case "lock-low":
				cells[4] = int64(-32769)
			case "lock-high":
				cells[4] = int64(32768)
			case "invalid-lock":
				cells[4] = "not-an-integer"
			case "numeric-string-cell":
				cells[2] = int64(123)
			case "invalid-utf8":
				cells[5] = []byte{0xff}
			case "projection":
				rows = sqlmock.NewRows([]string{"userid", "siteid", "password", "managerlvl", "LockUser"}).AddRow(int64(7), int64(1000), "pass", "02", int64(0))
			case "row-error":
				rows.RowError(0, errors.New("read interrupted"))
			case "close-error":
				rows = nativeMemberIdentityTestRows().CloseError(errors.New("read close failed"))
			case "query-error":
				mock.ExpectQuery(regexp.QuoteMeta(nativeMemberIdentitySQL)).WithArgs(int64(1000), int64(7)).WillReturnError(errors.New("query failed"))
			}
			if scenario != "query-error" {
				if scenario != "duplicate" && scenario != "projection" && scenario != "row-error" && scenario != "close-error" {
					rows = nativeMemberIdentityTestRows(cells)
				}
				expectNativeMemberIdentityRead(mock, rows)
			}
			member, err := store.LoadNativeMemberIdentity(context.Background(), 1000, 7)
			if err == nil || member != nil {
				t.Fatalf("uncertain result became a record or missing success; err=%v", err)
			}
		})
	}
}

func TestNativeMemberIdentityStorageGuardFailsBeforeIdentityQuery(t *testing.T) {
	for _, scenario := range []string{"charset-query-error", "wrong-client", "wrong-connection", "wrong-results", "ddl-error", "wrong-table", "unknown-ddl", "missing-sid-column"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeMemberIdentityTestStore(t)
			client, connection, results := "utf8mb4", "utf8mb4", "utf8mb4"
			switch scenario {
			case "wrong-client":
				client = "latin1"
			case "wrong-connection":
				connection = "latin1"
			case "wrong-results":
				results = "latin1"
			}
			q := mock.ExpectQuery(regexp.QuoteMeta(nativeMemberIdentityCharsetSQL))
			if scenario == "charset-query-error" {
				q.WillReturnError(errors.New("charset evidence unavailable"))
			} else {
				q.WillReturnRows(sqlmock.NewRows([]string{"client", "connection", "results"}).AddRow(client, connection, results))
			}
			if scenario == "ddl-error" || scenario == "wrong-table" || scenario == "unknown-ddl" || scenario == "missing-sid-column" {
				q := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`"))
				if scenario == "ddl-error" {
					q.WillReturnError(errors.New("DDL unavailable"))
				} else {
					table, ddl := "user", nativeMemberIdentityTestDDL(t, "mysql_wap_user_write_ddl.txt")
					if scenario == "wrong-table" {
						table = "other"
					} else if scenario == "unknown-ddl" {
						ddl = strings.ReplaceAll(ddl, "InnoDB", "MyISAM")
					} else {
						ddl = strings.ReplaceAll(ddl, "`SidTimeOut`", "`MissingSidTimeOut`")
					}
					q.WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow(table, ddl))
				}
			}
			member, err := store.LoadNativeMemberIdentity(context.Background(), 1000, 7)
			if member != nil || err == nil {
				t.Fatalf("guard failure became identity/missing success; err=%v", err)
			}
		})
	}
}

func TestNativeMemberIdentityDependenciesAndCancellationNeverFabricateAccounts(t *testing.T) {
	for _, scenario := range []string{"no-db", "no-timeout", "nil-context", "invalid-site", "anonymous-user", "negative-user", "canceled-context"} {
		t.Run(scenario, func(t *testing.T) {
			store, _ := nativeMemberIdentityTestStore(t)
			ctx, site, user := context.Background(), int64(1000), int64(7)
			switch scenario {
			case "no-db":
				store.ReadDB = nil
			case "no-timeout":
				store.Timeout = 0
			case "nil-context":
				ctx = nil
			case "invalid-site":
				site = 0
			case "anonymous-user":
				user = 0
			case "negative-user":
				user = -1
			case "canceled-context":
				canceled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = canceled
			}
			member, err := store.LoadNativeMemberIdentity(ctx, site, user)
			if member != nil || err == nil || scenario != "canceled-context" && !errors.Is(err, ErrNativeMemberIdentityDependencies) {
				t.Fatalf("invalid dependency became a member; err=%v", err)
			}
		})
	}
}

func TestNativeMemberIdentityRepositoryFeedsActualSIDVerifier(t *testing.T) {
	for _, scenario := range []string{"confirmed", "missing", "locked", "null-sid", "wrong-sid"} {
		t.Run(scenario, func(t *testing.T) {
			store, mock := nativeMemberIdentityTestStore(t)
			expectNativeMemberIdentityGuard(t, mock, "mysql_wap_user_write_ddl.txt")
			cells := []driver.Value{int64(7), int64(1000), nil, "02", int64(2), "aBc"}
			want := auth.NativeMemberIdentityConfirmed
			switch scenario {
			case "missing":
				want = auth.NativeMemberIdentityMissing
			case "locked":
				cells[4] = int64(1)
				want = auth.NativeMemberIdentityLocked
			case "null-sid":
				cells[5] = nil
				want = auth.NativeMemberIdentityExpired
			case "wrong-sid":
				cells[5] = "different"
				want = auth.NativeMemberIdentityExpired
			}
			rows := nativeMemberIdentityTestRows(cells)
			if scenario == "missing" {
				rows = nativeMemberIdentityTestRows()
			}
			expectNativeMemberIdentityRead(mock, rows)
			token, err := legacy.EncodeSIDPayload("9999_8_0007_unused_AbC")
			if err != nil {
				t.Fatal(err)
			}
			result, err := (auth.NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, legacy.TextFromString(token))
			if err != nil || result.Outcome != want || (result.Member != nil) != (want == auth.NativeMemberIdentityConfirmed) {
				t.Fatalf("real lookup/SID decision changed: outcome=%s err=%v", result.Outcome, err)
			}
			if result.Member != nil && (result.Member.Record().UserID != 7 || result.Member.Record().SiteID != 1000 || result.Member.PasswordIdentity().UserIDText.String() != "0007") {
				t.Fatal("verified lookup scope or original SID userid text changed")
			}
		})
	}
}
