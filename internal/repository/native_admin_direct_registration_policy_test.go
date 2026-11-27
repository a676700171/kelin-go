package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

// NOTRUN. Opening a lazy production connector does not Connect or Ping.
func nativeRegistrationQualifiedCommand(t *testing.T) *sql.DB {
	t.Helper()
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "native_policy_unit", Username: "unit", PasswordEnv: "KELIN_NATIVE_POLICY_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	db, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func nativeRegistrationDirectReadFixture(t *testing.T) (*NativeAdminDirectRegistrationPolicyRepository, sqlmock.Sqlmock) {
	t.Helper()
	read, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = read.Close()
	})
	command := nativeRegistrationQualifiedCommand(t)
	// Read tests cannot silently switch to a command or provider connection.
	if err := command.Close(); err != nil {
		t.Fatal(err)
	}
	repository, err := NewNativeAdminDirectRegistrationPolicyRepository(NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()})
	if err != nil {
		t.Fatal(err)
	}
	return repository, mock
}

func expectNativeRegistrationRuntimeSchema(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	data, err := os.ReadFile("testdata/native_admin_registration_policy_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(smsRegSessionQuery)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 67108864, 1, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_sms_reg`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_sms_reg", strings.TrimSuffix(string(data), "\n")))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT INSERT, UPDATE, TRIGGER ON `kelin`.`wap_sms_reg` TO `unit`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_sms_reg'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func expectNativeRegistrationDirectGuard(t *testing.T, mock sqlmock.Sqlmock, foreign int64) {
	t.Helper()
	expectNativeAdminDirectBinding(mock)
	expectNativeRegistrationRuntimeSchema(t, mock)
	mock.ExpectQuery(regexp.QuoteMeta(nativeRegistrationPolicyForeignKeySQL)).WillReturnRows(sqlmock.NewRows([]string{"foreign"}).AddRow(foreign))
}

func TestNativeAdminDirectRegistrationPolicyConstructorRejectsFabricatedCapability(t *testing.T) {
	read, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	command := nativeRegistrationQualifiedCommand(t)
	valid := NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
	for _, kind := range []string{"nil-read", "nil-command", "shared-pool", "unqualified", "timeout", "binding"} {
		t.Run(kind, func(t *testing.T) {
			pool := valid
			switch kind {
			case "nil-read":
				pool.ReadDB = nil
			case "nil-command":
				pool.CommandDB = nil
			case "shared-pool":
				pool.ReadDB = command
			case "unqualified":
				pool.CommandDB = read
			case "timeout":
				pool.Timeout = 0
			case "binding":
				pool.Binding.Schema = " wrong"
			}
			if repository, err := NewNativeAdminDirectRegistrationPolicyRepository(pool); repository != nil || !errors.Is(err, ErrNativeAdminDirectPool) {
				t.Fatal("fabricated direct capability admitted", repository, err)
			}
		})
	}
}

func TestNativeAdminDirectRegistrationPolicyReadUsesReadLeaseAndRechecksBinding(t *testing.T) {
	repository, mock := nativeRegistrationDirectReadFixture(t)
	expectNativeAdminDirectBinding(mock)
	expectNativeRegistrationDirectGuard(t, mock, 0)
	old := nativeRegistrationPolicyTestRecord()
	old.IsClose, old.Remark, old.FirstName, old.HangBiaoShi = 5, sql.NullString{}, sql.NullString{}, sql.NullInt64{}
	expectNativeRegistrationPolicyRead(mock, old)
	expectNativeRegistrationDirectGuard(t, mock, 0)
	policy, err := repository.Read(context.Background(), 1000)
	if err != nil || policy != nativeRegistrationPolicyView(1000, &old) || !policy.RemarkIsNull {
		t.Fatal(policy, err)
	}
}

func TestNativeAdminDirectRegistrationPolicyForeignKeysAndBindingDriftHideRead(t *testing.T) {
	for _, kind := range []string{"incoming-or-outgoing-fk", "post-read-fk", "post-read-binding"} {
		t.Run(kind, func(t *testing.T) {
			repository, mock := nativeRegistrationDirectReadFixture(t)
			expectNativeAdminDirectBinding(mock)
			if kind == "incoming-or-outgoing-fk" {
				expectNativeRegistrationDirectGuard(t, mock, 1)
			} else {
				expectNativeRegistrationDirectGuard(t, mock, 0)
				expectNativeRegistrationPolicyRead(mock, nativeRegistrationPolicyTestRecord())
				if kind == "post-read-fk" {
					expectNativeRegistrationDirectGuard(t, mock, 1)
				} else {
					profile := nativeAdminDirectTestProfile()
					profile[0] = "different-server"
					mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(profile...))
				}
			}
			policy, err := repository.Read(context.Background(), 1000)
			if err == nil || policy != (NativeAdminRegistrationPolicy{}) {
				t.Fatal("unproved read was exposed", policy, err)
			}
		})
	}
	if !strings.Contains(nativeRegistrationPolicyForeignKeySQL, "UNIQUE_CONSTRAINT_SCHEMA=DATABASE()") || !strings.Contains(nativeRegistrationPolicyForeignKeySQL, "CONSTRAINT_SCHEMA=DATABASE()") {
		t.Fatal("guard does not cover incoming and outgoing dependencies")
	}
}

