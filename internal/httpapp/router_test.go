package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type loginFunc func(context.Context, *http.Request, LoginKind) (Response, error)

func (f loginFunc) ServeLogin(c context.Context, r *http.Request, k LoginKind) (Response, error) {
	return f(c, r, k)
}

type authFunc func(context.Context, *http.Request) (*Principal, error)

func (f authFunc) Authenticate(c context.Context, r *http.Request) (*Principal, error) {
	return f(c, r)
}

func TestPendingRoutesNeverIssueIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := Router(PendingLoginFlow{}, PendingAuthenticator{})
	for _, path := range []string{"/waplogin.aspx", "/WapLogin.aspx", "/WAPLOGIN.ASPX", "/Admin/Login.aspx", "/admin/index.aspx"} {
		for _, method := range []string{"GET", "POST"} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader("action=login&logname=admin&logpass=secret")))
			if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 || !strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") {
				t.Fatalf("unsafe pending route: %s %s %d", method, path, w.Code)
			}
		}
	}
}

func TestOriginalRequestAndResponseRemainRaw(t *testing.T) {
	body := []byte{0xb5, 0xc7, 0xc2, 0xbc}
	called := false
	f := loginFunc(func(_ context.Context, r *http.Request, kind LoginKind) (Response, error) {
		called = true
		form, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/Admin/Login.aspx" || r.URL.RawQuery != "A=1&a=2" || string(form) != "UserName=a&Password=b" || kind != AdminLogin {
			t.Fatal("legacy input was rewritten")
		}
		return Response{Status: 200, Header: http.Header{"Content-Type": {"text/html; charset=gb2312"}, "Set-Cookie": {"a=1; path=/", "b=2; path=/"}}, Body: body}, nil
	})
	w := httptest.NewRecorder()
	Router(f, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("POST", "/Admin/Login.aspx?A=1&a=2", strings.NewReader("UserName=a&Password=b")))
	if !called || w.Code != 200 || !bytes.Equal(w.Body.Bytes(), body) || len(w.Header().Values("Set-Cookie")) != 2 {
		t.Fatal("legacy output was rewritten")
	}
}

func TestAuthorizedWAPRoutesDelegateUntouchedRequests(t *testing.T) {
	for _, path := range []string{"/waplogin.aspx", "/WapLogin.aspx", "/WAPLOGIN.ASPX", "/%77aplogin.aspx"} {
		for _, method := range []string{"GET", "POST"} {
			t.Run(method+path, func(t *testing.T) {
				request := httptest.NewRequest(method, path+"?ACTION=login&a=1&a=2", strings.NewReader("logname=wap&logpass=synthetic&action=login"))
				called := false
				flow := loginFunc(func(_ context.Context, got *http.Request, kind LoginKind) (Response, error) {
					called = true
					body, err := io.ReadAll(got.Body)
					if err != nil || got != request || kind != WAPLogin || got.URL.RawQuery != "ACTION=login&a=1&a=2" || string(body) != "logname=wap&logpass=synthetic&action=login" {
						t.Fatal("router consumed or changed the original login request")
					}
					// Dispatch evidence only, never a real authentication result.
					return Response{Status: http.StatusNoContent}, nil
				})
				response := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(response, request)
				if !called || response.Code != http.StatusNoContent || len(response.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("authorized flow was blocked or router fabricated identity")
				}
			})
		}
	}
}

func TestMiddlewareStopsOnEveryFailure(t *testing.T) {
	for _, failure := range []error{ErrAnonymous, ErrCompatibilityPending, errors.New("db offline")} {
		r := gin.New()
		r.GET("/protected", RequireLogin(authFunc(func(context.Context, *http.Request) (*Principal, error) {
			return &Principal{UserID: 1}, failure
		})), func(c *gin.Context) { t.Fatal("protected handler reached") })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/protected", nil))
		if w.Code != 503 {
			t.Fatal("unexpected pending rejection")
		}
	}
}

func TestMiddlewarePropagatesVerifiedPrincipal(t *testing.T) {
	r := gin.New()
	r.GET("/protected", RequireLogin(authFunc(func(context.Context, *http.Request) (*Principal, error) {
		return &Principal{UserID: 5, SiteID: 1000, ManagerLevel: "00"}, nil
	})), func(c *gin.Context) {
		p := c.MustGet("legacy.principal").(Principal)
		if p.UserID != 5 || p.ManagerLevel != "00" {
			t.Fatal("principal altered")
		}
		c.Status(204)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/protected", nil))
	if w.Code != 204 {
		t.Fatal("verified principal rejected")
	}
}

func TestMiddlewareRejectsNilAndGuestPrincipals(t *testing.T) {
	for _, principal := range []*Principal{nil, {UserID: 0}} {
		r := gin.New()
		r.GET("/protected", RequireLogin(authFunc(func(context.Context, *http.Request) (*Principal, error) {
			return principal, nil
		})), func(c *gin.Context) { t.Fatal("guest reached protected handler") })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/protected", nil))
		if w.Code != 503 {
			t.Fatal("guest was not rejected")
		}
	}
}

func TestReferenceAndDiagnosticsAreNotPublic(t *testing.T) {
	r := Router(PendingLoginFlow{}, PendingAuthenticator{})
	for _, path := range []string{"/reference/legacy/Web.config", "/livez", "/readyz", "/api/login", "/waplogin.aspx/"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 || w.Header().Get("Location") != "" {
			t.Fatalf("unexpected route or redirect: %s", path)
		}
	}
}

func TestDiagnosticsDoesNotClaimLoginReadiness(t *testing.T) {
	h := Diagnostics(func(context.Context) error { return nil })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 503 || !strings.Contains(w.Body.String(), "reachable") || !strings.Contains(w.Body.String(), "compatibility_pending") {
		t.Fatal("unverified login was reported ready")
	}
}
