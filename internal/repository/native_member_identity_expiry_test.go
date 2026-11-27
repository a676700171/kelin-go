package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const nativeIdentityExpiryTestReadSQL = "SELECT `siteid`,`userid`,`SessionTimeout`,CAST(`endTime` AS CHAR) AS `end_time` FROM `user` WHERE `siteid`=? AND `userid`=?"
const nativeIdentityExpiryTestClearSQL = "UPDATE `user` SET `SessionTimeout`=0,`endTime`=NULL WHERE `siteid`=? AND `userid`=? AND `SessionTimeout`=? AND `endTime` <=> ?"

type nativeIdentityExpiryTestStore struct {
	record auth.NativeMemberIdentityRecord
}

func (s nativeIdentityExpiryTestStore) LoadNativeMemberIdentity(context.Context, int64, int64) (*auth.NativeMemberIdentityRecord, error) {
	return &s.record, nil
}

func nativeIdentityExpiryTestPlan(t *testing.T) auth.NativeMemberIdentityExpiryPlan {
	t.Helper()
	record := auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1003, Password: legacy.TextFromString("fixture-password"),
		ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("0123456789ABCDEF")}
	token, err := legacy.EncodeSIDPayload("1000_5000_1003_0_0123456789ABCDEF")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeIdentityExpiryTestStore{record}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatalf("fixture real verifier failed: %v", err)
	}
	end, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 14, 12, 34, 56, 123000000, legacy.Shanghai()), 2)
	if err != nil {
		t.Fatal(err)
	}
	now := legacy.CLRDateTimeValue{Ticks: end.Ticks + 864000000000}
	plan, err := auth.PlanNativeMemberIdentityExpiry(auth.NativeMemberIdentityExpiryInput{Member: identity.Member,
		Expected: auth.NativeMemberIdentityExpirySnapshot{SiteID: 1000, UserID: 1003, SessionTimeout: 7, EndTime: &end}}, &now)
	if err != nil || !plan.RequiresClear {
		t.Fatalf("fixture pure plan failed: %v", err)
	}
	return plan
}

func nativeIdentityExpiryTestDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		if n := db.Stats().InUse; n != 0 {
			t.Errorf("native expiry lease remains in use: %d", n)
		}
		_ = db.Close()
	})
	return db, mock
}

func nativeIdentityExpiryTestDDL(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "admin_site_settings_runtime_user_ddl.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
}

func nativeIdentityExpiryTestReadGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery("SELECT @@session.character_set_client,@@session.character_set_connection,@@session.character_set_results").
		WillReturnRows(sqlmock.NewRows([]string{"client", "connection", "results"}).AddRow("utf8mb4", "utf8mb4", "utf8mb4"))
	mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", nativeIdentityExpiryTestDDL(t)))
}

func nativeIdentityExpiryTestWriteGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", nativeIdentityExpiryTestDDL(t)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT, UPDATE, TRIGGER ON `owned`.`user` TO `fixture`@`localhost`"))
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(nativeLogoutUniqueUserSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
}

func nativeIdentityExpiryTestOpen(t *testing.T) (*nativeMemberIdentityExpiryOperation, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := nativeIdentityExpiryTestDB(t)
	nativeIdentityExpiryTestReadGuard(t, mock)
	mock.ExpectQuery("SELECT @@session.autocommit,DATABASE(),CURRENT_ROLE()").
		WillReturnRows(sqlmock.NewRows([]string{"auto", "catalog", "role"}).AddRow(1, "owned", "NONE"))
	nativeIdentityExpiryTestWriteGuard(t, mock)
	op, err := (NativeMemberIdentityExpiryRepository{DB: db}).OpenIdentityExpiry(context.Background(), nativeIdentityExpiryTestPlan(t))
	if err != nil {
		t.Fatal(err)
	}
	o := op.(*nativeMemberIdentityExpiryOperation)
	t.Cleanup(func() { _ = o.Close() })
	return o, mock
}

