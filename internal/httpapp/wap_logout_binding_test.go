package httpapp

// Preserve the original Logout static owner in the default HTTP binding.

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPLogoutBindingCandidate20261107(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s, _ := auth.NewWAPLogoutState()
	s.UserID, s.SiteID = legacy.TextFromString("23"), legacy.TextFromString("1000")
	owner := &repository.WAPBLLConnection{CommandDB: db}
	statics := &auth.WAPLogoutStaticValues{Connection: owner}
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("Logout borrowed global resolver")
		return nil, nil
	}}}
	failure := errors.New("pure saved Logout profile query failure")
	mock.ExpectQuery("SELECT @@session.sql_mode").WillReturnError(failure)
	late := 0
	p := f.bindLogoutPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPLogoutPageSteps{
		Static:         statics,
		IsLogin:        func(legacy.Text, legacy.Text) error { return nil },
		RequestValue:   func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("OK"), nil },
		HTTPHost:       func() (legacy.Text, error) { late++; return nil, nil },
		SetCookieValue: func(legacy.Text, legacy.Text) error { late++; return nil },
		SetSessionText: func(legacy.Text, legacy.Text) error { late++; return nil },
		Redirect:       func(legacy.Text) error { late++; return nil },
	})
	if err := auth.LoadWAPLogoutPage(s, p); !errors.Is(err, failure) || late != 0 {
		t.Fatal("default binding did not use saved static command pool or advanced after failure", err, late)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []any{nil, struct{}{}, (*repository.WAPBLLConnection)(nil)} {
		if err := p.ExecuteNonQuery(bad, 1, legacy.TextFromString("delete from [fcount] where userid=23")); !errors.Is(err, auth.ErrWAPLogoutPending) {
			t.Fatal("wrong saved static owner admitted", err)
		}
	}
	calls := 0
	override := func(any, int32, legacy.Text) error { calls++; return failure }
	custom := f.bindLogoutPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPLogoutPageSteps{ExecuteNonQuery: override})
	if err := custom.ExecuteNonQuery(struct{}{}, 1, nil); !errors.Is(err, failure) || calls != 1 {
		t.Fatal("explicit callback was overwritten", err, calls)
	}
}
