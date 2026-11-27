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

type bookListDispatchFlow struct {
	PendingLoginFlow
	serve func(*gin.Context) error
}

func (f bookListDispatchFlow) ServeWAPBookList(c *gin.Context) error { return f.serve(c) }
func (f bookListDispatchFlow) ServeWAPHomepage(*gin.Context) error {
	panic("Book_List must not invoke WapIndex")
}

func TestBookListRouterKeepsRawRequestMethodsAndCasing(t *testing.T) {
	for _, path := range []string{"/bbs/book_list.aspx", "/bbs/Book_List.aspx", "/BBS/BOOK_LIST.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			request := httptest.NewRequest(method, path+"?siteid=1000&action=new&page=1&PAGE=2", strings.NewReader("page=3&sid=original"))
			called := 0
			flow := bookListDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != request || c.Request.URL.Path != path || c.Request.URL.RawQuery != "siteid=1000&action=new&page=1&PAGE=2" || string(body) != "page=3&sid=original" {
					t.Fatal("forum routing rewrote or consumed the original request", err)
				}
				c.Status(http.StatusNoContent)
				c.Writer.WriteHeaderNow()
				return nil
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if called != 1 || w.Code != http.StatusNoContent || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("routing added auth, redirect, cookies or another invocation", path, method, called, w.Code)
			}
		}
	}
}

func TestBookListRouterPreservesPendingAndCommittedResponse(t *testing.T) {
	for _, committed := range []bool{false, true} {
		flow := bookListDispatchFlow{serve: func(c *gin.Context) error {
			if committed {
				c.Status(http.StatusOK)
				c.Header("Content-Type", "text/html; charset=utf-8")
				c.Header("Cache-Control", "private")
				c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
				_, _ = c.Writer.WriteString("original committed output")
				c.Writer.Flush()
			}
			return errors.New("unimplemented original edge")
		}}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/Book_List.aspx?action=new", nil))
		if committed {
			if w.Code != http.StatusOK || w.Body.String() != "original committed output" || w.Header().Get("Cache-Control") != "private" || len(w.Header().Values("Set-Cookie")) != 2 {
				t.Fatal("forum failure replaced committed bytes or headers", w.Code, w.Body.String(), w.Header())
			}
		} else if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal("uncommitted failure fabricated a forum page", w.Code, w.Body.String())
		}
	}
}

func TestBookListRouterDoesNotAliasOtherPagesOrUnsupportedMethods(t *testing.T) {
	flow := bookListDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unrelated request entered Book_List"); return nil }}
	for _, path := range []string{"/bbs/book_list.aspx/", "/article/book_list.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatal("distinct page was aliased or redirected", path, w.Code)
		}
	}
	for _, path := range []string{"/bbs/index.aspx", "/BBS/InDeX.AsPx", "/bbs/admin_userlistWAP.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Location") != "" {
			t.Fatal("missing independent management flow aliased the list", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view.aspx", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("missing detail flow aliased the list or fabricated detail output", w.Code)
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/bbs/Book_List.aspx", nil))
		if w.Code != http.StatusNotFound {
			t.Fatal("unwitnessed method entered the forum", method, w.Code)
		}
	}
	w = httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_list.aspx", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("missing forum flow used a substitute endpoint", w.Code)
	}
}
