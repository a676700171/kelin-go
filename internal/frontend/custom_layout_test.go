package frontend

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

const fixtureCustomLayout = `<!doctype html>
<html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1">
<head>{{template "native-page-head" .}}<style>.qa-shell{max-width:100%;}</style></head>
<body class="kl-native{{if .Page.MainSite}} kl-native--main-login{{end}}">
{{template "native-header" .Layout}}
<div class="qa-shell" data-qa-custom="1">{{template "native-page-body" .Page}}</div>
{{template "native-footer" .Layout}}
</body></html>`

func fixtureMyFileLayout() string {
	return strings.Replace(fixtureCustomLayout, `{{if .Page.MainSite}} kl-native--main-login{{end}}`, "", 1)
}

func TestNativeCustomLayoutCompleteLoginAndSuccessPolicy(t *testing.T) {
	for _, presentation := range []LoginPresentation{LoginMainSite, LoginGeneral} {
		for _, outcome := range []LoginOutcome{LoginForm, LoginWrongPassword, LoginAuthenticated} {
			view := fixtureLoginView()
			view.Presentation, view.Outcome = presentation, outcome
			view.ContinueURL = "/myfile.html?siteid=1000&sid=test-only"
			view.Username = `"><script>custom-user</script>`
			view.CustomLayout = &NativePageLayout{Template: fixtureCustomLayout}
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err != nil {
				t.Fatal(err)
			}
			text := body.String()
			customExpected := presentation != LoginMainSite || outcome != LoginAuthenticated
			if strings.Contains(text, `data-qa-custom="1"`) != customExpected {
				t.Fatal("main/general custom success selection changed")
			}
			if strings.Count(text, `data-native-slot="body"`) != 1 || strings.Count(text, `class="kl-native-search"`) != 1 {
				t.Fatal("complete dynamic body or shared search omitted/duplicated")
			}
			if outcome == LoginAuthenticated {
				if strings.Count(text, `http-equiv="refresh"`) != 1 || !strings.Contains(text, `content="2;url=/myfile.html`) || strings.Contains(text, `name="logpass"`) {
					t.Fatal("native successful continuation is not preserved")
				}
			} else {
				if !strings.Contains(text, `name="logpass"`) || !strings.Contains(text, `name="action" value="login"`) || strings.Contains(text, `<script>custom-user`) {
					t.Fatal("custom shell lost complete escaped form")
				}
				if strings.Contains(text, `name="savesid"`) != (presentation == LoginGeneral) {
					t.Fatal("custom shell changed cookie-mode form contract")
				}
			}
			if err := ValidateLoginView(view); err != nil {
				t.Fatalf("backend preflight disagrees with renderer: %v", err)
			}
		}
	}
}

func TestNativeCustomLayoutMyFileCompleteAndDeniedPrivacy(t *testing.T) {
	view := fixtureMyFileView()
	view.AdminLinks = []MyFileLink{{Key: "site-admin", Label: "ADMIN INSIDE BODY", URL: "/hjw/adminindex.html?siteid=1000"}}
	view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
	var body bytes.Buffer
	if err := RenderMyFile(&body, view); err != nil {
		t.Fatal(err)
	}
	if strings.Count(body.String(), "data-myfile-link=") != 32 || !strings.Contains(body.String(), "ADMIN INSIDE BODY") || !strings.Contains(body.String(), `data-qa-custom="1"`) {
		t.Fatal("custom myfile body is incomplete")
	}
	if err := ValidateMyFileView(view); err != nil {
		t.Fatal(err)
	}
	view.Outcome, view.Message = MyFileDenied, "DENIED ONLY"
	view.CustomLayout.Template = strings.Replace(fixtureMyFileLayout(), `<div class="qa-shell"`, `<aside>{{.Page.Member.Username}}{{range .Page.AdminLinks}}{{.Label}}{{end}}</aside><div class="qa-shell"`, 1)
	body.Reset()
	if err := RenderMyFile(&body, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), "fixture-user") || strings.Contains(body.String(), "ADMIN INSIDE BODY") || strings.Contains(body.String(), "data-myfile-link=") || !strings.Contains(body.String(), "DENIED ONLY") {
		t.Fatal("custom denial shell exposed private fields")
	}
}

