package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminUserDDLWitnessMock(t *testing.T) (NativeAdminDirectPool, sqlmock.Sqlmock) {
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
	return NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}, mock
}

func nativeAdminUserDDLWitnessFixture(t *testing.T, current bool) string {
	t.Helper()
	path := "testdata/mysql_wap_user_write_ddl.txt"
	if current {
		path = "testdata/admin_site_settings_runtime_user_ddl.txt"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ddl := string(data)
	if !current {
		ddl = strings.TrimSpace(ddl)
	}
	if !adminSiteSettingsDDLProven(ddl) {
		t.Fatal("existing full DDL test witness is not admitted")
	}
	return ddl
}

func expectNativeAdminUserDDLWitness(mock sqlmock.Sqlmock, ddl string) {
	mock.ExpectQuery("^" + regexp.QuoteMeta(nativeAdminUserDDLWitnessSQL) + "$").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", ddl)).RowsWillBeClosed()
}

func TestNativeAdminUserDDLWitnessCapturesBothApprovedCompleteLayouts(t *testing.T) {
	for _, current := range []bool{false, true} {
		name := "original"
		if current {
			name = "current"
		}
		t.Run(name, func(t *testing.T) {
			pool, mock := nativeAdminUserDDLWitnessMock(t)
			ddl := nativeAdminUserDDLWitnessFixture(t, current)
			expectNativeAdminDirectBinding(mock)
			expectNativeAdminUserDDLWitness(mock, ddl)
			expectNativeAdminDirectBinding(mock)
			schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool)
			if err != nil || schema.UserDDL != ddl || len(nativeDefaultsSchemaColumns(schema.UserDDL)) < 2 {
				t.Fatal("full raw live-response DDL changed or missing", schema, err)
			}
			if pool.CommandDB != nil {
				t.Fatal("capture required a fake command pool")
			}
		})
	}
}

func TestNativeAdminUserDDLWitnessInvalidPoolStopsBeforeSQL(t *testing.T) {
	for _, scenario := range []string{"context", "read", "timeout_zero", "timeout_negative", "binding_server", "binding_schema", "binding_actor", "binding_whitespace"} {
		t.Run(scenario, func(t *testing.T) {
			pool, mock := nativeAdminUserDDLWitnessMock(t)
			_ = mock
			ctx := context.Background()
			switch scenario {
			case "context":
				ctx = nil
			case "read":
				pool.ReadDB = nil
			case "timeout_zero":
				pool.Timeout = 0
			case "timeout_negative":
				pool.Timeout = -time.Second
			case "binding_server":
				pool.Binding.ServerUUID = ""
			case "binding_schema":
				pool.Binding.Schema = ""
			case "binding_actor":
				pool.Binding.Actor = ""
			case "binding_whitespace":
				pool.Binding.Actor = " actor "
			}
			schema, err := CaptureNativeAdminUserBulkLockSchema(ctx, pool)
			if !errors.Is(err, ErrNativeAdminDirectPool) || schema != (NativeAdminUserBulkLockSchema{}) {
				t.Fatal("unbound read reached SQL/published witness", scenario, schema, err)
			}
		})
	}
}

