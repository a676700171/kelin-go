package frontend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

type homepageServiceFunc func(context.Context, *http.Request) (HomepageResult, error)

func (f homepageServiceFunc) LoadHomepagePage(ctx context.Context, r *http.Request) (HomepageResult, error) {
	return f(ctx, r)
}

func homepageTestView() HomepageView {
	return HomepageView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "TEST SITE", Lang: "0"},
		Outcome:     HomepageReady, Title: "TEST HOME",
		Content: &HomepageContent{
			Template: `<p>{{.Values.intro}}</p><nav class="kl-home-links">{{range .Lists.account}}<a href="{{.URL}}">{{.Label}}</a>{{end}}</nav><ul class="kl-home-list">{{range .Lists.columns}}<li>{{if .URL}}<a href="{{.URL}}">{{.Label}}</a>{{else}}{{.Label}} <span class="kl-home-pending">{{.PendingReason}}</span>{{end}}{{if .ImageURL}}<img src="{{.ImageURL}}" alt="{{.ImageAlt}}">{{end}}<small>{{.Detail}}</small></li>{{end}}</ul><p>{{.Values.footer}}</p>`,
			Values:   map[string]string{"intro": "actual intro <not markup>", "footer": "actual footer"},
			Lists: map[string][]HomepageItem{
				"account": {{Key: "login", Label: "Log in", URL: LoginPath + "?siteid=1000"}},
				"columns": {{Key: "c12", Label: "Column 12", URL: "/wapindex.html?siteid=1000&classid=12", Detail: "formatted count 7"}, {Key: "c13", Label: "Column 13", PendingReason: "not migrated", ImageURL: LoginLogoPath, ImageAlt: "column image"}},
			},
		},
	}
}

func TestNativeHomepageDynamicContentAndCompleteCustomBody(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := homepageTestView()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err != nil {
			t.Fatal(err)
		}
		text := body.String()
		for _, value := range []string{"TEST HOME", "Column 12", "Column 13", "formatted count 7", "not migrated", "actual footer", "&lt;not markup&gt;", `class="kl-native-search"`, HomepageStylesheetPath} {
			if !strings.Contains(text, value) {
				t.Fatalf("missing actual homepage content %q", value)
			}
		}
		if strings.Count(text, `data-native-slot="body"`) != 1 || strings.Index(text, "Column 12") > strings.Index(text, "Column 13") || strings.Contains(text, ".aspx") {
			t.Fatal("homepage dropped or reordered content")
		}
		if err := ValidateHomepageView(view); err != nil {
			t.Fatal(err)
		}
		view.Content.Values["intro"] = "a different live value"
		view.Content.Lists["columns"][0].Label = "new real column label"
		body.Reset()
		if err := RenderHomepage(&body, view); err != nil || !strings.Contains(body.String(), "new real column label") || strings.Contains(body.String(), "actual intro") {
			t.Fatal("homepage is a fixed/sample document")
		}
	}
}

func TestNativeHomepageReferenceContentHasNoExtraCardOrHeading(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := homepageTestView()
		view.Content.Template = `<div class="search2" style="height:150px"><div style="position:relative;top:115px"><form id="search-form2" class="search-form2" action="/bbs/book_list.html" method="get"><input class="search-input2" type="text" name="key"><button class="search-btn2" type="submit"></button></form></div></div><ul class="index-nav"><li>{{.Values.intro}}</li></ul><div class="tabBox"><div class="hd">original tab header</div><div class="bd">{{.Values.footer}}</div></div>`
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var output bytes.Buffer
		if err := RenderHomepage(&output, view); err != nil {
			t.Fatal(err)
		}
		body := output.String()
		if strings.Contains(body, `class="kl-native-card"`) || strings.Contains(body, `id="homepage-title"`) ||
			!strings.Contains(body, `kl-native-homepage--reference`) || !strings.Contains(body, `aria-label="TEST HOME"`) {
			t.Fatal("ready homepage gained a replacement card/heading or lost its reference body")
		}
		for _, slot := range []string{"header", "body", "footer"} {
			if strings.Count(body, `data-native-slot="`+slot+`"`) != 1 {
				t.Fatalf("homepage changed the protected %s slot", slot)
			}
		}
		previous := -1
		for _, marker := range []string{`class="search2"`, "height:150px", "top:115px", `id="search-form2"`, `class="search-btn2"`, `class="index-nav"`, `class="tabBox"`, "actual footer"} {
			position := strings.Index(body, marker)
			if position <= previous {
				t.Fatalf("homepage changed original banner/control/content order at %q", marker)
			}
			previous = position
		}
		if !custom && !strings.Contains(body, `<body class="kl-native kl-native-reference">`) {
			t.Fatal("default ready homepage lost the shared reference presentation marker")
		}
	}
}

