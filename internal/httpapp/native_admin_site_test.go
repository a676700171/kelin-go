package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image/gif"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeAdminSiteAccountsFixture struct {
	*nativeAdminAccountsFixture
	reads       []int64
	readFailure error
}

func (f *nativeAdminSiteAccountsFixture) FindAdminByID(_ context.Context, id int64) (*auth.Account, error) {
	f.reads = append(f.reads, id)
	if f.readFailure != nil {
		return nil, f.readFailure
	}
	if f.account != nil && f.account.Profile != nil && id == f.account.Profile.UserID {
		return f.account, nil
	}
	return f.owner, nil
}

func nativeAdminSiteTestFixture(t *testing.T) (*NativeAdminSite, *gin.Engine, *nativeAdminSiteAccountsFixture, *nativeDefaultsControllerFixture, *ASPNETSession) {
	t.Helper()
	service, account, session, _ := nativeAdminAuthenticationFixture(t)
	account.account.UserID = account.account.Profile.UserID
	accounts := &nativeAdminSiteAccountsFixture{nativeAdminAccountsFixture: account}
	_, _, defaults, _ := newNativeDefaultsController(t, "67", false)
	site, err := NewNativeAdminSite(NativeAdminSiteDependencies{
		Sessions: session.store, Accounts: accounts, Menus: accounts, Defaults: defaults,
		Settings:       service.Settings,
		Matching:       auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }},
		Now:            func() time.Time { return time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai()) },
		NewRandom:      func() (*legacy.FrameworkRandom, error) { return legacy.NewFrameworkRandom(54321), nil },
		OfficialDomain: "fixture.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := site.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	return site, router, accounts, defaults, session
}

func nativeAdminSiteTestRequest(method, path, sessionID string, form url.Values) *http.Request {
	r := httptest.NewRequest(method, "http://fixture.test"+path, strings.NewReader(form.Encode()))
	if sessionID != "" {
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: sessionID})
	}
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	}
	return r
}

func nativeAdminSiteTestServe(router *gin.Engine, request *http.Request) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func nativeAdminSiteTestRoutePins(router *gin.Engine) []string {
	var pins []string
	for _, route := range router.Routes() {
		pins = append(pins, route.Method+" "+route.Path+" "+route.Handler)
	}
	return pins
}

func nativeAdminSiteTestLogin(t *testing.T, router *gin.Engine, session *ASPNETSession) {
	t.Helper()
	code, _ := session.GetString("CheckCode")
	form := url.Values{"ActionStatus": {"login"}, "UserName": {"fixture"}, "Password": {"fixture-only"}, "CheckCode": {code}}
	response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, "/admin/login.html", session.ID(), form))
	if response.Code != http.StatusFound || response.Header().Get("Location") != "/admin/index.html" {
		t.Fatal("native login HTTP branch incomplete", response.Code, response.Body.String())
	}
	defer session.LockRequest()()
	if site, user, ok := nativeAdminLoginIdentity(session); !ok || site != 7 || user != 7 {
		t.Fatal("HTTP login did not publish complete native proof", site, user, ok)
	}
}

func TestNativeAdminSiteRegisteredHTMLMethodsAndUnsupportedMIMEAreExact(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	paths := map[string]bool{}
	for _, route := range router.Routes() {
		paths[route.Path] = true
		if strings.Contains(strings.ToLower(route.Path), "aspx") {
			t.Fatal("native registrar restored ASPX alias")
		}
	}
	for _, path := range []string{"/admin/login.html", "/admin/captcha.gif", "/admin/index.html", "/admin/top.html", "/admin/left.html", "/admin/mid.html", "/admin/welcome.html", "/admin/logout.html", "/admin/sitedefaults.html", "/admin/sitebasetree.html", "/admin/settingstip.html", nativeAdminOriginalShellCSSPath} {
		if !paths[path] {
			t.Fatal("missing declared route", path)
		}
		response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPut, path, session.ID(), nil))
		wantAllow := "GET"
		if path == "/admin/login.html" || path == "/admin/sitedefaults.html" {
			wantAllow = "GET, POST"
		}
		if path == nativeAdminOriginalShellCSSPath {
			wantAllow = "GET, HEAD"
		}
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != wantAllow || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("route method gate differs", path, response.Code, response.Header())
		}
	}
	if len(paths) != 12 || len(accounts.events) != 0 || len(accounts.reads) != 0 || len(defaults.trace) != 0 {
		t.Fatal("method guards triggered backend or unrelated routes")
	}
	for _, kind := range []string{"", "application/json", "multipart/form-data", "text/plain", "broken;"} {
		request := nativeAdminSiteTestRequest(http.MethodPost, "/admin/login.html", session.ID(), nil)
		request.Header.Set("Content-Type", kind)
		response := nativeAdminSiteTestServe(router, request)
		if response.Code != http.StatusUnsupportedMediaType || len(accounts.events) != 0 {
			t.Fatal("unsupported login MIME reached authentication", kind, response.Code)
		}
	}
}

