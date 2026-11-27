package httpapp

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

type guestbookRouteDispatch struct {
	PendingLoginFlow
	enabled bool
	serve   func(*gin.Context) error
}

func (f guestbookRouteDispatch) ReferenceGuestbookEnabled() bool                 { return f.enabled }
func (f guestbookRouteDispatch) ServeWAPReferenceGuestbook(c *gin.Context) error { return f.serve(c) }

func TestWAPReferenceGuestbookRouterOptInMethodsAndExactAliases(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, path := range []string{"/bbs/userguessbook.aspx", "/BBS/UserGuessBook.aspx", "/%62bs/userGuessBook.aspx", "/bbs/userguestbook.aspx", "/bbs/userguessbook_pic.aspx", "/bbs/userguessbook_re.aspx", "/bbs/userguessbook_del.aspx", "/bbs/userguessbook.aspx/extra"} {
			for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
				calls := 0
				f := guestbookRouteDispatch{enabled: enabled, serve: func(c *gin.Context) error {
					calls++
					if c.Request.Method != method || c.Request.RequestURI != path+"?action=class&touserid=42" || c.Request.URL.RawQuery != "action=class&touserid=42" {
						t.Fatal("route changed request identity")
					}
					if err := c.Request.ParseForm(); err != nil {
						return err
					}
					if method == "POST" && c.Request.PostForm.Get("action") != "add" {
						t.Fatal("raw form lost")
					}
					c.String(200, "dynamic-guestbook")
					return nil
				}}
				r := httptest.NewRequest(method, path+"?action=class&touserid=42", strings.NewReader("action=add&content=hello"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				w := httptest.NewRecorder()
				Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
				validPath := path == "/bbs/userguessbook.aspx" || path == "/BBS/UserGuessBook.aspx" || path == "/%62bs/userGuessBook.aspx"
				if enabled && validPath && (method == "GET" || method == "POST") {
					if w.Code != 200 || calls != 1 || w.Body.String() != "dynamic-guestbook" {
						t.Fatal(enabled, path, method, w.Code, calls)
					}
				} else if w.Code != 404 || calls != 0 {
					t.Fatal(enabled, path, method, w.Code, calls)
				}
			}
		}
	}
}

func TestWAPReferenceGuestbookRouterErrorAndWrittenResponse(t *testing.T) {
	for _, written := range []bool{false, true} {
		f := guestbookRouteDispatch{enabled: true, serve: func(c *gin.Context) error {
			if written {
				c.String(202, "original-prefix")
			}
			return errors.New("guestbook reached dependency")
		}}
		w := httptest.NewRecorder()
		Router(f, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", "/BBS/UserGuessBook.aspx", nil))
		if written {
			if w.Code != 202 || w.Body.String() != "original-prefix" {
				t.Fatal(w.Code, w.Body.String())
			}
		} else if w.Code != 503 {
			t.Fatal(w.Code)
		}
	}
}

func TestWAPReferenceGuestbookRouterUsesRuntimeProfile(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{ReferencePostTemplate: enabled, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}}
		if f.ReferenceGuestbookEnabled() != enabled {
			t.Fatal("wrong profile")
		}
		w := httptest.NewRecorder()
		Router(f, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", "/bbs/userguessbook.aspx?siteid=invalid", nil))
		if enabled {
			if w.Code != 200 || !strings.Contains(w.Body.String(), "closed") || len(w.Header().Values("Set-Cookie")) != 1 {
				t.Fatal(w.Code, w.Body.String(), w.Header())
			}
		} else if w.Code != 404 || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatal(w.Code, w.Header())
		}
	}
}