func TestNativeHomepageReferenceWidthAndCompactSearchAreScoped(t *testing.T) {
	css, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		"main.kl-native-main.kl-native-homepage--reference { width: 100%; max-width: 720px; margin: 0 auto; box-shadow: 0 7px 17px #ccc; background: #f9f8f8; padding: 0; }",
		".kl-homepage-content .search2 { box-sizing: content-box; }",
		".kl-homepage-content #search-form2.search-form2 { display: flex; align-items: center; box-sizing: content-box; min-height: 0; height: 33px; line-height: 30px; padding-top: 0; padding-bottom: 0; }",
		".kl-homepage-content #search-form2 .search-input2 { box-sizing: border-box; width: auto; min-width: 0; flex: 1 1 auto; min-height: 0; border: 0; }",
		"html[data-kelin-unified=\"1\"] .kl-homepage-content #search-form2 .search-input2 { height: 30px !important; padding: 0 3px !important; margin: 0 38px 0 0 !important; border-radius: 0 !important; font-size: 15px !important; font-family: Arial, sans-serif; line-height: 30px !important; }",
		".kl-homepage-content #search-form2 .search-btn2 { box-sizing: border-box; min-height: 32px; height: 32px; width: 40px; top: 0; right: 0; margin: 0; padding: 0; background-position: center center; }",
	} {
		if !strings.Contains(string(css), rule) {
			t.Fatalf("homepage reference width/controls lost their scoped rule: %q", rule)
		}
	}
	for _, forbidden := range []string{"\n.search2 {", "height: 150px", "top: 115px", "background-image:", ".kl-native-main {"} {
		if strings.Contains("\n"+string(css), forbidden) {
			t.Fatalf("homepage stylesheet changed original banner or unrelated pages: %q", forbidden)
		}
	}
}

