package httpapp

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"kelin-go/internal/repository"
)

// Existing layout fixtures now provide the same explicit base-title capability.
func (f nativeHomepageForumReaderFunc) Titles(ctx context.Context, q repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error) {
	list, err := f(ctx, repository.NativeForumPublicQuery{SiteID: q.SiteID, ClassID: q.ClassID, Page: 1, Size: q.Count, Search: true})
	return list.Posts, err
}

type nativeHomepageExactTitleReader struct {
	t    *testing.T
	read func(context.Context, repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error)
}

func (r nativeHomepageExactTitleReader) Query(context.Context, repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
	r.t.Fatal("base-table title selector used the site-wide/search query")
	return repository.NativeForumPublicList{}, errors.New("wrong query")
}

func (r nativeHomepageExactTitleReader) Titles(ctx context.Context, q repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error) {
	return r.read(ctx, q)
}

func TestNativeHomepageOriginalSoftwareAndTrollTabsUseExactTitleReader(t *testing.T) {
	for _, tc := range []struct {
		selector, sort string
		class          int64
	}{
		{"874_10_20_20_0", "20", 874},
		{"873_10_5_15_0", "5", 873},
	} {
		t.Run(tc.selector, func(t *testing.T) {
			calls := 0
			provider := NativeHomepageForumProvider{Matching: nativeHomepageForumMatching(), Storage: nativeHomepageExactTitleReader{t: t, read: func(_ context.Context, q repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error) {
				calls++
				if q.SiteID != 1000 || q.ClassID != tc.class || q.Count != 10 || q.Sort != tc.sort {
					t.Fatalf("wrong title selector: %+v", q)
				}
				return []repository.NativeForumPublicPost{{ID: 9, SiteID: 1000, ClassID: tc.class, Title: "real stored title"}, {ID: 12, SiteID: 1000, ClassID: tc.class, Title: "another title"}}, nil
			}}}
			page := nativeHomepageForumContext()
			out, err := provider.LoadForumSummary(context.Background(), page, tc.selector)
			if err != nil || calls != 1 || out.PendingReason != "" || len(out.Items) != 2 || out.Items[0].Key != "9" || out.Items[1].Key != "12" {
				t.Fatalf("out=%+v calls=%d err=%v", out, calls, err)
			}
			for _, item := range out.Items {
				u, parseErr := url.Parse(item.URL)
				if parseErr != nil || u.Query().Get("sid") != page.SID || u.Query().Get("classid") != tc.selector[:3] || u.Query().Get("id") != item.Key {
					t.Fatalf("wrong native target: %+v", item)
				}
			}
		})
	}
}

func TestNativeHomepageBaseTitlesRejectForeignDuplicateOrReadFailure(t *testing.T) {
	for _, kind := range []string{"foreign-site", "foreign-class", "duplicate", "read-error"} {
		t.Run(kind, func(t *testing.T) {
			provider := NativeHomepageForumProvider{Matching: nativeHomepageForumMatching(), Storage: nativeHomepageExactTitleReader{t: t, read: func(context.Context, repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error) {
				posts := []repository.NativeForumPublicPost{{ID: 9, SiteID: 1000, ClassID: 874, Title: "real title"}, {ID: 12, SiteID: 1000, ClassID: 874, Title: "second title"}}
				switch kind {
				case "foreign-site":
					posts[0].SiteID = 999
				case "foreign-class":
					posts[0].ClassID = 873
				case "duplicate":
					posts[1].ID = posts[0].ID
				case "read-error":
					return nil, errors.New("actual reader failed")
				}
				return posts, nil
			}}}
			if _, err := provider.LoadForumSummary(context.Background(), nativeHomepageForumContext(), "874_10_20_20_0"); err == nil {
				t.Fatal("unconfirmed base-table title output accepted")
			}
		})
	}
}