func nativeIdentityExpiryTestRows(timeout, end any) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "end_time"}).AddRow(1000, 1003, timeout, end)
}

func nativeIdentityExpiryTestReadBefore(t *testing.T, o *nativeMemberIdentityExpiryOperation, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery(nativeIdentityExpiryTestReadSQL).WithArgs(int64(1000), int64(1003)).
		WillReturnRows(nativeIdentityExpiryTestRows(7, "2026-11-14 12:34:56.123")).RowsWillBeClosed()
	snapshot, err := o.ReadBefore(context.Background())
	if err != nil || !nativeIdentityExpiryEqual(snapshot, o.expected) {
		t.Fatalf("read-before failed: %+v %v", snapshot, err)
	}
}

func TestNativeMemberIdentityExpiryRepositoryOrderedCAS(t *testing.T) {
	o, mock := nativeIdentityExpiryTestOpen(t)
	nativeIdentityExpiryTestReadBefore(t, o, mock)
	mock.ExpectExec(nativeIdentityExpiryTestClearSQL).WithArgs(int64(1000), int64(1003), int64(7), "2026-11-14 12:34:56.123").
		WillReturnResult(sqlmock.NewResult(0, 1))
	receipt, err := o.ClearIdentity(context.Background())
	if err != nil || receipt.Stage != auth.NativeMemberIdentityExpiryClear || !receipt.Write || !receipt.Attempted || !receipt.Confirmed || receipt.Affected != 1 || receipt.Snapshot != nil {
		t.Fatalf("CAS receipt failed: %+v %v", receipt, err)
	}
	mock.ExpectQuery(nativeIdentityExpiryTestReadSQL).WithArgs(int64(1000), int64(1003)).
		WillReturnRows(nativeIdentityExpiryTestRows(0, nil)).RowsWillBeClosed()
	after, err := o.ReadAfter(context.Background())
	if err != nil || after.SiteID != 1000 || after.UserID != 1003 || after.SessionTimeout != 0 || after.EndTime != nil {
		t.Fatalf("read-after did not prove real NULL: %+v %v", after, err)
	}
	if err := o.Close(); err != nil || o.Close() != nil {
		t.Fatalf("idempotent close failed: %v", err)
	}
}

func TestNativeMemberIdentityExpiryRepositoryInputAndPlanBoundaries(t *testing.T) {
	db, _ := nativeIdentityExpiryTestDB(t)
	for _, name := range []string{"missing-db", "negative-timeout", "nil-context", "nil-member", "wrong-site", "wrong-user", "unlimited", "not-clear", "unevaluated", "positive-days", "null-end", "minvalue-end", "invalid-kind", "sub-millisecond"} {
		t.Run(name, func(t *testing.T) {
			plan := nativeIdentityExpiryTestPlan(t)
			r, ctx := NativeMemberIdentityExpiryRepository{DB: db}, context.Background()
			switch name {
			case "missing-db":
				r.DB = nil
			case "negative-timeout":
				r.Timeout = -time.Second
			case "nil-context":
				ctx = nil
			case "nil-member":
				plan.Input.Member = nil
			case "wrong-site":
				plan.Input.Expected.SiteID = 2000
			case "wrong-user":
				plan.Input.Expected.UserID = 2003
			case "unlimited":
				plan.Unlimited = true
			case "not-clear":
				plan.RequiresClear = false
			case "unevaluated":
				plan.DaysEvaluated = false
			case "positive-days":
				plan.RoundedDays = 1
			case "null-end":
				plan.Input.Expected.EndTime = nil
			case "minvalue-end":
				plan.Input.Expected.EndTime = &legacy.CLRDateTimeValue{}
			case "invalid-kind":
				plan.Input.Expected.EndTime.Kind = 3
			case "sub-millisecond":
				plan.Input.Expected.EndTime.Ticks++
			}
			if op, err := r.OpenIdentityExpiry(ctx, plan); op != nil || err == nil {
				t.Fatal("unconfirmed plan reached SQL")
			}
		})
	}
}