func TestNativeHomepageOriginalCenteredWidthWinsAfterSharedReferenceCSS(t *testing.T) {
	data, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	// (0,2,1) must beat the later shared (0,2,0) rule without changing other pages.
	rule := "main.kl-native-main.kl-native-homepage--reference { width: 100%; max-width: 720px; margin: 0 auto; box-shadow: 0 7px 17px #ccc; background: #f9f8f8; padding: 0; }"
	// A search-button margin is unrelated to the main container's cascade.
	mainMarginOverride := func(stylesheet string) bool {
		for _, block := range strings.Split(stylesheet, "}") {
			selector, declarations, ok := strings.Cut(block, "{")
			if ok && (strings.Contains(selector, ".kl-native-main") || strings.Contains(selector, ".kl-native-homepage--reference")) && strings.Contains(declarations, "!important; margin") {
				return true
			}
		}
		return false
	}
	for _, tc := range []struct {
		name string
		css  string
		want bool
	}{
		{"compact-search", ".kl-homepage-content #search-form2 .search-btn2 { width: 40px !important; margin: 0; }", false},
		{"main-override", "main.kl-native-main.kl-native-homepage--reference { width: 100% !important; margin: 0; }", true},
		{"shared-override", ".kl-native-reference .kl-native-main { width: 100% !important; margin: 0; }", true},
		{"homepage-override", ".kl-native-homepage--reference { width: 100% !important; margin: 0; }", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mainMarginOverride(tc.css); got != tc.want {
				t.Fatalf("main margin override = %v, want %v", got, tc.want)
			}
		})
	}
	if strings.Count(css, rule) != 1 || strings.Contains(css, "max-width: none") || mainMarginOverride(css) {
		t.Fatal("original homepage lost its single scoped centered-width rule")
	}
	shared, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shared), ".kl-native-reference .kl-native-main { max-width: none; margin: 0; padding: 0; }") ||
		!strings.Contains(string(shared), ".kl-native-header--reference { position: sticky; top: 0;") {
		t.Fatal("shared reference cascade/header changed; recheck homepage width and top-offset ownership")
	}
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "custom"
		}
		t.Run(name, func(t *testing.T) {
			view := homepageTestView()
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			var output bytes.Buffer
			if err := RenderHomepage(&output, view); err != nil {
				t.Fatal(err)
			}
			body := output.String()
			asset := HomepageStylesheetPath + "?v=" + HomepageStylesheetVersion
			homeStyle, sharedStyle := strings.Index(body, asset), strings.Index(body, StylesheetPath+"?v="+StylesheetVersion)
			if strings.Count(body, asset) != 1 || homeStyle < 0 || sharedStyle <= homeStyle ||
				strings.Count(body, `data-native-slot="body"`) != 1 || strings.Contains(body, `<div class="mains">`) ||
				!strings.Contains(body, `<main class="kl-native-main kl-native-homepage kl-native-homepage--reference"`) {
				t.Fatal("homepage width fix lost its asset/cascade or duplicated the original main shell")
			}
			if strings.Index(body, "Column 12") >= strings.Index(body, "Column 13") || !strings.Contains(body, "not migrated") {
				t.Fatal("homepage width fix changed actual content order or pending explanation")
			}
		})
	}
}

func TestNativeHomepageInvalidContentFailsBeforeOutput(t *testing.T) {
	cases := map[string]func(*HomepageView){
		"no content":            func(v *HomepageView) { v.Content = nil },
		"no title":              func(v *HomepageView) { v.Title = "" },
		"missing value":         func(v *HomepageView) { delete(v.Content.Values, "intro") },
		"missing query list":    func(v *HomepageView) { delete(v.Content.Lists, "columns") },
		"missing indexed value": func(v *HomepageView) { v.Content.Template = `<p>{{index .Values "absent"}}</p>` },
		"out of range index":    func(v *HomepageView) { v.Content.Template = `<p>{{(index .Lists.columns 9).Label}}</p>` },
		"empty body":            func(v *HomepageView) { v.Content.Template = "{{range .Lists.columns}}{{end}}" },
		"legacy definition":     func(v *HomepageView) { v.Content.Template = `<a href="/wapindex.aspx">old</a>` },
		"injected document":     func(v *HomepageView) { v.Content.Template = `<meta http-equiv="refresh" content="0;url=/">` },
		"protected main":        func(v *HomepageView) { v.Content.Template = `<main id="main">{{.Values.intro}}</main>` },
		"protected slot":        func(v *HomepageView) { v.Content.Template = `<div data-native-slot="body">{{.Values.intro}}</div>` },
		"server markup":         func(v *HomepageView) { v.Content.Template = `<div runat="server">{{.Values.intro}}</div>` },
		"legacy value URL": func(v *HomepageView) {
			v.Content.Template = `<a href="{{.Values.intro}}">old</a>`
			v.Content.Values["intro"] = "/wapindex%252Easpx"
		},
		"duplicate item":      func(v *HomepageView) { v.Content.Lists["columns"][1].Key = "c12" },
		"active pending item": func(v *HomepageView) { v.Content.Lists["columns"][0].PendingReason = "pending" },
		"bad image":           func(v *HomepageView) { v.Content.Lists["columns"][1].ImageURL = "javascript:alert(1)" },
		"ambiguous outbound":  func(v *HomepageView) { v.Content.Lists["columns"][0].ExternalURL = "https://fixture.example/outbound" },
		"bad UTF8":            func(v *HomepageView) { v.Content.Values["intro"] = string([]byte{0xff}) },
		"unknown outcome":     func(v *HomepageView) { v.Outcome = "SUCCESS" },
		"invalid custom":      func(v *HomepageView) { v.CustomLayout = &NativePageLayout{Template: `<html>lost body</html>`} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			view := homepageTestView()
			mutate(&view)
			var body bytes.Buffer
			if err := RenderHomepage(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("invalid homepage emitted partial success")
			}
		})
	}
}

