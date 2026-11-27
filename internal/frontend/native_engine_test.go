package frontend_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

type integrationLoginService struct{ calls int }

func (s *integrationLoginService) LoadLoginPage(_ context.Context, r *http.Request) (frontend.LoginResult, error) {
	s.calls++
	if r.URL.Path != frontend.LoginPath && r.URL.Path != frontend.GeneralLoginPath {
		return frontend.LoginResult{}, errors.New("request path changed")
	}
	return frontend.LoginResult{
		Status: http.StatusOK,
		View: frontend.LoginView{
			PageContext: frontend.PageContext{SiteID: "1000", Lang: "0", SiteName: "Native engine integration fixture"},
			Outcome:     frontend.LoginForm, SaveSID: "0",
			Presentation: frontend.LoginGeneral, RegistrationURL: "/wapreg.html?siteid=1000",
		},
	}, nil
}

func TestNativeLoginEngineIntegrationNoLegacyBridge(t *testing.T) {
	service := &integrationLoginService{}
	f, err := frontend.NewLoginFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r, err := httpapp.NativeApplication(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, frontend.LoginPath+"?siteid=1000", nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "/wapreg.html?") || strings.Contains(w.Body.String(), ".aspx") {
			t.Fatalf("native engine integration failed: %d %q", w.Code, w.Body.String())
		}
	}
	if service.calls != 2 {
		t.Fatal("native service was not invoked once per page request")
	}
	for _, path := range []string{frontend.StylesheetPath, strings.Split(frontend.CompactStylesheet, "?")[0]} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") || w.Body.Len() < 1000 {
			t.Fatalf("real native style delivery failed for %s: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/waplogin.aspx", "/wapindex.aspx", "/unimplemented.html"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatal("old URL fallback or placeholder route was served")
		}
	}
	if service.calls != 2 {
		t.Fatal("asset/missing URL request reached authentication")
	}
}

type integrationMyFileService struct{ calls int }

func (s *integrationMyFileService) LoadMyFilePage(_ context.Context, r *http.Request) (frontend.MyFileResult, error) {
	s.calls++
	if r.URL.Path != frontend.MyFilePath {
		return frontend.MyFileResult{}, errors.New("myfile request path changed")
	}
	return frontend.MyFileResult{Status: http.StatusForbidden, View: frontend.MyFileView{
		PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0", Lang: "0", SiteName: "Native account routing fixture"},
		Outcome:     frontend.MyFileDenied, Message: "Integration routing fixture: private data denied",
	}}, nil
}

type integrationLogoutService struct{ calls int }

func (s *integrationLogoutService) LoadLogoutPage(_ context.Context, r *http.Request) (frontend.LogoutResult, error) {
	s.calls++
	if r.URL.Path != frontend.LogoutPath {
		return frontend.LogoutResult{}, errors.New("logout request path changed")
	}
	return frontend.LogoutResult{Status: http.StatusOK, View: frontend.LogoutView{
		PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "QA-only", Lang: "0", SiteName: "Native account routing fixture"},
		Outcome:     frontend.LogoutForm,
		HiddenFields: []frontend.NativeHiddenField{
			{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"},
			{Name: "sid", Value: "QA-only"}, {Name: "isGO", Value: "OK"},
		},
	}}, nil
}

func TestNativeMemberAccountApplicationIntegration(t *testing.T) {
	login, myfile, logout := &integrationLoginService{}, &integrationMyFileService{}, &integrationLogoutService{}
	f, err := frontend.NewMemberAccountFrontend(login, myfile, logout)
	if err != nil {
		t.Fatal(err)
	}
	r, err := httpapp.NativeApplication(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path   string
		status int
		marker string
	}{
		{frontend.LoginPath, http.StatusOK, "logname"},
		{frontend.GeneralLoginPath, http.StatusOK, "logname"},
		{frontend.MyFilePath, http.StatusForbidden, "Integration routing fixture: private data denied"},
		{frontend.LogoutPath, http.StatusOK, "logout-form"},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(method, test.path+"?siteid=1000", nil))
			if w.Code != test.status || !strings.Contains(w.Body.String(), test.marker) ||
				strings.Contains(w.Body.String(), ".aspx") || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" {
				t.Fatalf("native account route %s %s failed: %d", method, test.path, w.Code)
			}
		}
	}
	for _, path := range []string{frontend.StylesheetPath, frontend.MyFileStylesheetPath, strings.Split(frontend.CompactStylesheet, "?")[0]} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") || w.Body.Len() < 1000 {
			t.Fatalf("native account stylesheet unavailable: %s %d", path, w.Code)
		}
	}
	for _, path := range []string{frontend.SearchPath, "/waplogin.aspx", "/myfile.aspx", "/waplogout.aspx"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("unregistered or legacy page unexpectedly served: %s %d", path, w.Code)
		}
	}
	if login.calls != 4 || myfile.calls != 2 || logout.calls != 2 {
		t.Fatalf("wrong account service dispatch: login=%d myfile=%d logout=%d", login.calls, myfile.calls, logout.calls)
	}
}
