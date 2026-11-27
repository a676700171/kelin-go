package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeHomepageForumReaderFunc func(context.Context, repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error)

func (f nativeHomepageForumReaderFunc) Query(ctx context.Context, q repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
	return f(ctx, q)
}

func nativeHomepageForumMatching() auth.WAPCultureSteps {
	return auth.WAPCultureSteps{IndexOf: func(source, needle legacy.Text) (int, error) {
		for n := 0; n+len(needle) <= len(source); n++ {
			if source[n:n+len(needle)].String() == needle.String() {
				return n, nil
			}
		}
		return -1, nil
	}}
}

func nativeHomepageForumContext() frontend.PageContext {
	return frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "token&name=one", SiteName: "real site", Lang: "0"}
}

func TestNativeHomepageForumUsesRealLatestPostsAndNativeLinks(t *testing.T) {
	page := nativeHomepageForumContext()
	provider := NativeHomepageForumProvider{Matching: nativeHomepageForumMatching(), Storage: nativeHomepageForumReaderFunc(func(_ context.Context, q repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
		if q.SiteID != 1000 || q.ClassID != 0 || !q.Search || q.Page != 1 || q.Size != 8 || q.Key != "" || q.NumericKey != nil {
			t.Fatalf("wrong real-query selector: %+v", q)
		}
		return repository.NativeForumPublicList{Total: 2, Page: 1, Pages: 1, Size: 8, Posts: []repository.NativeForumPublicPost{{ID: 42, SiteID: 1000, ClassID: 7, Title: "actual <unsafe", Date: "2026-11-16 01:02:03"}, {ID: 40, SiteID: 1000, ClassID: 8, Title: "second actual post", Date: "2026-11-15 01:02:03"}}}, nil
	})}
	got, err := provider.LoadForumSummary(context.Background(), page, "0_8_1_20_2")
	if err != nil || got.PendingReason != "" || len(got.Items) != 2 || got.Items[0].Label != "actual <unsafe" || got.Items[0].Detail != "11-16" {
		t.Fatalf("summary=%+v err=%v", got, err)
	}
	for _, item := range got.Items {
		u, err := url.Parse(item.URL)
		if err != nil || u.Path != frontend.BookViewPath || u.Query().Get("sid") != page.SID || u.Query().Get("id") != item.Key || strings.Contains(item.URL, ".aspx") {
			t.Fatalf("invalid native link: %+v", item)
		}
	}
	definition, err := got.Definition("forum1")
	if err != nil || !strings.Contains(definition.Template, `.Lists.forum1`) || !strings.Contains(definition.Template, `class="right"`) {
		t.Fatalf("definition=%+v err=%v", definition, err)
	}
	definition.Lists["forum1"][0].Label = "changed clone"
	if got.Items[0].Label != "actual <unsafe" {
		t.Fatal("definition shared mutable result slices")
	}
}

func TestNativeHomepageForumUnsupportedSelectorsStayPendingWithoutRead(t *testing.T) {
	provider := NativeHomepageForumProvider{Storage: nativeHomepageForumReaderFunc(func(context.Context, repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
		t.Fatal("unproven selector performed a read")
		return repository.NativeForumPublicList{}, nil
	})}
	for _, selector := range []string{"7_8_1_20_2", "0_8_0_20_2", "0_8_2_20_2", "0_8_7_20_2", "0_8_1_20_1", "0_100_1_20_2", "7|8_8_1_20_2", "0_8_1_-1_0", "0_8_1_20", "0_8_1_20_100*code"} {
		got, err := provider.LoadForumSummary(context.Background(), nativeHomepageForumContext(), selector)
		if err != nil || got.PendingReason == "" || len(got.Items) != 1 || got.Items[0].URL != "" || got.Items[0].PendingReason == "" {
			t.Fatalf("selector=%s summary=%+v err=%v", selector, got, err)
		}
	}
}

