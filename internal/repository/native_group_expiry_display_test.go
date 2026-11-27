package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeGroupExpirySameLeaseExactActorClearAndNoOps(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after bool
		identity      int64
		end           any
		rows          int64
		noOp, want    bool
	}{
		{"clear", true, true, 102, "2026-11-18 13:14:15", 1, false, true},
		{"already-clear", true, true, 0, nil, 1, true, true},
		{"absent", false, false, 0, nil, 0, true, true},
		{"lost-actor", true, false, 102, "2026-11-18 13:14:15", 1, false, false},
		{"appeared-actor", false, true, 0, nil, 1, false, false},
		{"zero-matched-existing", true, true, 102, "2026-11-18 13:14:15", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			before := sqlmock.NewRows([]string{"SessionTimeout", "endTime"})
			if tc.before {
				before.AddRow(tc.identity, tc.end)
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeGroupExpiryReadSQL)).WithArgs(int64(1001), int64(1000)).WillReturnRows(before)
			mock.ExpectExec(regexp.QuoteMeta(nativeGroupExpiryUpdateSQL)).WithArgs(int64(1001), int64(1000)).WillReturnResult(sqlmock.NewResult(0, tc.rows))
			after := sqlmock.NewRows([]string{"SessionTimeout", "endTime"})
			if tc.after {
				after.AddRow(0, nil)
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeGroupExpiryReadSQL)).WithArgs(int64(1001), int64(1000)).WillReturnRows(after)
			r, err := nativeGroupExpiryClearLease(context.Background(), conn, 1000, 1001)
			if (err == nil) != tc.want || !r.Attempted || !r.Committed || r.ReadBackVerified != tc.want || r.NoOp != tc.noOp || !r.RetryForbidden || r.Partial == tc.want {
				t.Fatal(r, err)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeGroupExpiryAfterFailureKeepsAutocommitReceipt(t *testing.T) {
	for _, stage := range []string{"exec", "rows", "readback"} {
		t.Run(stage, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			mock.ExpectQuery(regexp.QuoteMeta(nativeGroupExpiryReadSQL)).WithArgs(int64(1001), int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"SessionTimeout", "endTime"}).AddRow(102, "2026-11-18 13:14:15"))
			exec := mock.ExpectExec(regexp.QuoteMeta(nativeGroupExpiryUpdateSQL)).WithArgs(int64(1001), int64(1000))
			failure := errors.New("synthetic expiry failure")
			if stage == "exec" {
				exec.WillReturnError(failure)
			} else if stage == "rows" {
				exec.WillReturnResult(sqlmock.NewErrorResult(failure))
			} else {
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectQuery(regexp.QuoteMeta(nativeGroupExpiryReadSQL)).WithArgs(int64(1001), int64(1000)).WillReturnError(failure)
			}
			r, err := nativeGroupExpiryClearLease(context.Background(), conn, 1000, 1001)
			if !errors.Is(err, failure) || !r.Attempted || r.Committed != (stage != "exec") || r.ReadBackVerified || !r.Partial || !r.RetryForbidden {
				t.Fatal(r, err)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeGroupExpiryReadRejectsDuplicateAndDoesNotWrite(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mock.ExpectQuery(regexp.QuoteMeta(nativeGroupExpiryReadSQL)).WithArgs(int64(1001), int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"SessionTimeout", "endTime"}).AddRow(102, nil).AddRow(104, nil))
	r, err := nativeGroupExpiryClearLease(context.Background(), conn, 1000, 1001)
	if err == nil || r.Attempted || r.Committed || r.RetryForbidden {
		t.Fatal(r, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeGroupExpiryMissingOwnerOrMasterNeverOpensPool(t *testing.T) {
	if r, err := (NativeGroupExpiryRepository{}).ClearGroupExpiredIdentity(context.Background(), nil); err == nil || r.Attempted {
		t.Fatal(r, err)
	}
	if r, err := nativeGroupExpiryClearLease(context.Background(), nil, 1000, 1000); err == nil || r.Attempted {
		t.Fatal(r, err)
	}
}