func TestNativeAdminSiteCaptchaSharesLoginSessionAndRealGIF(t *testing.T) {
	_, router, accounts, _, session := nativeAdminSiteTestFixture(t)
	login := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/login.html", session.ID(), nil))
	if login.Code != http.StatusOK || login.Header().Get("Content-Type") != "text/html; charset=utf-8" || !utf8.Valid(login.Body.Bytes()) || !strings.Contains(login.Body.String(), "/admin/captcha.gif") || strings.Contains(strings.ToLower(login.Body.String()), ".aspx") {
		t.Fatal("native login presentation/MIME differs", login.Code, login.Header())
	}
	captcha := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/captcha.gif", session.ID(), nil))
	image, err := gif.Decode(bytes.NewReader(captcha.Body.Bytes()))
	if err != nil || captcha.Code != http.StatusOK || captcha.Header().Get("Content-Type") != "image/gif" || captcha.Header().Get("Cache-Control") != "no-store" || image.Bounds().Dx() != 70 || image.Bounds().Dy() != 20 {
		t.Fatal("captcha was not the real native GIF", captcha.Code, err)
	}
	want, _ := legacy.NumericCaptchaCode(legacy.NewFrameworkRandom(54321), 4)
	if code, _ := session.GetString("CheckCode"); code != want || len(captcha.Result().Cookies()) != 0 || len(accounts.events) != 0 {
		t.Fatal("captcha changed Session identity or consulted accounts", code, want)
	}
	nativeAdminSiteTestLogin(t, router, session)
	if code, _ := session.GetString("CheckCode"); code != want {
		t.Fatal("HTTP login silently consumed captcha")
	}
	fresh := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/captcha.gif", "", nil))
	cookies := fresh.Result().Cookies()
	if fresh.Code != http.StatusOK || len(cookies) != 1 || cookies[0].Name != ASPNETSessionCookieName || !legacy.ValidASPNETSessionID(cookies[0].Value) || !cookies[0].HttpOnly {
		t.Fatal("fresh captcha did not establish login Session", fresh.Code, cookies)
	}
}

func TestNativeAdminSiteRejectsDuplicateAndInvalidUTF8LoginBeforeAuth(t *testing.T) {
	for _, scenario := range []string{"query-repeat", "form-repeat", "case-repeat", "cookie-repeat", "utf8"} {
		t.Run(scenario, func(t *testing.T) {
			_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
			request := nativeAdminSiteTestRequest(http.MethodPost, "/admin/login.html", session.ID(), nil)
			switch scenario {
			case "query-repeat":
				request.URL.RawQuery = "UserName=fixture&UserName=other"
			case "form-repeat":
				request.Body = io.NopCloser(strings.NewReader("UserName=fixture&UserName=other"))
			case "case-repeat":
				request.Body = io.NopCloser(strings.NewReader("UserName=fixture&username=other"))
			case "cookie-repeat":
				request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: "cccccccccccccccccccccccc"})
			case "utf8":
				request.Body = io.NopCloser(strings.NewReader("UserName=%ff"))
			}
			response := nativeAdminSiteTestServe(router, request)
			if response.Code != http.StatusBadRequest || len(accounts.events) != 0 || len(accounts.reads) != 0 || len(defaults.trace) != 0 {
				t.Fatal("malformed login reached backend", response.Code, accounts.events, defaults.trace)
			}
		})
	}
}

