package httpapp

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type gamesIndexDispatch struct {
	PendingLoginFlow
	calls *int
}

func (f gamesIndexDispatch) ServeWAPGamesIndex(c *gin.Context) error {
	*f.calls++
	c.String(200, "games-index")
	return nil
}

func TestWAPGamesIndexRouter20261111(t *testing.T) {
	for _, path := range []string{"/Games/gamesindex.aspx", "/games/GamesIndex.aspx", "/%47ames/gamesindex.aspx"} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
			t.Run(method+"_"+path, func(t *testing.T) {
				calls := 0
				w := httptest.NewRecorder()
				Router(gamesIndexDispatch{calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
				if method == "GET" || method == "POST" {
					if calls != 1 || w.Code != 200 || w.Body.String() != "games-index" {
						t.Fatal(calls, w.Code, w.Body.String())
					}
				} else if calls != 0 || w.Code != 404 {
					t.Fatal(calls, w.Code)
				}
			})
		}
	}
	var unbound WAPHomepageRuntime
	if err := unbound.ServeWAPGamesIndex(nil); !errors.Is(err, auth.ErrWAPGamesIndexPending) {
		t.Fatal("unqualified profile", err)
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", "/Games/gamesindex.aspx", nil))
	if w.Code != 503 {
		t.Fatal("missing flow", w.Code)
	}
}

func TestWAPGamesIndexTransport20261111(t *testing.T) {
	for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
		t.Run(stop, func(t *testing.T) {
			generated, resolves, renders := 0, 0, 0
			f := LegacyFlow{ReferencePostTemplate: true, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("eager provider")
			}}}
			s := auth.NewWAPGamesIndexState(legacy.TextFromString("instance"))
			h, w := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/Games/gamesindex.aspx"
			marker := errors.New("games marker")
			err := f.loadGamesIndexHTTP(h, s, &wapGamesIndexHTTPHooks{
				Load: func(cur *auth.WAPGamesIndexState, base auth.WAPHomepageSteps, p auth.WAPGamesIndexSteps) error {
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || resolves != 0 || p.NewAd == nil || p.NewConfig == nil || p.GetList == nil || base.Completion.ReferenceLayout == nil {
						t.Fatal("lazy owners")
					}
					a, e := base.Input.SID.Session()
					if e != nil {
						return e
					}
					b, e := base.Completion.Tail.Session()
					if e != nil || a != b {
						t.Fatal("different session", e)
					}
					if stop == "load-error" {
						return marker
					}
					if stop == "load-end" {
						return h.End()
					}
					return nil
				},
				Render: func(cur *auth.WAPGamesIndexState, p render.WAPGamesIndexRenderSteps) (bool, error) {
					renders++
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || resolves != 0 || !p.ReferenceTemplate || p.IsCheckManager == nil || p.Top == nil || p.Down == nil || p.Convert == nil {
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
					return false, write(legacy.TextFromString("games-output"))
				},
			})
			bookListLifecycleLocked(t, f.Sessions, false)
			if stop == "load-error" || stop == "render-error" {
				if !errors.Is(err, marker) {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			wantRenders := 1
			if stop == "load-error" || stop == "load-end" {
				wantRenders = 0
			}
			if resolves != 0 || generated != 1 || renders != wantRenders || len(w.Header().Values("Set-Cookie")) != 1 {
				t.Fatal(resolves, generated, renders, w.Header())
			}
			if stop == "none" && w.Body.String() != "games-output" {
				t.Fatal(w.Body.String())
			}
		})
	}
}