func TestNativeHomepageDeniedAndPasswordDoNotLeakContent(t *testing.T) {
	for _, custom := range []bool{false, true} {
		for _, outcome := range []HomepageOutcome{HomepageDenied, HomepagePasswordRequired, HomepagePasswordRejected} {
			view := homepageTestView()
			view.Outcome = outcome
			view.SID = "private-sid"
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			if outcome == HomepageDenied {
				view.Message = "No permission"
			} else {
				view.Prompt = &MemberPasswordPrompt{FormActionURL: HomepagePath, ClientIP: "127.0.0.1", HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "sid", Value: view.SID}}}
			}
			var body bytes.Buffer
			if err := RenderHomepage(&body, view); err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"actual intro", "Column 12", "actual footer", "TEST HOME"} {
				if strings.Contains(body.String(), secret) {
					t.Fatalf("non-ready homepage leaked %q", secret)
				}
			}
			if outcome == HomepageDenied && strings.Contains(body.String(), "private-sid") {
				t.Fatal("denied homepage leaked SID")
			}
			if !strings.Contains(body.String(), `class="kl-native-card"`) || !strings.Contains(body.String(), `id="homepage-title"`) || strings.Contains(body.String(), "kl-native-homepage--reference") {
				t.Fatal("homepage gate lost its message/password panel or gained ready-only width")
			}
			if outcome != HomepageDenied && (!strings.Contains(body.String(), `name="needpassword"`) || !strings.Contains(body.String(), `action="/wapindex.html"`) || !strings.Contains(body.String(), `name="go"`)) {
				t.Fatal("homepage password form lost original submission contract")
			}
		}
	}
}

