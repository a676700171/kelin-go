package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

type nativeDetailTestStore struct {
	post          *repository.NativeForumPostSnapshot
	recorded      repository.NativeForumPostSnapshot
	replies       []repository.NativeForumDetailReply
	reads, writes int
	queries       []repository.NativeForumReplyQuery
	update        repository.NativeForumViewAuthorization
	failWrite     bool
}

func (s *nativeDetailTestStore) ReadPost(_ context.Context, q repository.NativeForumPostQuery) (*repository.NativeForumPostSnapshot, error) {
	s.reads++
	if q.SiteID != 1000 || q.PostID != 7 || q.ClassID != 0 {
		return nil, errors.New("wrong detail scope")
	}
	return s.post, nil
}
func (s *nativeDetailTestStore) ReadReplies(_ context.Context, q repository.NativeForumReplyQuery) (repository.NativeForumReplies, error) {
	s.queries = append(s.queries, q)
	if q.Pinned {
		return repository.NativeForumReplies{}, nil
	}
	replies := s.replies
	if replies == nil {
		replies = []repository.NativeForumDetailReply{nativeDetailTestReply()}
	}
	return repository.NativeForumReplies{Total: 8, Page: 1, Size: 5, Pages: 2, Replies: replies}, nil
}

func nativeDetailTestReply() repository.NativeForumDetailReply {
	return repository.NativeForumDetailReply{ID: 21, SiteID: 1000, PostID: 7, AuthorID: sql.NullInt64{Int64: 1001, Valid: true}, Content: sql.NullString{String: "actual reply", Valid: true}, Nickname: sql.NullString{String: "actual author", Valid: true}, Date: sql.NullString{String: "2026-11-16 01:00:00", Valid: true}}
}

func (s *nativeDetailTestStore) RecordView(_ context.Context, a repository.NativeForumViewAuthorization, p repository.NativeForumPostSnapshot) (repository.NativeForumViewResult, error) {
	s.writes++
	s.update = a
	s.recorded = p
	if s.failWrite {
		return repository.NativeForumViewResult{RetryForbidden: true, Receipt: repository.NativeMemberCommonEffectsReceipt{Attempted: true}}, errors.New("uncertain write")
	}
	if a.Increment {
		p.Post.Views.Int64++
	}
	return repository.NativeForumViewResult{Post: p, Receipt: repository.NativeMemberCommonEffectsReceipt{Attempted: a.Increment, Confirmed: true}}, nil
}

type nativeDetailTestContent struct {
	calls int
	fail  bool
}

type nativeDetailTestAction struct {
	state repository.NativeForumDetailActionState
}

func (s nativeDetailTestAction) ReadActionState(_ context.Context, site, user int64) (repository.NativeForumDetailActionState, error) {
	if site != s.state.SiteID || user != s.state.UserID {
		return repository.NativeForumDetailActionState{}, errors.New("action identity mismatch")
	}
	return s.state, nil
}

func (s *nativeDetailTestContent) Produce(_ context.Context, in NativeForumDetailContentInput) (NativeForumDetailContentResult, error) {
	s.calls++
	if s.fail {
		return NativeForumDetailContentResult{}, ErrNativeForumPublicPending
	}
	return NativeForumDetailContentResult{Body: frontend.BookViewContent{HTML: in.Content.String()}, Page: in.Page, Pages: 3}, nil
}

