package httpapp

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

type linkAdminDelDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f linkAdminDelDispatchFlow) ServeWAPLinkAdminDel(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkAdminDelRouterIncrement(t *testing.T) {
	t.Run("get-post-exact-casefold-and-decoded-route-preserve-request", func(t *testing.T) {
		for _, method := range []string{"GET", "POST"} {
			for _, path := range []string{"/link/admin_WAPdel.aspx", "/LINK/ADMIN_WAPDEL.ASPX", "/%6cink/admin_WAPdel.aspx"} {
				r := httptest.NewRequest(method, path+"?action=godel&id=9&id=10", strings.NewReader("action=go&id=form&page=raw+page"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "ASP.NET_SessionId=raw-session")
				calls := 0
				f := linkAdminDelDispatchFlow{loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
					t.Fatal("Delete entered login controller")
					return Response{}, nil
				},
					serve: func(c *gin.Context) error {
						calls++
						body, err := io.ReadAll(c.Request.Body)
						if err != nil || c.Request != r || r.URL.RawQuery != "action=godel&id=9&id=10" || string(body) != "action=go&id=form&page=raw+page" || r.Header.Get("Cookie") != "ASP.NET_SessionId=raw-session" {
							t.Fatal("request changed", err)
						}
						c.Header("Set-Cookie", "original=1; path=/")
						c.Status(http.StatusOK)
						_, _ = c.Writer.WriteString("original Delete prefix")
						return errors.New("later failure")
					}}
				w := httptest.NewRecorder()
				Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "original Delete prefix" || w.Header().Get("Set-Cookie") != "original=1; path=/" || w.Header().Get("Location") != "" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
	})
	t.Run("unbound-and-pending-no-fabricated-success", func(t *testing.T) {
		f := linkAdminDelDispatchFlow{serve: func(*gin.Context) error { return ErrCompatibilityPending }}
		for _, flow := range []LoginFlow{PendingLoginFlow{}, f} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", "/link/admin_WAPdel.aspx", nil))
			if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	})
}