func TestNativeHomepageRawRequestsJSONAndRedirectAtomicity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	view := homepageTestView()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, path := range []string{HomepagePath, "/"} {
			request := httptest.NewRequest(method, path+"?siteid=1000&classid=12&x=%26%23", strings.NewReader("needpassword=test-only&classid=0"))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			called := false
			f, _ := NewHomepageFrontend(homepageServiceFunc(func(ctx context.Context, actual *http.Request) (HomepageResult, error) {
				called = actual == request && ctx == request.Context()
				raw, _ := io.ReadAll(actual.Body)
				if string(raw) != "needpassword=test-only&classid=0" {
					t.Fatal("frontend consumed original submission")
				}
				return HomepageResult{Status: 200, View: view}, nil
			}))
			r := gin.New()
			if err := f.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, request)
			if !called || w.Code != 200 {
				t.Fatal("homepage/root does not directly dispatch real request")
			}
		}
	}
	for _, data := range []string{"null", "[]", `[{"classname":"original query value"}]`} {
		f, _ := NewHomepageFrontend(homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) {
			return HomepageResult{Status: 200, JSON: json.RawMessage(data)}, nil
		}))
		r := gin.New()
		_ = f.RegisterNativeRoutes(r)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", HomepagePath+"?output=json", nil))
		if w.Code != 200 || w.Body.String() != data || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Fatal("actual homepage JSON changed or gained document chrome")
		}
	}
	for _, result := range []HomepageResult{
		{Status: 302, ExternalRedirectURL: "javascript:alert(1)", SetCookies: []string{"sid=; Path=/"}},
		{Status: 302, ExternalRedirectURL: "https://fixture.example/page", RedirectURL: HomepagePath, SetCookies: []string{"sid=; Path=/"}},
		{Status: 302, RedirectURL: "/wapindex.aspx", SetCookies: []string{"sid=; Path=/"}},
		{Status: 302, RedirectURL: HomepagePath, View: view, SetCookies: []string{"sid=; Path=/"}},
		{Status: 200, View: view, JSON: json.RawMessage(`[]`), SetCookies: []string{"sid=; Path=/"}},
		{Status: 200, JSON: json.RawMessage(`{}`), SetCookies: []string{"sid=; Path=/"}},
		{Status: 200, View: view, SetCookies: []string{"x=1\r\ny=2"}},
	} {
		f, _ := NewHomepageFrontend(homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) { return result, nil }))
		r := gin.New()
		_ = f.RegisterNativeRoutes(r)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", HomepagePath, nil))
		if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "TEST HOME") {
			t.Fatal("incomplete homepage emitted Cookie/redirect/success")
		}
	}
	f, _ := NewHomepageFrontend(homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) {
		return HomepageResult{Status: 303, RedirectURL: LoginPath + "?siteid=1000", SetCookies: []string{"old=; Path=/"}}, nil
	}))
	r := gin.New()
	_ = f.RegisterNativeRoutes(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", HomepagePath, nil))
	if w.Code != 303 || w.Header().Get("Location") != LoginPath+"?siteid=1000" || len(w.Header().Values("Set-Cookie")) != 1 {
		t.Fatal("real service redirect not passed through")
	}
}

func TestNativeSiteFrontendFourServicesAndAtomicComposition(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stop := errors.New("routing only; no real account operation")
	home := homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) { return HomepageResult{}, stop })
	login := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) { return LoginResult{}, stop })
	myfile := myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) { return MyFileResult{}, stop })
	logout := logoutServiceFunc(func(context.Context, *http.Request) (LogoutResult, error) { return LogoutResult{}, stop })
	var nilHome homepageServiceFunc
	for _, h := range []HomepagePageService{nil, nilHome} {
		if _, err := NewSiteFrontend(h, login, myfile, logout, nil); err == nil {
			t.Fatal("missing homepage accepted")
		}
	}
	for i := 0; i < 3; i++ {
		var l LoginPageService = login
		var m MyFilePageService = myfile
		var o LogoutPageService = logout
		if i == 0 {
			l = nil
		}
		if i == 1 {
			m = nil
		}
		if i == 2 {
			o = nil
		}
		if _, err := NewSiteFrontend(home, l, m, o, nil); err == nil {
			t.Fatal("missing account service accepted")
		}
	}
	f, err := NewSiteFrontend(home, login, myfile, logout, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{HomepagePath, "/", HomepageStylesheetPath, LoginPath, MyFilePath, LogoutPath, StylesheetPath} {
		r := gin.New()
		r.GET(path, func(*gin.Context) {})
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 1 {
			t.Fatal("site conflict partially mutated route batch")
		}
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, route := range r.Routes() {
		counts[route.Method+" "+route.Path]++
	}
	for _, path := range []string{HomepagePath, "/", LoginPath, GeneralLoginPath, MyFilePath, LogoutPath} {
		for _, method := range []string{"GET", "POST"} {
			if counts[method+" "+path] != 1 {
				t.Fatalf("missing complete site route %s %s", method, path)
			}
		}
	}
	if counts["GET "+StylesheetPath] != 1 || counts["GET "+SearchPath] != 0 {
		t.Fatal("duplicate assets or invented forum")
	}
	forum, err := NewForumFrontend(searchServiceFixture{}, bookListServiceFunc(func(context.Context, *http.Request) (BookListResult, error) { return BookListResult{}, stop }))
	if err != nil {
		t.Fatal(err)
	}
	f, err = NewSiteFrontend(home, login, myfile, logout, forum)
	if err != nil {
		t.Fatal(err)
	}
	r = gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/wapindex.aspx", nil))
	if w.Code != 404 {
		t.Fatal("ASPX alias introduced")
	}
	if _, err := NewSiteFrontend(home, login, myfile, logout, &ForumFrontend{}); err == nil {
		t.Fatal("incomplete forum accepted")
	}
}

func TestNativeHomepageConfiguredOutboundLinksAndRedirects(t *testing.T) {
	view := homepageTestView()
	view.Content.Template = `<a href="{{(index .Lists.outbound 0).ExternalURL}}">{{(index .Lists.outbound 0).Label}}</a>`
	view.Content.Lists["outbound"] = []HomepageItem{{Key: "outbound", Label: "Original configured link", ExternalURL: "https://fixture.example/target?siteid=1000"}}
	var body bytes.Buffer
	if err := RenderHomepage(&body, view); err != nil || !strings.Contains(body.String(), "https://fixture.example/target?siteid=1000") {
		t.Fatal("configured outbound link lost")
	}
	f, _ := NewHomepageFrontend(homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) {
		return HomepageResult{Status: 302, ExternalRedirectURL: "https://fixture.example/target?siteid=1000"}, nil
	}))
	r := gin.New()
	_ = f.RegisterNativeRoutes(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", HomepagePath, nil))
	if w.Code != 302 || w.Header().Get("Location") != "https://fixture.example/target?siteid=1000" {
		t.Fatal("service-selected outbound redirect changed")
	}
}