func TestNativeAdminDirectRegistrationPolicyInvalidBeforeAnyLease(t *testing.T) {
	repository := NativeAdminDirectRegistrationPolicyRepository{}
	if _, err := repository.Read(context.Background(), 0); !errors.Is(err, ErrNativeAdminRegistrationPolicyInvalid) {
		t.Fatal(err)
	}
	input := nativeRegistrationPolicyTestInput(nil)
	input.Mode = 6
	result, err := repository.Save(context.Background(), 1000, input)
	if !errors.Is(err, ErrNativeAdminRegistrationPolicyInvalid) || result.WriteAttempted || result.State != NativeAdminRegistrationPolicyNotWritten {
		t.Fatal(result, err)
	}
	input.Mode = 5
	result, err = repository.Save(context.Background(), 1000, input)
	if !errors.Is(err, ErrNativeAdminDirectPool) || result.WriteAttempted || result.State != NativeAdminRegistrationPolicyNotWritten {
		t.Fatal(result, err)
	}
}

// Exercise the exact shared save core with a controlled same-lease guard.
// This is not a claim that sqlmock has production matched-row capability.
func TestNativeAdminDirectRegistrationPolicyGuardOrderAndUnknownAfterWrite(t *testing.T) {
	for _, kind := range []string{"pre-write", "post-write", "unchanged"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var lease *sql.Conn
			var packet int64
			open := func(ctx context.Context, required int64) (*sql.Conn, context.Context, context.CancelFunc, error) {
				packet = required
				lease, err = db.Conn(ctx)
				return lease, ctx, func() {}, err
			}
			calls := 0
			failure := errors.New("controlled schema drift")
			guard := func(ctx context.Context, conn *sql.Conn, required int64) error {
				calls++
				if conn != lease || required != packet || ctx == nil {
					t.Fatal("guard switched lease, packet or context")
				}
				if kind == "pre-write" || kind == "unchanged" || calls == 2 {
					return failure
				}
				return nil
			}
			old := nativeRegistrationPolicyTestRecord()
			input := nativeRegistrationPolicyTestInput(&old)
			if kind == "unchanged" {
				input.Mode, input.Remark = old.IsClose, old.Remark.String
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
			expectNativeRegistrationPolicyRead(mock, old)
			if kind == "post-write" {
				mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
				fresh := old
				fresh.IsClose, fresh.Remark = input.Mode, sql.NullString{String: input.Remark, Valid: true}
				expectNativeRegistrationPolicyRead(mock, fresh)
			}
			expectNativeRegistrationPolicyRelease(mock)
			result, err := saveNativeAdminRegistrationPolicy(context.Background(), 1000, input, open, guard)
			if !errors.Is(err, failure) || result.WriteAttempted != (kind == "post-write") {
				t.Fatal(result, err, calls)
			}
			if kind == "post-write" {
				if calls != 2 || result.State != NativeAdminRegistrationPolicyUnconfirmed || !errors.Is(err, ErrNativeAdminRegistrationPolicyUnconfirmed) {
					t.Fatal("post-write drift claimed success", result, err, calls)
				}
			} else if calls != 1 || result.State != NativeAdminRegistrationPolicyNotWritten {
				t.Fatal("pre-write guard allowed an effect", result, err, calls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminDirectRegistrationPolicyNULLToEmptyPreservesOtherFields(t *testing.T) {
	mock, open, guard, calls := nativeRegistrationGuardedCoreFixture(t)
	old := nativeRegistrationPolicyTestRecord()
	old.IsClose = 5
	old.Remark, old.FirstName, old.HangBiaoShi = sql.NullString{}, sql.NullString{}, sql.NullInt64{}
	input := nativeRegistrationPolicyTestInput(&old)
	input.Mode, input.Remark = old.IsClose, ""
	expectNativeRegistrationDirectGuard(t, mock, 0)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
	expectNativeRegistrationPolicyRead(mock, old)
	expectNativeRegistrationDirectGuard(t, mock, 0)
	mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
	fresh := old
	fresh.Remark = sql.NullString{Valid: true}
	expectNativeRegistrationPolicyRead(mock, fresh)
	expectNativeRegistrationDirectGuard(t, mock, 0)
	expectNativeRegistrationPolicyRelease(mock)
	result, err := saveNativeAdminRegistrationPolicy(context.Background(), 1000, input, open, guard)
	if err != nil || !result.WriteAttempted || result.State != NativeAdminRegistrationPolicySaved || result.Policy.RemarkIsNull || *calls != 3 {
		t.Fatal("NULL/empty conflated or unrelated NULLs changed", result, err)
	}
}

func TestNativeAdminDirectRegistrationPolicyRuntimeDDLRejectsEveryColumnDrift(t *testing.T) {
	data, err := os.ReadFile("testdata/native_admin_registration_policy_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSuffix(string(data), "\n")
	if !nativeDirectRegistrationPolicyDDLProven(strings.ReplaceAll(ddl, "\n", "\r\n")) {
		t.Fatal("same runtime DDL CRLF not admitted")
	}
	for _, change := range [][2]string{
		{"`myorder` varchar(50)", "`myorder` varchar(51)"},
		{"`myorderid` bigint NOT NULL", "`myorderid` bigint DEFAULT NULL"},
		{"`checkCode` varchar(20)", "`checkCode` varchar(21)"},
		{"`isClose` int NOT NULL DEFAULT '0'", "`isClose` int NOT NULL DEFAULT '5'"},
		{"`remark` varchar(200)", "`remark` varchar(201)"},
		{"`firstName` varchar(10)", "`firstName` varchar(11)"},
		{"`HangBiaoShi` int DEFAULT NULL", "`HangBiaoShi` int NOT NULL DEFAULT '0'"},
	} {
		mutated := strings.Replace(ddl, change[0], change[1], 1)
		if mutated == ddl || nativeDirectRegistrationPolicyDDLProven(mutated) {
			t.Fatal("complete witnessed DDL boundary relaxed", change[0])
		}
	}
	var _ driver.Result = nativeRegistrationPolicyIdentityError{}
}
