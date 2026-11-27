package httpapp

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type linkListContinuationFlow struct {
	PendingLoginFlow
	serve func(*gin.Context) error
}

func (f linkListContinuationFlow) ServeWAPLinkList(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkListContinuationRoute(t *testing.T) {
	t.Run("raw-get-post-dispatch", func(t *testing.T) {
		for _, method := range []string{"GET", "POST"} {
			for _, path := range []string{"/link/book_list.aspx", "/LINK/BOOK_LIST.ASPX"} {
				request := httptest.NewRequest(method, path+"?action=back&classid=00&getTotal=9", strings.NewReader("page=2&sid=RAW"))
				calls := 0
				flow := linkListContinuationFlow{serve: func(c *gin.Context) error {
					calls++
					body, e := io.ReadAll(c.Request.Body)
					if e != nil || c.Request != request || string(body) != "page=2&sid=RAW" || request.URL.RawQuery != "action=back&classid=00&getTotal=9" {
						t.Fatal(e, string(body))
					}
					c.Status(200)
					_, e = c.Writer.WriteString("LIST")
					return e
				}}
				response := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(response, request)
				if calls != 1 || response.Code != 200 || response.Body.String() != "LIST" {
					t.Fatal(calls, response.Code, response.Body.String())
				}
			}
		}
	})
	t.Run("unbound-list-is-pending", func(t *testing.T) {
		response := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(response, httptest.NewRequest("GET", "/link/book_list.aspx", nil))
		if response.Code != 503 || response.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal(response.Code, response.Body.String())
		}
	})
}
