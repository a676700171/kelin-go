package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceClassSiteMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		m.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return db, m
}

func TestReferenceClassToSiteSQLClassDBNullAndMissing(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
		want string
	}{
		{"number", sqlmock.NewRows([]string{"userid"}).AddRow(int64(1000)), "1000"},
		{"null", sqlmock.NewRows([]string{"userid"}).AddRow(nil), ""},
		{"missing", sqlmock.NewRows([]string{"userid"}), "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, m := referenceClassSiteMock(t)
			m.ExpectQuery(referenceClassSiteSQL).WithArgs(int64(875)).WillReturnRows(tc.rows).RowsWillBeClosed()
			got, err := readReferenceClassSite(context.Background(), &WAPBLLConnection{CommandDB: db}, "class", int64(875))
			if err != nil || got.String() != tc.want {
				t.Fatal(got, err)
			}
		})
	}
}

func TestReferenceClassToSiteSQLUsesSourceCIEqualityAndProvider(t *testing.T) {
	db, m := referenceClassSiteMock(t)
	m.ExpectQuery(referenceDomainSiteCandidatesSQL).WillReturnRows(sqlmock.NewRows([]string{"domain", "realpath"}).AddRow(nil, "ignored").AddRow("EXAMPLE.TEST  ", "/?siteid=1000")).RowsWillBeClosed()
	m.ExpectQuery(referenceUsernameSiteCandidatesSQL).WillReturnRows(sqlmock.NewRows([]string{"username", "siteid"}).AddRow("ALICE ", int64(42))).RowsWillBeClosed()
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if instance.String() != "saved-instance" {
			t.Fatal(instance)
		}
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	p := r.ReferenceClassSiteLookups(context.Background(), func() (legacy.Text, error) { return legacy.TextFromString("saved-instance"), nil })
	if resolves != 0 {
		t.Fatal("eager provider")
	}
	got, err := p.DomainPath(legacy.TextFromString("example.test"))
	if err != nil || got.String() != "/?siteid=1000" {
		t.Fatal(got, err)
	}
	got, err = p.UsernameSite(legacy.TextFromString("alice"))
	if err != nil || got.String() != "42" || resolves != 2 {
		t.Fatal(got, err, resolves)
	}
}

func TestReferenceClassToSiteSQLAbsentAndFailure(t *testing.T) {
	for _, kind := range []string{"domain", "username"} {
		t.Run(kind, func(t *testing.T) {
			db, m := referenceClassSiteMock(t)
			query, want := referenceDomainSiteCandidatesSQL, ""
			if kind == "username" {
				query, want = referenceUsernameSiteCandidatesSQL, "0"
			}
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"name", "value"})).RowsWillBeClosed()
			got, err := readReferenceClassSite(context.Background(), &WAPBLLConnection{CommandDB: db}, kind, legacy.TextFromString("missing"))
			if err != nil || got.String() != want {
				t.Fatal(got, err)
			}
		})
	}
	t.Run("SQL error", func(t *testing.T) {
		db, m := referenceClassSiteMock(t)
		stop := errors.New("source SQL failure")
		m.ExpectQuery(referenceClassSiteSQL).WithArgs(int64(875)).WillReturnError(stop)
		got, err := readReferenceClassSite(context.Background(), &WAPBLLConnection{CommandDB: db}, "class", int64(875))
		if got != nil || err != stop {
			t.Fatal(got, err)
		}
	})
	t.Run("unrepresentable parameter", func(t *testing.T) {
		db, _ := referenceClassSiteMock(t)
		got, err := readReferenceClassSite(context.Background(), &WAPBLLConnection{CommandDB: db}, "domain", legacy.Text{0xd800})
		if got != nil || !errors.Is(err, auth.ErrWAPReferenceClassSitePending) {
			t.Fatal(got, err)
		}
	})
}

func TestReferenceClassToSiteSQLUnresolvedPrefixCannotYieldLaterScalar(t *testing.T) {
	for _, kind := range []string{"domain", "username"} {
		t.Run(kind, func(t *testing.T) {
			db, m := referenceClassSiteMock(t)
			query := referenceDomainSiteCandidatesSQL
			if kind == "username" {
				query = referenceUsernameSiteCandidatesSQL
			}
			m.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"name", "value"}).AddRow("\u4e2d", "first").AddRow("MATCH", "later")).RowsWillBeClosed()
			got, err := readReferenceClassSite(context.Background(), &WAPBLLConnection{CommandDB: db}, kind, legacy.TextFromString("match"))
			if got != nil || !errors.Is(err, auth.ErrWAPReferenceClassSitePending) {
				t.Fatal("unqualified earlier candidate was discarded", got, err)
			}
		})
	}
}
