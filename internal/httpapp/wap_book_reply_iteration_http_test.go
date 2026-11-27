package httpapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestOrdinaryReplyHTTPDefaultAddAndOriginalFormInputs(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil), WAPSettings: bookReplySettings(t)}
			s := bookReplyHTTPState(t)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			url := "http://wap.site.test/bbs/Book_Re.aspx?siteid=1000&classid=42&action=add&id=101&content=ordinary&reply=0&sendmsg=0"
			body := ""
			if method == http.MethodPost {
				url = "http://wap.site.test/bbs/Book_Re.aspx?action=show&id=999&content=query"
				body = "siteid=1000&classid=42&action=add&id=101&content=ordinary&reply=0&sendmsg=0"
			}
			c.Request = httptest.NewRequest(method, url, strings.NewReader(body))
			if method == http.MethodPost {
				c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			loads := 0
			err := f.loadBookReplyHTTPWithHooks(h, s, &wapBookReplyHTTPHooks{
				Load: func(got *auth.WAPBookReplyState, _ auth.WAPHomepageSteps, page auth.WAPBookReplyPageSteps) error {
					loads++
					bookListLifecycleLocked(t, f.Sessions, true)
					if got != s || page.Add == nil {
						t.Fatal("formal reply HTTP lost default Add/shared frame")
					}
					for key, want := range map[string]string{"action": "add", "id": "101", "content": "ordinary", "siteid": "1000", "classid": "42", "reply": "0", "sendmsg": "0"} {
						value, err := page.RequestValue(legacy.TextFromString(key))
						if err != nil || value.String() != want {
							t.Fatal("original GET/POST or Form-before-Query changed", key, value, err)
						}
					}
					// Transport-only regression; do not call an injected Submit a DB proof.
					return auth.ErrWAPBookReplyPending
				},
			})
			if err != auth.ErrWAPBookReplyPending || loads != 1 || h.committed || h.ended || w.Body.Len() != 0 {
				t.Fatal("incomplete transport test fabricated a submitted reply", err, loads)
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