func TestNativeAdminUserDDLWitnessRejectsProjectionMissingAndAmbiguousRows(t *testing.T) {
	for _, scenario := range []string{"projection", "missing", "duplicate", "wrong_table", "null_table", "null_ddl", "temporary", "utf8", "empty"} {
		t.Run(scenario, func(t *testing.T) {
			pool, mock := nativeAdminUserDDLWitnessMock(t)
			ddl := nativeAdminUserDDLWitnessFixture(t, false)
			expectNativeAdminDirectBinding(mock)
			columns := []string{"Table", "Create Table"}
			if scenario == "projection" {
				columns[1] = "inferred columns"
			}
			var table, value driver.Value = "user", ddl
			switch scenario {
			case "wrong_table":
				table = "other"
			case "null_table":
				table = nil
			case "null_ddl":
				value = nil
			case "temporary":
				value = strings.Replace(ddl, "CREATE TABLE `user` (", "CREATE TEMPORARY TABLE `user` (", 1)
			case "utf8":
				value = string([]byte{0xff})
			case "empty":
				value = ""
			}
			rows := sqlmock.NewRows(columns)
			if scenario != "missing" {
				rows.AddRow(table, value)
			}
			if scenario == "duplicate" {
				rows.AddRow("user", ddl)
			}
			mock.ExpectQuery("^" + regexp.QuoteMeta(nativeAdminUserDDLWitnessSQL) + "$").WillReturnRows(rows).RowsWillBeClosed()
			schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool)
			if err == nil || schema != (NativeAdminUserBulkLockSchema{}) {
				t.Fatal("ambiguous/projected DDL admitted", scenario, schema, err)
			}
		})
	}
}

func TestNativeAdminUserDDLWitnessRejectsCompleteSchemaDrift(t *testing.T) {
	ddl := nativeAdminUserDDLWitnessFixture(t, true)
	cases := []struct{ name, old, new string }{
		{"nickname", "`nickname` varchar(16)", "`nickname` varchar(50)"},
		{"username", "`username` varchar(50)", "`username` varchar(51)"},
		{"type", "`userid` bigint", "`userid` bigint unsigned"},
		{"row_format", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPRESSED"},
		{"collation", "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool, mock := nativeAdminUserDDLWitnessMock(t)
			changed := strings.Replace(ddl, c.old, c.new, 1)
			if changed == ddl {
				t.Fatal("test drift did not edit actual witness", c.name)
			}
			expectNativeAdminDirectBinding(mock)
			expectNativeAdminUserDDLWitness(mock, changed)
			schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool)
			if !errors.Is(err, ErrNativeAdminUserDDLWitness) || schema != (NativeAdminUserBulkLockSchema{}) {
				t.Fatal("unrelated complete DDL drift qualified", c.name, schema, err)
			}
		})
	}
	pool, mock := nativeAdminUserDDLWitnessMock(t)
	expectNativeAdminDirectBinding(mock)
	expectNativeAdminUserDDLWitness(mock, "CREATE TABLE `user` (`userid` bigint,`siteid` bigint,`LockUser` int,`managerlvl` varchar(2)) ENGINE=InnoDB")
	if schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool); err == nil || schema != (NativeAdminUserBulkLockSchema{}) {
		t.Fatal("minimal field sketch became complete witness", schema, err)
	}
}

func TestNativeAdminUserDDLWitnessPreservesActualAllocatorAndExactBytes(t *testing.T) {
	ddl := nativeAdminUserDDLWitnessFixture(t, true)
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	changed := userVisitWriteAutoIncrement.ReplaceAllString(lines[last], "AUTO_INCREMENT=123456789")
	if changed == lines[last] {
		t.Fatal("current fixture lacks admitted allocator")
	}
	lines[last] = changed
	observed := strings.Join(lines, "\n")
	pool, mock := nativeAdminUserDDLWitnessMock(t)
	expectNativeAdminDirectBinding(mock)
	expectNativeAdminUserDDLWitness(mock, observed)
	expectNativeAdminDirectBinding(mock)
	schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool)
	if err != nil || schema.UserDDL != observed || !nativeAdminUserBulkDDLMatches(ddl, schema.UserDDL) {
		t.Fatal("captured bytes normalized/invented or allocator guard changed", schema, err)
	}
}

