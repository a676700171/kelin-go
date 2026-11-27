package auth

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkPagePathsDefaultAndExplicit(t *testing.T) {
	defaults := WAPLinkPagePaths{}
	for name, got := range map[string]string{
		"list": defaults.ListPagePath().String(), "search": defaults.SearchPagePath().String(),
		"view": defaults.ViewPagePath().String(), "add": defaults.AddPagePath().String(),
		"return": defaults.ReturnPagePath().String(), "home": defaults.HomePagePath().String(),
		"go": defaults.GoPagePath().String(), "vote": defaults.VotePagePath().String(),
	} {
		want := map[string]string{"list": "link/book_list.aspx", "search": "link/book_search.aspx", "view": "link/book_view.aspx", "add": "link/admin_WAPadd.aspx", "return": "link/gourl.aspx", "home": "wapindex.aspx", "go": "link/g.aspx", "vote": "link/vote.aspx"}[name]
		if got != want {
			t.Fatalf("default %s path = %q, want %q", name, got, want)
		}
	}
	if got := defaults.URL(legacy.TextFromString("http://host/"), defaults.ListPagePath()).String(); got != "http://host/link/book_list.aspx" {
		t.Fatalf("default absolute URL = %q", got)
	}
	native := WAPLinkPagePaths{List: "/link/list.html", Search: "/link/search.html", View: "/link/view.html", Add: "/link/add.html", Return: "/link/gourl.html", Home: "/", Go: "/link/go.html", Vote: "/link/vote.html"}
	for name, got := range map[string]string{
		"list": native.ListPagePath().String(), "search": native.SearchPagePath().String(),
		"view": native.ViewPagePath().String(), "add": native.AddPagePath().String(),
		"return": native.ReturnPagePath().String(), "home": native.HomePagePath().String(),
		"go": native.GoPagePath().String(), "vote": native.VotePagePath().String(),
	} {
		want := map[string]string{"list": "/link/list.html", "search": "/link/search.html", "view": "/link/view.html", "add": "/link/add.html", "return": "/link/gourl.html", "home": "/", "go": "/link/go.html", "vote": "/link/vote.html"}[name]
		if got != want {
			t.Fatalf("explicit %s path = %q, want %q", name, got, want)
		}
	}
	if got := native.URL(legacy.TextFromString("http://host/"), native.ListPagePath()).String(); got != "/link/list.html" {
		t.Fatalf("native application URL = %q", got)
	}
}

func TestWAPLinkDesktopPagePathsDefaultAndExplicit(t *testing.T) {
	for _, tc := range []struct {
		name, ordinary, super string
		paths                 WAPLinkPagePaths
	}{
		{name: "default", ordinary: "userlist.aspx", super: "admin_userlist.aspx"},
		{name: "native", ordinary: "/link/userlist.html", super: "/link/admin_userlist.html", paths: WAPLinkPagePaths{AdminDesktopList: "/link/userlist.html", AdminDesktopList00: "/link/admin_userlist.html"}},
		{name: "ordinary-only", ordinary: "link/userlist.html", super: "admin_userlist.aspx", paths: WAPLinkPagePaths{AdminDesktopList: "link/userlist.html"}},
		{name: "super-only", ordinary: "userlist.aspx", super: "link/admin_userlist.html", paths: WAPLinkPagePaths{AdminDesktopList00: "link/admin_userlist.html"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.paths.AdminDesktopListPagePath().String(); got != tc.ordinary {
				t.Fatalf("ordinary desktop path = %q, want %q", got, tc.ordinary)
			}
			if got := tc.paths.AdminDesktopList00PagePath().String(); got != tc.super {
				t.Fatalf("super desktop path = %q, want %q", got, tc.super)
			}
		})
	}
}

func TestWAPLinkModifyImagePagePathsDefaultAndExplicit(t *testing.T) {
	if got := (WAPLinkPagePaths{}).AdminModifyImagePagePath().String(); got != "link/admin_WAPModifyadd.aspx" {
		t.Fatal("original image editor default changed", got)
	}
	paths := WAPLinkPagePaths{AdminModifyImage: "/link/admin_wapmodifyadd.html"}
	if got := paths.URL(legacy.TextFromString("https://site.test/"), paths.AdminModifyImagePagePath()).String(); got != paths.AdminModifyImage {
		t.Fatal("native image editor target changed", got)
	}
}

func TestWAPLinkVoteUsesConfiguredViewPath(t *testing.T) {
	x := legacy.TextFromString
	var target legacy.Text
	err := LoadWAPLinkVote(WAPLinkVoteSteps{
		QueryGet: func(key legacy.Text) (legacy.Text, error) {
			if key.String() != "id" {
				t.Fatalf("QueryString.Get key = %q", key)
			}
			return x("1000-9-42"), nil
		},
		Trim:      TrimWAPLinkListText,
		IsNumeric: legacy.CLRIsNumericZhCN,
		ViewPath:  x("/link/book_view.html"),
		Transfer:  func(value legacy.Text) error { target = append(legacy.Text(nil), value...); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := target.String(), "/link/book_view.html?action=smalltype&siteid=1000&classid=9&id=42"; got != want {
		t.Fatalf("vote transfer = %q, want %q", got, want)
	}
}