func TestNativeAdminSiteCompleteLoginIndexAndCookieDefaultsChain(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, router, session)
	index := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/index.html", session.ID(), nil))
	if index.Code != http.StatusOK || !strings.Contains(index.Body.String(), `src="/admin/welcome.html"`) || strings.Contains(index.Body.String(), "/visitecount/counttree.html") || strings.Contains(index.Body.String(), "/admin/sitedefaults.html") || index.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatal("complete login index points to missing/legacy main panel", index.Code)
	}
	first := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/sitedefaults.html?siteid=999&userid=888", session.ID(), nil))
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `name="needpassword"`) || len(defaults.trace) != 0 {
		t.Fatal("defaults read preceded real Cookie/password authorization", first.Code, defaults.trace)
	}
	csrf, _ := session.GetString("NativeAdminDefaults:CSRF")
	form := url.Values{"action": {"authorize"}, "csrf": {csrf}, "needpassword": {"fixture-only"}, "siteid": {"999"}, "userid": {"888"}}
	approved := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, "/admin/sitedefaults.html", session.ID(), form))
	if approved.Code != http.StatusOK || !strings.Contains(approved.Body.String(), "stored-details") || strings.Contains(approved.Body.String(), "server-only-par64") || !reflect.DeepEqual(defaults.trace, []string{"defaults-read"}) {
		t.Fatal("authorized 67 defaults lost trusted read path", approved.Code, defaults.trace)
	}
	cookies := approved.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "GET7" {
		t.Fatal("default authorization did not issue actual Cookie", cookies)
	}
	defaults.trace = nil
	form = nativeDefaultsControllerForm(defaults)
	form.Set("csrf", csrf)
	form.Set("siteid", "999")
	form.Set("userid", "888")
	save := nativeAdminSiteTestRequest(http.MethodPost, "/admin/sitedefaults.html", session.ID(), form)
	save.AddCookie(cookies[0])
	response := nativeAdminSiteTestServe(router, save)
	if response.Code != http.StatusOK || !reflect.DeepEqual(defaults.trace, []string{"defaults-read", "defaults-save"}) || defaults.input.Params[64].String() != "server-only-par64" || len(response.Result().Cookies()) != 0 {
		t.Fatal("native proof/Cookie did not reach exact shared save/readback core", response.Code, defaults.trace)
	}
	for _, id := range accounts.reads {
		if id != 7 {
			t.Fatal("posted scope escaped current Session owner", accounts.reads)
		}
	}
}

func TestNativeAdminSiteForgedCacheAndFreshDowngradeCannotReachDefaults(t *testing.T) {
	for _, scenario := range []string{"cache-only", "role-downgrade", "actor-lock", "site-drift", "account-missing"} {
		t.Run(scenario, func(t *testing.T) {
			_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
			if scenario == "cache-only" {
				setAdminSession(session, accounts.account.Profile)
				session.SetString("Cache:SID", "forged-cached-sid")
			} else {
				nativeAdminSiteTestLogin(t, router, session)
				switch scenario {
				case "role-downgrade":
					accounts.account.Profile.ManagerLevel = "02"
				case "actor-lock":
					accounts.account.LockUser = 1
					accounts.account.Profile.LockUser = 1
				case "site-drift":
					accounts.account.Profile.SiteID = 8
				case "account-missing":
					accounts.account = nil
				}
			}
			accounts.reads = nil
			index := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/index.html", session.ID(), nil))
			if index.Code != http.StatusFound || index.Header().Get("Location") != "/admin/login.html" {
				t.Fatal("forged/downgraded login reached index", scenario, index.Code)
			}
			response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/sitedefaults.html", session.ID(), nil))
			if response.Code != http.StatusFound || response.Header().Get("Location") != "/admin/login.html" || len(defaults.trace) != 0 {
				t.Fatal("rejected Session reached defaults", scenario, response.Code, defaults.trace)
			}
			if scenario == "cache-only" && len(accounts.reads) != 0 {
				t.Fatal("cached role alone triggered authenticated backend reads")
			}
		})
	}
}