func TestNativeAdminUserDDLWitnessBindingFailureBeforeOrAfterReadPublishesNothing(t *testing.T) {
	for _, after := range []bool{false, true} {
		name := "before"
		if after {
			name = "after"
		}
		t.Run(name, func(t *testing.T) {
			pool, mock := nativeAdminUserDDLWitnessMock(t)
			if after {
				expectNativeAdminDirectBinding(mock)
				expectNativeAdminUserDDLWitness(mock, nativeAdminUserDDLWitnessFixture(t, true))
			}
			cause := errors.New("live binding changed")
			mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(cause)
			schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool)
			if !errors.Is(err, cause) || schema != (NativeAdminUserBulkLockSchema{}) {
				t.Fatal("binding failure leaked captured DDL", schema, err)
			}
		})
	}
}

func TestNativeAdminUserDDLWitnessReadAndExplicitCloseErrorsAreRetained(t *testing.T) {
	for _, scenario := range []string{"query", "row", "early_close"} {
		t.Run(scenario, func(t *testing.T) {
			pool, mock := nativeAdminUserDDLWitnessMock(t)
			expectNativeAdminDirectBinding(mock)
			cause := errors.New("observed " + scenario + " failure")
			e := mock.ExpectQuery("^" + regexp.QuoteMeta(nativeAdminUserDDLWitnessSQL) + "$")
			if scenario == "query" {
				e.WillReturnError(cause)
			} else {
				columns := []string{"Table", "Create Table"}
				if scenario == "early_close" {
					columns[0] = "wrong"
				}
				rows := sqlmock.NewRows(columns).AddRow("user", nativeAdminUserDDLWitnessFixture(t, true))
				if scenario == "row" {
					rows.RowError(0, cause)
				} else {
					rows.CloseError(cause)
				}
				e.WillReturnRows(rows).RowsWillBeClosed()
			}
			schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool)
			if !errors.Is(err, cause) || schema != (NativeAdminUserBulkLockSchema{}) {
				t.Fatal("read/close cause or failure zero-output lost", schema, err)
			}
		})
	}
}

func TestNativeAdminUserDDLWitnessLeaseCleanupCannotPublishFailedWitness(t *testing.T) {
	closeErr, contextErr, readErr := errors.New("owned lease close"), context.DeadlineExceeded, errors.New("read failed")
	for _, scenario := range []string{"success", "close", "context", "existing", "joined"} {
		out := NativeAdminUserBulkLockSchema{UserDDL: "captured full DDL"}
		var err, closeFailure, contextFailure error
		switch scenario {
		case "close":
			closeFailure = closeErr
		case "context":
			contextFailure = contextErr
		case "existing":
			err = readErr
		case "joined":
			err, closeFailure, contextFailure = readErr, closeErr, contextErr
		}
		nativeAdminUserDDLWitnessCleanup(&out, &err, closeFailure, contextFailure)
		if scenario == "success" {
			if err != nil || out.UserDDL == "" {
				t.Fatal("clean lease discarded valid witness")
			}
			continue
		}
		if err == nil || out != (NativeAdminUserBulkLockSchema{}) {
			t.Fatal("failed lease retained usable witness", scenario, out, err)
		}
		for _, cause := range []error{readErr, closeFailure, contextFailure} {
			if cause != nil && (scenario == "joined" || cause != readErr) && !errors.Is(err, cause) {
				t.Fatal("cleanup cause dropped", scenario, err)
			}
		}
		if scenario == "existing" && !errors.Is(err, readErr) {
			t.Fatal("existing failure lost", err)
		}
	}
}

func TestNativeAdminUserDDLWitnessCancelledReadIsNotAFallback(t *testing.T) {
	pool, mock := nativeAdminUserDDLWitnessMock(t)
	pool.Timeout = 250 * time.Millisecond
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery("^" + regexp.QuoteMeta(nativeAdminUserDDLWitnessSQL) + "$").WillDelayFor(time.Second).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", nativeAdminUserDDLWitnessFixture(t, true)))
	schema, err := CaptureNativeAdminUserBulkLockSchema(context.Background(), pool)
	if err == nil || schema != (NativeAdminUserBulkLockSchema{}) {
		t.Fatal("timeout became cached/fixture witness", schema, err)
	}
}
