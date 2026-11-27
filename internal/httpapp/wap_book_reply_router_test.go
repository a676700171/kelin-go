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

type bookReplyDispatchFlow struct {
	PendingLoginFlow
	serve func(*gin.Context) error
}

func (f bookReplyDispatchFlow) ServeWAPBookReply(c *gin.Context) error { return f.serve(c) }
func (f bookReplyDispatchFlow) ServeWAPBookView(*gin.Context) error {
	panic("Book_Re must not enter Book_View")
}
func (f bookReplyDispatchFlow) ServeWAPBookList(*gin.Context) error {
	panic("Book_Re must not enter Book_List")
}

func TestBookReplyRouterPreservesRawRequestAndCommittedPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_re.aspx", "/BBS/BOOK_RE.ASPX", "/bbs/Book_Re.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			request := httptest.NewRequest(method, path+"?action=add&id=1&ID=2", strings.NewReader("content=raw&reply=2"))
			called := 0
			flow := bookReplyDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != request || c.Request.URL.Path != path || c.Request.URL.RawQuery != "action=add&id=1&ID=2" || string(body) != "content=raw&reply=2" {
					t.Fatal("reply dispatch changed original request", err)
				}
				c.Status(http.StatusOK)
				c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
				_, _ = c.Writer.WriteString("original reply prefix")
				return errors.New("later pending edge")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if called != 1 || w.Code != http.StatusOK || w.Body.String() != "original reply prefix" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("Location") != "" {
				t.Fatal("reply dispatch replaced prefix/cookies or redirected", called, w.Code, w.Header())
			}
		}
	}
	for _, flow := range []LoginFlow{PendingLoginFlow{}, bookReplyDispatchFlow{serve: func(*gin.Context) error { return ErrCompatibilityPending }}} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_re.aspx", nil))
		if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal("missing reply flow invented successful output", w.Code, w.Body.String())
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_RE.ASPX", nil))
		if w.Code != http.StatusNotFound {
			t.Fatal("unwitnessed reply method became supported", method, w.Code)
		}
	}
}