func TestNativeAdminSiteLogoutAbandonsLatestSessionWithoutDatabaseCookieRevocation(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, router, session)
	session.SetString("front-login-state", "frontend-value")
	accounts.events, accounts.reads = nil, nil
	request := nativeAdminSiteTestRequest(http.MethodGet, "/admin/logout.html", session.ID(), nil)
	request.AddCookie(&http.Cookie{Name: "GET7", Value: "fixture-password-proof"})
	response := nativeAdminSiteTestServe(router, request)
	if response.Code != http.StatusFound || response.Header().Get("Location") != "/admin/login.html" ||
		!reflect.DeepEqual(response.Header().Values("Set-Cookie"), []string{"Cache:ManagerLvl=; path=/"}) ||
		len(accounts.events) != 0 || len(accounts.reads) != 0 || len(defaults.trace) != 0 {
		t.Fatal("latest logout changed database or outgoing-cookie protocol", response.Code, response.Header())
	}
	if _, _, ok := nativeAdminLoginIdentity(session); ok {
		t.Fatal("logout retained native proof")
	}
	if _, ok := session.GetString("front-login-state"); ok {
		t.Fatal("latest source requires Session.Abandon")
	}
	id := session.ID()
	fresh, emit, err := session.store.Open(&id)
	if err != nil || emit || fresh.entry == session.entry {
		t.Fatal("abandoned valid cookie did not reopen empty state", err)
	}
	for _, key := range []string{"Cache:SID", "front-login-state", "Cache:UserName", "Cache:ManagerLvl", "CheckCode"} {
		if _, ok := fresh.GetString(key); ok {
			t.Fatal("prior private value survived in replacement state", key)
		}
	}
	denied := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodGet, "/admin/index.html", id, nil))
	if denied.Code != http.StatusFound || denied.Header().Get("Location") != "/admin/login.html" {
		t.Fatal("old browser cookie retained administrator authority")
	}
}

func TestNativeAdminSiteDependencyFailureIsUnavailableNotLoginSuccess(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	accounts.failAt = "log"
	code, _ := session.GetString("CheckCode")
	response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, "/admin/login.html", session.ID(), url.Values{"ActionStatus": {"login"}, "UserName": {"fixture"}, "Password": {"fixture-only"}, "CheckCode": {code}}))
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Location") != "" || response.Header().Get("Content-Type") != "text/plain; charset=utf-8" || !utf8.Valid(response.Body.Bytes()) || len(defaults.trace) != 0 {
		t.Fatal("unconfirmed login became redirect/success", response.Code)
	}
	defer session.LockRequest()()
	if _, _, ok := nativeAdminLoginIdentity(session); ok {
		t.Fatal("failed log emitted native proof")
	}
	if sid, _ := session.GetString("Cache:SID"); sid == "" {
		t.Fatal("native HTTP wrapper rolled back partial original SID")
	}
	if !reflect.DeepEqual(accounts.events, []string{"account", "sid", "log"}) {
		t.Fatal("failed HTTP login skipped, retried or reordered persistence", accounts.events)
	}
}

func TestNativeAdminSiteDefaultsIndependentlyRechecksRoleLockAndScope(t *testing.T) {
	for _, scenario := range []string{"role-downgrade", "actor-lock", "site-drift", "missing-account"} {
		t.Run(scenario, func(t *testing.T) {
			_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
			nativeAdminSiteTestLogin(t, router, session)
			want := http.StatusForbidden
			switch scenario {
			case "role-downgrade":
				accounts.account.Profile.ManagerLevel = "02"
				want = http.StatusFound
			case "actor-lock":
				accounts.account.Profile.LockUser = 1
			case "site-drift":
				accounts.account.Profile.SiteID = 8
			case "missing-account":
				accounts.account = nil
				want = http.StatusFound
			}
			accounts.reads = nil
			request := nativeAdminSiteTestRequest(http.MethodGet, "/admin/sitedefaults.html?level=00&classadmin=7", session.ID(), nil)
			request.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
			response := nativeAdminSiteTestServe(router, request)
			if response.Code != want || len(defaults.trace) != 0 || !reflect.DeepEqual(accounts.reads, []int64{7}) {
				t.Fatal("Cookie/posted role overrode current defaults admission", scenario, response.Code, accounts.reads, defaults.trace)
			}
			if want == http.StatusFound && response.Header().Get("Location") != "/admin/login.html" {
				t.Fatal("changed role did not return native login")
			}
		})
	}
}

