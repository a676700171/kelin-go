package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

type nativeForumTestStore struct {
	queries      []repository.NativeForumPublicQuery
	result       repository.NativeForumPublicList
	countUpdates int
	fail         bool
}

func (s *nativeForumTestStore) Query(_ context.Context, q repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
	s.queries = append(s.queries, q)
	if s.fail {
		return repository.NativeForumPublicList{}, errors.New("controlled query failure")
	}
	return s.result, nil
}
func (s *nativeForumTestStore) UpdateAuthorCount(context.Context, int64, int64, int64) (NativeMemberCommonReceipt, error) {
	s.countUpdates++
	return NativeMemberCommonReceipt{Stage: "forum-author-count", Attempted: true, Confirmed: true, Affected: 1}, nil
}
func nativeForumTestService(t *testing.T) (NativeForumPublicService, *nativeForumTestStore) {
	t.Helper()
	pages, _, sessions, _ := nativePageTestSource(t)
	store := &nativeForumTestStore{result: repository.NativeForumPublicList{Total: 25, Page: 1, Pages: 3, Size: 10, Posts: []repository.NativeForumPublicPost{{ID: 7, SiteID: 1000, Title: "actual row", Author: "actual author", AuthorID: "1001", Date: "2026-11-15 11:00:00", Views: 2, Replies: 1}}}}
	return NativeForumPublicService{Pages: pages, Sessions: sessions, Storage: store, Visits: nativeVisitTestExecutor(t, nil, nil)}, store
}

