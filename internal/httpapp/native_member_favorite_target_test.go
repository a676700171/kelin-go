package httpapp

import (
	"context"
	"net/url"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeFavoriteTargetReadStore struct {
	*nativeRelationsServiceTestStore
	rows  []*auth.WAPFavoriteDetail
	trace []string
}

func (s *nativeFavoriteTargetReadStore) FavoriteCount(_ context.Context, owner *auth.NativeMemberRelationOwner, _ legacy.Text) (int32, error) {
	if !owner.Owns(1000, 1001) {
		return 0, auth.ErrNativeMemberRelations
	}
	s.trace = append(s.trace, "count")
	return int32(len(s.rows)), nil
}

func (s *nativeFavoriteTargetReadStore) Favorites(_ context.Context, owner *auth.NativeMemberRelationOwner, _ auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteDetail, error) {
	if !owner.Owns(1000, 1001) {
		return nil, auth.ErrNativeMemberRelations
	}
	s.trace = append(s.trace, "list")
	return s.rows, nil
}

func TestNativeFavoriteForumBookmarksRenderOverviewAndList(t *testing.T) {
	for _, tc := range []struct {
		name  string
		path  string
		kind  frontend.MemberFavoriteKind
		query string
		trace []string
	}{
		{"overview", "/bbs/myfav.html", frontend.MemberFavoriteOverview, "", []string{"list"}},
		{"list", "/bbs/favlist.html", frontend.MemberFavoriteList, "&action=class&favtypeid=0", []string{"count", "list"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, base, fixture := nativeRelationsServiceFixture(t)
			date, err := legacy.CLRBusinessDateTime(fixture.envelope.clock, 2)
			if err != nil {
				t.Fatal(err)
			}
			store := &nativeFavoriteTargetReadStore{nativeRelationsServiceTestStore: base, rows: []*auth.WAPFavoriteDetail{
				{ID: 71, SiteID: 1000, UserID: 1001, Title: legacy.TextFromString("real topic"), URL: legacy.TextFromString("bbs/book_view.aspx?siteid=1000&id=42&classid=9"), AddDate: date},
				{ID: 72, SiteID: 1000, UserID: 1001, Title: legacy.TextFromString("real board"), URL: legacy.TextFromString("/bbs/book_list.html?siteid=1000&classid=9&action=search&type=title&key=literal.aspx&page=3"), AddDate: date},
			}}
			service.Storage = store
			request, _ := nativePageRequest(t, tc.path, true, tc.query)
			result, err := service.LoadMemberFavoritePage(context.Background(), request, tc.kind)
			if err != nil {
				t.Fatalf("legal source bookmarks must render: %v", err)
			}
			items := result.View.RecentItems
			if tc.kind == frontend.MemberFavoriteList {
				items = result.View.Items
			}
			if result.Status != 200 || result.View.Receipt != nil || len(items) != 2 || !reflect.DeepEqual(store.trace, tc.trace) {
				t.Fatalf("favorite read was dropped or mutated: status=%d items=%+v trace=%v", result.Status, items, store.trace)
			}
			for i, wantPath := range []string{"/bbs/view.html", "/bbs/book_list.html"} {
				u, err := url.Parse(items[i].URL)
				if err != nil || u.Path != wantPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "9" {
					t.Fatalf("bookmark target context changed: %+v", items[i])
				}
				if i == 0 && u.Query().Get("id") != "42" || i == 1 && (u.Query().Get("key") != "literal.aspx" || u.Query().Get("page") != "3" || u.Query().Get("type") != "title") {
					t.Fatalf("bookmark query was rewritten: %s", items[i].URL)
				}
				if (items[i].Move != nil) != (tc.kind == frontend.MemberFavoriteList) || (items[i].Delete != nil) != (tc.kind == frontend.MemberFavoriteList) {
					t.Fatalf("original list controls changed: %+v", items[i])
				}
			}
			if err := frontend.ValidateMemberFavoriteView(result.View); err != nil {
				t.Fatalf("produced favorite view cannot render: %v", err)
			}
		})
	}
}

func TestNativeFavoriteTargetKeepsReturnControlAllowlistSeparate(t *testing.T) {
	base := frontend.MemberSocialBaseView{PageContext: frontend.PageContext{SiteID: "1000", SID: "test-only"}}
	if got := nativeRelationsReturnURL("/bbs/view.html?siteid=1000&id=42", base, "/myfile.html?siteid=1000"); got != "/myfile.html?siteid=1000" {
		t.Fatalf("social return allowlist was widened: %s", got)
	}
	got, err := nativeFavoriteTargetURL("/bbs/book_view.aspx?id=42", base)
	if err != nil || got != "/bbs/view.html?id=42&siteid=1000" {
		t.Fatalf("bookmark did not retain native topic: %q %v", got, err)
	}
}

func TestNativeFavoriteTargetRejectsUnsafeOrAmbiguousLocalURL(t *testing.T) {
	base := frontend.MemberSocialBaseView{PageContext: frontend.PageContext{SiteID: "1000", SID: "test-only"}}
	for _, target := range []string{
		"", "?id=42",
		"//fixture.test/bbs/view.html?id=42", "javascript:alert(1)",
		"/bbs/../view.html?id=42", "/bbs/view.html?siteid=2000&id=42",
		"/bbs/view.html?siteid=1000&siteid=1000&id=42", "/bbs/view.html?id=42&id=43",
		"/bbs/view.html?id=42&sid=unadmitted", "/bbs/view.html?id=42&password=private",
		"/bbs/view.html?id=42&csrf=private", "/bbs/view.html?id=42&key=%0a",
		"/bbs/view.html?id=42#fragment", "/bbs/view.html?",
	} {
		t.Run(target, func(t *testing.T) {
			if got, err := nativeFavoriteTargetURL(target, base); err == nil || got != "" {
				t.Fatalf("invalid bookmark became native navigation: %q %v", got, err)
			}
		})
	}
}
