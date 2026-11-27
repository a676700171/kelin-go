package httpapp

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestNativeAdminLatestLogoutDropsNewSessionCookieAndRetainsOriginalPasswordCookieSemantics(t *testing.T) {
	site, _, accounts, defaults, _ := nativeAdminSiteTestFixture(t)
	request := nativeAdminSiteTestRequest(http.MethodGet, "/admin/logout.html", "", nil)
	request.AddCookie(&http.Cookie{Name: "GET7", Value: "existing-proof"})
	response, err := site.logoutLatest(context.Background(), request)
	if err != nil || response.Status != http.StatusFound || response.Header.Get("Location") != "/admin/login.html" ||
		!reflect.DeepEqual(response.Header.Values("Set-Cookie"), []string{"Cache:ManagerLvl=; path=/"}) ||
		len(accounts.events) != 0 || len(defaults.trace) != 0 {
		t.Fatal("latest outgoing cookie clearing or read-only logout differs", response, err)
	}
}

func TestNativeAdminLatestLogoutMethodGuardDoesNotAbandonSession(t *testing.T) {
	site, _, accounts, _, session := nativeAdminSiteTestFixture(t)
	if !session.SetString("marker", "keep") {
		t.Fatal("fixture session unavailable")
	}
	response, err := site.logoutLatest(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, "/admin/logout.html", session.ID(), nil))
	if err != nil || response.Status != http.StatusMethodNotAllowed || response.Header.Get("Allow") != "GET" || len(response.Header.Values("Set-Cookie")) != 0 {
		t.Fatal("unsupported method reached logout", response, err)
	}
	if marker, _ := session.GetString("marker"); marker != "keep" || len(accounts.events) != 0 {
		t.Fatal("method guard changed state")
	}
}
