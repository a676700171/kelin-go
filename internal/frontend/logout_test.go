package frontend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

type logoutServiceFunc func(context.Context, *http.Request) (LogoutResult, error)

func (f logoutServiceFunc) LoadLogoutPage(ctx context.Context, r *http.Request) (LogoutResult, error) {
	return f(ctx, r)
}

func nativeLogoutTestView() LogoutView {
	return LogoutView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "fixture-sid", Lang: "0", SiteName: "logout test"}, Outcome: LogoutForm,
		HiddenFields: []NativeHiddenField{{"siteid", "1000"}, {"classid", "0"}, {"sid", "fixture-sid"}, {"isGO", "OK"}, {"csrf", "backend-token"}}}
}

const logoutTestCustom = `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<aside data-qa-custom="1">custom logout</aside>{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`

func TestNativeLogoutFormThreeLanguagesAndCompleteCustomBody(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, custom := range []bool{false, true} {
			view := nativeLogoutTestView()
			view.Lang = lang
			if custom {
				view.CustomLayout = &NativePageLayout{Template: logoutTestCustom}
			}
			if err := ValidateLogoutView(view); err != nil {
				t.Fatal(lang, custom, err)
			}
			var b bytes.Buffer
			if err := RenderLogout(&b, view); err != nil {
				t.Fatal(err)
			}
			body := b.String()
			headerLabels, _ := labelsFor(lang)
			for _, needle := range []string{`action="/waplogout.html"`, `method="post"`, `accept-charset="utf-8"`, `name="isGO" value="OK"`, `name="sid" value="fixture-sid"`, `type="submit"`, `aria-label="` + headerLabels.Search + `"`} {
				if !strings.Contains(body, needle) {
					t.Fatalf("missing logout contract %s, lang=%s custom=%v", needle, lang, custom)
				}
			}
			if strings.Count(body, `id="logout-form"`) != 1 || strings.Count(body, `data-native-slot="body"`) != 1 || strings.Contains(body, ".aspx") {
				t.Fatal("logout duplicated or retained legacy page")
			}
		}
	}
}

func TestNativeLogoutRejectsInvalidHiddenContext(t *testing.T) {
	cases := map[string]func(*LogoutView){
		"no fields":              func(v *LogoutView) { v.HiddenFields = nil },
		"missing SID":            func(v *LogoutView) { v.SID = "" },
		"mismatched site":        func(v *LogoutView) { v.HiddenFields[0].Value = "1001" },
		"lowercase action value": func(v *LogoutView) { v.HiddenFields[3].Value = "ok" },
		"lowercase action name":  func(v *LogoutView) { v.HiddenFields[3].Name = "isgo" },
		"duplicate case":         func(v *LogoutView) { v.HiddenFields = append(v.HiddenFields, NativeHiddenField{"SID", "other"}) },
		"password": func(v *LogoutView) {
			v.HiddenFields = append(v.HiddenFields, NativeHiddenField{"needpassword", "secret"})
		},
		"alternate action": func(v *LogoutView) { v.HiddenFields = append(v.HiddenFields, NativeHiddenField{"go", "1"}) },
		"backurl": func(v *LogoutView) {
			v.HiddenFields = append(v.HiddenFields, NativeHiddenField{"backurl", "/myfile.html"})
		},
		"empty CSRF":         func(v *LogoutView) { v.HiddenFields[4].Value = " " },
		"invalid field name": func(v *LogoutView) { v.HiddenFields = append(v.HiddenFields, NativeHiddenField{"bad name", "value"}) },
		"invalid UTF8": func(v *LogoutView) {
			v.HiddenFields = append(v.HiddenFields, NativeHiddenField{"lang", string([]byte{0xff})})
		},
		"invalid custom":  func(v *LogoutView) { v.CustomLayout = &NativePageLayout{Template: "<html>no slots</html>"} },
		"unknown outcome": func(v *LogoutView) { v.Outcome = "SUCCESS" },
		"empty denial":    func(v *LogoutView) { v.Outcome, v.Message = LogoutDenied, " " },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			view := nativeLogoutTestView()
			change(&view)
			var b bytes.Buffer
			if err := RenderLogout(&b, view); err == nil || b.Len() != 0 {
				t.Fatal("invalid logout context emitted content")
			}
		})
	}
	view := nativeLogoutTestView()
	view.HiddenFields = view.HiddenFields[:4]
	if err := ValidateLogoutView(view); err != nil {
		t.Fatal("renderer introduced a CSRF policy not supplied by backend", err)
	}
}

func TestNativeLogoutDeniedSanitizesCustomContext(t *testing.T) {
	view := nativeLogoutTestView()
	view.Outcome, view.Message = LogoutDenied, `<script>denied</script>`
	view.HiddenFields = append(view.HiddenFields, NativeHiddenField{"password", "private value"})
	view.CustomLayout = &NativePageLayout{Template: strings.Replace(logoutTestCustom, "custom logout", `custom logout {{range .Page.HiddenFields}}{{.Value}}{{end}}`, 1)}
	var b bytes.Buffer
	if err := RenderLogout(&b, view); err != nil {
		t.Fatal(err)
	}
	body := b.String()
	if strings.Contains(body, "private value") || strings.Contains(body, "backend-token") || strings.Contains(body, "logout-form") || strings.Contains(body, "<script>denied") || !strings.Contains(body, "&lt;script&gt;denied&lt;/script&gt;") {
		t.Fatal("logout denial leaked confirmation data or failed escaping")
	}
	if len(view.HiddenFields) != 6 {
		t.Fatal("renderer mutated caller context")
	}
}

