package httpapp

import (
	"errors"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type albumListDispatch struct {
	PendingLoginFlow
	calls *int
}

func (f albumListDispatch) ServeWAPAlbumList(c *gin.Context) error {
	*f.calls++
	c.String(200, "dynamic-album")
	return nil
}

func TestWAPAlbumListRouterMethodsAndCase(t *testing.T) {
	for _, path := range []string{"/album/albumlist.aspx", "/ALBUM/AlbumList.aspx", "/%61lbum/albumlist.aspx"} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
			calls := 0
			w := httptest.NewRecorder()
			Router(albumListDispatch{calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?touserid=1000", nil))
			if method == "GET" || method == "POST" {
				if calls != 1 || w.Code != 200 || w.Body.String() != "dynamic-album" {
					t.Fatal(path, method, w.Code, calls)
				}
			} else if calls != 0 || w.Code != 404 {
				t.Fatal(path, method, w.Code, calls)
			}
		}
	}
}

func TestWAPAlbumListTransportProfilesSessionsAndStops(t *testing.T) {
	for _, ref := range []bool{false, true} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			generated, resolves := 0, 0
			f := LegacyFlow{ReferencePostTemplate: ref, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("eager database")
			}}}
			s := auth.NewWAPAlbumListState(legacy.TextFromString("saved"))
			h, w := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/album/albumlist.aspx"
			var log []string
			marker := errors.New("injected failure")
			err := f.loadAlbumListHTTP(h, s, &wapAlbumListHTTPHooks{
				Load: func(cur *auth.WAPAlbumListState, base auth.WAPHomepageSteps, p auth.WAPAlbumListPageSteps) error {
					log = append(log, "load")
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || p.ReferenceTemplate != ref || p.RequestValue == nil || p.Count == nil || p.List == nil || p.Subject == nil || p.PageLinkTOP == nil || p.PageLink == nil || p.IsNumeric == nil || resolves != 0 {
						t.Fatal("binding")
					}
					a, e := base.Input.SID.Session()
					if e != nil {
						return e
					}
					b, e := base.Completion.Tail.Session()
					if e != nil || a != b {
						t.Fatal("not same session", e)
					}
					if (base.Completion.ReferenceLayout != nil) != ref {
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
				Render: func(cur *auth.WAPAlbumListState, p render.WAPAlbumListRenderSteps) (bool, error) {
					log = append(log, "render")
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || p.ReferenceTemplate != ref || p.GetVS == nil || p.URLEncode == nil || resolves != 0 {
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
					return false, write(legacy.TextFromString("album-output"))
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
				t.Fatal(ref, stop, generated, resolves, log)
			}
			if stop == "none" && w.Body.String() != "album-output" {
				t.Fatal(w.Body.String())
			}
		}
	}
}
