package httpapp

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type bookSearchDispatch struct {
	PendingLoginFlow
	calls *int
}

func (f bookSearchDispatch) ServeWAPBookSearch(c *gin.Context) error {
	*f.calls++
	c.String(200, "original-search-form")
	return nil
}

func TestWAPBookSearchRouter20261111(t *testing.T) {
	for _, path := range []string{"/bbs/book_search.aspx", "/BBS/Book_Search.aspx", "/%62bs/book_search.aspx"} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
			t.Run(method+"_"+path, func(t *testing.T) {
				calls := 0
				w := httptest.NewRecorder()
				Router(bookSearchDispatch{calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?siteid=1000&classid=876&key=original", nil))
				if method == "GET" || method == "POST" {
					if calls != 1 || w.Code != 200 || w.Body.String() != "original-search-form" {
						t.Fatal(path, method, calls, w.Code, w.Body.String())
					}
				} else if calls != 0 || w.Code != 404 {
					t.Fatal("unsupported method entered original page", path, method, calls, w.Code)
				}
			})
		}
	}
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/bbs/book_search.aspx", nil))
		if w.Code != 503 {
			t.Fatal("missing flow falsely succeeded", method, w.Code)
		}
	}
}

func TestWAPBookSearchTransport20261111(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			t.Run(fmt.Sprintf("reference_%t_%s", reference, stop), func(t *testing.T) {
				generated, resolves := 0, 0
				f := LegacyFlow{ReferencePostTemplate: reference, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					return nil, errors.New("eager database")
				}}}
				s := auth.NewWAPBookSearchState()
				h, w := bookAdminTransportHTTP()
				h.context.Request.URL.Path = "/bbs/book_search.aspx"
				var events []string
				marker := errors.New("injected search failure")
				err := f.loadBookSearchHTTP(h, s, &wapBookSearchHTTPHooks{
					Load: func(cur *auth.WAPBookSearchState, base auth.WAPHomepageSteps) error {
						events = append(events, "load")
						bookListLifecycleLocked(t, f.Sessions, true)
						if cur != s || resolves != 0 || (base.Completion.ReferenceLayout != nil) != reference {
							t.Fatal("mixed/eager page owner")
						}
						a, err := base.Input.SID.Session()
						if err != nil {
							return err
						}
						b, err := base.Completion.Tail.Session()
						if err != nil || a != b {
							t.Fatal("lifecycle did not retain one Session", err)
						}
						if stop == "load-error" {
							return marker
						}
						if stop == "load-end" {
							return h.End()
						}
						return nil
					},
					Render: func(cur *auth.WAPBookSearchState, p render.WAPBookSearchRenderSteps) (bool, error) {
						events = append(events, "render")
						bookListLifecycleLocked(t, f.Sessions, true)
						if cur != s || p.ReferenceTemplate != reference || p.Top == nil || p.Down == nil || p.WEB == nil || p.Convert == nil || p.VS == nil || resolves != 0 {
							t.Fatal("render dependencies not bound")
						}
						if stop == "render-error" {
							return false, marker
						}
						if stop == "render-end" {
							return true, h.End()
						}
						write, err := p.Response()
						if err != nil {
							return false, err
						}
						return false, write(legacy.TextFromString("search-output"))
					},
				})
				bookListLifecycleLocked(t, f.Sessions, false)
				want := []string{"load", "render"}
				if stop == "load-error" || stop == "load-end" {
					want = want[:1]
				}
				if stop == "load-error" || stop == "render-error" {
					if err != marker {
						t.Fatal("original failure lost", err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if generated != 1 || resolves != 0 || !reflect.DeepEqual(events, want) || len(w.Header().Values("Set-Cookie")) != 1 {
					t.Fatal("request ownership", generated, resolves, events)
				}
				if stop == "none" && w.Body.String() != "search-output" {
					t.Fatal(w.Body.String())
				}
			})
		}
	}
}
