package httpapp

import (
	"errors"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
	"net/http/httptest"
	"reflect"
	"testing"
)

type albumBookDispatch struct {
	PendingLoginFlow
	calls *int
}

func (f albumBookDispatch) ServeWAPAlbumBookView(c *gin.Context) error {
	*f.calls++
	c.String(200, "dynamic-photo")
	return nil
}

func TestWAPAlbumBookViewRouterMethodsAndCase(t *testing.T) {
	for _, path := range []string{"/album/book_view.aspx", "/ALBUM/Book_View.aspx", "/%61lbum/book_view.aspx"} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
			calls := 0
			w := httptest.NewRecorder()
			Router(albumBookDispatch{calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?siteid=1000&id=3", nil))
			if method == "GET" || method == "POST" {
				if calls != 1 || w.Code != 200 || w.Body.String() != "dynamic-photo" {
					t.Fatal(path, method, w.Code, calls)
				}
			} else if calls != 0 || w.Code != 404 {
				t.Fatal(path, method, w.Code, calls)
			}
		}
	}
}

func TestWAPAlbumBookViewTransportLazyBindingsAndStops(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			generated, resolves := 0, 0
			f := LegacyFlow{ReferencePostTemplate: reference, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("eager database")
			}}}
			s := auth.NewWAPAlbumBookViewState(legacy.TextFromString("saved"))
			h, w := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/album/book_view.aspx"
			var log []string
			marker := errors.New("failure")
			err := f.loadAlbumBookViewHTTP(h, s, &wapAlbumBookViewHTTPHooks{
				Load: func(cur *auth.WAPAlbumBookViewState, base auth.WAPHomepageSteps, p auth.WAPAlbumBookViewPageSteps) error {
					log = append(log, "load")
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || p.ReferenceTemplate != reference || p.RequestValue == nil || p.Query == nil || p.Book == nil || p.Click == nil || p.PreNext == nil || p.Replies == nil || p.Ad == nil || p.SetReferenceHead == nil || p.UpdateSQL == nil || p.ShowTip == nil || p.CheckViewSubMoney == nil || p.Visit == nil || p.RewriteOpen == nil || resolves != 0 {
						t.Fatal("lazy binding")
					}
					a, e := base.Input.SID.Session()
					if e != nil {
						return e
					}
					b, e := base.Completion.Tail.Session()
					if e != nil || a != b {
						t.Fatal("not same session", e)
					}
					if (base.Completion.ReferenceLayout != nil) != reference {
						t.Fatal("mixed shared profile")
					}
					if stop == "load-error" {
						return marker
					}
					if stop == "load-end" {
						return h.End()
					}
					return nil
				},
				Render: func(cur *auth.WAPAlbumBookViewState, p render.WAPAlbumBookViewRenderSteps) (bool, error) {
					log = append(log, "render")
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || p.ReferenceTemplate != reference || p.GetVS == nil || p.URLEncode == nil || p.DateText == nil || p.RewriteOpen == nil || p.WEB == nil || resolves != 0 {
						t.Fatal("render binding")
					}
					if stop == "render-error" {
						return false, marker
					}
					if stop == "render-end" {
						return true, h.End()
					}
					write, e := p.Response()
					if e != nil {
						return false, e
					}
					return false, write(legacy.TextFromString("photo-output"))
				},
			})
			bookListLifecycleLocked(t, f.Sessions, false)
			want := []string{"load", "render"}
			if stop == "load-error" || stop == "load-end" {
				want = want[:1]
			}
			if stop == "load-error" || stop == "render-error" {
				if err != marker {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if generated != 1 || resolves != 0 || !reflect.DeepEqual(log, want) || len(w.Header().Values("Set-Cookie")) != 1 {
				t.Fatal(reference, stop, generated, resolves, log)
			}
			if stop == "none" && w.Body.String() != "photo-output" {
				t.Fatal(w.Body.String())
			}
		}
	}
}
