package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

func TestNativeLogoutFactoryRejectsMissingRealDependencies(t *testing.T) {
	if h, err := configuredNativeLogoutHandler(repository.Users{}, nil, nil, nil, nil, nil, nil, "", ""); err == nil || h != nil {
		t.Fatal("missing native dependencies selected legacy or a fake page")
	}
}

func TestNativeLogoutFactoryRealServiceHasNoLegacyFallback(t *testing.T) {
	// Construction/routing only: this empty engine and mock DB are not a real
	// authentication fixture or evidence of successful member logout.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	authority, err := licensing.OpenAuthority("", "", false)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := httpapp.NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	h, err := configuredNativeLogoutHandler(repository.Users{DB: db, Timeout: time.Second}, db, settings, &clrculture.Engine{}, authority, sessions, time.Now, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/waplogout.aspx", "/waplogin.html", "/myfile.html", "/"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://site.test"+path, nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatalf("unregistered module did not remain absent: %s %d", path, w.Code)
		}
	}
	wAsset := httptest.NewRecorder()
	h.ServeHTTP(wAsset, httptest.NewRequest(http.MethodGet, "http://site.test"+frontend.StylesheetPath, nil))
	if wAsset.Code != http.StatusOK || wAsset.Body.Len() == 0 {
		t.Fatalf("real shared stylesheet missing: %d", wAsset.Code)
	}
	// Host without a dotted label currently fails the existing Cookie preflight
	// before SQL; this proves the registered handler is the real failing service,
	// not an always-successful confirmation view.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://localhost:18888"+frontend.LogoutPath+"?siteid=1000", nil))
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("real service was replaced with success: %d %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
