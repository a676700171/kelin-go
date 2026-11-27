package frontend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

import "github.com/gin-gonic/gin"

type loginServiceFunc func(context.Context, *http.Request) (LoginResult, error)

func (f loginServiceFunc) LoadLoginPage(ctx context.Context, r *http.Request) (LoginResult, error) {
	return f(ctx, r)
}

func fixtureLoginView() LoginView {
	return LoginView{
		PageContext: PageContext{SiteID: "1000", ClassID: "12", SID: "-3-0-0-0-240", SiteName: "Frontend test site", Lang: "0"},
		Outcome:     LoginForm, SaveSID: "0", ShowSiteRegistration: true,
		Presentation: LoginGeneral, RegistrationURL: "/wapreg.html?siteid=1000&classid=12",
	}
}

func fixtureRouter(t *testing.T, service LoginPageService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f, err := NewLoginFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNativeLoginRequiresRealService(t *testing.T) {
	var typedNil loginServiceFunc
	for _, service := range []LoginPageService{nil, typedNil} {
		if f, err := NewLoginFrontend(service); err == nil || f != nil {
			t.Fatalf("missing service accepted: %#v, %v", f, err)
		}
	}
}

func TestNativeLoginRegistersOnlyDirectRoutes(t *testing.T) {
	service := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) {
		return LoginResult{Status: http.StatusOK, View: fixtureLoginView()}, nil
	})
	r := fixtureRouter(t, service)
	wanted := map[string]bool{"GET " + LoginPath: true, "POST " + LoginPath: true, "GET " + GeneralLoginPath: true, "POST " + GeneralLoginPath: true, "GET " + StylesheetPath: true, "GET " + HeaderInteractionScriptPath: true, "GET " + LoginLogoPath: true, "GET " + LoginBackgroundPath: true}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if !wanted[key] {
			t.Fatalf("unexpected route: %s", key)
		}
		delete(wanted, key)
	}
	if len(wanted) != 0 {
		t.Fatalf("missing routes: %v", wanted)
	}
	f, _ := NewLoginFrontend(service)
	if err := f.RegisterNativeRoutes(r); err == nil {
		t.Fatal("duplicate registration accepted")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/waplogin.aspx", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("historical alias was served: %d", w.Code)
	}
}

func TestNativeLoginPassesOriginalRequestToService(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			form := "action=login&logname=test-user&logpass=not-a-real-password&savesid=1&siteid=1000&classid=12&sid=test-sid&backurl=%2Fwapindex.html&g=Login"
			req := httptest.NewRequest(method, LoginPath+"?siteid=1000", strings.NewReader(form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			calls := 0
			r := fixtureRouter(t, loginServiceFunc(func(ctx context.Context, actual *http.Request) (LoginResult, error) {
				calls++
				if actual != req || ctx != req.Context() || actual.URL.Path != LoginPath || actual.Method != method {
					t.Fatal("request replaced, redirected or rewritten")
				}
				body, err := io.ReadAll(actual.Body)
				if err != nil || string(body) != form {
					t.Fatalf("controller consumed or altered form: %q, %v", body, err)
				}
				return LoginResult{Status: http.StatusOK, View: fixtureLoginView(), SetCookies: []string{"ASPNET_SessionId=test-session; Path=/; HttpOnly"}}, nil
			}))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if calls != 1 || w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("incorrect response: calls=%d status=%d headers=%v", calls, w.Code, w.Header())
			}
			if w.Header().Get("Set-Cookie") != "ASPNET_SessionId=test-session; Path=/; HttpOnly" {
				t.Fatal("service cookie was changed")
			}
			if strings.Contains(w.Body.String(), "not-a-real-password") || strings.Contains(w.Body.String(), ".aspx") {
				t.Fatal("password echoed or ASPX navigation emitted")
			}
		})
	}
}

