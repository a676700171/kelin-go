package httpapp

import (
	"bytes"
	"context"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

func TestNativeForumPublicLatestRootBindsReplyCountToRowClassAndReturn(t *testing.T) {
	s, store := nativeForumTestService(t)
	fixture := s.Pages.Classes.(*nativePageFixture)
	fixture.envelope.site.MaxPerPageDefault = store.result.Size
	s.Authority = nativeForumTestAuthority(t, fixture)
	s.ReplyRoutesReady = func() bool { return true }
	store.result.Posts[0].ClassID = 9
	store.result.Posts[0].Replies = 13
	store.result.Page = 2
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&classid=0&action=new&page=2&getTotal=25&stype=7")
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || result.Status != http.StatusOK || len(result.View.Posts) != 1 {
		t.Fatalf("latest list status=%d, rows=%d, err=%v", result.Status, len(result.View.Posts), err)
	}
	row := result.View.Posts[0]
	if row.Title.URL != "" || row.Title.PendingReason == "" || row.Replies.Label != "13" || row.Replies.PendingReason != "" {
		t.Fatalf("title and replies did not use independent readiness: title=%+v replies=%+v", row.Title, row.Replies)
	}
	target, err := url.Parse(row.Replies.URL)
	if err != nil || target.Path != frontend.BookRepliesPath || target.Host != "" || target.Scheme != "" {
		t.Fatalf("reply target = %v, %v", target, err)
	}
	q := target.Query()
	if q.Get("action") != "class" || q.Get("siteid") != "1000" || q.Get("classid") != "9" || q.Get("id") != "7" || q.Get("getTotal") != "13" || q.Get("lpage") != "2" || result.View.SID == "" || q.Get("sid") != result.View.SID {
		t.Fatalf("reply target lost actual record, reply count, list page, or display identity: %v", q)
	}
	if q.Has("return") || q.Has("stype") {
		t.Fatalf("reply target invented latest-list return or subtype: %v", q)
	}
	next, err := http.NewRequest(http.MethodGet, row.Replies.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolved := nativeMemberResolvedPage{envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000}}}
	back, err := nativeForumDetailBack(next, resolved, 9, 2)
	if err != nil || back != (NativeForumReturnContext{SiteID: 1000, ClassID: 9, Page: 2, Action: "class"}) {
		t.Fatalf("reply actual-column fallback = %+v, %v", back, err)
	}
	var body bytes.Buffer
	if err := frontend.RenderBookList(&body, result.View); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `<a href="`+html.EscapeString(row.Replies.URL)+`" data-link-key="replies-7">13</a>`) {
		t.Fatal("reply count did not render as the actual replies anchor")
	}
	for _, source := range []struct {
		name string
		back NativeForumReturnContext
	}{
		{name: "latest", back: NativeForumReturnContext{SiteID: 1000, ClassID: 0, Page: 4, TotalHint: 55, Action: "new", SubType: "7", SID: result.View.SID}},
		{name: "search", back: NativeForumReturnContext{SiteID: 1000, ClassID: 3, Page: 5, TotalHint: 25, Action: "search", SearchType: "title", SearchKey: "Book_View.aspx & ? = + % _", SID: result.View.SID}},
	} {
		t.Run(source.name, func(t *testing.T) {
			var view frontend.BookListPost
			if err := nativeForumBindReplyTarget(store.result.Posts[0], source.back, &view); err != nil {
				t.Fatal(err)
			}
			request, err := http.NewRequest(http.MethodGet, view.Replies.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			query := request.URL.Query()
			if request.URL.Path != frontend.BookRepliesPath || query.Get("action") != "class" || query.Get("siteid") != "1000" || query.Get("id") != "7" || query.Get("getTotal") != "13" || query.Get("sid") != result.View.SID || query.Has("return") || query.Has("stype") || query.Has("type") || query.Has("key") {
				t.Fatalf("reply entry carries wrong row or source-list state: %v", query)
			}
			class, err := strconv.ParseInt(query.Get("classid"), 10, 64)
			if err != nil || class != store.result.Posts[0].ClassID {
				t.Fatalf("reply entry lost actual column: %d, %v", class, err)
			}
			page, err := strconv.ParseInt(query.Get("lpage"), 10, 64)
			if err != nil || page != source.back.Page {
				t.Fatalf("reply entry lost list page: %d, %v", page, err)
			}
			// Reply identify delegates this exact no-return branch to the shared
			// helper; it must return the actual column, not the source query.
			returned, err := nativeForumDetailBack(request, resolved, class, page)
			if err != nil || returned != (NativeForumReturnContext{SiteID: 1000, ClassID: class, Page: page, Action: "class"}) {
				t.Fatalf("reply fallback changed original actual-column return: %+v, %v", returned, err)
			}
		})
	}
}

func TestNativeForumPublicReplyCountLinksRespectRegistrationOnOrdinaryRows(t *testing.T) {
	s, store := nativeForumTestService(t)
	fixture := s.Pages.Classes.(*nativePageFixture)
	fixture.class = &auth.ClassInfo{UserID: 1000, ClassID: 9, Name: "actual forum", TypePath: "bbs/index.aspx", IsModel: 10}
	s.Authority = nativeForumTestAuthority(t, fixture)
	s.DetailEnabled = true
	store.result.Posts[0].ClassID = 9
	pin := store.result.Posts[0]
	pin.ID, pin.Replies, pin.Top = 8, 0, 1
	store.result.Pinned = []repository.NativeForumPublicPost{pin}
	replies := &NativeForumReplyService{}
	for _, tc := range []struct {
		name  string
		probe bool
		ready bool
	}{
		{name: "unbound"},
		{name: "not-registered", probe: true},
		{name: "registered", probe: true, ready: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := s
			replies.RoutesInstalled = tc.ready
			if tc.probe {
				service.ReplyRoutesReady = func() bool { return replies.RoutesInstalled }
			}
			r, _ := nativePageRequest(t, frontend.BookListPath, false, "&classid=9&action=class")
			result, err := service.LoadBookListPage(context.Background(), r)
			if err != nil || result.Status != http.StatusOK || len(result.View.Pinned) != 1 || len(result.View.Posts) != 1 {
				t.Fatalf("ordinary list status=%d, pinned=%d, rows=%d, err=%v", result.Status, len(result.View.Pinned), len(result.View.Posts), err)
			}
			for _, row := range []struct {
				post        frontend.BookListPost
				id, replies string
			}{
				{result.View.Pinned[0], "8", "0"},
				{result.View.Posts[0], "7", "1"},
			} {
				if row.post.Title.URL == "" || row.post.Title.PendingReason != "" || row.post.Replies.Label != row.replies {
					t.Fatalf("detail title or reply count changed: %+v", row.post)
				}
				link := row.post.Replies
				if !tc.ready {
					if link.URL != "" || link.PendingReason == "" {
						t.Fatalf("uninstalled route became clickable: %+v", link)
					}
					continue
				}
				u, err := url.Parse(link.URL)
				if err != nil || u.Path != frontend.BookRepliesPath || u.Query().Get("id") != row.id || u.Query().Get("classid") != "9" || u.Query().Get("getTotal") != row.replies || u.Query().Has("return") || u.Query().Has("stype") || link.PendingReason != "" {
					t.Fatalf("registered route not bound for row %s: %+v, %v", row.id, link, err)
				}
			}
		})
	}
}