func TestNativeCustomLayoutRejectsInvalidDefinitionsAndRenderedSlots(t *testing.T) {
	for name, source := range map[string]string{
		"empty": "", "too large": strings.Repeat(" ", maxLayoutSource+1),
		"parse": "{{", "legacy directive": fixtureCustomLayout + "<%= User.Name %>",
		"legacy URL":                 fixtureCustomLayout + `<a href="/myfile.aspx">old</a>`,
		"encoded legacy URL":         strings.Replace(fixtureCustomLayout, `<div class="qa-shell"`, `<a href="/myfile.%61spx">old</a><div class="qa-shell"`, 1),
		"protected definition":       fixtureCustomLayout + `{{define "native-header"}}fake{{end}}`,
		"empty protected definition": fixtureCustomLayout + `{{define "native-footer"}}{{end}}`,
		"direct internal body":       fixtureCustomLayout + `{{template "login-body" .Page}}`,
		"wrong data":                 strings.Replace(fixtureCustomLayout, `"native-page-body" .Page`, `"native-page-body" .Layout`, 1),
		"missing slot":               strings.Replace(fixtureCustomLayout, `{{template "native-page-body" .Page}}`, "", 1),
		"duplicate slot":             fixtureCustomLayout + `{{template "native-footer" .Layout}}`,
		"conditional missing":        strings.Replace(fixtureCustomLayout, `{{template "native-page-body" .Page}}`, `{{if .Page.Success}}{{template "native-page-body" .Page}}{{end}}`, 1),
		"range duplicate":            strings.Replace(fixtureCustomLayout, `{{template "native-header" .Layout}}`, `{{range .Page.Layout.Stylesheets}}{{template "native-header" $.Layout}}{{end}}`, 1),
		"partial duplicate":          strings.Replace(fixtureCustomLayout, `{{template "native-page-body" .Page}}`, `{{template "qa-part" .}}{{template "qa-part" .}}`, 1) + `{{define "qa-part"}}{{template "native-page-body" .Page}}{{end}}`,
		"recursive partial":          fixtureCustomLayout + `{{define "cycle"}}{{template "cycle" .}}{{end}}`,
		"unknown partial":            fixtureCustomLayout + `{{template "unknown" .}}`,
		"wrong lang":                 strings.Replace(fixtureCustomLayout, `{{.Layout.HTMLLang}}`, "xx", 1),
		"missing native class":       strings.Replace(fixtureCustomLayout, `class="kl-native`, `class="other`, 1),
		"missing main class":         strings.Replace(fixtureCustomLayout, `{{if .Page.MainSite}} kl-native--main-login{{end}}`, "", 1),
		"hidden ancestor":            strings.Replace(fixtureCustomLayout, `class="qa-shell"`, `class="qa-shell" hidden`, 1),
		"inline hidden ancestor":     strings.Replace(fixtureCustomLayout, `class="qa-shell"`, `class="qa-shell" style="DISPLAY: none !important"`, 1),
		"inactive template":          strings.Replace(fixtureCustomLayout, `<div class="qa-shell" data-qa-custom="1">{{template "native-page-body" .Page}}</div>`, `<template>{{template "native-page-body" .Page}}</template>`, 1),
		"commented body":             strings.Replace(fixtureCustomLayout, `{{template "native-page-body" .Page}}`, `<!-- {{template "native-page-body" .Page}} -->`, 1),
		"altered body via context":   strings.Replace(fixtureCustomLayout, `"native-page-body" .Page`, `"native-page-body" .Page`, 1) + `<div data-native-slot="body">extra</div>`,
		"duplicate document":         fixtureCustomLayout + `<html><head></head><body></body></html>`,
		"missing explicit head":      strings.Replace(fixtureCustomLayout, "</head>", "", 1),
		"override title":             strings.Replace(fixtureCustomLayout, "</head>", "<title>override</title></head>", 1),
		"override refresh":           strings.Replace(fixtureCustomLayout, "</head>", `<meta http-equiv="refresh" content="0;url=/wapindex.html"></head>`, 1),
		"body refresh":               strings.Replace(fixtureCustomLayout, `<div class="qa-shell"`, `<meta http-equiv="refresh" content="0;url=/wapindex.html"><div class="qa-shell"`, 1),
		"body base":                  strings.Replace(fixtureCustomLayout, `<div class="qa-shell"`, `<base href="https://example.test/"><div class="qa-shell"`, 1),
		"duplicate field ID":         strings.Replace(fixtureCustomLayout, `<div class="qa-shell"`, `<input id="logname"><div class="qa-shell"`, 1),
		"duplicate native search":    strings.Replace(fixtureCustomLayout, `<div class="qa-shell"`, `<a class="kl-native-search" href="/search.html">fake</a><div class="qa-shell"`, 1),
		"duplicate native main":      strings.Replace(fixtureCustomLayout, `<div class="qa-shell"`, `<div class="kl-native-main">fake</div><div class="qa-shell"`, 1),
		"base":                       strings.Replace(fixtureCustomLayout, "</head>", `<base href="https://example.test/"></head>`, 1),
		"server script":              strings.Replace(fixtureCustomLayout, "</head>", `<script runat="server">code</script></head>`, 1),
		"server language":            strings.Replace(fixtureCustomLayout, "</head>", `<script language="C#">code</script></head>`, 1),
		"external navigation":        strings.Replace(fixtureCustomLayout, `<div class="qa-shell"`, `<a href="https://example.test/x.html">external</a><div class="qa-shell"`, 1),
		"bad user field":             fixtureCustomLayout + `{{.Page.Password}}`,
	} {
		t.Run(name, func(t *testing.T) {
			view := fixtureLoginView()
			view.Presentation = LoginMainSite
			view.Stylesheets = []string{"/one.css", "/two.css"}
			view.CustomLayout = &NativePageLayout{Template: source}
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err == nil || body.Len() != 0 {
				t.Fatalf("invalid custom layout rendered: %v, %d bytes", err, body.Len())
			}
			if err := ValidateLoginView(view); err == nil {
				t.Fatal("backend preflight allowed an invalid custom layout")
			}
		})
	}
}

