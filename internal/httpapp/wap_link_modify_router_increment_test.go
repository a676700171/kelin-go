package httpapp

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type linkModifyDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f linkModifyDispatchFlow) ServeWAPLinkModify(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkModifyRouterIncrement(t *testing.T) {
	t.Run("raw-form-cookie-exact-and-casefold-dispatch", func(t *testing.T) {
		for _, method := range []string{"GET", "POST"} {
			for _, path := range []string{"/link/admin_WAPmodify.aspx", "/LINK/ADMIN_WAPMODIFY.ASPX", "/%6cink/admin_WAPmodify.aspx"} {
				body := "action=gomod&id=form&page=3&sid=raw&toshare=0&r=a&bt=submit"
				r := httptest.NewRequest(method, path+"?action=go&id=9&id=10", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "ASP.NET_SessionId=original-session")
				calls := 0
				f := linkModifyDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					got, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != r || string(got) != body || r.URL.RawQuery != "action=go&id=9&id=10" || r.Header.Get("Cookie") != "ASP.NET_SessionId=original-session" {
						t.Fatal("raw request changed", err)
					}
					c.Status(http.StatusOK)
					c.Header("Set-Cookie", "original=1; path=/")
					_, _ = c.Writer.WriteString("original Modify prefix")
					return errors.New("after prefix")
				}}
				w := httptest.NewRecorder()
				Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "original Modify prefix" || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "original=1; path=/" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
	})
	t.Run("pending-or-unbound-never-fabricates-body", func(t *testing.T) {
		f := linkModifyDispatchFlow{serve: func(*gin.Context) error { return ErrCompatibilityPending }}
		for _, flow := range []LoginFlow{PendingLoginFlow{}, f} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("POST", "/link/admin_WAPmodify.aspx", nil))
			if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	})
}
