package httpapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

func TestSelfLicenseHTTPManagement(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Unix(1793260800, 0)
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	id := "cccccccccccccccccccccccc"
	session, _, err := sessions.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	session.SetString("Cache:UserID", "1000")
	session.SetString("Cache:SiteId", "1000")
	session.SetString("Cache:ManagerLvl", "00")
	self, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: sessions, SelfLicenses: self, LicenseOperations: &sync.Mutex{}, Now: func() time.Time { return now }}
	router := Router(flow, PendingAuthenticator{})
	request := func(form url.Values) *httptest.ResponseRecorder {
		method := http.MethodGet
		if form != nil {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, "http://127.0.0.1:8080/Admin/LicenseManage.aspx", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
		out := httptest.NewRecorder()
		router.ServeHTTP(out, r)
		return out
	}
	out := request(nil)
	if out.Code != 200 || !strings.Contains(out.Body.String(), "签发自有授权码") || strings.Contains(out.Body.String(), "private_seed") {
		t.Fatal("self management unavailable or leaked private key")
	}
	csrf, _ := session.GetString("License:CSRF")
	issue := url.Values{"action": {"issue-self"}, "csrf": {csrf}, "issue_domain": {"127.0.0.1"}, "issue_site": {"1000"}, "issue_version": {"3"}, "issue_features": {"website,admin_pc"}, "permanent": {"yes"}, "request_id": {strings.Repeat("a", 32)}}
	issue.Set("csrf", "bad")
	if out := request(issue); out.Code != 403 {
		t.Fatal("issuance accepted bad CSRF")
	}
	issue.Set("csrf", csrf)
	if out := request(issue); out.Code != 200 || !strings.Contains(out.Body.String(), "自有授权码已签发") {
		t.Fatal("HTTP issuance failed")
	}
	views, total := self.Records(now, 0, 30)
	if total != 1 {
		t.Fatal("missing issued record")
	}
	if out := request(issue); out.Code != 200 {
		t.Fatal("duplicate submission failed")
	}
	if _, total := self.Records(now, 0, 30); total != 1 {
		t.Fatal("duplicate POST issued twice")
	}
	activate := url.Values{"action": {"activate-self"}, "csrf": {csrf}, "self_code": {views[0].Code}}
	if out := request(activate); out.Code != 200 || !strings.Contains(out.Body.String(), "自有授权有效") {
		t.Fatal("HTTP activation failed")
	}
	revoke := url.Values{"action": {"revoke-self"}, "csrf": {csrf}, "license_id": {views[0].Claims.ID}}
	if out := request(revoke); !strings.Contains(out.Body.String(), "请先勾选撤销确认") {
		t.Fatal("revocation without confirmation")
	}
	revoke.Set("confirm", "yes")
	if out := request(revoke); !strings.Contains(out.Body.String(), "已撤销") {
		t.Fatal("HTTP revocation failed")
	}
	if out := request(activate); strings.Contains(out.Body.String(), "自有授权有效") || !strings.Contains(out.Body.String(), "不能激活") {
		t.Fatal("revoked activation accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSelfExpiryShanghaiDayBoundary(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, legacy.Shanghai())
	expires, err := selfExpiry("2026-10-29", false, now)
	want := time.Date(2026, 10, 30, 0, 0, 0, 0, legacy.Shanghai()).Unix()
	if err != nil || expires != want {
		t.Fatal("expiry not inclusive Shanghai date")
	}
	if _, err := selfExpiry("2026-10-28", false, now); err == nil {
		t.Fatal("past expiry allowed")
	}
	if expires, err := selfExpiry("invalid", true, now); err != nil || expires != 0 {
		t.Fatal("permanent expiry failed")
	}
}
