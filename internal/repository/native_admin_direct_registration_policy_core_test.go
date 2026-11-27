package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// NOTRUN. A controlled opener exercises the exact direct Save core and guard
// on one lease. It does not fabricate the production CLIENT_FOUND_ROWS proof.
func nativeRegistrationGuardedCoreFixture(t *testing.T) (sqlmock.Sqlmock, nativeRegistrationPolicyOpen, nativeRegistrationPolicyGuard, *int) {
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
		if db.Stats().InUse != 0 {
			t.Error("registration operation retained its lease")
		}
		_ = db.Close()
	})
	var leased *sql.Conn
	var leasedContext context.Context
	var packet int64
	calls := new(int)
	direct := NativeAdminDirectRegistrationPolicyRepository{Pool: NativeAdminDirectPool{Binding: nativeAdminDirectTestBinding()}}
	guard := func(ctx context.Context, conn *sql.Conn, required int64) error {
		(*calls)++
		if conn != leased || ctx != leasedContext || required != packet {
			t.Fatal("direct guard changed lease, context or packet")
		}
		return direct.guard(ctx, conn, required)
	}
	open := func(ctx context.Context, required int64) (*sql.Conn, context.Context, context.CancelFunc, error) {
		packet, leasedContext = required, ctx
		var err error
		leased, err = db.Conn(ctx)
		if err == nil {
			err = guard(ctx, leased, required)
		}
		if err != nil && leased != nil {
			_ = leased.Close()
		}
		return leased, ctx, func() {}, err
	}
	return mock, open, guard, calls
}

func TestNativeAdminDirectRegistrationPolicyCoreSixModesSameLeaseAndCompleteReadback(t *testing.T) {
	for mode := int32(0); mode <= 5; mode++ {
		for _, kind := range []string{"insert", "update", "unchanged"} {
			t.Run(fmt.Sprintf("mode%d/%s", mode, kind), func(t *testing.T) {
				mock, open, guard, calls := nativeRegistrationGuardedCoreFixture(t)
				old := nativeRegistrationPolicyTestRecord()
				old.IsClose = mode
				input := nativeRegistrationPolicyTestInput(&old)
				input.Mode = mode
				if kind == "insert" {
					input.Revision = nativeRegistrationPolicyView(1000, nil).Revision
				} else if kind == "unchanged" {
					input.Remark = old.Remark.String
				}
				expectNativeRegistrationDirectGuard(t, mock, 0)
				mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
				if kind == "insert" {
					expectNativeRegistrationPolicyRead(mock)
				} else {
					expectNativeRegistrationPolicyRead(mock, old)
				}
				expectNativeRegistrationDirectGuard(t, mock, 0)
				fresh := old
				fresh.IsClose, fresh.Remark = mode, sql.NullString{String: input.Remark, Valid: true}
				if kind != "unchanged" {
					if kind == "insert" {
						fresh = nativeRegistrationPolicyRecord{ID: 201, SiteID: 1000, IsClose: mode, Remark: fresh.Remark, FirstName: sql.NullString{Valid: true}, HangBiaoShi: sql.NullInt64{Valid: true}}
						mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyInsertSQL)).WithArgs(int64(1000), "", int64(0), "", int64(mode), input.Remark, "", int64(0), int64(1000)).WillReturnResult(sqlmock.NewResult(201, 1))
					} else {
						mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
					}
					expectNativeRegistrationPolicyRead(mock, fresh)
					expectNativeRegistrationDirectGuard(t, mock, 0)
				}
				expectNativeRegistrationPolicyRelease(mock)
				result, err := saveNativeAdminRegistrationPolicy(context.Background(), 1000, input, open, guard)
				wantState, wantCalls := NativeAdminRegistrationPolicySaved, 3
				if kind == "unchanged" {
					wantState, wantCalls = NativeAdminRegistrationPolicyUnchanged, 2
				}
				if err != nil || result.State != wantState || result.WriteAttempted != (kind != "unchanged") || result.Policy != nativeRegistrationPolicyView(1000, &fresh) || *calls != wantCalls {
					t.Fatal(result, err, *calls)
				}
			})
		}
	}
}

