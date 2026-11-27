package httpapp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

func TestAdminTopReadsOnlySelfLicenseState(t *testing.T) {
	for _, state := range []string{"active", "permanent", "expired", "revoked", "host", "site", "inactive"} {
		t.Run(state, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery("SELECT msg_title FROM sys_wap_message").WillReturnRows(sqlmock.NewRows([]string{"msg_title"}))
			now := time.Date(2026, 10, 29, 12, 0, 0, 0, legacy.Shanghai())
			self, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
			if err != nil {
				t.Fatal(err)
			}
			expires := time.Date(2026, 10, 30, 0, 0, 0, 0, legacy.Shanghai()).Unix()
			if state == "permanent" {
				expires = 0
			}
			claims, code, err := self.Issue(licensing.IssueInput{Domain: "127.0.0.1", SiteID: 1000, Version: "3", ExpiresAt: expires, RequestID: strings.Repeat("a", 32)}, now)
			if err != nil {
				t.Fatal(err)
			}
			if state != "inactive" {
				if err := self.Activate(code, "127.0.0.1", 1000, now); err != nil {
					t.Fatal(err)
				}
			}
			if state == "revoked" {
				if err := self.Revoke(claims.ID, now); err != nil {
					t.Fatal(err)
				}
			}
			if state == "expired" {
				now = time.Unix(expires, 0)
			}
			sessions, err := NewDefaultASPNETSessionStore()
			if err != nil {
				t.Fatal(err)
			}
			id := strings.Repeat("b", 24)
			session, _, err := sessions.Open(&id)
			if err != nil {
				t.Fatal(err)
			}
			session.SetString("Cache:SiteId", "1000")
			session.SetString("Cache:UserID", "1000")
			session.SetString("Cache:ManagerLvl", "00")
			if state == "site" {
				session.SetString("Cache:SiteId", "1001")
			}
			r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/Admin/top.aspx", nil)
			if state == "host" {
				r.Host = "other.test:8080"
			}
			r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
			flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: sessions, SelfLicenses: self, Now: func() time.Time { return now }}
			out := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(out, r)
			want := map[string]string{"active": "自有授权有效 · 3版 · 至2026-10-29", "permanent": "自有授权有效 · 3版 · 永久", "expired": "自有授权已到期", "revoked": "自有授权已撤销", "host": "不匹配", "site": "不匹配", "inactive": "未激活自有授权"}[state]
			body := out.Body.String()
			if out.Code != 200 || !strings.Contains(body, want) || !strings.Contains(body, `href="/Admin/LicenseManage.aspx" target="main"`) || !strings.Contains(body, "官方站点：site.example.invalid") || strings.Contains(strings.ToLower(body), "kelink.com") {
				t.Fatalf("state %s: status %d missing %q", state, out.Code, want)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
