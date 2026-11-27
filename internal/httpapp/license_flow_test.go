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
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestLicenseManagementSelfOnlySessionCSRFAndRetiredActions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	sessions, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	licenses, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: sessions, SelfLicenses: licenses, LicenseOperations: &sync.Mutex{}, Now: func() time.Time { return now }}
	router := Router(flow, PendingAuthenticator{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/Admin/LicenseManage.aspx", nil))
	if response.Code != http.StatusFound || response.Header().Get("Location") != "/Admin/login.aspx" {
		t.Fatal("anonymous manager access allowed")
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, _, err := sessions.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	session.SetString("Cache:UserID", "1000")
	session.SetString("Cache:SiteId", "1000")
	session.SetString("Cache:ManagerLvl", "01")
	request := func(method, query string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/ADMIN/LICENSEMANAGE.ASPX"+query, strings.NewReader(form.Encode()))
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
		out := httptest.NewRecorder()
		router.ServeHTTP(out, r)
		return out
	}
	if out := request(http.MethodGet, "", nil); out.Code != http.StatusForbidden {
		t.Fatal("site owner gained system licensing privilege")
	}
	session.SetString("Cache:ManagerLvl", "00")
	if out := request(http.MethodGet, "?action=disable", nil); out.Code != 200 || !strings.Contains(out.Body.String(), `id="self-code"`) || !strings.Contains(out.Body.String(), `href="https://site.example.invalid"`) || strings.Contains(out.Body.String(), "原厂") || strings.Contains(out.Body.String(), "private_seed") {
		t.Fatal("manager page missing")
	}
	if _, total := licenses.Records(now, 0, 30); total != 0 {
		t.Fatal("GET changed self license")
	}
	csrf, ok := session.GetString("License:CSRF")
	if !ok || len(csrf) != 64 {
		t.Fatal("missing form CSRF token")
	}
	if out := request(http.MethodPost, "", url.Values{"action": {"disable"}, "csrf": {"wrong"}, "confirm": {"yes"}}); out.Code != http.StatusForbidden {
		t.Fatal("bad CSRF accepted")
	}
	for _, action := range []string{"save", "gomod", "disable", "restore"} {
		if out := request(http.MethodPost, "", url.Values{"action": {action}, "csrf": {csrf}, "licensecode": {"bad+code="}, "par0": {"new.test"}, "confirm": {"yes"}}); out.Code != 200 || !strings.Contains(out.Body.String(), "此操作已停用") || strings.Contains(out.Body.String(), ">bad+code=</textarea>") {
			t.Fatalf("retired action %s accepted", action)
		}
	}
	if _, total := licenses.Records(now, 0, 30); total != 0 {
		t.Fatal("retired actions changed self licenses")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMobileLicensePasswordPreservesLegacyRules(t *testing.T) {
	for _, c := range []struct {
		stored, input, check string
		want                 bool
	}{
		{legacy.MD5("password"), "password", "", true},
		{legacy.MD5("password"), "wrong", "", false},
		{"plainpass", "PLAINPASS", "", true},
		{"1234567890123456", "1234567890123456", "", false},
		{legacy.MD5("password"), "password", "system-code", false},
		{legacy.MD5("password"), "system-code", "system-code", true},
	} {
		if mobileAdminPasswordMatches(c.stored, c.input, c.check) != c.want {
			t.Fatal("mobile admin password rule changed")
		}
	}
}

func TestLicensePageEscapesInputAndSupportsWML(t *testing.T) {
	p := render.LicensePage{OfficialDomain: `"><script>alert(1)</script>`, OfficialURL: "https://site.example.invalid", Token: "test", SiteID: "1000", SID: "token-2-0-0-0-500", ActionURL: "/Admin/LicenseManage.aspx", Self: render.SelfLicensePage{Enabled: true, Host: `"><script>alert(1)</script>`}}
	if body := render.License(p); strings.Contains(body, p.Self.Host) || !strings.Contains(body, `name="csrf"`) {
		t.Fatal("license page input was not escaped")
	}
	if body := render.LicenseWML(p); !strings.Contains(body, `<postfield name="self_code"`) || strings.Contains(body, p.Self.Host) {
		t.Fatal("WML manager missing or unescaped")
	}
	p.Message = "saved"
	if body := render.License(p); strings.Contains(body, "frames['top']") || !strings.Contains(body, `querySelector('frame[name="top"]')`) {
		t.Fatal("header refresh must not reload the reserved top-level window")
	}
}
