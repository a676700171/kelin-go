package httpapp

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestWAPAlbumBookListLoginBindingPreservesProfile(t *testing.T) {
	engine := bookReNLSHTTP(t)
	x := legacy.TextFromString
	for _, ref := range []bool{false, true} {
		h, w := bookAdminTransportHTTP()
		s := auth.NewWAPAlbumBookListState(x("saved"))
		s.HTTPStart, s.SiteID, s.ClassID, s.SID = x("http://127.0.0.1:8080/"), x("1000"), x("886"), x("retained-sid")
		p := (LegacyFlow{Culture: engine, ReferencePostTemplate: ref}).bindAlbumBookListPage(context.Background(), s, h, auth.WAPHomepageSteps{})
		err := p.IsLogin(x("0"), x("album/book_list.aspx?siteid=1000&classid=886"))
		if err != nil && !errors.Is(err, ErrWAPHomepageResponseEnded) {
			t.Fatal(err)
		}
		location := w.Header().Get("Location")
		if !strings.Contains(location, "waplogin.aspx?siteid=1000&classid=886&backurl=album%2fbook_list.aspx") || strings.Contains(location, "&sid=retained-sid") == ref {
			t.Fatal(ref, location)
		}
	}
}

func TestWAPAlbumBookListTransportProfilesSessionsAndStops(t *testing.T) {
	engine := bookReNLSHTTP(t)
	for _, ref := range []bool{false, true} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			t.Run(fmt.Sprint(ref, "/", stop), func(t *testing.T) {
				generated, resolves := 0, 0
				f := LegacyFlow{Culture: engine, ReferencePostTemplate: ref, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					return nil, errors.New("eager database")
				}}}
				s := auth.NewWAPAlbumBookListState(legacy.TextFromString("saved"))
				h, w := bookAdminTransportHTTP()
				h.context.Request.URL.Path = "/album/book_list.aspx"
				var log []string
				marker := errors.New("failure")
				err := f.loadAlbumBookListHTTP(h, s, &wapAlbumBookListHTTPHooks{
					Load: func(cur *auth.WAPAlbumBookListState, base auth.WAPHomepageSteps, p auth.WAPAlbumBookListPageSteps) error {
						log = append(log, "load")
						bookListLifecycleLocked(t, f.Sessions, true)
						if cur != s || p.ReferenceTemplate != ref || p.RequestValue == nil || p.Query == nil || p.IsLogin == nil || p.Count == nil || p.List == nil || p.ClassPath == nil || p.AdModel == nil || p.Rewrite == nil || p.LayoutPageLink == nil || resolves != 0 {
							t.Fatal("lazy page bindings")
						}
						a, e := base.Input.SID.Session()
						if e != nil {
							return e
						}
						b, e := base.Completion.Tail.Session()
						if e != nil || a != b {
							t.Fatal("session mismatch", e)
						}
						if (base.Completion.ReferenceLayout != nil) != ref {
							t.Fatal("profile mismatch")
						}
						n, e := p.IsNumeric(legacy.TextFromString("-1"))
						if e != nil || n == ref {
							t.Fatal("numeric profile", n, e)
						}
						if stop == "load-error" {
							return marker
						}
						if stop == "load-end" {
							return h.End()
						}
						return nil
					},
					Render: func(cur *auth.WAPAlbumBookListState, p render.WAPAlbumBookListRenderSteps) (bool, error) {
						log = append(log, "render")
						bookListLifecycleLocked(t, f.Sessions, true)
						if cur != s || p.ReferenceTemplate != ref || p.GetVS == nil || p.WEB == nil || p.DateText == nil || p.GeneralDateText == nil || p.GetListLayout == nil || p.RewriteOpen == nil || p.StartsWith == nil || p.Lower == nil || resolves != 0 {
							t.Fatal("render bindings")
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
						return false, write(legacy.TextFromString("public-album-output"))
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
					t.Fatal(generated, resolves, log)
				}
				if stop == "none" && w.Body.String() != "public-album-output" {
					t.Fatal(w.Body.String())
				}
			})
		}
	}
}

func TestWAPAlbumBookListDependencyErrorsAndOwnerChecks(t *testing.T) {
	for _, err := range []error{auth.ErrWAPAlbumBookListPending, auth.ErrWAPAlbumBookViewPending, auth.ErrWAPWMLContentPending,
		auth.ErrWAPMyAlbumPending, auth.ErrWAPReferenceUserInfoPending, auth.ErrWAPRequestValuePending, auth.ErrWAPLayoutPaginationPending,
		repository.ErrWAPFavoritesStoragePending, repository.ErrWAPBBSListStoragePending, repository.ErrWAPAdShowStoragePending, repository.ErrWAPClassPathPending, ErrWAPHomepageResponseEnded} {
		if !albumBookListPending(fmt.Errorf("wrapped: %w", err)) {
			t.Fatal(err)
		}
	}
	if albumBookListPending(errors.New("ordinary provider error")) {
		t.Fatal("ordinary error swallowed")
	}
	h, _ := bookAdminTransportHTTP()
	f := LegacyFlow{}
	p := f.bindAlbumBookListPage(context.Background(), auth.NewWAPAlbumBookListState(nil), h, auth.WAPHomepageSteps{})
	if _, err := p.Count(nil, nil); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal(err)
	}
	if _, err := p.List(nil, auth.WAPMyAlbumQuery{}); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal(err)
	}
	if _, err := p.ClassPath(nil, 0, nil); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal(err)
	}
	if _, err := p.AdModel(nil, nil); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal(err)
	}
	if _, err := p.LayoutPageLink(auth.WAPLayoutPaginationInput{}); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal(err)
	}
	if _, err := p.ErrorToString(nil); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
		t.Fatal(err)
	}
}