func TestNativeLogoutPassesRawGetPostAndRedirectsOnlyAfterService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r := httptest.NewRequest(method, LogoutPath+"?siteid=1000&isGO=other", strings.NewReader("siteid=1000&isGO=OK&sid=raw%2Bsid"))
		called := false
		service := logoutServiceFunc(func(_ context.Context, got *http.Request) (LogoutResult, error) {
			called = true
			body, err := io.ReadAll(got.Body)
			if got != r || err != nil || string(body) != "siteid=1000&isGO=OK&sid=raw%2Bsid" || got.URL.RawQuery != "siteid=1000&isGO=other" {
				t.Fatal("frontend consumed or rewrote original logout request")
			}
			return LogoutResult{Status: http.StatusFound, RedirectURL: "/wapindex.html?siteid=1000", SetCookies: []string{"sidtest=; Path=/", "GET42=; Path=/"}}, nil
		})
		f, err := NewLogoutFrontend(service)
		if err != nil {
			t.Fatal(err)
		}
		engine := gin.New()
		if err := f.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		if !called || w.Code != http.StatusFound || w.Header().Get("Location") != "/wapindex.html?siteid=1000" || len(w.Header().Values("Set-Cookie")) != 2 {
			t.Fatal("native logout did not deliver verified service result", w.Code)
		}
		w = httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/waplogout.aspx", nil))
		if w.Code != http.StatusNotFound {
			t.Fatal("old logout alias was registered")
		}
	}
}

func TestNativeLogoutFailureDoesNotEmitCookiesOrLocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name   string
		result LogoutResult
		err    error
	}{
		{"service error", LogoutResult{}, errors.New("business incomplete")},
		{"bad redirect", LogoutResult{Status: 302, RedirectURL: "/wapindex.aspx", SetCookies: []string{"sidtest=; Path=/"}}, nil},
		{"mixed redirect", LogoutResult{Status: 302, RedirectURL: "/wapindex.html", View: nativeLogoutTestView(), SetCookies: []string{"sidtest=; Path=/"}}, nil},
		{"wrong form status", LogoutResult{Status: 403, View: nativeLogoutTestView(), SetCookies: []string{"sidtest=; Path=/"}}, nil},
		{"missing fields", LogoutResult{Status: 200, View: LogoutView{PageContext: nativeLogoutTestView().PageContext, Outcome: LogoutForm}, SetCookies: []string{"sidtest=; Path=/"}}, nil},
		{"bad Cookie", LogoutResult{Status: 200, View: nativeLogoutTestView(), SetCookies: []string{"x=1\r\nLocation: /bad"}}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			f, _ := NewLogoutFrontend(logoutServiceFunc(func(context.Context, *http.Request) (LogoutResult, error) { return test.result, test.err }))
			engine := gin.New()
			if err := f.RegisterNativeRoutes(engine); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, LogoutPath, strings.NewReader("isGO=OK")))
			if w.Code != 503 || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("failed native logout emitted partial HTTP result")
			}
		})
	}
}

func TestNativeMemberSessionFrontendRequiresLogoutAndAtomicRegistration(t *testing.T) {
	login := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) { return LoginResult{}, nil })
	myfile := myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) { return MyFileResult{}, nil })
	if _, err := NewMemberSessionFrontend(login, searchServiceFixture{}, myfile, nil); err == nil {
		t.Fatal("complete member batch accepted missing logout")
	}
	f, err := NewMemberSessionFrontend(login, searchServiceFixture{}, myfile, logoutServiceFunc(func(context.Context, *http.Request) (LogoutResult, error) { return LogoutResult{}, nil }))
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST(LogoutPath, func(*gin.Context) {})
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("logout collision partially registered member batch")
	}
	r = gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, route := range r.Routes() {
		counts[route.Method+" "+route.Path]++
	}
	for _, key := range []string{"GET " + LogoutPath, "POST " + LogoutPath, "GET " + MyFilePath, "GET " + StylesheetPath} {
		if counts[key] != 1 {
			t.Fatal("missing or duplicated member route", key)
		}
	}
}

func TestNativeLogoutConcurrentTemplateIsolation(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(custom bool) {
			defer wg.Done()
			view := nativeLogoutTestView()
			if custom {
				view.CustomLayout = &NativePageLayout{Template: logoutTestCustom}
			}
			var b bytes.Buffer
			if err := RenderLogout(&b, view); err != nil || strings.Contains(b.String(), "custom logout") != custom {
				t.Error("logout template isolation failed", err)
			}
		}(i%2 == 0)
	}
	wg.Wait()
}
