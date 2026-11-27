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

type linkAddDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f linkAddDispatchFlow) ServeWAPLinkAdd(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkAddRouterIncrement(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		for _, path := range []string{"/link/admin_WAPadd.aspx", "/LINK/ADMIN_WAPADD.ASPX", "/%6cink/admin_WAPadd.aspx"} {
			r := httptest.NewRequest(method, path+"?action=gomod&classid=42&classid=43", strings.NewReader("book_title=raw&book_content=synthetic"))
			calls := 0
			f := linkAddDispatchFlow{loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
				t.Fatal("link entered login controller")
				return Response{}, nil
			}, serve: func(c *gin.Context) error {
				calls++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || r.URL.RawQuery != "action=gomod&classid=42&classid=43" || string(body) != "book_title=raw&book_content=synthetic" {
					t.Fatal("raw request changed", err)
				}
				c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("original link prefix")
				return errors.New("later native edge")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "original link prefix" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("Location") != "" {
				t.Fatal("prefix/cookies changed", calls, w.Code, w.Body.String())
			}
		}
	}
}

func TestWAPLinkAddRouterPendingIncrement(t *testing.T) {
	f := linkAddDispatchFlow{serve: func(*gin.Context) error { return ErrCompatibilityPending }}
	for _, flow := range []LoginFlow{PendingLoginFlow{}, f} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", "/link/admin_WAPadd.aspx", nil))
		if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
			t.Fatal("unbound link fabricated output", w.Code, w.Body.String())
		}
	}
	// Original ASPX has no derived verb gate. HEAD and other verbs need their
	// own original transport evidence; GET/POST coverage cannot qualify 404.
}