func TestNativeHomepageTabStripGeometry(t *testing.T) {
	css, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		".kl-homepage-content .swipe-wrap { width: 100% !important; height: auto !important; transform: none !important; }",
		".kl-homepage-content .swipe-wrap > .touch_roll { float: none; width: 100% !important; height: auto !important; }",
	} {
		if !strings.Contains(string(css), rule) {
			t.Fatal("native ordered tab content inherits fixed slide geometry")
		}
	}
	var body bytes.Buffer
	if err := RenderHomepage(&body, homepageTestView()); err != nil ||
		!strings.Contains(body.String(), HomepageStylesheetPath+"?v="+HomepageStylesheetVersion) {
		t.Fatal("native homepage stylesheet revision not rendered")
	}
}

func TestNativeHomepagePendingSummaryWrap(t *testing.T) {
	css, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := ".kl-homepage-content .native-module-pending { display: block; max-width: 100%; white-space: normal; overflow-wrap: anywhere; }"
	if !strings.Contains(string(css), rule) || strings.Contains(string(css), ".mx {") {
		t.Fatal("native pending notes inherit clipping or change ordinary legacy rows")
	}
	view := homepageTestView()
	view.Content.Template = `<div class="mx"><span class="native-module-pending">{{.Values.pending}}</span></div>`
	view.Content.Values["pending"] = "forum summary pending & explanation remains visible"
	var body bytes.Buffer
	if err := RenderHomepage(&body, view); err != nil ||
		!strings.Contains(body.String(), `class="native-module-pending"`) ||
		!strings.Contains(body.String(), "forum summary pending &amp; explanation remains visible") ||
		!strings.Contains(body.String(), HomepageStylesheetPath+"?v="+HomepageStylesheetVersion) {
		t.Fatal("pending note or revised scoped stylesheet was lost", err)
	}
}