func TestNativeAdminDirectRegistrationPolicyCoreReadbackRejectsEveryStoredCell(t *testing.T) {
	changes := []struct {
		name   string
		mutate func(*nativeRegistrationPolicyRecord)
	}{
		{"id", func(r *nativeRegistrationPolicyRecord) { r.ID++ }},
		{"siteid", func(r *nativeRegistrationPolicyRecord) { r.SiteID++ }},
		{"myorder-byte", func(r *nativeRegistrationPolicyRecord) { r.MyOrder += " " }},
		{"myorderid", func(r *nativeRegistrationPolicyRecord) { r.MyOrderID++ }},
		{"checkCode-byte", func(r *nativeRegistrationPolicyRecord) { r.CheckCode += " " }},
		{"isClose", func(r *nativeRegistrationPolicyRecord) { r.IsClose = 4 }},
		{"remark-byte", func(r *nativeRegistrationPolicyRecord) { r.Remark.String += " " }},
		{"remark-null", func(r *nativeRegistrationPolicyRecord) { r.Remark = sql.NullString{} }},
		{"firstName-null-to-empty", func(r *nativeRegistrationPolicyRecord) { r.FirstName = sql.NullString{Valid: true} }},
		{"HangBiaoShi-null", func(r *nativeRegistrationPolicyRecord) { r.HangBiaoShi = sql.NullInt64{} }},
	}
	for _, change := range changes {
		t.Run(change.name, func(t *testing.T) {
			mock, open, guard, calls := nativeRegistrationGuardedCoreFixture(t)
			old := nativeRegistrationPolicyTestRecord()
			input := nativeRegistrationPolicyTestInput(&old)
			input.Mode = 5
			expectNativeRegistrationDirectGuard(t, mock, 0)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
			expectNativeRegistrationPolicyRead(mock, old)
			expectNativeRegistrationDirectGuard(t, mock, 0)
			mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
			fresh := old
			fresh.IsClose, fresh.Remark = 5, sql.NullString{String: input.Remark, Valid: true}
			change.mutate(&fresh)
			expectNativeRegistrationPolicyRead(mock, fresh)
			expectNativeRegistrationPolicyRelease(mock)
			result, err := saveNativeAdminRegistrationPolicy(context.Background(), 1000, input, open, guard)
			if !errors.Is(err, ErrNativeAdminRegistrationPolicyUnconfirmed) || result.State != NativeAdminRegistrationPolicyUnconfirmed || !result.WriteAttempted || *calls != 2 {
				t.Fatal("complete readback mismatch became success or retry", result, err, *calls)
			}
		})
	}
}

func TestNativeAdminDirectRegistrationPolicyCoreForeignKeyDriftStopsOrUnconfirms(t *testing.T) {
	for _, afterWrite := range []bool{false, true} {
		t.Run(fmt.Sprintf("afterWrite%t", afterWrite), func(t *testing.T) {
			mock, open, guard, calls := nativeRegistrationGuardedCoreFixture(t)
			old := nativeRegistrationPolicyTestRecord()
			input := nativeRegistrationPolicyTestInput(&old)
			input.Mode = 5
			expectNativeRegistrationDirectGuard(t, mock, 0)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
			expectNativeRegistrationPolicyRead(mock, old)
			if afterWrite {
				expectNativeRegistrationDirectGuard(t, mock, 0)
				mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
				fresh := old
				fresh.IsClose, fresh.Remark = 5, sql.NullString{String: input.Remark, Valid: true}
				expectNativeRegistrationPolicyRead(mock, fresh)
			}
			expectNativeRegistrationDirectGuard(t, mock, 1)
			expectNativeRegistrationPolicyRelease(mock)
			result, err := saveNativeAdminRegistrationPolicy(context.Background(), 1000, input, open, guard)
			wantState, wantCalls := NativeAdminRegistrationPolicyNotWritten, 2
			if afterWrite {
				wantState, wantCalls = NativeAdminRegistrationPolicyUnconfirmed, 3
			}
			if !errors.Is(err, ErrWAPSMSRegStoragePending) || result.State != wantState || result.WriteAttempted != afterWrite || *calls != wantCalls || errors.Is(err, ErrNativeAdminRegistrationPolicyUnconfirmed) != afterWrite {
				t.Fatal("actual direct FK guard allowed or confirmed a drifted write", result, err, *calls)
			}
		})
	}
}

func TestNativeAdminDirectRegistrationPolicyCanceledAfterFinalGuardHidesSuccess(t *testing.T) {
	for _, kind := range []string{"read", "save"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var leased *sql.Conn
			open := func(actual context.Context, _ int64) (*sql.Conn, context.Context, context.CancelFunc, error) {
				leased, err = db.Conn(actual)
				return leased, actual, func() {}, err
			}
			calls := 0
			guard := func(actual context.Context, conn *sql.Conn, _ int64) error {
				calls++
				if actual != ctx || conn != leased {
					t.Fatal("cancellation guard changed actual lease")
				}
				if kind == "read" || calls == 2 {
					cancel()
				}
				return nil
			}
			old := nativeRegistrationPolicyTestRecord()
			if kind == "read" {
				expectNativeRegistrationPolicyRead(mock, old)
				policy, err := readNativeAdminRegistrationPolicy(ctx, 1000, open, guard)
				if !errors.Is(err, context.Canceled) || policy != (NativeAdminRegistrationPolicy{}) || calls != 1 {
					t.Fatal("canceled read was exposed", policy, err, calls)
				}
			} else {
				input := nativeRegistrationPolicyTestInput(&old)
				input.Mode = 5
				mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
				expectNativeRegistrationPolicyRead(mock, old)
				mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
				fresh := old
				fresh.IsClose, fresh.Remark = 5, sql.NullString{String: input.Remark, Valid: true}
				expectNativeRegistrationPolicyRead(mock, fresh)
				expectNativeRegistrationPolicyRelease(mock)
				result, err := saveNativeAdminRegistrationPolicy(ctx, 1000, input, open, guard)
				if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrNativeAdminRegistrationPolicyUnconfirmed) || result.State != NativeAdminRegistrationPolicyUnconfirmed || !result.WriteAttempted || calls != 2 {
					t.Fatal("canceled save was confirmed or retried", result, err, calls)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
