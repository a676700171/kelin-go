package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type albumReDispatch struct {
	PendingLoginFlow
	calls *int
}

func (f albumReDispatch) ServeWAPAlbumBookRe(c *gin.Context) error {
	*f.calls++
	c.String(200, "dynamic-comments")
	return nil
}

func TestWAPAlbumBookReRouterMethodsAndCase(t *testing.T) {
	for _, path := range []string{"/album/book_re.aspx", "/ALBUM/Book_Re.aspx", "/%61lbum/book_re.aspx"} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
			t.Run(method+path, func(t *testing.T) {
				calls := 0
				w := httptest.NewRecorder()
				Router(albumReDispatch{calls: &calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?siteid=1000&id=3", nil))
				if method == "GET" || method == "POST" {
					if calls != 1 || w.Code != 200 || w.Body.String() != "dynamic-comments" {
						t.Fatal(w.Code, calls, w.Body.String())
					}
				} else if calls != 0 || w.Code != 404 {
					t.Fatal(w.Code, calls)
				}
			})
		}
	}
}

func TestWAPAlbumBookReTransportAndSession(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			t.Run(fmt.Sprintf("%v/%s", reference, stop), func(t *testing.T) {
				generated, resolves := 0, 0
				f := LegacyFlow{ReferencePostTemplate: reference, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					return nil, errors.New("eager database")
				}}}
				s := auth.NewWAPAlbumBookReState(legacy.TextFromString("saved"), legacy.TextFromString("5"))
				h, w := bookAdminTransportHTTP()
				h.context.Request.URL.Path = "/album/book_re.aspx"
				var log []string
				marker := errors.New("failure")
				err := f.loadAlbumBookReHTTP(h, s, &wapAlbumBookReHTTPHooks{
					Load: func(cur *auth.WAPAlbumBookReState, base auth.WAPHomepageSteps, p auth.WAPAlbumBookRePageSteps) error {
						log = append(log, "load")
						bookListLifecycleLocked(t, f.Sessions, true)
						if cur != s || p.ReferenceTemplate != reference || p.RequestValue == nil || p.FormAction == nil || p.Count == nil || p.List == nil || p.Counter == nil || p.Insert == nil || p.CheckIPTime == nil || p.Visit == nil || p.SessionGet == nil || p.SessionSet == nil || p.PageLink == nil || resolves != 0 {
							t.Fatal("lazy bindings")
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
							t.Fatal("mixed layout profile")
						}
						key, value := legacy.TextFromString("content"), legacy.TextFromString("complete-comment")
						if old, e := p.SessionGet(key); e != nil || old != nil {
							t.Fatal(old, e)
						}
						if e := p.SessionSet(key, value); e != nil {
							t.Fatal(e)
						}
						if old, e := p.SessionGet(key); e != nil || !reflect.DeepEqual(old, value) {
							t.Fatal(old, e)
						}
						if stop == "load-error" {
							return marker
						}
						if stop == "load-end" {
							return h.End()
						}
						return nil
					},
					Render: func(cur *auth.WAPAlbumBookReState, p render.WAPAlbumBookReRenderSteps) (bool, error) {
						log = append(log, "render")
						bookListLifecycleLocked(t, f.Sessions, true)
						if cur != s || p.ReferenceTemplate != reference || p.GetVS == nil || p.URLEncode == nil || p.DateText == nil || p.SiteNumber == nil || p.WEB == nil || resolves != 0 {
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
						return false, write(legacy.TextFromString("comment-output"))
					},
				})
				bookListLifecycleLocked(t, f.Sessions, false)
				want := []string{"load", "render"}
				if strings.HasPrefix(stop, "load-") {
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
					t.Fatal(generated, resolves, log)
				}
				if stop == "none" && w.Body.String() != "comment-output" {
					t.Fatal(w.Body.String())
				}
			})
		}
	}
}

func TestWAPAlbumBookReRawFormAction(t *testing.T) {
	for _, tc := range []struct {
		method, query, body, want string
		null                      bool
	}{
		{"GET", "action=add", "", "", true},
		{"POST", "action=add", "", "", true},
		{"POST", "action=class", "action=add", "add", false},
		{"POST", "action=add", "action=", "", false},
		{"POST", "action=add", "action=add&action=class", "add,class", false},
	} {
		t.Run(tc.method+"/"+tc.query+"/"+tc.body, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(tc.method, "/album/book_re.aspx?"+tc.query, strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			f := LegacyFlow{ReferencePostTemplate: true}
			p := f.bindAlbumBookRePage(context.Background(), auth.NewWAPAlbumBookReState(nil, nil), h, nil, auth.WAPHomepageSteps{})
			got, err := p.FormAction()
			if err != nil || got.String() != tc.want || (got == nil) != tc.null {
				t.Fatal(got, err)
			}
		})
	}
}

func TestWAPAlbumBookRePendingNotBusinessFailure(t *testing.T) {
	f := LegacyFlow{}
	p := f.bindAlbumBookRePage(context.Background(), auth.NewWAPAlbumBookReState(nil, nil), &WAPHomepageHTTP{}, nil, auth.WAPHomepageSteps{})
	for _, err := range []error{auth.ErrWAPAlbumBookRePending, auth.ErrWAPAlbumBookViewPending, auth.ErrWAPRequestValuePending, auth.ErrWAPLayoutPaginationPending, repository.ErrWAPBBSReplyStoragePending, repository.ErrWAPUserPersonalWritePending, ErrWAPHomepageResponseEnded} {
		if !p.IsPending(fmt.Errorf("wrap: %w", err)) {
			t.Fatal(err)
		}
	}
	if p.IsPending(errors.New("ordinary failure")) {
		t.Fatal("ordinary exception misclassified")
	}
	if _, err := p.SessionGet(legacy.TextFromString("content")); !errors.Is(err, auth.ErrWAPAlbumBookRePending) {
		t.Fatal(err)
	}
}