func TestNativeHomepagePendingMenuRowsSizeToContent(t *testing.T) {
	css, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		".kl-homepage-content .index-nav { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); }",
		".kl-homepage-content .index-nav > li { float: none; width: auto; height: auto; min-width: 0; }",
		".kl-homepage-content .index-nav .native-module-pending { font-size: 12px; }",
	} {
		if !strings.Contains(string(css), rule) {
			t.Fatalf("native menu retains fixed-height clipping: missing %q", rule)
		}
	}
	view := homepageTestView()
	view.Content.Template = `<ul class="index-nav"><li><span class="native-module-pending"><i class="iconfont index-nav-ico">icon</i>module <small>(pending native action)</small></span></li><li><a href="/myfile.html?siteid=1000">active member page</a></li></ul>`
	var output bytes.Buffer
	if err := RenderHomepage(&output, view); err != nil {
		t.Fatal(err)
	}
	body := output.String()
	previous := -1
	for _, marker := range []string{`class="index-nav"`, `class="native-module-pending"`, "icon</i>module", "(pending native action)", `href="/myfile.html?siteid=1000"`, "active member page"} {
		position := strings.Index(body, marker)
		if position <= previous {
			t.Fatalf("native menu lost content or changed provider order at %q", marker)
		}
		previous = position
	}
	if !strings.Contains(body, HomepageStylesheetPath+"?v="+HomepageStylesheetVersion) {
		t.Fatal("native menu repair lost its stylesheet version")
	}
}

func TestNativeHomepagePendingTabHeadersSizeToContent(t *testing.T) {
	css, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		".kl-homepage-content .tabBox > .hd { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; height: auto; min-height: 45px; line-height: 24px; }",
		".kl-homepage-content .tabBox > .hd > h3 { float: none; min-width: 0; max-width: 100%; }",
		".kl-homepage-content .tabBox > .hd > ul { display: flex; flex-wrap: wrap; float: none; min-width: 0; max-width: 100%; margin-left: auto; }",
		".kl-homepage-content .tabBox > .hd > ul > li { float: none; min-width: 0; max-width: 100%; }",
	} {
		if !strings.Contains(string(css), rule) {
			t.Fatalf("native tab header retains fixed-height or floated clipping: missing %q", rule)
		}
	}
	view := homepageTestView()
	view.Content.Template = `<div class="tabBox"><div class="hd"><h3>native topic<span>News</span></h3><ul><li><span class="native-module-pending">software <small>(pending native tab)</small></span></li><li><span class="native-module-pending">tools <small>(pending native tab)</small></span></li></ul></div><div class="bd">retained topic body</div></div>`
	var output bytes.Buffer
	if err := RenderHomepage(&output, view); err != nil {
		t.Fatal(err)
	}
	body := output.String()
	previous := -1
	for _, marker := range []string{`class="tabBox"`, `class="hd"`, "native topic", "News", "software", "tools", `class="bd"`, "retained topic body"} {
		position := strings.Index(body, marker)
		if position <= previous {
			t.Fatalf("native tab header lost content or changed provider order at %q", marker)
		}
		previous = position
	}
	if strings.Count(body, "(pending native tab)") != 2 || !strings.Contains(body, HomepageStylesheetPath+"?v="+HomepageStylesheetVersion) {
		t.Fatal("native tab repair lost pending reasons or its stylesheet version")
	}
}

func TestNativeHomepageCloneAndConcurrentRendering(t *testing.T) {
	view := homepageTestView()
	original := CloneHomepageContent(view.Content)
	copy := CloneHomepageContent(view.Content)
	copy.Values["intro"] = "changed"
	copy.Lists["columns"][0].Label = "changed"
	if !reflect.DeepEqual(original, view.Content) {
		t.Fatal("content clone aliases producer data")
	}
	var workers sync.WaitGroup
	failures := make(chan error, 8)
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			var body bytes.Buffer
			if err := RenderHomepage(&body, view); err != nil {
				failures <- err
			}
		}()
	}
	workers.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, view.Content) {
		t.Fatal("render mutated producer content")
	}
}
