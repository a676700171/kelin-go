package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeFindIDRepositoryFixture(t *testing.T) (NativeFindIDRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	r, err := NewNativeFindIDRepository(Users{DB: db, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return r, mock
}

func TestNativeFindIDRepositoryExactSiteEmailAllNumericIDs(t *testing.T) {
	r, mock := nativeFindIDRepositoryFixture(t)
	email := "O'Reilly+member@Example.test"
	mock.ExpectQuery(regexp.QuoteMeta(nativeFindIDQuery)).WithArgs(int64(1000), email).
		WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(100).AddRow(10).AddRow(2).AddRow(10))
	ids, err := r.FindNativeMemberIDs(context.Background(), 1000, email)
	if err != nil || !reflect.DeepEqual(ids, []int64{2, 10, 10, 100}) {
		t.Fatal("site-local exact query changed mailbox, count, duplicates or numeric order", ids, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeFindIDRepositoryEmptyResultIsNotQueryFailure(t *testing.T) {
	r, mock := nativeFindIDRepositoryFixture(t)
	mock.ExpectQuery(regexp.QuoteMeta(nativeFindIDQuery)).WithArgs(int64(1000), "none@example.test").
		WillReturnRows(sqlmock.NewRows([]string{"userid"}))
	ids, err := r.FindNativeMemberIDs(context.Background(), 1000, "none@example.test")
	if err != nil || len(ids) != 0 {
		t.Fatal("genuine empty mailbox lookup was not an empty successful query", ids, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeFindIDRepositoryFailureDiscardsPartialIDs(t *testing.T) {
	for _, kind := range []string{"query", "row", "scan", "invalid-id", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeFindIDRepositoryFixture(t)
			ctx := context.Background()
			if kind == "cancelled" {
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			} else {
				expect := mock.ExpectQuery(regexp.QuoteMeta(nativeFindIDQuery)).WithArgs(int64(1000), "member@example.test")
				switch kind {
				case "query":
					expect.WillReturnError(errors.New("query failed"))
				case "row":
					expect.WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(2).AddRow(10).RowError(1, errors.New("row failed")))
				case "scan":
					expect.WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(2).AddRow("not-an-int64"))
				case "invalid-id":
					expect.WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(2).AddRow(0))
				}
			}
			ids, err := r.FindNativeMemberIDs(ctx, 1000, "member@example.test")
			if err == nil || ids != nil {
				t.Fatal("failed lookup leaked a partial public receipt", ids, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeFindIDRepositoryRejectsUnboundOrInvalidScopeBeforeSQL(t *testing.T) {
	if _, err := NewNativeFindIDRepository(Users{}); err == nil {
		t.Fatal("unbound read pool accepted")
	}
	r, mock := nativeFindIDRepositoryFixture(t)
	for _, tc := range []struct {
		site  int64
		email string
	}{{0, "member@example.test"}, {1000, ""}} {
		if ids, err := r.FindNativeMemberIDs(context.Background(), tc.site, tc.email); err == nil || ids != nil {
			t.Fatal("invalid scope reached mailbox SQL", ids, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
