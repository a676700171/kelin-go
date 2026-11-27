package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeLogoutRepoInput() auth.NativeMemberLogoutInput {
	return auth.NativeMemberLogoutInput{SiteID: 1000, UserID: 1003, SIDTimeOut: legacy.TextFromString("AB12cd34EF56ab78")}
}

func nativeLogoutRepoMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return db, mock
}

func nativeLogoutRepoDDL(t *testing.T, table string) string {
	t.Helper()
	name := map[string]string{"user": "admin_site_settings_runtime_user_ddl.txt", "fcount": "online_visit_fcount_20261107.sql"}[table]
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
}

func nativeLogoutRepoSession(mock sqlmock.Sqlmock, auto, partial int, catalog, roles, charset string) {
	mock.ExpectQuery(nativeLogoutSessionSQL).WillReturnRows(sqlmock.NewRows([]string{"auto", "client", "connection", "results", "catalog", "roles", "partial"}).AddRow(auto, charset, charset, charset, catalog, roles, partial))
}

func nativeLogoutRepoTables(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	for _, table := range []string{"user", "fcount"} {
		mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, nativeLogoutRepoDDL(t, table)))
	}
}

func nativeLogoutRepoGrants(mock sqlmock.Sqlmock, grants ...string) {
	rows := sqlmock.NewRows([]string{"grant"})
	for _, grant := range grants {
		rows.AddRow(grant)
	}
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(rows)
}