func TestNativeMemberIdentityExpiryRepositoryGuardStopsBeforeWrites(t *testing.T) {
	for _, name := range []string{"charset", "read-ddl", "no-autocommit", "missing-catalog", "active-role", "session-query", "write-ddl", "no-trigger-visibility", "trigger", "nonunique"} {
		t.Run(name, func(t *testing.T) {
			db, mock := nativeIdentityExpiryTestDB(t)
			charset := "utf8mb4"
			if name == "charset" {
				charset = "latin1"
			}
			mock.ExpectQuery("SELECT @@session.character_set_client,@@session.character_set_connection,@@session.character_set_results").
				WillReturnRows(sqlmock.NewRows([]string{"client", "connection", "results"}).AddRow(charset, charset, charset))
			if name != "charset" {
				ddl := nativeIdentityExpiryTestDDL(t)
				if name == "read-ddl" {
					ddl += "\nchanged"
				}
				mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", ddl))
			}
			if name != "charset" && name != "read-ddl" {
				q := mock.ExpectQuery("SELECT @@session.autocommit,DATABASE(),CURRENT_ROLE()")
				auto, catalog, role := 1, "owned", "NONE"
				switch name {
				case "no-autocommit":
					auto = 0
				case "missing-catalog":
					catalog = ""
				case "active-role":
					role = "fixture-role"
				}
				if name == "session-query" {
					q.WillReturnError(errors.New("session witness unavailable"))
				} else {
					q.WillReturnRows(sqlmock.NewRows([]string{"auto", "catalog", "role"}).AddRow(auto, catalog, role))
				}
			}
			if name == "write-ddl" || name == "no-trigger-visibility" || name == "trigger" || name == "nonunique" {
				ddl := nativeIdentityExpiryTestDDL(t)
				if name == "write-ddl" {
					ddl += "\nchanged"
				}
				mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", ddl))
				if name != "write-ddl" {
					grants := "GRANT SELECT, UPDATE, TRIGGER ON `owned`.`user` TO `fixture`@`localhost`"
					if name == "no-trigger-visibility" {
						grants = "GRANT SELECT, UPDATE ON `owned`.`user` TO `fixture`@`localhost`"
					}
					mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grants))
				}
				if name == "trigger" || name == "nonunique" {
					n := 0
					if name == "trigger" {
						n = 1
					}
					mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'").
						WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(n))
				}
				if name == "nonunique" {
					mock.ExpectQuery(nativeLogoutUniqueUserSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				}
			}
			if op, err := (NativeMemberIdentityExpiryRepository{DB: db}).OpenIdentityExpiry(context.Background(), nativeIdentityExpiryTestPlan(t)); op != nil || err == nil {
				t.Fatal("missing connection/schema/actor witness admitted operation")
			}
		})
	}
}

