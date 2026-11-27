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

type bookAdminDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f bookAdminDispatchFlow) ServeWAPBookAdmin(c *gin.Context) error { return f.serve(c) }

func TestWAPBookAdminRouterRawMethodsCasingAndCommittedPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_view_admin.aspx", "/BBS/BOOK_VIEW_ADMIN.ASPX", "/bbs/Book_View_admin.aspx", "/%62bs/book_view_admin.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(method+path, func(t *testing.T) {
				request := httptest.NewRequest(method, path+"?id=17&ID=18&lpage=2", strings.NewReader("id=19&lpage=3"))
				called := 0
				flow := bookAdminDispatchFlow{
					loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
						t.Fatal("management menu entered a login dispatch not present in the original page")
						return Response{}, nil
					},
					serve: func(c *gin.Context) error {
						called++
						body, err := io.ReadAll(c.Request.Body)
						if err != nil || c.Request != request || c.Request.URL.RawQuery != "id=17&ID=18&lpage=2" || string(body) != "id=19&lpage=3" {
							t.Fatal("management route consumed or replaced the raw request", err)
						}
						c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
						c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
						c.Status(http.StatusOK)
						_, _ = c.Writer.WriteString("management-prefix")
						return errors.New("later original render boundary")
					},
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
				if called != 1 || w.Code != http.StatusOK || w.Body.String() != "management-prefix" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("Location") != "" {
					t.Fatal("management route changed casing/prefix/cookies", called, w.Code, w.Header(), w.Body.String())
				}
			})
		}
	}
}

func TestWAPBookAdminRouterMissingFlowAndOtherActionsStaySeparate(t *testing.T) {
	flow := bookAdminDispatchFlow{loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
		return Response{}, ErrCompatibilityPending
	}, serve: func(*gin.Context) error { return ErrCompatibilityPending }}
	for _, missing := range []LoginFlow{PendingLoginFlow{}, flow} {
		w := httptest.NewRecorder()
		Router(missing, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_admin.aspx", nil))
		if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
			t.Fatal("missing management page fabricated a successful menu", w.Code, w.Body.String())
		}
	}
	flow.serve = func(*gin.Context) error { t.Fatal("another action became a management-menu alias"); return nil }
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_VIEW_ADMIN.ASPX", nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatal("unwitnessed management method became supported", method, w.Code)
		}
	}
	for _, path := range []string{"/bbs/book_admin.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatal("management route unexpectedly implemented another action", path, w.Code)
		}
	}
	for _, path := range []string{"/bbs/book_view_top.aspx", "/bbs/book_view_good.aspx", "/bbs/book_view_del.aspx", "/bbs/book_view_mod.aspx", "/bbs/book_view_check.aspx", "/bbs/book_view_modadd.aspx", "/bbs/book_view_change.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal("separate reward action with no implementation became a menu alias", path, w.Code)
		}
	}
}