func TestNativeCustomLayoutMyFilePreflightAndCookieAtomicity(t *testing.T) {
	view := fixtureMyFileView()
	view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `{{template "native-page-body" .Page}}`, "", 1)}
	if err := ValidateMyFileView(view); err == nil {
		t.Fatal("myfile preflight did not validate custom composition")
	}
	member := myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) {
		return MyFileResult{Status: 200, View: view, SetCookies: []string{"qa=1; Path=/"}}, nil
	})
	login := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) {
		v := fixtureLoginView()
		v.CustomLayout = &NativePageLayout{Template: ""}
		return LoginResult{Status: 200, View: v, SetCookies: []string{"qa=1; Path=/"}}, nil
	})
	f, err := NewMemberFrontend(login, searchServiceFixture{}, member)
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{LoginPath, MyFilePath} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "fixture-user") {
			t.Fatal("custom render failure emitted cookies, redirects or private content")
		}
	}
}

func TestNativeCustomLayoutPartialsAndConcurrentIsolation(t *testing.T) {
	source := strings.Replace(fixtureCustomLayout, `{{template "native-page-body" .Page}}`, `{{template "qa-part" .}}`, 1) + `{{define "qa-part"}}{{template "native-page-body" .Page}}{{end}}`
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			view := fixtureLoginView()
			if i%2 == 0 {
				view.CustomLayout = &NativePageLayout{Template: source}
			}
			var body bytes.Buffer
			if err := RenderLogin(&body, view); err != nil {
				t.Error(err)
				return
			}
			if strings.Contains(body.String(), `data-qa-custom="1"`) != (i%2 == 0) {
				t.Error("custom layout leaked to another request")
			}
		}(i)
	}
	wg.Wait()
	view := fixtureLoginView()
	view.CustomLayout = &NativePageLayout{Template: fixtureCustomLayout}
	view.Username = strings.Repeat("x", maxLayoutOutput)
	if err := RenderLogin(io.Discard, view); err == nil {
		t.Fatal("unbounded render output accepted")
	}
}