func TestNativeLoginPreservesFormContractAndEscapesData(t *testing.T) {
	view := fixtureLoginView()
	view.SiteName = `<script>site</script>`
	view.Username = `"><script>username</script>`
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	html := body.String()
	for _, marker := range []string{
		`name="logname"`, `name="logpass"`, `name="savesid"`, `name="action" value="login"`,
		`name="siteid"`, `name="classid"`, `name="sid"`, `name="backurl"`, `name="g"`,
		`type="checkbox" name="savesid" value="0" checked`, `method="post"`, `accept-charset="utf-8"`,
		`/wapreg.html?`, `/wapgetpw.html?`, `/wapregsite.html?`, `/wapindex.html?`, `/bbs/book_search.html?`,
		CompactStylesheet, `class="kl-native-search"`, `<svg width="20" height="20"`,
	} {
		if !strings.Contains(html, marker) {
			t.Errorf("missing marker: %s", marker)
		}
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, `name="logpass" value=`) || strings.Contains(html, " required") || strings.Contains(html, "maxlength=") {
		t.Fatal("unescaped input, echoed password or added validation rule")
	}
	if !strings.Contains(html, "&lt;script&gt;site&lt;/script&gt;") {
		t.Fatal("site title was not escaped")
	}
}

func TestNativeLoginOutcomePresentation(t *testing.T) {
	for _, outcome := range []LoginOutcome{LoginForm, LoginEmptyUsername, LoginEmptyPassword, LoginUnknownUser, LoginWrongPassword, LoginLockedUser, LoginLimitReached, LoginDenied} {
		t.Run(string(outcome), func(t *testing.T) {
			view := fixtureLoginView()
			view.Outcome, view.SaveSID, view.LoginLimit, view.Message = outcome, "1", "0", "Site policy rejected the request."
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err != nil {
				t.Fatal(err)
			}
			html := body.String()
			if !strings.Contains(html, `type="checkbox" name="savesid" value="0" checked`) || strings.Contains(html, `http-equiv="refresh"`) || strings.Contains(html, `kl-native-message--success`) {
				t.Fatal("new reference checkbox contract lost or rejection presented as success")
			}
			if outcome != LoginForm && !strings.Contains(html, `role="alert"`) {
				t.Fatal("business error was hidden")
			}
		})
	}
}

func TestNativeLoginSuccessKeepsNativeTimedContinuation(t *testing.T) {
	view := fixtureLoginView()
	view.Outcome = LoginAuthenticated
	view.ContinueURL = "/bbs/userinfo.html?siteid=1000&sid=test-signed-sid"
	var body bytes.Buffer
	if err := RenderLogin(&body, view); err != nil {
		t.Fatal(err)
	}
	html := body.String()
	if !strings.Contains(html, `http-equiv="refresh" content="2;url=/bbs/userinfo.html?siteid=1000&amp;sid=test-signed-sid"`) ||
		!strings.Contains(html, `class="kl-native-button" href="/bbs/userinfo.html?siteid=1000&amp;sid=test-signed-sid"`) || strings.Contains(html, "<form") {
		t.Fatal("native success timer/manual continuation missing, or login form remains")
	}
}

func TestNativeLoginLanguageMapping(t *testing.T) {
	for _, tc := range []struct{ lang, htmlLang, label string }{
		{"0", "zh-CN", "\u767b\u5f55\u7f51\u7ad9"}, {"1", "zh-TW", "\u767b\u9304\u7db2\u7ad9"}, {"2", "en", "Log in"}, {"unexpected", "en", "Log in"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			view := fixtureLoginView()
			view.Lang = tc.lang
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(body.String(), `lang="`+tc.htmlLang+`"`) || !strings.Contains(body.String(), tc.label) {
				t.Fatal("original language selection changed")
			}
		})
	}
}

func TestNativeLoginRejectsIncompleteOrObsoleteView(t *testing.T) {
	mutations := map[string]func(*LoginView){
		"missing-site":         func(v *LoginView) { v.SiteID = "" },
		"missing-presentation": func(v *LoginView) { v.Presentation = "" },
		"unknown-presentation": func(v *LoginView) { v.Presentation = "UNKNOWN" },
		"missing-registration": func(v *LoginView) { v.RegistrationURL = "" },
		"old-registration":     func(v *LoginView) { v.RegistrationURL = "/wapreg.aspx" },
		"unknown-result":       func(v *LoginView) { v.Outcome = "UNKNOWN" },
		"missing-denial":       func(v *LoginView) { v.Outcome = LoginDenied },
		"aspx-backurl":         func(v *LoginView) { v.BackURL = "/wapindex.aspx?siteid=1000" },
		"aspx-success":         func(v *LoginView) { v.Outcome, v.ContinueURL = LoginAuthenticated, "/wapindex.aspx" },
		"missing-success-url":  func(v *LoginView) { v.Outcome = LoginAuthenticated },
		"external-stylesheet":  func(v *LoginView) { v.Stylesheets = []string{"https://external.test/style.css"} },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			view := fixtureLoginView()
			mutate(&view)
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err == nil || body.Len() != 0 {
				t.Fatalf("invalid view accepted or partially emitted: err=%v bytes=%d", err, body.Len())
			}
		})
	}
}

