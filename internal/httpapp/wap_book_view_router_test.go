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

type bookViewDispatchFlow struct {
	PendingLoginFlow
	serve func(*gin.Context) error
}

func (f bookViewDispatchFlow) ServeWAPBookView(c *gin.Context) error { return f.serve(c) }
func (f bookViewDispatchFlow) ServeWAPBookList(*gin.Context) error {
	panic("Book_View must not invoke Book_List")
}
func (f bookViewDispatchFlow) ServeWAPHomepage(*gin.Context) error {
	panic("Book_View must not invoke WapIndex")
}

func TestBookViewRouterKeepsRawRequestMethodsAndCasing(t *testing.T) {
	for _, path := range []string{"/bbs/book_view.aspx", "/bbs/Book_View.aspx", "/BBS/BOOK_VIEW.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			request := httptest.NewRequest(method, path+"?siteid=1000&id=1&ID=2", strings.NewReader("id=3&sid=original"))
			called := 0
			flow := bookViewDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != request || c.Request.URL.Path != path || c.Request.URL.RawQuery != "siteid=1000&id=1&ID=2" || string(body) != "id=3&sid=original" {
					t.Fatal("detail routing rewrote or consumed the request", err)
				}
				c.Status(http.StatusNoContent)
				c.Writer.WriteHeaderNow()
				return nil
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if called != 1 || w.Code != http.StatusNoContent || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("detail routing added auth, redirect, cookies or invocation", path, method, called, w.Code)
			}
		}
	}
}

func TestBookViewRouterPreservesPendingAndCommittedResponse(t *testing.T) {
	for _, committed := range []bool{false, true} {
		flow := bookViewDispatchFlow{serve: func(c *gin.Context) error {
			if committed {
				c.Status(http.StatusOK)
				c.Header("Content-Type", "text/html; charset=utf-8")
				c.Header("Cache-Control", "private")
				c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
				_, _ = c.Writer.WriteString("original committed detail output")
				c.Writer.Flush()
			}
			return errors.New("unimplemented original detail edge")
		}}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/Book_View.aspx?action=buy", nil))
		if committed {
			if w.Code != http.StatusOK || w.Body.String() != "original committed detail output" || w.Header().Get("Cache-Control") != "private" || len(w.Header().Values("Set-Cookie")) != 2 {
				t.Fatal("detail failure replaced committed bytes or headers", w.Code, w.Body.String(), w.Header())
			}
		} else if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal("uncommitted detail failure fabricated a page", w.Code, w.Body.String())
		}
	}
}

func TestBookViewRouterDoesNotAliasOtherPagesOrUnsupportedMethods(t *testing.T) {
	flow := bookViewDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unrelated request entered Book_View"); return nil }}
	for _, path := range []string{"/bbs/book_view.aspx/", "/bbs/book_view_bak.aspx", "/article/book_view.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatal("distinct page aliased or redirected", path, w.Code)
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/bbs/Book_View.aspx", nil))
		if w.Code != http.StatusNotFound {
			t.Fatal("unwitnessed method entered detail", method, w.Code)
		}
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view.aspx", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("missing detail flow used a substitute endpoint", w.Code)
	}
}