func TestNativeMemberIdentityExpiryRepositoryReadBeforeConflicts(t *testing.T) {
	marker := errors.New("read dependency failed")
	for _, name := range []string{"missing", "duplicate", "projection", "wrong-site", "wrong-user", "null-site", "null-user", "null-timeout", "bad-timeout", "renewed-timeout", "renewed-end", "null-end", "minvalue-end", "invalid-date", "zero-date", "query", "tail", "close"} {
		t.Run(name, func(t *testing.T) {
			o, mock := nativeIdentityExpiryTestOpen(t)
			q := mock.ExpectQuery(nativeIdentityExpiryTestReadSQL).WithArgs(int64(1000), int64(1003))
			rows := nativeIdentityExpiryTestRows(7, "2026-11-14 12:34:56.123")
			switch name {
			case "missing":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "end_time"})
			case "duplicate":
				rows.AddRow(1000, 1003, 7, "2026-11-14 12:34:56.123")
			case "projection":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "wrong"}).AddRow(1000, 1003, 7, nil)
			case "wrong-site":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "end_time"}).AddRow(2000, 1003, 7, "2026-11-14 12:34:56.123")
			case "wrong-user":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "end_time"}).AddRow(1000, 2003, 7, "2026-11-14 12:34:56.123")
			case "null-site":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "end_time"}).AddRow(nil, 1003, 7, "2026-11-14 12:34:56.123")
			case "null-user":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "end_time"}).AddRow(1000, nil, 7, "2026-11-14 12:34:56.123")
			case "null-timeout":
				rows = nativeIdentityExpiryTestRows(nil, "2026-11-14 12:34:56.123")
			case "bad-timeout":
				rows = nativeIdentityExpiryTestRows("not-a-number", "2026-11-14 12:34:56.123")
			case "renewed-timeout":
				rows = nativeIdentityExpiryTestRows(9, "2026-11-14 12:34:56.123")
			case "renewed-end":
				rows = nativeIdentityExpiryTestRows(7, "2027-11-14 12:34:56.123")
			case "null-end":
				rows = nativeIdentityExpiryTestRows(7, nil)
			case "minvalue-end":
				rows = nativeIdentityExpiryTestRows(7, "0001-01-01 00:00:00.000")
			case "invalid-date":
				rows = nativeIdentityExpiryTestRows(7, "not-a-date")
			case "zero-date":
				rows = nativeIdentityExpiryTestRows(7, "0000-00-00 00:00:00.000")
			case "query":
				q.WillReturnError(marker)
			case "tail":
				rows.AddRow(1000, 1003, 7, "2026-11-14 12:34:56.123").RowError(1, marker)
			case "close":
				rows.CloseError(marker)
			}
			if name != "query" {
				q.WillReturnRows(rows).RowsWillBeClosed()
			}
			if _, err := o.ReadBefore(context.Background()); err == nil {
				t.Fatal("unconfirmed before snapshot was accepted")
			}
			if receipt, err := o.ClearIdentity(context.Background()); err == nil || receipt.Attempted {
				t.Fatal("before-read failure allowed an UPDATE")
			}
		})
	}
}

func TestNativeMemberIdentityExpiryRepositoryCASFailureNeverRetries(t *testing.T) {
	marker := errors.New("CAS dependency failed")
	for _, name := range []string{"renewal-no-match", "ambiguous-match", "exec-error", "rows-affected-error"} {
		t.Run(name, func(t *testing.T) {
			o, mock := nativeIdentityExpiryTestOpen(t)
			nativeIdentityExpiryTestReadBefore(t, o, mock)
			q := mock.ExpectExec(nativeIdentityExpiryTestClearSQL).WithArgs(int64(1000), int64(1003), int64(7), "2026-11-14 12:34:56.123")
			switch name {
			case "renewal-no-match":
				q.WillReturnResult(sqlmock.NewResult(0, 0))
			case "ambiguous-match":
				q.WillReturnResult(sqlmock.NewResult(0, 2))
			case "exec-error":
				q.WillReturnError(marker)
			case "rows-affected-error":
				q.WillReturnResult(sqlmock.NewErrorResult(marker))
			}
			receipt, err := o.ClearIdentity(context.Background())
			if err == nil || !receipt.Attempted || !receipt.Write || receipt.Confirmed {
				t.Fatalf("uncertain write was treated as success: %+v %v", receipt, err)
			}
			if retried, err := o.ClearIdentity(context.Background()); err == nil || retried.Attempted {
				t.Fatal("uncertain CAS was retried")
			}
			if _, err := o.ReadAfter(context.Background()); err == nil {
				t.Fatal("failed CAS unlocked a confirmed read-after")
			}
		})
	}
}