func TestNativeHomepageForumLayoutsPreserveTitleLengthAndOrdering(t *testing.T) {
	provider := NativeHomepageForumProvider{Matching: nativeHomepageForumMatching(), Storage: nativeHomepageForumReaderFunc(func(_ context.Context, q repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
		return repository.NativeForumPublicList{Total: 1, Page: 1, Pages: 1, Size: q.Size, Posts: []repository.NativeForumPublicPost{{ID: 42, SiteID: 1000, ClassID: 7, Title: "[Actual title]", Date: "2026-11-16 01:02:03"}}}, nil
	})}
	for _, tc := range []struct {
		selector, label, detail string
		separate                bool
	}{{"0_8_1_0_0", "\uff3bActual title\uff3d", "", true}, {"0_8_1_5_0", "\uff3bActu", "", false}, {"0_8_1_6_0", "\uff3bActua", "", true}, {"0_8_1_0_3", "\uff3bActual title\uff3d", "11-16", true}, {"0_8_1_0_4", "\uff3bActual title\uff3d", "1.", true}} {
		got, err := provider.LoadForumSummary(context.Background(), nativeHomepageForumContext(), tc.selector)
		if err != nil || got.Items[0].Label != tc.label || got.Items[0].Detail != tc.detail || got.SeparateRows != tc.separate {
			t.Fatalf("selector=%s summary=%+v err=%v", tc.selector, got, err)
		}
	}
}

func TestNativeHomepageForumRejectsUnexpectedRowsAndErrors(t *testing.T) {
	for _, kind := range []string{"foreign-site", "ascending", "bad-date", "pinned-list", "read-error"} {
		t.Run(kind, func(t *testing.T) {
			provider := NativeHomepageForumProvider{Matching: nativeHomepageForumMatching(), Storage: nativeHomepageForumReaderFunc(func(_ context.Context, q repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
				list := repository.NativeForumPublicList{Total: 2, Page: 1, Pages: 1, Size: q.Size, Posts: []repository.NativeForumPublicPost{{ID: 42, SiteID: 1000, ClassID: 7, Title: "actual", Date: "2026-11-16 01:02:03"}, {ID: 40, SiteID: 1000, ClassID: 7, Title: "actual", Date: "2026-11-16 01:02:03"}}}
				switch kind {
				case "foreign-site":
					list.Posts[0].SiteID = 2000
				case "ascending":
					list.Posts[1].ID = 43
				case "bad-date":
					list.Posts[0].Date = "unknown"
				case "pinned-list":
					list.Pinned = list.Posts
				case "read-error":
					return list, errors.New("owned read failed")
				}
				return list, nil
			})}
			if _, err := provider.LoadForumSummary(context.Background(), nativeHomepageForumContext(), "0_8_1_20_2"); err == nil {
				t.Fatal("unconfirmed summary was accepted")
			}
		})
	}
}

func TestNativeHomepageForumDefinitionRendersEscapedAndPendingItems(t *testing.T) {
	for _, pending := range []bool{false, true} {
		summary := NativeHomepageForumSummary{Mode: 2, SeparateRows: true, Items: []frontend.HomepageItem{{Key: "42", Label: "<escaped>", Detail: "11-16", URL: frontend.BookViewPath + "?id=42&siteid=1000&classid=7"}}}
		if pending {
			summary = nativeHomepageForumPending("unproven selector")
		}
		definition, err := summary.Definition("forum1")
		if err != nil {
			t.Fatal(err)
		}
		view := frontend.HomepageView{PageContext: nativeHomepageForumContext(), Outcome: frontend.HomepageReady, Title: "actual homepage", Content: definition}
		var rendered bytes.Buffer
		if err := frontend.RenderHomepage(&rendered, view); err != nil {
			t.Fatal(err)
		}
		if pending && (strings.Contains(rendered.String(), `/bbs/view.html`) || !strings.Contains(rendered.String(), "unproven selector")) || !pending && (!strings.Contains(rendered.String(), "&lt;escaped&gt;") || strings.Contains(rendered.String(), "<escaped>")) {
			t.Fatal("summary activated pending links or rendered raw values")
		}
	}
	for _, key := range []string{"", "Forum", "1forum", "forum;", "forum}}"} {
		if _, err := (NativeHomepageForumSummary{}).Definition(key); err == nil {
			t.Fatalf("unsafe definition key %q accepted", key)
		}
	}
}
