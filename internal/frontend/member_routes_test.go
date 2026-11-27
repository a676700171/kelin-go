package frontend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMemberFrontendRequiresAllServicesAndRegistersAtomically(t *testing.T) {
	login := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) { return LoginResult{}, nil })
	search := searchServiceFixture{}
	member := myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) { return MyFileResult{}, nil })
	if _, err := NewMemberFrontend(login, search, nil); err == nil {
		t.Fatal("missing private center provider accepted")
	}
	f, err := NewMemberFrontend(login, search, member)
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET(MyFilePath, func(*gin.Context) {})
	before := len(r.Routes())
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != before {
		t.Fatal("conflicting registration partially mutated router")
	}
	r = gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, route := range r.Routes() {
		counts[route.Method+" "+route.Path]++
	}
	for _, key := range []string{"GET " + LoginPath, "POST " + LoginPath, "GET " + GeneralLoginPath, "GET " + SearchPath, "GET " + MyFilePath, "POST " + MyFilePath, "GET " + StylesheetPath, "GET " + MyFileStylesheetPath} {
		if counts[key] != 1 {
			t.Fatalf("missing/duplicate combined route %s", key)
		}
	}
}

type searchServiceFixture struct{}

func (searchServiceFixture) LoadSearchPage(context.Context, *http.Request) (SearchResult, error) {
	return SearchResult{}, nil
}

func accountRoutingTestFrontend(t *testing.T) *MemberAccountFrontend {
	t.Helper()
	stop := errors.New("routing test only; no business operation")
	f, err := NewMemberAccountFrontend(
		loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) { return LoginResult{}, stop }),
		myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) { return MyFileResult{}, stop }),
		logoutServiceFunc(func(context.Context, *http.Request) (LogoutResult, error) { return LogoutResult{}, stop }),
	)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestNativeMemberAccountFrontendRequiresThreeServices(t *testing.T) {
	f := accountRoutingTestFrontend(t)
	login, myfile, logout := f.login.service, f.myfile.service, f.logout.service
	var nilLogin loginServiceFunc
	var nilMyFile myFileServiceFunc
	var nilLogout logoutServiceFunc
	for _, missing := range []struct {
		login  LoginPageService
		myfile MyFilePageService
		logout LogoutPageService
	}{
		{nil, myfile, logout}, {login, nil, logout}, {login, myfile, nil},
		{nilLogin, myfile, logout}, {login, nilMyFile, logout}, {login, myfile, nilLogout},
	} {
		if _, err := NewMemberAccountFrontend(missing.login, missing.myfile, missing.logout); err == nil {
			t.Fatal("missing or typed-nil account service accepted")
		}
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	for _, invalid := range []*MemberAccountFrontend{nil, {}, {login: f.login, myfile: f.myfile}} {
		if err := invalid.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("invalid account frontend mutated router")
		}
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("missing engine accepted")
	}
}

func TestNativeMemberAccountFrontendRegistersExactAtomicBatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := accountRoutingTestFrontend(t)
	expected := []string{
		"GET " + LoginPath, "POST " + LoginPath,
		"GET " + GeneralLoginPath, "POST " + GeneralLoginPath,
		"GET " + MyFilePath, "POST " + MyFilePath,
		"GET " + LogoutPath, "POST " + LogoutPath,
		"GET " + StylesheetPath, "GET " + MyFileStylesheetPath,
		"GET " + HeaderInteractionScriptPath,
		"GET " + LoginLogoPath, "GET " + LoginBackgroundPath,
	}
	for _, key := range expected {
		r := gin.New()
		parts := strings.SplitN(key, " ", 2)
		r.Handle(parts[0], parts[1], func(*gin.Context) {})
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 1 {
			t.Fatalf("conflicting %s caused partial registration", key)
		}
	}
	r := gin.New()
	r.GET("/already-integrated.html", func(*gin.Context) {})
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]int)
	for _, route := range r.Routes() {
		counts[route.Method+" "+route.Path]++
	}
	if len(counts) != len(expected)+1 || counts["GET /already-integrated.html"] != 1 {
		t.Fatal("account registration changed unrelated routes or added hidden routes")
	}
	for _, key := range expected {
		if counts[key] != 1 {
			t.Fatalf("missing or duplicate account route %s", key)
		}
	}
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != len(expected)+1 {
		t.Fatal("repeated registration mutated router")
	}
}

func TestNativeMemberAccountFrontendPreservesOriginalRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{LoginPath, GeneralLoginPath, MyFilePath, LogoutPath} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(method+path, func(t *testing.T) {
				type contextKey struct{}
				body := "siteid=1000&sid=QA-only&isGO=OK&untouched=%26"
				req := httptest.NewRequest(method, path+"?siteid=1001&isGO=not-OK", strings.NewReader(body))
				req = req.WithContext(context.WithValue(req.Context(), contextKey{}, "original-context"))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				calls := 0
				check := func(ctx context.Context, r *http.Request, expectedPath string) error {
					calls++
					if r != req || ctx != req.Context() || ctx.Value(contextKey{}) != "original-context" || r.URL.Path != expectedPath {
						t.Fatal("account registrar changed request, context or selected service")
					}
					raw, err := io.ReadAll(r.Body)
					if err != nil || string(raw) != body || r.URL.RawQuery != "siteid=1001&isGO=not-OK" || r.Method != method {
						t.Fatal("account registrar consumed or rewrote original parameters")
					}
					return errors.New("routing test only; no business operation")
				}
				f, err := NewMemberAccountFrontend(
					loginServiceFunc(func(ctx context.Context, r *http.Request) (LoginResult, error) {
						if path != LoginPath && path != GeneralLoginPath {
							t.Fatal("private request sent to login service")
						}
						return LoginResult{}, check(ctx, r, path)
					}),
					myFileServiceFunc(func(ctx context.Context, r *http.Request) (MyFileResult, error) {
						return MyFileResult{}, check(ctx, r, MyFilePath)
					}),
					logoutServiceFunc(func(ctx context.Context, r *http.Request) (LogoutResult, error) {
						return LogoutResult{}, check(ctx, r, LogoutPath)
					}),
				)
				if err != nil {
					t.Fatal(err)
				}
				r := gin.New()
				if err := f.RegisterNativeRoutes(r); err != nil {
					t.Fatal(err)
				}
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				if calls != 1 || w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
					t.Fatal("routing test executed multiple services or implied business success")
				}
			})
		}
	}
}

func TestNativeMemberAccountFrontendDoesNotInventSearchOrLegacyRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := accountRoutingTestFrontend(t).RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{SearchPath, "/waplogin.aspx", "/waplogi.aspx", "/myfile.aspx", "/waplogout.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" {
				t.Fatalf("unintegrated route %s %s was invented", method, path)
			}
		}
	}
}