func TestNativeMemberIdentityExpiryRepositoryReadAfterMustBeNull(t *testing.T) {
	for _, name := range []string{"not-cleared-timeout", "minvalue-not-null", "renewed", "missing", "query-error"} {
		t.Run(name, func(t *testing.T) {
			o, mock := nativeIdentityExpiryTestOpen(t)
			nativeIdentityExpiryTestReadBefore(t, o, mock)
			mock.ExpectExec(nativeIdentityExpiryTestClearSQL).WithArgs(int64(1000), int64(1003), int64(7), "2026-11-14 12:34:56.123").WillReturnResult(sqlmock.NewResult(0, 1))
			if _, err := o.ClearIdentity(context.Background()); err != nil {
				t.Fatal(err)
			}
			q := mock.ExpectQuery(nativeIdentityExpiryTestReadSQL).WithArgs(int64(1000), int64(1003))
			rows := nativeIdentityExpiryTestRows(0, nil)
			switch name {
			case "not-cleared-timeout":
				rows = nativeIdentityExpiryTestRows(7, nil)
			case "minvalue-not-null":
				rows = nativeIdentityExpiryTestRows(0, "0001-01-01 00:00:00.000")
			case "renewed":
				rows = nativeIdentityExpiryTestRows(7, "2027-11-14 12:34:56.123")
			case "missing":
				rows = sqlmock.NewRows([]string{"siteid", "userid", "SessionTimeout", "end_time"})
			case "query-error":
				q.WillReturnError(errors.New("readback unavailable"))
			}
			if name != "query-error" {
				q.WillReturnRows(rows).RowsWillBeClosed()
			}
			if _, err := o.ReadAfter(context.Background()); err == nil {
				t.Fatal("wrong read-after reported complete")
			}
			if _, err := o.ReadAfter(context.Background()); err == nil {
				t.Fatal("read-after failure retried the phase")
			}
		})
	}
}

func TestNativeMemberIdentityExpiryRepositoryCancellationAndPhaseOrder(t *testing.T) {
	o, mock := nativeIdentityExpiryTestOpen(t)
	if receipt, err := o.ClearIdentity(context.Background()); err == nil || receipt.Attempted {
		t.Fatal("UPDATE before read-before")
	}
	if _, err := o.ReadAfter(context.Background()); err == nil {
		t.Fatal("read-after before UPDATE")
	}
	nativeIdentityExpiryTestReadBefore(t, o, mock)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if receipt, err := o.ClearIdentity(ctx); !errors.Is(err, context.Canceled) || receipt.Attempted {
		t.Fatal("cancelled phase executed a write")
	}
	if receipt, err := o.ClearIdentity(context.Background()); err == nil || receipt.Attempted {
		t.Fatal("cancelled consumed phase was retried")
	}
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := o.ReadBefore(context.Background()); err == nil {
		t.Fatal("closed operation reused its lease")
	}
	db, _ := nativeIdentityExpiryTestDB(t)
	if op, err := (NativeMemberIdentityExpiryRepository{DB: db}).OpenIdentityExpiry(ctx, nativeIdentityExpiryTestPlan(t)); op != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled open reached SQL")
	}
}

func TestNativeMemberIdentityExpiryRepositoryDateNullMinValueAndCivilRoundTrip(t *testing.T) {
	for _, text := range []string{"0001-01-01 00:00:00.000", "2026-11-14 12:34:56.123", "9999-12-31 23:59:59.999"} {
		date, err := nativeIdentityExpiryParseDate(sql.NullString{String: text, Valid: true})
		if err != nil || date == nil {
			t.Fatalf("valid civil date failed: %v", err)
		}
		argument, err := nativeIdentityExpiryDateArgument(date)
		if err != nil || argument != text {
			t.Fatalf("civil date normalized or lost precision: %v %v", argument, err)
		}
	}
	if date, err := nativeIdentityExpiryParseDate(sql.NullString{}); date != nil || err != nil {
		t.Fatal("NULL became MinValue")
	}
	if argument, err := nativeIdentityExpiryDateArgument(nil); argument != nil || err != nil {
		t.Fatal("NULL argument became date text")
	}
	for _, text := range []string{"", "0000-00-00 00:00:00.000", "2026-02-30 00:00:00.000", "2026-11-14 12:34:56.1234"} {
		if _, err := nativeIdentityExpiryParseDate(sql.NullString{String: text, Valid: true}); err == nil {
			t.Fatal("invalid/rounded date silently admitted")
		}
	}
}