func nativeForumTestAuthority(t *testing.T, fixture *nativePageFixture) *licensing.Authority {
	t.Helper()
	authority, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "owned-fixture.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	now := fixture.envelope.clock
	_, code, err := authority.Issue(licensing.IssueInput{Domain: "example.test", SiteID: 1000, Version: "1", Features: []string{"bbs"}, ExpiresAt: now.Add(time.Hour).Unix(), RequestID: strings.Repeat("b", 32)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := authority.Activate(code, "example.test", 1000, now); err != nil {
		t.Fatal(err)
	}
	return authority
}
func TestNativeForumPublicSearchFormHasNoInventedVisit(t *testing.T) {
	s, store := nativeForumTestService(t)
	calls := 0
	s.Visits = nativeVisitTestExecutor(t, func(NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error) {
		calls++
		return nativeVisitConfirmed("daily"), nil
	}, nil)
	r, _ := nativePageRequest(t, frontend.SearchPath, false, "")
	result, err := s.LoadSearchPage(context.Background(), r)
	if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.SearchForm || len(store.queries) != 0 || calls != 0 {
		t.Fatalf("result=%+v query=%v calls=%d err=%v", result, store.queries, calls, err)
	}
}
func TestNativeForumPublicSearchResultsAndPaginationPreserveState(t *testing.T) {
	s, store := nativeForumTestService(t)
	keyword := "\u4e2d\u6587 &/#=tag"
	query := url.Values{"action": {"search"}, "type": {"title"}, "key": {keyword}}.Encode()
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&"+query)
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || result.Status != http.StatusOK || len(store.queries) != 1 || store.queries[0].Key != keyword || result.View.PageJump == nil || len(result.View.PageLinks) != 2 {
		t.Fatalf("result=%+v queries=%+v err=%v", result, store.queries, err)
	}
	for _, link := range result.View.PageLinks {
		u, err := url.Parse(link.URL)
		if err != nil || u.Path != frontend.BookListPath || u.Query().Get("key") != keyword || u.Query().Get("type") != "title" || u.Query().Get("action") != "search" || u.Query().Get("siteid") != "1000" {
			t.Fatal("pagination lost search state", link)
		}
	}
	if result.View.Posts[0].Title.URL != "" || result.View.Posts[0].Title.PendingReason == "" {
		t.Fatal("unmigrated post navigation activated")
	}
}
func TestNativeForumPublicSearchKeyAndNumbersUseCapturedRules(t *testing.T) {
	key, err := nativeForumSearchKey(legacy.TextFromString("a%2Bb[%]_"))
	if err != nil || key.String() != "a+b\uff3b\uff05\uff3d\u2014\u2014" {
		t.Fatalf("key=%q err=%v", key.String(), err)
	}
	key, err = nativeForumSearchKey(legacy.TextFromString(strings.Repeat("x", 60)))
	if err != nil || len(key) != 50 {
		t.Fatal("missing captured 50 UTF16 limit")
	}
	if nativeForumSize(0) != 10 || nativeForumSize(101) != 100 || nativeForumNumber(legacy.TextFromString("-1"), 1, 1000) != 1 || nativeForumNumber(legacy.TextFromString("9999"), 1, 1000) != 1000 {
		t.Fatal("captured page normalization changed")
	}
}
func TestNativeForumPublicInvalidDaysAndMemberIDStayDistinct(t *testing.T) {
	for _, typ := range []string{"days", "pub"} {
		s, store := nativeForumTestService(t)
		r, _ := nativePageRequest(t, frontend.BookListPath, false, "&action=search&type="+typ+"&key=bad")
		_, err := s.LoadBookListPage(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		q := store.queries[0]
		if typ == "days" && (q.NumericKey == nil || *q.NumericKey != 0 || q.NoMatch) || typ == "pub" && (!q.NoMatch || q.NumericKey != nil) {
			t.Fatalf("q=%+v", q)
		}
	}
}
func TestNativeForumPublicMemberCountAndQueryFailure(t *testing.T) {
	s, store := nativeForumTestService(t)
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&action=search&type=pub&key=1001")
	_, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || store.countUpdates != 1 {
		t.Fatalf("count=%d err=%v", store.countUpdates, err)
	}
	store.fail = true
	r = httptest.NewRequest(http.MethodGet, "http://example.test"+frontend.BookListPath+"?siteid=1000&action=search&type=title&key=x", nil)
	r.RemoteAddr = "198.51.100.7:3210"
	result, err := s.LoadBookListPage(context.Background(), r)
	if err == nil || len(result.SetCookies) != 0 || result.View.Outcome != "" || store.countUpdates != 1 {
		t.Fatal("query failure rendered success or retried count")
	}
}
func TestNativeForumPublicLoginRequirementPrecedesQuery(t *testing.T) {
	s, store := nativeForumTestService(t)
	s.Pages.Settings = nativePageTestSettings(t, map[string]string{"KL_search_need_login": "1"})
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&action=search&type=title&key=x")
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || result.Status != http.StatusFound || len(store.queries) != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	redirect, err := url.Parse(result.RedirectURL)
	if err != nil || redirect.Path != frontend.LoginPath || redirect.Query().Get("siteid") != "1000" ||
		redirect.Query().Get("classid") != "0" || len(redirect.Query()["backurl"]) != 1 {
		t.Fatalf("unsafe or incomplete login redirect: %q err=%v", result.RedirectURL, err)
	}
	values, err := legacy.ParseRequestValues(redirect.RawQuery, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	back, err := nativeMemberLoginBackURL(values, "1000")
	if err != nil || back.Path != frontend.BookListPath ||
		back.Query().Get("siteid") != "1000" || back.Query().Get("classid") != "0" ||
		back.Query().Get("action") != "search" || back.Query().Get("type") != "title" || back.Query().Get("key") != "x" {
		t.Fatalf("actual login consumer lost search state: back=%v err=%v", back, err)
	}
	loginService, _ := nativeMemberLoginTestService(t)
	loginRequest := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+redirect.RequestURI(), nil)
	loginRequest.RemoteAddr = "198.51.100.7:3210"
	loginResult, err := loginService.LoadLoginPage(context.Background(), loginRequest)
	if err != nil {
		t.Fatal(err)
	}
	var loginHTML bytes.Buffer
	if err := frontend.RenderLogin(&loginHTML, loginResult.View); err != nil {
		t.Fatal(err)
	}
	formBackURL := url.QueryEscape(back.String())
	if !strings.Contains(loginHTML.String(), `name="backurl" value="`+formBackURL+`"`) {
		t.Fatal("rendered login form does not preserve the canonical encoded search URL")
	}
	postedValues, err := legacy.ParseRequestValues("", []byte(url.Values{"backurl": {formBackURL}}.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	postedBack, err := nativeMemberLoginBackURL(postedValues, "1000")
	if err != nil || postedBack.String() != back.String() {
		t.Fatalf("login POST continuation changed reserved search characters: back=%v posted=%v err=%v", back, postedBack, err)
	}

	for _, key := range []string{"a+b", "100% ready", "x&y#z", "中文 空格"} {
		redirect, err := nativeForumSearchLoginRedirect(repository.NativeForumPublicQuery{
			SiteID: 1000, ClassID: 9, Search: true, Type: "title", Page: 2, TotalHint: 15,
		}, key)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(redirect)
		if err != nil || u.Path != frontend.LoginPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "9" {
			t.Fatalf("redirect=%q err=%v", redirect, err)
		}
		values, err := legacy.ParseRequestValues(u.RawQuery, nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		back, err := nativeMemberLoginBackURL(values, "1000")
		if err != nil || back.Path != frontend.BookListPath || back.Query().Get("siteid") != "1000" ||
			back.Query().Get("classid") != "9" || back.Query().Get("action") != "search" ||
			back.Query().Get("type") != "title" || back.Query().Get("key") != key ||
			back.Query().Get("page") != "2" || back.Query().Get("getTotal") != "15" ||
			back.Query().Get("sid") != "" {
			t.Fatalf("key=%q back=%v err=%v", key, back, err)
		}
		form := nativeMemberLoginTestForm("0")
		form.Set("backurl", url.QueryEscape(back.String()))
		login, _ := nativeMemberLoginTestService(t)
		post, err := login.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodPost, "", form))
		if err != nil || post.View.Outcome != frontend.LoginAuthenticated {
			t.Fatalf("login rejected native search continuation: %v", err)
		}
		continued, err := url.Parse(post.View.ContinueURL)
		if err != nil || continued.Path != frontend.BookListPath || continued.Query().Get("key") != key ||
			continued.Query().Get("action") != "search" || continued.Query().Get("page") != "2" ||
			continued.Query().Get("sid") == "" {
			t.Fatalf("authenticated continuation lost search state: key=%q url=%q err=%v", key, post.View.ContinueURL, err)
		}
	}
	for _, query := range []repository.NativeForumPublicQuery{
		{SiteID: 0, Search: true}, {SiteID: 1000, ClassID: -1, Search: true}, {SiteID: 1000, ClassID: 0},
	} {
		if target, err := nativeForumSearchLoginRedirect(query, ""); err == nil || target != "" {
			t.Fatalf("invalid query gained a redirect: query=%+v target=%q err=%v", query, target, err)
		}
	}
}

func TestNativeForumPublicOrdinaryListUsesActualNativeFeature(t *testing.T) {
	s, store := nativeForumTestService(t)
	fixture := s.Pages.Classes.(*nativePageFixture)
	fixture.class = &auth.ClassInfo{UserID: 1000, ClassID: 9, Name: "actual forum", TypePath: "bbs/index.aspx", IsModel: 10}
	store.result.Posts[0].ClassID = 9
	s.Authority = nativeForumTestAuthority(t, fixture)
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&classid=9&action=class")
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || result.Status != http.StatusOK || result.View.ClassName != "actual forum" || len(result.View.TopToolbar) != 5 || len(result.View.BottomToolbar) != 5 || len(store.queries) != 1 || store.queries[0].Search || store.queries[0].ClassID != 9 {
		var causes []string
		for cause := err; cause != nil; cause = errors.Unwrap(cause) {
			causes = append(causes, cause.Error())
		}
		t.Fatalf("result=%+v queries=%+v causes=%v", result, store.queries, causes)
	}
}

func TestNativeForumClassClosedUsesOriginalFlagAndManager01Bypass(t *testing.T) {
	for _, tc := range []struct {
		name    string
		small   string
		root    bool
		manager bool
		want    bool
		known   bool
	}{
		{name: "open", small: "0|other", want: false, known: true},
		{name: "closed-member", small: "1|other", want: true, known: true},
		{name: "closed-manager", small: "1|other", manager: true, want: false, known: true},
		{name: "virtual-root-default", root: true, want: false, known: true},
		{name: "unknown-nonroot", known: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			class := (*auth.ClassInfo)(nil)
			if tc.known {
				class = &auth.ClassInfo{SmallImg: tc.small}
			}
			closed, known := nativeForumClassClosed(class, tc.root)
			blocked := known && closed && !tc.manager
			if known != tc.known || blocked != tc.want {
				t.Fatalf("known=%t blocked=%t, want known=%t blocked=%t", known, blocked, tc.known, tc.want)
			}
		})
	}
}

func TestNativeForumPublicLatestRootPreservesActionAndDetailReturn(t *testing.T) {
	s, store := nativeForumTestService(t)
	fixture := s.Pages.Classes.(*nativePageFixture)
	fixture.envelope.site.MaxPerPageDefault = store.result.Size
	s.Authority = nativeForumTestAuthority(t, fixture)
	s.DetailEnabled = true
	store.result.Posts[0].ClassID = 9
	store.result.Page = 2
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&classid=0&action=new&page=2&getTotal=25&stype=7")
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || result.Status != http.StatusOK || result.View.ClassName != "\u6240\u6709\u6700\u65b0\u5e16\u5b50" || result.View.Action != "new" || len(store.queries) != 1 {
		t.Fatalf("latest page = %+v queries=%+v err=%v", result, store.queries, err)
	}
	query := store.queries[0]
	if !query.Latest || query.Search || query.ClassID != 0 || query.Page != 2 || query.LatestTotal == nil || *query.LatestTotal != 25 || query.Size != 10 || query.SubType != "7" {
		t.Fatalf("latest query = %+v", query)
	}
	if result.View.PageJump == nil || result.View.PageJump.Values["stype"] != "7" || !strings.Contains(result.View.PageJump.Template, `name="stype"`) {
		t.Fatalf("latest page jump lost stype: %+v", result.View.PageJump)
	}
	target, err := url.Parse(result.View.Posts[0].Title.URL)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseNativeForumReturnContext(target.Query().Get("return"), 1000)
	if err != nil || back.Action != "new" || back.Page != 2 || back.ClassID != 0 || back.TotalHint != 25 || back.SubType != "7" {
		t.Fatalf("latest detail return = %+v, %v", back, err)
	}
	for _, link := range result.View.PageLinks {
		u, err := url.Parse(link.URL)
		if err != nil || u.Query().Get("action") != "new" || u.Query().Get("classid") != "0" || u.Query().Get("stype") != "7" {
			t.Fatalf("latest pagination lost action: %+v %v", link, err)
		}
	}
}

func TestNativeForumPublicLatestClosedClassIsDeniedBeforeQuery(t *testing.T) {
	s, store := nativeForumTestService(t)
	fixture := s.Pages.Classes.(*nativePageFixture)
	fixture.class = &auth.ClassInfo{UserID: 1000, ClassID: 9, Name: "closed forum", TypePath: "bbs/index.aspx", SmallImg: "1|other"}
	s.Authority = nativeForumTestAuthority(t, fixture)
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&classid=9&action=new")
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || result.Status != http.StatusForbidden || result.View.Outcome != frontend.BookListDenied || len(store.queries) != 0 {
		t.Fatalf("closed latest result=%+v queries=%+v err=%v", result, store.queries, err)
	}
}

func TestNativeForumPublicRootWithoutActionRemainsDenied(t *testing.T) {
	s, store := nativeForumTestService(t)
	r, _ := nativePageRequest(t, frontend.BookListPath, false, "&classid=0")
	result, err := s.LoadBookListPage(context.Background(), r)
	if err != nil || result.Status != http.StatusForbidden || result.View.Outcome != frontend.BookListDenied || len(store.queries) != 0 {
		t.Fatalf("untyped root list = %+v queries=%+v err=%v", result, store.queries, err)
	}
}