func TestNativeLoginFailsClosedWithoutCookieOrExceptionLeak(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*LoginResult) error
	}{
		{"service-error", func(*LoginResult) error { return errors.New("private database details") }},
		{"missing-status", func(r *LoginResult) error { r.Status = 0; return nil }},
		{"redirect-status", func(r *LoginResult) error { r.Status = http.StatusFound; return nil }},
		{"bodyless-status", func(r *LoginResult) error { r.Status = http.StatusNoContent; return nil }},
		{"unknown-result", func(r *LoginResult) error { r.View.Outcome = "UNKNOWN"; return nil }},
		{"invalid-cookie", func(r *LoginResult) error { r.SetCookies = []string{"not-a-cookie"}; return nil }},
		{"cookie-injection", func(r *LoginResult) error { r.SetCookies = []string{"sid=ok\r\nLocation: /wapindex.aspx"}; return nil }},
		{"inconsistent-success", func(r *LoginResult) error {
			r.Status = http.StatusForbidden
			r.View.Outcome = LoginAuthenticated
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixtureRouter(t, loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) {
				result := LoginResult{Status: http.StatusOK, View: fixtureLoginView(), SetCookies: []string{"ASPNET_SessionId=test-session; Path=/; HttpOnly"}}
				err := tc.mutate(&result)
				return result, err
			}))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, LoginPath, nil))
			if w.Code != http.StatusServiceUnavailable || w.Body.String() != "FUNCTION_UNAVAILABLE\n" || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatalf("failure leaked cookie, details or success: %d %v %q", w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

func TestNativeFrontendStyleAsset(t *testing.T) {
	r := fixtureRouter(t, loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) {
		t.Fatal("asset request must not invoke authentication service")
		return LoginResult{}, nil
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, StylesheetPath+"?v=test", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatal("native stylesheet not served correctly")
	}
	for _, marker := range []string{"height: 32px", "min-height: 80px", "width: 30px; height: 30px"} {
		if !strings.Contains(w.Body.String(), marker) {
			t.Errorf("compact rule missing: %s", marker)
		}
	}
}

func TestNativeFrontendSharedCompactScopeAndSubmitTypeStyles(t *testing.T) {
	var body bytes.Buffer
	if err := RenderLogin(&body, fixtureLoginView()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `data-kelin-unified="1"`) {
		t.Fatal("shared compact stylesheet is loaded but its scope is absent")
	}
	css, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, excludedType := range []string{"submit", "button", "reset"} {
		if !strings.Contains(string(css), ":not([type="+excludedType+"])") {
			t.Fatalf("text input styles override %s button presentation", excludedType)
		}
	}
}

func TestNativePageURLValidation(t *testing.T) {
	for _, value := range []string{"/", "/wapindex.html?siteid=1000&sid=test", "/bbs/book_search.html?key=original.aspx", "/bbs/userinfo.html#section"} {
		actual, err := NativePageURL(value)
		if err != nil || actual != value {
			t.Errorf("native URL changed or rejected: %q => %q %v", value, actual, err)
		}
	}
	for _, value := range []string{"", "wapindex.html", "/wapindex.aspx", "/WAPINDEX.ASPX", "https://external.test/x.html", "//external.test/x.html", "/%2fexternal.test/x.html", "/../x.html", "/%2e%2e/x.html", "/x\\y.html", "/x%5cy.html", "/x.html\r\nLocation: /x.aspx", "javascript:alert(1)"} {
		if _, err := NativePageURL(value); err == nil {
			t.Errorf("non-native navigation accepted: %q", value)
		}
	}
	page := fixtureLoginView().PageContext
	page.SID = `test&sid=other"`
	parsed, err := url.Parse(pageURL(LoginPath, page, true))
	if err != nil || parsed.Query().Get("sid") != page.SID || len(parsed.Query()["sid"]) != 1 || parsed.Query().Get("classid") != "12" {
		t.Fatal("native navigation did not encode the original context atomically")
	}
}