func nativeDetailTestService(t *testing.T) (NativeForumDetailService, *nativeDetailTestStore, *nativeDetailTestContent) {
	t.Helper()
	public, _ := nativeForumTestService(t)
	fixture := public.Pages.Classes.(*nativePageFixture)
	fixture.class = &auth.ClassInfo{UserID: 1000, ClassID: 9, Name: "actual forum", TypePath: "bbs/index.aspx", SubMoney: "0"}
	authority, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "detail-license.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	now := fixture.envelope.clock
	_, code, err := authority.Issue(licensing.IssueInput{Domain: "example.test", SiteID: 1000, Version: "1", Features: []string{"bbs"}, ExpiresAt: now.Add(time.Hour).Unix(), RequestID: strings.Repeat("a", 32)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := authority.Activate(code, "example.test", 1000, now); err != nil {
		t.Fatal(err)
	}
	public.Authority = authority
	store := &nativeDetailTestStore{post: &repository.NativeForumPostSnapshot{Post: repository.NativeForumDetailPost{ID: 7, SiteID: 1000, ClassID: 9, Title: sql.NullString{String: "actual title", Valid: true}, Content: sql.NullString{String: "<p>actual body</p>", Valid: true}, AuthorID: sql.NullString{String: "1001", Valid: true}, Date: sql.NullString{String: "2026-11-16 00:00:00", Valid: true}, Views: sql.NullInt64{Int64: 2, Valid: true}, Replies: sql.NullInt64{Int64: 8, Valid: true}}}}
	content := &nativeDetailTestContent{}
	return NativeForumDetailService{Public: public, Storage: store, Content: content, ReplyOrderConfirmed: true}, store, content
}

func TestNativeForumDetailServiceReadyAndRealReplyOrder(t *testing.T) {
	s, store, content := nativeDetailTestService(t)
	r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7&lpage=2")
	result, err := s.LoadBookViewPage(context.Background(), r)
	if err != nil || result.Status != 200 || result.View.Outcome != frontend.BookViewReady || result.View.Views != "3" || store.writes != 1 || content.calls != 2 {
		t.Fatalf("result=%+v reads=%d writes=%d err=%v", result, store.reads, store.writes, err)
	}
	if !store.update.ResponsePreflightConfirmed || !store.update.AdmissionConfirmed || !store.update.Increment || store.update.DeltaText != "1" {
		t.Fatal("counter missing complete authorization", store.update)
	}
	if len(store.queries) != 2 || !store.queries[0].Pinned || store.queries[0].Descending || store.queries[1].Pinned || !store.queries[1].Descending {
		t.Fatal("top/normal source ordering changed", store.queries)
	}
	if len(result.View.Replies) != 1 || result.View.Replies[0].Floor != "8" || result.View.Replies[0].Content.HTML != "actual reply" {
		t.Fatal("latest reply lost true floor/content")
	}
	for _, link := range result.View.ReturnLinks {
		target, err := url.Parse(link.URL)
		if err != nil || target.Query().Has("sid") {
			t.Fatal("return leaked SID")
		}
	}
}

func TestNativeForumDetailServiceProtectedBranchesDoNotReadContentOrWrite(t *testing.T) {
	for _, test := range []struct {
		name                  string
		check, lock, viewType int64
		outcome               frontend.BookViewOutcome
	}{{"review", 1, 0, 0, frontend.BookViewDenied}, {"recycle", 2, 0, 0, frontend.BookViewDenied}, {"lock", 0, 1, 6, frontend.BookViewLocked}, {"paid", 0, 0, 6, frontend.BookViewPending}, {"reply", 0, 0, 3, frontend.BookViewPending}, {"login", 0, 0, 1, frontend.BookViewDenied}} {
		t.Run(test.name, func(t *testing.T) {
			s, store, content := nativeDetailTestService(t)
			store.post.Post.Check.Int64, store.post.Post.Lock.Int64, store.post.Post.ViewType.Int64 = test.check, test.lock, test.viewType
			r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7")
			result, err := s.LoadBookViewPage(context.Background(), r)
			if err != nil || result.View.Outcome != test.outcome || result.View.Body != nil || result.View.Author != nil || len(result.View.Replies) != 0 || content.calls != 0 || store.writes != 0 {
				t.Fatalf("outcome=%s writes=%d content=%d err=%v", result.View.Outcome, store.writes, content.calls, err)
			}
		})
	}
}

func TestNativeForumDetailServiceMigrationAndChargePendingBeforeWrites(t *testing.T) {
	for _, mode := range []string{"charge", "state", "content"} {
		t.Run(mode, func(t *testing.T) {
			s, store, content := nativeDetailTestService(t)
			query := "&classid=9&id=7"
			switch mode {
			case "charge":
				s.Public.Pages.Classes.(*nativePageFixture).class.SubMoney = "00"
			case "state":
				query += "&state=1"
			case "content":
				content.fail = true
			}
			r, _ := nativePageRequest(t, frontend.BookViewPath, false, query)
			result, err := s.LoadBookViewPage(context.Background(), r)
			if err != nil || result.Status != 503 || result.View.Outcome != frontend.BookViewPending || result.View.Body != nil || store.writes != 0 {
				t.Fatalf("result=%+v writes=%d err=%v", result, store.writes, err)
			}
		})
	}
}

func TestNativeForumDetailServiceMovedPostPreservesOriginalQuery(t *testing.T) {
	s, store, content := nativeDetailTestService(t)
	store.post.Post.ClassID = 10
	back := NativeForumReturnContext{SiteID: 1000, ClassID: 0, Page: 3, TotalHint: 20, Action: "search", SearchType: "title", SearchKey: "\u4e2d\u6587 &+=#"}
	backURL, _ := back.URL()
	r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7&return="+url.QueryEscape(backURL))
	result, err := s.LoadBookViewPage(context.Background(), r)
	u, parseErr := url.Parse(result.RedirectURL)
	if err != nil || parseErr != nil || result.Status != 302 || u.Query().Get("classid") != "10" || u.Query().Get("return") != backURL || content.calls != 0 || store.writes != 0 {
		t.Fatalf("redirect=%s err=%v", result.RedirectURL, err)
	}
}

func TestNativeForumDetailServiceCounterFailureNeverRendersOrRetries(t *testing.T) {
	s, store, _ := nativeDetailTestService(t)
	store.failWrite = true
	r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7&vpage=2")
	result, err := s.LoadBookViewPage(context.Background(), r)
	var failure *NativeForumDetailError
	if !errors.As(err, &failure) || !failure.RetryForbidden || result.View.Outcome != "" || len(result.SetCookies) != 0 || store.writes != 1 || store.update.Increment {
		t.Fatalf("result=%+v writes=%d err=%v", result, store.writes, err)
	}
}

func TestNativeForumPublicActivatesOnlyConfirmedNativeDetail(t *testing.T) {
	s, store := nativeForumTestService(t)
	s.DetailEnabled = true
	store.result.Posts[0].ClassID = 9
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&action=search&type=title&key=literal")
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	link, err := url.Parse(result.View.Posts[0].Title.URL)
	if err != nil || link.Path != frontend.BookViewPath || link.Query().Get("classid") != "9" || result.View.Posts[0].Title.PendingReason != "" {
		t.Fatal("real native detail link absent")
	}
	back, err := ParseNativeForumReturnContext(link.Query().Get("return"), 1000)
	if err != nil || back.SearchKey != "literal" || back.ClassID != 0 || back.SID != "" {
		t.Fatal("original search context was lost")
	}
}

func TestNativeForumDetailConfirmedCounterThenVisitFailureForbidsRetry(t *testing.T) {
	s, store, _ := nativeDetailTestService(t)
	s.Public.Visits = nativeVisitTestExecutor(t, nil, func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
		return NativeMemberVisitResult{}, errors.New("first visit operation unavailable")
	})
	r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7")
	result, err := s.LoadBookViewPage(context.Background(), r)
	var failure *NativeForumDetailError
	if !errors.As(err, &failure) || !failure.RetryForbidden || failure.View == nil || !failure.View.Receipt.Attempted || !failure.View.Receipt.Confirmed || result.View.Outcome != "" || len(result.SetCookies) != 0 || store.writes != 1 {
		t.Fatalf("confirmed counter lost its no-retry receipt: %+v %v", failure, err)
	}
}

func TestNativeForumDetailGlobalRecycleManagerRequiresPasswordProvider(t *testing.T) {
	s, store, content := nativeDetailTestService(t)
	fixture := s.Public.Pages.Profiles.(*nativePageFixture)
	fixture.envelope.member.ManagerLevel, fixture.profile.ManagerLevel = legacy.TextFromString("03"), "03"
	store.post.Post.Check.Int64 = 2
	r, _ := nativePageRequest(t, frontend.BookViewPath, true, "&classid=9&id=7")
	result, err := s.LoadBookViewPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.BookViewPending || result.View.Body != nil || result.View.Author != nil || len(result.View.Replies) != 0 || content.calls != 0 || store.writes != 0 {
		t.Fatalf("global role bypassed administrator password provider: %+v %v", result, err)
	}
}

func TestNativeForumDetailInvalidActualClassIsNotAReadyBody(t *testing.T) {
	s, store, content := nativeDetailTestService(t)
	store.post.Post.ClassID = 0
	r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&id=7")
	result, err := s.LoadBookViewPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.BookViewPending || result.View.Body != nil || content.calls != 0 || store.writes != 0 {
		t.Fatalf("invalid actual class leaked a body or panicked: %+v %v", result, err)
	}
}

func TestNativeHomepageForumSummaryIsBoundIntoRealDefinition(t *testing.T) {
	public, store := nativeForumTestService(t)
	store.result.Size = 2
	store.result.Posts[0].ClassID = 9
	s := NativeHomepageService{HTTPStart: "/", ForumEnabled: true, ForumSummary: &NativeHomepageForumProvider{Storage: store, Matching: public.Pages.Matching}}
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0", SiteName: "actual site", Lang: "0"}}
	content, err := s.content(page, auth.ClassInfo{Name: "actual site", Introduce: "<p>before</p>[bbs=0_2_1_20_2]<p>after</p>"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.queries) != 1 || len(content.Lists["forum0"]) != 1 || !strings.Contains(content.Template, ".Lists.forum0") || strings.Contains(content.Template, "kl-native-forum-") {
		t.Fatal("forum summary did not bind its real list and preserved position")
	}
	if err := frontend.ValidateHomepageView(frontend.HomepageView{PageContext: page.context, Outcome: frontend.HomepageReady, Title: "actual site", Content: content}); err != nil {
		t.Fatal(err)
	}
}

func TestNativeForumDetailMemberActionDateIsReadBeforeWrites(t *testing.T) {
	for _, sameDay := range []bool{false, true} {
		t.Run(strconv.FormatBool(sameDay), func(t *testing.T) {
			s, store, content := nativeDetailTestService(t)
			fixture := s.Public.Pages.Profiles.(*nativePageFixture)
			at := fixture.envelope.clock.AddDate(0, 0, -1)
			if sameDay {
				at = fixture.envelope.clock
			}
			s.Actions = nativeDetailTestAction{state: repository.NativeForumDetailActionState{SiteID: 1000, UserID: 1001, ActionTime: at, ActionState: "1"}}
			r, _ := nativePageRequest(t, frontend.BookViewPath, true, "&classid=9&id=7")
			result, err := s.LoadBookViewPage(context.Background(), r)
			if err != nil {
				t.Fatal(err)
			}
			if sameDay {
				if result.View.Outcome != frontend.BookViewPending || result.View.Body != nil || store.writes != 0 || content.calls != 0 {
					t.Fatal("same-day progress or content was partially activated")
				}
			} else if result.View.Outcome != frontend.BookViewReady || store.writes != 1 {
				t.Fatal("real old-day no-op did not preserve the source branch")
			}
		})
	}
}

func TestNativeForumDetailMetadataRetainsPairedZeroAndGiftRules(t *testing.T) {
	post := repository.NativeForumDetailPost{Bounty: sql.NullInt64{Int64: 5, Valid: true}, Gift: sql.NullInt64{Int64: 10, Valid: true}, FreeRule: sql.NullString{String: "1_2", Valid: true}}
	fields := nativeForumDetailMetadata(post)
	want := []string{"bounty=5", "bounty-paid=0", "gift=10", "gift-sent=10", "gift-left=0", "gift-rule=\u6bcf\u4eba\u6bcf\u65e5\u4e00\u6b21\u6d3e\u793c:2"}
	if len(fields) != len(want) {
		t.Fatalf("paired metadata missing: %+v", fields)
	}
	for i, field := range fields {
		if field.Key+"="+field.Text != want[i] {
			t.Fatalf("metadata order/value %d: %+v", i, field)
		}
	}
	post.FreeRule.String = "1|3_2|4"
	fields = nativeForumDetailMetadata(post)
	if len(fields) != 7 || fields[5].Text != "\u697c\u5c42:1 \u6d3e\u793c:2" || fields[6].Text != "\u697c\u5c42:3 \u6d3e\u793c:4" {
		t.Fatalf("floor gift rules not preserved: %+v", fields)
	}
	post.FreeRule.String = "1|3_2"
	fields = nativeForumDetailMetadata(post)
	if fields[len(fields)-1].Key != "gift-rule-pending" {
		t.Fatal("invalid gift rule became fabricated display")
	}
}

func TestNativeForumDetailDisplayCountersAndMissingProvidersAreExplicit(t *testing.T) {
	s, store, _ := nativeDetailTestService(t)
	store.post.Post.Support.Int64, store.post.Post.Oppose.Int64 = 4, 0
	r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7")
	result, err := s.LoadBookViewPage(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	view := result.View
	if view.Actions[0].Label != "\u9001\u82b1(4)" || view.Actions[1].Label != "\u6254\u86cb(0)" || view.Actions[0].URL != "" || view.Actions[1].PendingReason == "" {
		t.Fatal("reaction counters missing or unimplemented reaction activated")
	}
	for _, fragment := range []*frontend.BookListFragment{view.TopAd, view.BottomAd, view.FooterNote} {
		if fragment == nil || fragment.Values["message"] == "" {
			t.Fatal("missing provider silently rendered as original empty configuration")
		}
	}
	if view.DownNavigation != nil || len(view.ReturnLinks) == 0 || !strings.Contains(view.FooterNote.Values["message"], "\u5e95\u90e8\u5bfc\u822a") {
		t.Fatal("missing custom down navigation suppressed the real query return")
	}
	for _, key := range []string{"avatar-pending", "color-pending", "icons-pending"} {
		found := false
		for _, field := range view.Author.Fields {
			found = found || field.Key == key && field.Text != ""
		}
		if !found {
			t.Fatalf("author display capability %s silently omitted", key)
		}
	}
	if err := frontend.ValidateBookViewView(view); err != nil {
		t.Fatal(err)
	}
}

func TestNativeForumDetailMemberContentPagingKeepsVerifiedSIDOutsideReturn(t *testing.T) {
	s, _, _ := nativeDetailTestService(t)
	fixture := s.Public.Pages.Profiles.(*nativePageFixture)
	s.Actions = nativeDetailTestAction{state: repository.NativeForumDetailActionState{SiteID: 1000, UserID: 1001, ActionTime: fixture.envelope.clock.AddDate(0, 0, -1), ActionState: "0"}}
	r, _ := nativePageRequest(t, frontend.BookViewPath, true, "&classid=9&id=7")
	result, err := s.LoadBookViewPage(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if result.View.SID == "" || len(result.View.BodyLinks) == 0 {
		t.Fatal("member content page lacks verified navigation")
	}
	for _, link := range result.View.BodyLinks {
		if link.Key != "content-next" && link.Key != "content-prev" {
			continue
		}
		u, err := url.Parse(link.URL)
		if err != nil || u.Query().Get("sid") != result.View.SID {
			t.Fatal("content paging lost canonical SID or leaked it into public return")
		}
		back, err := url.Parse(u.Query().Get("return"))
		if err != nil || back.Query().Has("sid") {
			t.Fatal("content paging leaked canonical SID into public return")
		}
	}
}

func TestNativeForumDetailAuthorIdentityConfigIsExplicitPendingNotDisplayText(t *testing.T) {
	for _, packed := range []string{"NetImages/vip4.gif#ff4500_100_100", "<img src=\"NetImages/vip4.gif\">#ff4500_100_100"} {
		t.Run(packed, func(t *testing.T) {
			s, store, _ := nativeDetailTestService(t)
			profile := &s.Public.Pages.Profiles.(*nativePageFixture).profile
			profile.IDName, profile.City, profile.Remark = packed, "actual city", "actual signature"
			r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7")
			result, err := s.LoadBookViewPage(context.Background(), r)
			if err != nil || result.View.Author == nil || result.View.Outcome != frontend.BookViewReady || store.writes != 1 {
				t.Fatalf("author presentation=%+v err=%v", result, err)
			}
			author := result.View.Author
			if author.ID != "1001" || author.Nickname != profile.Nickname || author.Signature != "actual signature" || author.Color != "" || len(author.Icons) != 0 {
				t.Fatalf("unbound nickname provider guessed typed presentation: %+v", author)
			}
			identity, city := false, false
			for _, field := range author.Fields {
				if field.Key == "identity" {
					identity = field.Text == "\u8eab\u4efd\u56fe\u6807\u8f6c\u6362\u5c1a\u672a\u63a5\u5165"
				}
				city = city || field.Key == "city" && field.Text == "actual city"
				for _, raw := range []string{packed, "vip4.gif", "ff4500", "_100_100"} {
					if strings.Contains(field.Text, raw) {
						t.Fatalf("raw IDName escaped into display Text: %+v", field)
					}
				}
			}
			if !identity || !city {
				t.Fatal("identity pending or unrelated author field was lost")
			}
			var body strings.Builder
			if err := frontend.RenderBookView(&body, result.View); err != nil {
				t.Fatal(err)
			}
			for _, raw := range []string{packed, "vip4.gif", "ff4500", "_100_100"} {
				if strings.Contains(body.String(), raw) {
					t.Fatalf("raw IDName escaped into HTML: %q", raw)
				}
			}
			if profile.IDName != packed {
				t.Fatal("display cleanup changed the profile's stored configuration")
			}
		})
	}
}

func TestNativeForumDetailDisplayDatesKeepRawSnapshotAndViewAuthorization(t *testing.T) {
	for _, page := range []string{"1", "2"} {
		t.Run("content-page="+page, func(t *testing.T) {
			s, store, _ := nativeDetailTestService(t)
			store.post.Post.Date = sql.NullString{String: "2026-11-16 00:00:00.987654", Valid: true}
			reply := nativeDetailTestReply()
			reply.Date = sql.NullString{String: "2026-11-16 01:00:00.123456", Valid: true}
			store.replies = []repository.NativeForumDetailReply{reply}
			before := store.post.Post
			r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7&vpage="+page)
			result, err := s.LoadBookViewPage(context.Background(), r)
			if err != nil || result.View.Outcome != frontend.BookViewReady || result.View.Date != "2026-11-16 00:00:00" || len(result.View.Replies) != 1 || result.View.Replies[0].Date != "2026-11-16 01:00:00" {
				t.Fatalf("display dates=%+v err=%v", result, err)
			}
			if store.post.Post != before || store.recorded.Post != before || store.replies[0] != reply {
				t.Fatal("presentation changed the raw snapshot/row supplied to storage or counter CAS")
			}
			if store.writes != 1 || store.update.SiteID != 1000 || store.update.ClassID != 9 || store.update.PostID != 7 || !store.update.AdmissionConfirmed || !store.update.ResponsePreflightConfirmed || store.update.Increment != (page == "1") || store.update.DeltaText != "1" {
				t.Fatalf("display date changed view authorization: %+v", store.update)
			}
			if len(store.queries) != 2 || !store.queries[0].Pinned || store.queries[0].Descending || store.queries[1].Pinned || !store.queries[1].Descending || result.View.Replies[0].ID != "21" || result.View.Replies[0].Floor != "8" {
				t.Fatal("display date changed raw reply ordering/floor")
			}
			var body strings.Builder
			if err := frontend.RenderBookView(&body, result.View); err != nil {
				t.Fatal(err)
			}
			for _, raw := range []string{before.Date.String, reply.Date.String, ".987654", ".123456"} {
				if strings.Contains(body.String(), raw) {
					t.Fatalf("raw microseconds escaped into HTML: %q", raw)
				}
			}
		})
	}
}

func TestNativeForumDetailInvalidDisplayDateStopsBeforeContentAndCounter(t *testing.T) {
	for _, date := range []sql.NullString{{}, {String: "2026-02-30 00:00:00", Valid: true}, {String: "2026-11-16 00:00:00.00000", Valid: true}, {String: "2026-11-16 00:00:00", Valid: false}} {
		t.Run(date.String+"/valid="+strconv.FormatBool(date.Valid), func(t *testing.T) {
			s, store, content := nativeDetailTestService(t)
			store.post.Post.Date = date
			before := store.post.Post
			r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7")
			result, err := s.LoadBookViewPage(context.Background(), r)
			var failure *NativeForumDetailError
			if !errors.Is(err, ErrNativeForumPublicPending) || !errors.As(err, &failure) || failure.Stage != "detail display date" || result.View.Outcome != "" || len(result.SetCookies) != 0 || result.RedirectURL != "" || store.writes != 0 || content.calls != 0 || store.post.Post != before {
				t.Fatalf("invalid display date partially escaped: %+v err=%v", result, err)
			}
		})
	}
}

func TestNativeForumDetailInvalidReplyDateClearsEarlierDisplayRows(t *testing.T) {
	s, store, content := nativeDetailTestService(t)
	first, invalid := nativeDetailTestReply(), nativeDetailTestReply()
	first.ID = 22
	invalid.Date = sql.NullString{String: "<invalid-date>", Valid: true}
	store.replies = []repository.NativeForumDetailReply{first, invalid}
	before := store.post.Post
	r, _ := nativePageRequest(t, frontend.BookViewPath, false, "&classid=9&id=7")
	result, err := s.LoadBookViewPage(context.Background(), r)
	if err != nil || result.View.Outcome != frontend.BookViewReady || result.View.ReplyState != frontend.BookViewRepliesPending || len(result.View.Replies) != 0 || result.View.ReplyMessage != "\u56de\u590d\u65e5\u671f\u4e0d\u53ef\u786e\u8ba4\uff0c\u6682\u4e0d\u5c55\u793a\u56de\u590d" || content.calls != 2 {
		t.Fatalf("invalid later date kept partial rows: %+v err=%v", result, err)
	}
	if store.post.Post != before || store.recorded.Post != before || store.replies[0] != first || store.replies[1] != invalid || store.writes != 1 || !store.update.Increment || !store.update.ResponsePreflightConfirmed || !store.update.AdmissionConfirmed || store.update.DeltaText != "1" {
		t.Fatal("reply display failure changed raw rows or page-view authorization")
	}
	var body strings.Builder
	if err := frontend.RenderBookView(&body, result.View); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), "invalid-date") || strings.Contains(body.String(), "actual reply") {
		t.Fatal("invalid reply date or earlier private row escaped into HTML")
	}
}
