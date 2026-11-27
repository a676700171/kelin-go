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

type rankDispatch struct {
	PendingLoginFlow
	calls *int
}

func (f rankDispatch) ServeWAPBookListRank(c *gin.Context) error {
	*f.calls++
	c.String(200, "member-rank")
	return nil
}

func TestWAPBookListRankRouter20261111(t *testing.T) {
	for _, path := range []string{"/bbs/book_list_rank.aspx", "/BBS/Book_List_Rank.aspx", "/%62bs/book_list_rank.aspx"} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
			t.Run(method+"_"+path, func(t *testing.T) {
				calls := 0
				w := httptest.NewRecorder()
				Router(rankDispatch{calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
				if method == "GET" || method == "POST" {
					if calls != 1 || w.Code != 200 || w.Body.String() != "member-rank" {
						t.Fatal(calls, w.Code, w.Body.String())
					}
				} else if calls != 0 || w.Code != 404 {
					t.Fatal(calls, w.Code)
				}
			})
		}
	}
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/bbs/book_list_rank.aspx", nil))
		if w.Code != 503 {
			t.Fatal("missing flow falsely succeeds", w.Code)
		}
	}
	var unbound WAPHomepageRuntime
	if err := unbound.ServeWAPBookListRank(nil); !errors.Is(err, auth.ErrWAPBookListRankPending) {
		t.Fatal("unqualified F profile", err)
	}
}

func TestWAPBookListRankTransport20261111(t *testing.T) {
	for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
		t.Run(stop, func(t *testing.T) {
			generated, resolves := 0, 0
			f := LegacyFlow{ReferencePostTemplate: true, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("eager database")
			}}}
			s := auth.NewWAPBookListRankState(legacy.TextFromString("instance"))
			h, w := bookAdminTransportHTTP()
			h.context.Request.URL.Path = "/bbs/book_list_rank.aspx"
			marker := errors.New("injected rank failure")
			renders := 0
			err := f.loadBookListRankHTTP(h, s, &wapBookListRankHTTPHooks{
				Load: func(cur *auth.WAPBookListRankState, base auth.WAPHomepageSteps, p auth.WAPBookListRankSteps) error {
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || resolves != 0 || p.NewUser == nil || p.Count == nil || base.Completion.ReferenceLayout == nil {
						t.Fatal("owner/lazy binding")
					}
					a, e := base.Input.SID.Session()
					if e != nil {
						return e
					}
					b, e := base.Completion.Tail.Session()
					if e != nil || a != b {
						t.Fatal("different Session", e)
					}
					if stop == "load-error" {
						return marker
					}
					if stop == "load-end" {
						return h.End()
					}
					return nil
				},
				Render: func(cur *auth.WAPBookListRankState, p render.WAPBookListRankRenderSteps) (bool, error) {
					renders++
					bookListLifecycleLocked(t, f.Sessions, true)
					if cur != s || resolves != 0 || p.ColorNickname == nil || p.Query == nil || p.WEB == nil || !p.ReferenceTemplate || p.Top == nil || p.Down == nil || p.Convert == nil {
						t.Fatal("render binding")
					}
					web, e := p.WEB(legacy.TextFromString("876"))
					if e != nil || web.String() != "" {
						t.Fatal("S default WEB", e, web)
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
					return false, write(legacy.TextFromString("rank-output"))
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
			if stop == "load-end" || stop == "load-error" {
				if renders != 0 {
					t.Fatal(renders)
				}
			} else if renders != 1 {
				t.Fatal(renders)
			}
			if generated != 1 || resolves != 0 || len(w.Result().Cookies()) != 1 {
				t.Fatal(generated, resolves, w.Result().Cookies())
			}
			if stop == "none" && w.Body.String() != "rank-output" {
				t.Fatal(w.Body.String())
			}
		})
	}
}
