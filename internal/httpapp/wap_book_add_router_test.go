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

type bookAddDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f bookAddDispatchFlow) ServeWAPBookAdd(c *gin.Context) error { return f.serve(c) }
func (f bookAddDispatchFlow) ServeWAPBookReply(*gin.Context) error {
	panic("Book_View_add must not enter Book_Re")
}
func (f bookAddDispatchFlow) ServeWAPBookView(*gin.Context) error {
	panic("Book_View_add must not enter Book_View")
}
func (f bookAddDispatchFlow) ServeWAPBookList(*gin.Context) error {
	panic("Book_View_add must not enter Book_List")
}

func TestWAPBookAddRouterRawPathsAndCommittedPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_view_add.aspx", "/BBS/BOOK_VIEW_ADD.ASPX", "/bbs/Book_View_add.aspx", "/%62bs/book_view_add.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(method+path, func(t *testing.T) {
				request := httptest.NewRequest(method, path+"?action=gomod&classid=1&CLASSID=2", strings.NewReader("book_title=raw&book_content=synthetic"))
				called := 0
				flow := bookAddDispatchFlow{
					loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
						t.Fatal("add path entered login dispatch")
						return Response{}, nil
					},
					serve: func(c *gin.Context) error {
						called++
						body, err := io.ReadAll(c.Request.Body)
						if err != nil || c.Request != request || c.Request.URL.RawQuery != "action=gomod&classid=1&CLASSID=2" || string(body) != "book_title=raw&book_content=synthetic" {
							t.Fatal("add router consumed/replaced raw input", err)
						}
						c.Status(http.StatusOK)
						c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
						c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
						_, _ = c.Writer.WriteString("original add prefix")
						return errors.New("later pending renderer edge")
					},
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
				if called != 1 || w.Code != http.StatusOK || w.Body.String() != "original add prefix" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("Location") != "" {
					t.Fatal("add routing changed prefix/cookies or redirected path", called, w.Code, w.Header(), w.Body.String())
				}
			})
		}
	}
}

func TestWAPBookAddRouterPendingMethodsAndAdminUnchanged(t *testing.T) {
	for _, flow := range []LoginFlow{PendingLoginFlow{}, bookAddDispatchFlow{loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
		return Response{}, ErrCompatibilityPending
	}, serve: func(*gin.Context) error { return ErrCompatibilityPending }}} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_add.aspx", nil))
		if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("missing add dependency fabricated output/identity", w.Code, w.Body.String(), w.Header())
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_VIEW_ADD.ASPX", nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatal("unwitnessed add method became supported/redirected", method, w.Code)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, path := range []string{"/Admin/Login.aspx", "/ADMIN/LOGIN.ASPX"} {
			called := 0
			request := httptest.NewRequest(method, path+"?ActionStatus=login", strings.NewReader("UserName=raw&Password=synthetic"))
			flow := bookAddDispatchFlow{
				serve: func(*gin.Context) error { t.Fatal("admin login entered add dispatch"); return nil },
				loginFunc: func(_ context.Context, got *http.Request, kind LoginKind) (Response, error) {
					called++
					body, err := io.ReadAll(got.Body)
					if err != nil || got != request || kind != AdminLogin || string(body) != "UserName=raw&Password=synthetic" || got.URL.RawQuery != "ActionStatus=login" {
						t.Fatal("add activation changed admin login input", err)
					}
					return Response{Status: http.StatusOK, Body: []byte("admin-unchanged")}, nil
				},
			}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if called != 1 || w.Code != http.StatusOK || w.Body.String() != "admin-unchanged" || w.Header().Get("Location") != "" {
				t.Fatal("admin dispatch changed after add activation", called, w.Code, w.Body.String())
			}
		}
	}
}