func TestNativeAdminSiteFormPrecedenceAndDefaultsMIMEFailBeforeEffects(t *testing.T) {
	_, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	code, _ := session.GetString("CheckCode")
	form := url.Values{"ActionStatus": {"login"}, "UserName": {"fixture"}, "Password": {"fixture-only"}, "CheckCode": {code}}
	response := nativeAdminSiteTestServe(router, nativeAdminSiteTestRequest(http.MethodPost, "/admin/login.html?ActionStatus=wrong&UserName=wrong&Password=wrong&CheckCode=wrong", session.ID(), form))
	if response.Code != http.StatusFound || response.Header().Get("Location") != "/admin/index.html" {
		t.Fatal("query overrode nonempty prepared login form", response.Code)
	}
	accounts.reads = nil
	for _, kind := range []string{"application/json", "multipart/form-data", ""} {
		request := nativeAdminSiteTestRequest(http.MethodPost, "/admin/sitedefaults.html", session.ID(), url.Values{"action": {"gomod"}})
		request.Header.Set("Content-Type", kind)
		response := nativeAdminSiteTestServe(router, request)
		if response.Code != http.StatusUnsupportedMediaType || len(accounts.reads) != 0 || len(defaults.trace) != 0 {
			t.Fatal("unsupported defaults MIME reached factory/store", kind, response.Code)
		}
	}
}

func TestNativeAdminSiteConstructorAndRoutePreflightFailAtomically(t *testing.T) {
	site, router, _, _, _ := nativeAdminSiteTestFixture(t)
	for _, scenario := range []string{"sessions", "accounts", "typed-nil-accounts", "menus", "defaults", "typed-nil-defaults", "settings", "matching", "clock"} {
		t.Run(scenario, func(t *testing.T) {
			d := site.dependencies
			switch scenario {
			case "sessions":
				d.Sessions = nil
			case "accounts":
				d.Accounts = nil
			case "typed-nil-accounts":
				d.Accounts = (*nativeAdminSiteAccountsFixture)(nil)
			case "menus":
				d.Menus = nil
			case "defaults":
				d.Defaults = nil
			case "typed-nil-defaults":
				d.Defaults = (*nativeDefaultsControllerFixture)(nil)
			case "settings":
				d.Settings = nil
			case "matching":
				d.Matching = auth.WAPCultureSteps{}
			case "clock":
				d.Now = nil
			}
			if got, err := NewNativeAdminSite(d); got != nil || !errors.Is(err, ErrNativeAdminSiteDependencies) {
				t.Fatal("incomplete composition was accepted", got, err)
			}
		})
	}
	before := nativeAdminSiteTestRoutePins(router)
	if err := site.RegisterNativeRoutes(router); err == nil || !reflect.DeepEqual(before, nativeAdminSiteTestRoutePins(router)) {
		t.Fatal("duplicate registrar partially modified existing router", err)
	}
	conflict := gin.New()
	conflict.GET("/admin/index.html", func(c *gin.Context) { c.Status(http.StatusTeapot) })
	before = nativeAdminSiteTestRoutePins(conflict)
	if err := site.RegisterNativeRoutes(conflict); err == nil || !reflect.DeepEqual(before, nativeAdminSiteTestRoutePins(conflict)) {
		t.Fatal("existing path did not atomically refuse composition", err)
	}
	response := nativeAdminSiteTestServe(conflict, nativeAdminSiteTestRequest(http.MethodGet, "/admin/index.html", "", nil))
	if response.Code != http.StatusTeapot {
		t.Fatal("preflight replaced existing handler")
	}
	if err := site.RegisterNativeRoutes(nil); !errors.Is(err, ErrNativeAdminSiteDependencies) {
		t.Fatal("nil router accepted", err)
	}
}