func nativeLogoutRepoMetadataEnd(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(nativeLogoutUniqueUserSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(nativeLogoutTriggerSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(nativeLogoutForeignKeySQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeLogoutRepoGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	nativeLogoutRepoSession(mock, 1, 0, "owned", "NONE", "utf8mb4")
	nativeLogoutRepoTables(t, mock)
	nativeLogoutRepoGrants(mock, "GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`")
	nativeLogoutRepoMetadataEnd(mock)
}

func nativeLogoutRepoMember(mock sqlmock.Sqlmock, sid any) {
	mock.ExpectQuery(nativeLogoutMemberSQL).WithArgs(int64(1003)).WillReturnRows(sqlmock.NewRows([]string{"userid", "siteid", "sid_timeout", "LockUser"}).AddRow(1003, 1000, sid, 0))
}

func nativeLogoutRepoOnline(mock sqlmock.Sqlmock, count int) {
	rows := sqlmock.NewRows([]string{"fid", "userid", "fuserid"})
	for i := 1; i <= count; i++ {
		rows.AddRow(i, 1003, 1000)
	}
	mock.ExpectQuery(nativeLogoutOnlineSQL).WithArgs(int64(1003)).WillReturnRows(rows)
}

func nativeLogoutRepoCount(mock sqlmock.Sqlmock, count int) {
	mock.ExpectQuery(nativeLogoutOnlineCountSQL).WithArgs(int64(1003)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
}

func nativeLogoutRepoOpen(t *testing.T, count int) (*nativeMemberLogoutOperation, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := nativeLogoutRepoMock(t)
	nativeLogoutRepoGuard(t, mock)
	nativeLogoutRepoMember(mock, nativeLogoutRepoInput().SIDTimeOut.String())
	nativeLogoutRepoOnline(mock, count)
	op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(context.Background(), nativeLogoutRepoInput())
	if err != nil {
		t.Fatal(err)
	}
	o := op.(*nativeMemberLogoutOperation)
	t.Cleanup(func() { _ = o.Close() })
	return o, mock
}

func nativeLogoutRepoDelete(t *testing.T, o *nativeMemberLogoutOperation, mock sqlmock.Sqlmock, count int) {
	t.Helper()
	nativeLogoutRepoMember(mock, nativeLogoutRepoInput().SIDTimeOut.String())
	nativeLogoutRepoOnline(mock, count)
	mock.ExpectExec(nativeLogoutDeleteSQL).WithArgs(int64(1003)).WillReturnResult(sqlmock.NewResult(0, int64(count)))
	nativeLogoutRepoCount(mock, 0)
	r, err := o.DeleteOnline(context.Background())
	if err != nil || !r.Attempted || !r.Confirmed || r.Affected != int64(count) || r.OnlineRemaining != 0 {
		t.Fatalf("delete=%+v error=%v", r, err)
	}
}

func TestNativeMemberLogoutRepositoryDDL(t *testing.T) {
	for _, table := range []string{"user", "fcount"} {
		ddl := nativeLogoutRepoDDL(t, table)
		if !nativeLogoutDDLProven(table, ddl) {
			t.Fatalf("complete %s witness rejected", table)
		}
		for _, changed := range []string{
			strings.Replace(ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1),
			strings.Replace(ddl, "bigint", "bigint unsigned", 1),
			strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1),
			strings.Replace(ddl, "KEY `", "KEY `unexpected_", 1),
			ddl + "\n",
		} {
			if nativeLogoutDDLProven(table, changed) {
				t.Fatalf("changed %s DDL accepted", table)
			}
		}
	}
	if nativeLogoutDDLProven("other", nativeLogoutRepoDDL(t, "user")) {
		t.Fatal("unmapped table accepted")
	}
}

func TestNativeMemberLogoutRepositoryDependencies(t *testing.T) {
	db, _ := nativeLogoutRepoMock(t)
	for _, repository := range []NativeMemberLogoutRepository{{}, {DB: db, Timeout: -time.Second}} {
		if op, err := repository.OpenLogout(context.Background(), nativeLogoutRepoInput()); op != nil || !errors.Is(err, auth.ErrNativeMemberLogoutDependencies) {
			t.Fatalf("op=%v error=%v", op, err)
		}
	}
	for _, input := range []auth.NativeMemberLogoutInput{{}, {SiteID: 1000, UserID: 1003, SIDTimeOut: legacy.TextFromString("not-hex-token!!!")}} {
		if op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(context.Background(), input); op != nil || !errors.Is(err, auth.ErrNativeMemberLogoutDependencies) {
			t.Fatalf("op=%v error=%v", op, err)
		}
	}
	if op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(nil, nativeLogoutRepoInput()); op != nil || !errors.Is(err, auth.ErrNativeMemberLogoutDependencies) {
		t.Fatalf("op=%v error=%v", op, err)
	}
}

func TestNativeMemberLogoutRepositorySessionGuards(t *testing.T) {
	for _, name := range []string{"no-autocommit", "wrong-charset", "missing-catalog", "active-role", "unknown-partial-mode", "query-error"} {
		t.Run(name, func(t *testing.T) {
			db, mock := nativeLogoutRepoMock(t)
			auto, partial, catalog, roles, charset := 1, 0, "owned", "NONE", "utf8mb4"
			switch name {
			case "no-autocommit":
				auto = 0
			case "wrong-charset":
				charset = "utf8"
			case "missing-catalog":
				catalog = ""
			case "active-role":
				roles = "fixture_role"
			case "unknown-partial-mode":
				partial = 2
			}
			if name == "query-error" {
				mock.ExpectQuery(nativeLogoutSessionSQL).WillReturnError(errors.New("metadata unavailable"))
			} else {
				nativeLogoutRepoSession(mock, auto, partial, catalog, roles, charset)
			}
			if op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(context.Background(), nativeLogoutRepoInput()); err == nil || op != nil {
				t.Fatal("unproved session opened")
			}
		})
	}
}

func TestNativeMemberLogoutRepositoryMetadataGuards(t *testing.T) {
	for _, name := range []string{"user-ddl", "fcount-ddl", "not-unique", "trigger", "foreign-key"} {
		t.Run(name, func(t *testing.T) {
			db, mock := nativeLogoutRepoMock(t)
			nativeLogoutRepoSession(mock, 1, 0, "owned", "NONE", "utf8mb4")
			for _, table := range []string{"user", "fcount"} {
				ddl := nativeLogoutRepoDDL(t, table)
				if name == table+"-ddl" {
					ddl = strings.Replace(ddl, "bigint", "bigint unsigned", 1)
				}
				mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl))
				if name == table+"-ddl" {
					break
				}
			}
			if name != "user-ddl" && name != "fcount-ddl" {
				nativeLogoutRepoGrants(mock, "GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`")
				unique := 1
				if name == "not-unique" {
					unique = 0
				}
				mock.ExpectQuery(nativeLogoutUniqueUserSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(unique))
				if name != "not-unique" {
					triggers := 0
					if name == "trigger" {
						triggers = 1
					}
					mock.ExpectQuery(nativeLogoutTriggerSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(triggers))
					if name != "trigger" {
						mock.ExpectQuery(nativeLogoutForeignKeySQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
					}
				}
			}
			if op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(context.Background(), nativeLogoutRepoInput()); op != nil || !errors.Is(err, ErrNativeMemberLogoutStoragePending) {
				t.Fatalf("op=%v error=%v", op, err)
			}
		})
	}
}

func TestNativeMemberLogoutRepositoryGrantScopes(t *testing.T) {
	for _, scenario := range []struct {
		name    string
		partial int
		grant   string
		valid   bool
	}{
		{"global", 1, "GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`", true},
		{"database", 0, "GRANT SELECT,UPDATE,DELETE,TRIGGER ON `owned_db`.* TO `fixture`@`localhost`", true},
		{"escaped-literal", 0, "GRANT SELECT,UPDATE,DELETE,TRIGGER ON `owned\\_db`.* TO `fixture`@`localhost`", true},
		{"escaped-not-literal", 1, "GRANT SELECT,UPDATE,DELETE,TRIGGER ON `owned\\_db`.* TO `fixture`@`localhost`", false},
		{"wrong-database", 0, "GRANT ALL PRIVILEGES ON `other`.* TO `fixture`@`localhost`", false},
		{"missing-delete", 0, "GRANT SELECT,UPDATE,TRIGGER ON `owned_db`.* TO `fixture`@`localhost`", false},
		{"missing-visibility", 0, "GRANT SELECT,UPDATE,DELETE ON `owned_db`.* TO `fixture`@`localhost`", false},
		{"partial-revoke", 1, "REVOKE SELECT ON `owned_db`.* FROM `fixture`@`localhost`", false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			db, mock := nativeLogoutRepoMock(t)
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			nativeLogoutRepoGrants(mock, scenario.grant)
			err = nativeLogoutPrivileges(context.Background(), conn, "owned_db", scenario.partial)
			if (err == nil) != scenario.valid {
				t.Fatalf("valid=%v error=%v", scenario.valid, err)
			}
		})
	}
}

func TestNativeMemberLogoutRepositoryPrincipalGuards(t *testing.T) {
	for _, name := range []string{"missing", "duplicate", "wrong-user", "wrong-site", "sid-null", "sid-empty", "sid-case-changed", "sid-type", "locked", "lock-null", "lock-range", "columns", "row-error"} {
		t.Run(name, func(t *testing.T) {
			db, mock := nativeLogoutRepoMock(t)
			nativeLogoutRepoGuard(t, mock)
			columns := []string{"userid", "siteid", "sid_timeout", "LockUser"}
			if name == "columns" {
				columns[2] = "unexpected"
			}
			values := []driver.Value{int64(1003), int64(1000), nativeLogoutRepoInput().SIDTimeOut.String(), int64(0)}
			switch name {
			case "wrong-user":
				values[0] = int64(1004)
			case "wrong-site":
				values[1] = int64(2000)
			case "sid-null":
				values[2] = nil
			case "sid-empty":
				values[2] = ""
			case "sid-case-changed":
				values[2] = strings.ToLower(values[2].(string))
			case "sid-type":
				values[2] = int64(1)
			case "locked":
				values[3] = int64(1)
			case "lock-null":
				values[3] = nil
			case "lock-range":
				values[3] = int64(32768)
			}
			rows := sqlmock.NewRows(columns)
			if name != "missing" {
				rows.AddRow(values...)
			}
			if name == "duplicate" {
				rows.AddRow(values...)
			}
			if name == "row-error" {
				rows.RowError(0, errors.New("row unavailable"))
			}
			mock.ExpectQuery(nativeLogoutMemberSQL).WithArgs(int64(1003)).WillReturnRows(rows)
			if op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(context.Background(), nativeLogoutRepoInput()); op != nil || err == nil {
				t.Fatal("unverified principal opened")
			}
		})
	}
}

func TestNativeMemberLogoutRepositoryOnlineScopeGuards(t *testing.T) {
	for _, name := range []string{"foreign-site", "null-site", "wrong-user", "duplicate-id", "negative-id", "columns"} {
		t.Run(name, func(t *testing.T) {
			db, mock := nativeLogoutRepoMock(t)
			nativeLogoutRepoGuard(t, mock)
			nativeLogoutRepoMember(mock, nativeLogoutRepoInput().SIDTimeOut.String())
			columns := []string{"fid", "userid", "fuserid"}
			if name == "columns" {
				columns[2] = "siteid"
			}
			values := []driver.Value{int64(1), int64(1003), int64(1000)}
			switch name {
			case "foreign-site":
				values[2] = int64(2000)
			case "null-site":
				values[2] = nil
			case "wrong-user":
				values[1] = int64(1004)
			case "negative-id":
				values[0] = int64(-1)
			}
			rows := sqlmock.NewRows(columns).AddRow(values...)
			if name == "duplicate-id" {
				rows.AddRow(values...)
			}
			mock.ExpectQuery(nativeLogoutOnlineSQL).WithArgs(int64(1003)).WillReturnRows(rows)
			if op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(context.Background(), nativeLogoutRepoInput()); op != nil || err == nil {
				t.Fatal("unproved online deletion domain opened")
			}
		})
	}
}

func TestNativeMemberLogoutRepositorySuccessfulLeaves(t *testing.T) {
	for _, count := range []int{0, 2} {
		o, mock := nativeLogoutRepoOpen(t, count)
		nativeLogoutRepoDelete(t, o, mock, count)
		nativeLogoutRepoMember(mock, nativeLogoutRepoInput().SIDTimeOut.String())
		mock.ExpectExec(nativeLogoutClearSQL).WithArgs(int64(1003)).WillReturnResult(sqlmock.NewResult(0, 1))
		nativeLogoutRepoMember(mock, nil)
		nativeLogoutRepoCount(mock, 0)
		r, err := o.ClearSID(context.Background())
		if err != nil || !r.Attempted || !r.Confirmed || !r.SIDCleared || r.Affected != 1 || r.OnlineRemaining != 0 {
			t.Fatalf("clear=%+v error=%v", r, err)
		}
		if r, err := o.DeleteOnline(context.Background()); err == nil || r.Attempted {
			t.Fatal("delete replay admitted")
		}
		if r, err := o.ClearSID(context.Background()); err == nil || r.Attempted {
			t.Fatal("clear replay admitted")
		}
		if err := o.Close(); err != nil {
			t.Fatal(err)
		}
		if err := o.Close(); err != nil {
			t.Fatal("close is not idempotent")
		}
	}
}

func TestNativeMemberLogoutRepositoryDeleteFailures(t *testing.T) {
	for _, name := range []string{"preflight", "exec", "affected-error", "affected-mismatch", "readback-error", "still-online"} {
		t.Run(name, func(t *testing.T) {
			o, mock := nativeLogoutRepoOpen(t, 2)
			cause := errors.New("delete failure")
			if name == "preflight" {
				mock.ExpectQuery(nativeLogoutMemberSQL).WithArgs(int64(1003)).WillReturnError(cause)
			} else {
				nativeLogoutRepoMember(mock, nativeLogoutRepoInput().SIDTimeOut.String())
				nativeLogoutRepoOnline(mock, 2)
				exec := mock.ExpectExec(nativeLogoutDeleteSQL).WithArgs(int64(1003))
				switch name {
				case "exec":
					exec.WillReturnError(cause)
				case "affected-error":
					exec.WillReturnResult(sqlmock.NewErrorResult(cause))
				case "affected-mismatch":
					exec.WillReturnResult(sqlmock.NewResult(0, 0))
				default:
					exec.WillReturnResult(sqlmock.NewResult(0, 2))
					if name == "readback-error" {
						mock.ExpectQuery(nativeLogoutOnlineCountSQL).WithArgs(int64(1003)).WillReturnError(cause)
					} else {
						nativeLogoutRepoCount(mock, 1)
					}
				}
			}
			r, err := o.DeleteOnline(context.Background())
			if err == nil || r.Confirmed || r.Attempted != (name != "preflight") {
				t.Fatalf("receipt=%+v error=%v", r, err)
			}
			if r, err := o.DeleteOnline(context.Background()); err == nil || r.Attempted {
				t.Fatal("failed delete replayed")
			}
			if r, err := o.ClearSID(context.Background()); err == nil || r.Attempted {
				t.Fatal("clear followed an unconfirmed delete")
			}
		})
	}
}

func TestNativeMemberLogoutRepositoryClearFailures(t *testing.T) {
	for _, name := range []string{"preflight", "exec", "zero-affected", "affected-error", "sid-empty", "sid-not-null", "readback-error", "online-error", "online-recreated"} {
		t.Run(name, func(t *testing.T) {
			o, mock := nativeLogoutRepoOpen(t, 1)
			nativeLogoutRepoDelete(t, o, mock, 1)
			cause := errors.New("clear failure")
			if name == "preflight" {
				mock.ExpectQuery(nativeLogoutMemberSQL).WithArgs(int64(1003)).WillReturnError(cause)
			} else {
				nativeLogoutRepoMember(mock, nativeLogoutRepoInput().SIDTimeOut.String())
				exec := mock.ExpectExec(nativeLogoutClearSQL).WithArgs(int64(1003))
				switch name {
				case "exec":
					exec.WillReturnError(cause)
				case "zero-affected":
					exec.WillReturnResult(sqlmock.NewResult(0, 0))
				case "affected-error":
					exec.WillReturnResult(sqlmock.NewErrorResult(cause))
				default:
					exec.WillReturnResult(sqlmock.NewResult(0, 1))
					if name == "readback-error" {
						mock.ExpectQuery(nativeLogoutMemberSQL).WithArgs(int64(1003)).WillReturnError(cause)
					} else {
						var sid any
						if name == "sid-empty" {
							sid = ""
						} else if name == "sid-not-null" {
							sid = nativeLogoutRepoInput().SIDTimeOut.String()
						}
						nativeLogoutRepoMember(mock, sid)
						if sid == nil {
							if name == "online-error" {
								mock.ExpectQuery(nativeLogoutOnlineCountSQL).WithArgs(int64(1003)).WillReturnError(cause)
							} else {
								nativeLogoutRepoCount(mock, 1)
							}
						}
					}
				}
			}
			r, err := o.ClearSID(context.Background())
			if err == nil || r.Confirmed || r.Attempted != (name != "preflight") {
				t.Fatalf("receipt=%+v error=%v", r, err)
			}
			if r, err := o.ClearSID(context.Background()); err == nil || r.Attempted {
				t.Fatal("failed clear replayed")
			}
		})
	}
}

func TestNativeMemberLogoutRepositoryOrderAndCancellation(t *testing.T) {
	o, _ := nativeLogoutRepoOpen(t, 0)
	if r, err := o.ClearSID(context.Background()); err == nil || r.Attempted {
		t.Fatal("clear ran before delete")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r, err := o.DeleteOnline(ctx); !errors.Is(err, context.Canceled) || r.Attempted {
		t.Fatalf("receipt=%+v error=%v", r, err)
	}
	if r, err := o.DeleteOnline(context.Background()); err == nil || r.Attempted {
		t.Fatal("cancelled leaf replayed")
	}
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
	if r, err := o.ClearSID(context.Background()); err == nil || r.Attempted {
		t.Fatal("closed operation reused")
	}
}

func TestNativeMemberLogoutRepositoryCopiesInput(t *testing.T) {
	db, mock := nativeLogoutRepoMock(t)
	input := nativeLogoutRepoInput()
	nativeLogoutRepoGuard(t, mock)
	nativeLogoutRepoMember(mock, input.SIDTimeOut.String())
	nativeLogoutRepoOnline(mock, 0)
	op, err := (NativeMemberLogoutRepository{DB: db}).OpenLogout(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer op.Close()
	input.SIDTimeOut[0] = '0'
	nativeLogoutRepoDelete(t, op.(*nativeMemberLogoutOperation), mock, 0)
}

type nativeLogoutOwnedFaultStore struct {
	repository  NativeMemberLogoutRepository
	afterOpen   func() error
	afterDelete func() error
}

type nativeLogoutOwnedFaultOperation struct {
	auth.NativeMemberLogoutOperation
	afterDelete func() error
}

func (s nativeLogoutOwnedFaultStore) OpenLogout(ctx context.Context, input auth.NativeMemberLogoutInput) (auth.NativeMemberLogoutOperation, error) {
	op, err := s.repository.OpenLogout(ctx, input)
	if err != nil {
		return nil, err
	}
	if s.afterOpen != nil {
		if err := s.afterOpen(); err != nil {
			return nil, errors.Join(err, op.Close())
		}
	}
	return nativeLogoutOwnedFaultOperation{NativeMemberLogoutOperation: op, afterDelete: s.afterDelete}, nil
}

func (o nativeLogoutOwnedFaultOperation) DeleteOnline(ctx context.Context) (auth.NativeMemberLogoutReceipt, error) {
	r, err := o.NativeMemberLogoutOperation.DeleteOnline(ctx)
	if err == nil && o.afterDelete != nil {
		err = o.afterDelete()
	}
	return r, err
}

func nativeLogoutOwnedSnapshot(t *testing.T, ctx context.Context, db *sql.DB, query string) string {
	t.Helper()
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var values [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		pointers := make([]any, len(cells))
		for i := range cells {
			pointers[i] = &cells[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		values = append(values, cells)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(struct {
		Columns []string
		Values  [][]sql.NullString
	}{columns, values})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Source access is metadata only. Every seed, fault, write and full-row witness
// below belongs to one new random database with a confirmed DROP/absence ledger.
func TestNativeMemberLogoutMySQLOwned(t *testing.T) {
	if os.Getenv("KELIN_NATIVE_LOGOUT_INTEGRATION") != "1" {
		t.Skip("new owned logout SQL scope not requested")
	}
	password := os.Getenv("KELIN_NATIVE_LOGOUT_ROOT_PASSWORD")
	if password == "" {
		t.Fatal("approved sandbox root credential unavailable")
	}
	const source = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net, cfg.Addr = "root", password, "tcp", "127.0.0.1:13306"
	cfg.Timeout = 5 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4", "autocommit": "1"}
	root, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("approved root connection unavailable")
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var uuid, actor string
	var port int
	if err := root.QueryRowContext(ctx, "SELECT @@server_uuid,@@port,CURRENT_USER()").Scan(&uuid, &port, &actor); err != nil ||
		uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || port != 13306 || !strings.HasPrefix(actor, "root@") {
		t.Fatal("approved MySQL identity not confirmed")
	}
	for _, table := range []string{"user", "fcount"} {
		var name, ddl string
		if err := root.QueryRowContext(ctx, "SHOW CREATE TABLE `"+source+"`.`"+table+"`").Scan(&name, &ddl); err != nil || name != table || !nativeLogoutDDLProven(table, ddl) {
			t.Fatal("source metadata profile not confirmed: " + table)
		}
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	owned := "native_logout_" + hex.EncodeToString(random[:])
	quoted := "`" + owned + "`"
	if _, err := root.ExecContext(ctx, "CREATE DATABASE "+quoted+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal("owned database creation failed")
	}
	t.Logf("owned_database=%s source_metadata_only=%s server_uuid=%s", owned, source, uuid)
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		if _, err := root.ExecContext(cleanup, "DROP DATABASE "+quoted); err != nil {
			t.Error("owned database DROP failed")
			return
		}
		var count int
		if err := root.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", owned).Scan(&count); err != nil || count != 0 {
			t.Error("owned database absence not confirmed")
		} else {
			t.Logf("owned_database_absent=%s", owned)
		}
	}()
	for _, table := range []string{"user", "fcount"} {
		if _, err := root.ExecContext(ctx, "CREATE TABLE "+quoted+".`"+table+"` LIKE `"+source+"`.`"+table+"`"); err != nil {
			t.Fatal("metadata-only clone failed: " + table)
		}
	}
	cfg.DBName = owned
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("owned connection unavailable")
	}
	defer db.Close()
	for _, name := range []string{"online-two", "online-empty", "cross-site-online", "delete-exec-failure", "clear-exec-failure", "clear-preflight-failure", "clear-not-null-readback"} {
		t.Run(name, func(t *testing.T) {
			for _, query := range []string{"DROP TRIGGER IF EXISTS `owned_logout_fault`", "DELETE FROM `fcount`", "DELETE FROM `user`"} {
				if _, err := db.ExecContext(ctx, query); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`LockUser`,`SidTimeOut`) VALUES (1003,1000,'owned-target','target','fixture',0,?),(1004,1000,'owned-other','other','fixture',0,'1111222233334444'),(2003,2000,'owned-external','external','fixture',0,'AAAABBBBCCCCDDDD')", nativeLogoutRepoInput().SIDTimeOut.String()); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO `fcount` (`fid`,`userid`,`fuserid`,`nickname`) VALUES (3,1004,1000,'other'),(4,2003,2000,'external')"); err != nil {
				t.Fatal(err)
			}
			if name != "online-empty" {
				if _, err := db.ExecContext(ctx, "INSERT INTO `fcount` (`fid`,`userid`,`fuserid`,`nickname`) VALUES (1,1003,1000,'target-1'),(2,1003,1000,'target-2')"); err != nil {
					t.Fatal(err)
				}
			}
			if name == "cross-site-online" {
				if _, err := db.ExecContext(ctx, "INSERT INTO `fcount` (`fid`,`userid`,`fuserid`,`nickname`) VALUES (5,1003,2000,'cross-site-target')"); err != nil {
					t.Fatal(err)
				}
			}
			otherUsers := nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `user` WHERE `userid`<>1003 ORDER BY `userid`")
			otherOnline := nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `fcount` WHERE `userid`<>1003 ORDER BY `fid`")
			beforeAll := nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `user` ORDER BY `userid`") + nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `fcount` ORDER BY `fid`")
			fault := nativeLogoutOwnedFaultStore{repository: NativeMemberLogoutRepository{DB: db}}
			// These explicit faults are injected AFTER the real no-trigger Open
			// guard. They test partial failures, not a supported trigger profile.
			if name == "delete-exec-failure" || name == "clear-exec-failure" || name == "clear-not-null-readback" {
				fault.afterOpen = func() error {
					query := "CREATE TRIGGER `owned_logout_fault` BEFORE DELETE ON `fcount` FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='owned delete fault'"
					if name == "clear-exec-failure" {
						query = "CREATE TRIGGER `owned_logout_fault` BEFORE UPDATE ON `user` FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='owned clear fault'"
					} else if name == "clear-not-null-readback" {
						query = "CREATE TRIGGER `owned_logout_fault` BEFORE UPDATE ON `user` FOR EACH ROW SET NEW.SidTimeOut=''"
					}
					_, err := db.ExecContext(ctx, query)
					return err
				}
			}
			if name == "clear-preflight-failure" {
				fault.afterDelete = func() error {
					_, err := db.ExecContext(ctx, "UPDATE `user` SET `SidTimeOut`='0123456789ABCDEF' WHERE `userid`=1003")
					return err
				}
			}
			r, err := (auth.NativeMemberLogoutService{Store: fault}).Apply(ctx, nativeLogoutRepoInput())
			var sid sql.NullString
			var online int
			if scanErr := db.QueryRowContext(ctx, "SELECT `SidTimeOut` FROM `user` WHERE `userid`=1003").Scan(&sid); scanErr != nil {
				t.Fatal(scanErr)
			}
			if scanErr := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `fcount` WHERE `userid`=1003").Scan(&online); scanErr != nil {
				t.Fatal(scanErr)
			}
			switch name {
			case "online-two", "online-empty":
				if err != nil || r.State != "complete" || r.Partial || !r.RetryForbidden || sid.Valid || online != 0 || len(r.Receipts) != 2 || !r.Receipts[0].Confirmed || !r.Receipts[1].Confirmed {
					t.Fatalf("real complete result=%+v sid_null=%v online=%d error=%v", r, !sid.Valid, online, err)
				}
				if op, err := fault.repository.OpenLogout(ctx, nativeLogoutRepoInput()); op != nil || !errors.Is(err, ErrNativeMemberLogoutConflict) {
					t.Fatal("old authenticated SID was accepted after NULL clear")
				}
			case "cross-site-online":
				if !errors.Is(err, ErrNativeMemberLogoutConflict) || r.State != "not_written" || r.RetryForbidden || online != 3 || !sid.Valid || sid.String != nativeLogoutRepoInput().SIDTimeOut.String() {
					t.Fatalf("cross-site result=%+v error=%v", r, err)
				}
			case "delete-exec-failure":
				if err == nil || r.State != "unconfirmed" || !r.RetryForbidden || r.Partial || r.FailureStage != auth.NativeMemberLogoutDeleteOnline || online != 2 || !sid.Valid || sid.String != nativeLogoutRepoInput().SIDTimeOut.String() {
					t.Fatalf("delete failure result=%+v error=%v", r, err)
				}
			default:
				if err == nil || r.State != "partial" || !r.Partial || !r.RetryForbidden || r.FailureStage != auth.NativeMemberLogoutClearSID || online != 0 || !sid.Valid || len(r.Receipts) != 2 || !r.Receipts[0].Confirmed || r.Receipts[1].Confirmed {
					t.Fatalf("clear failure result=%+v sid_null=%v online=%d error=%v", r, !sid.Valid, online, err)
				}
				if name == "clear-preflight-failure" && r.Receipts[1].Attempted {
					t.Fatal("changed authenticated SID was mutated")
				}
				if name == "clear-exec-failure" && sid.String != nativeLogoutRepoInput().SIDTimeOut.String() {
					t.Fatal("failed SID UPDATE changed the previous SID")
				}
				if name == "clear-preflight-failure" && sid.String != "0123456789ABCDEF" {
					t.Fatal("preflight rejection overwrote the refreshed SID")
				}
				if name == "clear-not-null-readback" && (sid.String != "" || r.Receipts[1].SIDCleared) {
					t.Fatal("empty text was falsely confirmed as SQL NULL")
				}
			}
			if otherUsers != nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `user` WHERE `userid`<>1003 ORDER BY `userid`") ||
				otherOnline != nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `fcount` WHERE `userid`<>1003 ORDER BY `fid`") {
				t.Fatal("another account/site full row changed")
			}
			if name == "cross-site-online" || name == "delete-exec-failure" {
				afterAll := nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `user` ORDER BY `userid`") + nativeLogoutOwnedSnapshot(t, ctx, db, "SELECT * FROM `fcount` ORDER BY `fid`")
				if beforeAll != afterAll {
					t.Fatal("pre-write rejection/failed DELETE changed owned business rows")
				}
			}
			t.Logf("state=%s partial=%t retry_forbidden=%t sid_null=%t online=%d unrelated_full_rows_unchanged=true", r.State, r.Partial, r.RetryForbidden, !sid.Valid, online)
		})
	}
}
