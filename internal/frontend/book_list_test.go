package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

type bookListServiceFunc func(context.Context, *http.Request) (BookListResult, error)

func (f bookListServiceFunc) LoadBookListPage(ctx context.Context, r *http.Request) (BookListResult, error) {
	return f(ctx, r)
}

func fixtureBookLink(key, label, path string) BookListLink {
	return BookListLink{Key: key, Label: label, URL: path}
}

func fixtureBookListView() BookListView {
	post := BookListPost{ID: "101", Date: "QA date", Views: "6789", AuthorPlain: true,
		Title:   fixtureBookLink("title", "QA <escaped title>", "/bbs/view.html?id=101&lpage=2"),
		Author:  BookListLink{Key: "author", Label: "QA <reader>"},
		Replies: fixtureBookLink("replies", "17", "/bbs/book_re.html?actoin=class&id=101&getTotal=17&lpage=2")}
	pin := post
	pin.ID = "100"
	pin.Tags = []BookListTag{BookTagPinned, BookTagHot, BookTagTopic, BookTagGood, BookTagLocked, BookTagBounty, BookTagVote, BookTagAttachment, BookTagGift, BookTagLottery}
	other := post
	other.ID = "102"
	other.Tags = []BookListTag{BookTagEnded, BookTagSunk}
	global := post
	global.ID = "99"
	global.Tags = []BookListTag{BookTagGlobal}
	query := url.Values{"action": {"search"}, "key": {"\u4e2d\u6587 & raw=value #"}, "type": {"title"}, "siteid": {"1000"}, "classid": {"12"}, "page": {"3"}}
	return BookListView{PageContext: PageContext{SiteID: "1000", ClassID: "12", SID: "QA-only-SID", SiteName: "Book list display fixture", Lang: "0"}, Outcome: BookListReady,
		ClassName: "QA forum", Action: "search", State: BookListRecords, Pinned: []BookListPost{pin, global}, Posts: []BookListPost{post, other}, PageSummary: "QA page 2 / 7",
		PageLinks:    []BookListLink{fixtureBookLink("next", "Next", BookListPath+"?"+query.Encode())},
		ModeLinks:    []BookListLink{fixtureBookLink("return-search", "Return search", SearchPath+"?siteid=1000&classid=12")},
		ReturnLinks:  []BookListLink{fixtureBookLink("parent", "Parent", "/wapindex.html?siteid=1000&classid=3"), fixtureBookLink("home", "Home", "/wapindex.html?siteid=1000&classid=0")},
		Introduction: &BookListFragment{Template: `<p class="qa-intro">{{index .Values "text"}}</p>`, Values: map[string]string{"text": "QA <introduction>"}},
		TopAd:        &BookListFragment{Template: `<p class="qa-top">QA top advertisement</p>`},
		BottomAd:     &BookListFragment{Template: `<p class="qa-bottom">QA bottom advertisement</p>`},
		FooterNote:   &BookListFragment{Template: `<p class="qa-footer">QA footer note</p>`},
		PageJump:     &BookListFragment{Template: `<form action="/bbs/book_list.html" method="get"><input type="hidden" name="siteid" value="{{.Context.SiteID}}"><input type="text" name="page" value="2"><button class="kl-native-button" type="submit">Go</button></form>`},
	}
}

func fixtureBookOrdinary(view BookListView) BookListView {
	view.Action = "class"
	view.ModeLinks = nil
	for _, key := range []string{"post", "moderation", "good", "topic", "rank"} {
		view.TopToolbar = append(view.TopToolbar, BookListLink{Key: key, Label: key, PendingReason: "QA target unavailable"})
	}
	for _, key := range []string{"search", "today", "log", "online", "prison"} {
		view.BottomToolbar = append(view.BottomToolbar, BookListLink{Key: key, Label: key, PendingReason: "QA target unavailable"})
	}
	return view
}

func TestNativeBookListCompleteLatestBodyAndCustom(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, custom := range []bool{false, true} {
			view := fixtureBookListView()
			view.Lang = lang
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			var body bytes.Buffer
			if err := RenderBookList(&body, view); err != nil {
				t.Fatal(err)
			}
			if err := ValidateBookListView(view); err != nil {
				t.Fatal(err)
			}
			output := body.String()
			for _, wanted := range []string{`data-records="pinned"`, `data-records="ordinary"`, `data-post-id="100"`, `data-post-id="102"`, `class="qa-intro"`, `class="qa-top"`, `class="qa-bottom"`, `class="qa-footer"`, `method="get"`, `name="page"`, `QA page 2 / 7`, `QA &lt;reader&gt;`, `QA &lt;escaped title&gt;`} {
				if !strings.Contains(output, wanted) {
					t.Fatalf("missing body element %s", wanted)
				}
			}
			if strings.Count(output, `data-native-slot="body"`) != 1 || strings.Contains(output, `.aspx`) || strings.Contains(output, `<escaped title>`) {
				t.Fatal("body lost, duplicated or unescaped")
			}
			for tag := range bookListTagLabels {
				if !strings.Contains(output, `data-tag="`+string(tag)+`"`) {
					t.Fatalf("missing latest tag %s", tag)
				}
			}
			if !strings.Contains(output, `%E4%B8%AD%E6%96%87`) || !strings.Contains(output, `page=3`) || !strings.Contains(output, `type=title`) {
				t.Fatal("native pagination dropped the actual query")
			}
			ordinary := fixtureBookOrdinary(view)
			keyword := fixtureBookListView()
			keyword.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			keyword.PageLinks[0].URL = BookListPath + "?action=search&type=title&key=" + url.QueryEscape("original .aspx & %2easpx text")
			if err := ValidateBookListView(keyword); err != nil {
				t.Fatalf("search keyword was confused with a legacy target: %v", err)
			}
			body.Reset()
			if err := RenderBookList(&body, ordinary); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"post", "moderation", "good", "topic", "rank", "search", "today", "log", "online", "prison"} {
				if !strings.Contains(body.String(), `data-link-key="`+key+`"`) {
					t.Fatal("ordinary toolbar incomplete")
				}
			}
		}
	}
}

func TestNativeBookListRejectsIncompleteStatesAndNavigation(t *testing.T) {
	cases := map[string]func(*BookListView){
		"query state": func(v *BookListView) { v.State = "" }, "missing records": func(v *BookListView) { v.Posts = nil },
		"fake empty":          func(v *BookListView) { v.State = BookListEmpty; v.EmptyMessage = "No records" },
		"empty not confirmed": func(v *BookListView) { v.State = BookListEmpty; v.Posts = nil },
		"missing class":       func(v *BookListView) { v.ClassID = "" }, "missing title": func(v *BookListView) { v.ClassName = "" },
		"missing summary": func(v *BookListView) { v.PageSummary = "" }, "missing counter": func(v *BookListView) { v.Posts[0].Views = "" },
		"invalid color":    func(v *BookListView) { v.Posts[0].TitleColor = `red;display:none` },
		"unknown tag":      func(v *BookListView) { v.Posts[0].Tags = []BookListTag{"UNKNOWN"} },
		"conflicting tags": func(v *BookListView) { v.Posts[0].Tags = []BookListTag{BookTagLocked, BookTagEnded} },
		"legacy title":     func(v *BookListView) { v.Posts[0].Title.URL = "/bbs/view.aspx?id=101" },
		"missing return":   func(v *BookListView) { v.ModeLinks = nil }, "missing bottom navigation": func(v *BookListView) { v.ReturnLinks = nil },
		"return SID leak":    func(v *BookListView) { v.ModeLinks[0].URL += "&sid=QA-private" },
		"incomplete toolbar": func(v *BookListView) { *v = fixtureBookOrdinary(*v); v.TopToolbar = v.TopToolbar[:4] },
		"filtered toolbar": func(v *BookListView) {
			v.TopToolbar = []BookListLink{{Key: "post", Label: "Post", URL: "/bbs/add.html"}}
		},
		"unsafe native custom": func(v *BookListView) { v.CustomLayout = &NativePageLayout{Template: `<html>broken</html>`} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := fixtureBookListView()
			change(&v)
			var b bytes.Buffer
			if err := RenderBookList(&b, v); err == nil || b.Len() != 0 {
				t.Fatal("invalid view emitted page bytes")
			}
		})
	}
	v := fixtureBookListView()
	v.State = BookListEmpty
	v.Posts = nil
	v.EmptyMessage = "Real provider confirmed no ordinary records"
	if err := ValidateBookListView(v); err != nil {
		t.Fatal(err)
	}
	v.Action = "good"
	v.ModeLinks = []BookListLink{fixtureBookLink("all-good", "All featured", BookListPath+"?action=good&classid=0&siteid=1000")}
	if err := ValidateBookListView(v); err != nil {
		t.Fatal(err)
	}
}

func TestNativeBookListFragmentsAreNativeAndProtected(t *testing.T) {
	for _, definition := range []string{`<a href="/x.aspx">Old</a>`, `<a href="/x.html?back=%252ex%252easpx">Old</a>`, `<% Response.Write("x"); %>`, `<script runat="server">x</script>`, `<div data-native-slot="body">x</div>`, `<div id="book-list-title">x</div>`, `<head></head>`, `<meta charset="ascii">`} {
		v := fixtureBookListView()
		v.TopAd = &BookListFragment{Template: definition}
		var b bytes.Buffer
		if err := RenderBookList(&b, v); err == nil || b.Len() != 0 {
			t.Fatalf("accepted invalid native fragment %s", definition)
		}
	}
	v := fixtureBookListView()
	v.TopAd = &BookListFragment{Template: `html<p><b>native display</b><script src="/assets/forum.js"></script><img src="/assets/ad.png"></p>`}
	if err := ValidateBookListView(v); err != nil {
		t.Fatal(err)
	}
	v.DownNavigation = &BookListFragment{Template: `<nav><a href="/wapindex.html?siteid={{.Context.SiteID}}">Native down link</a></nav>`}
	v.ReturnLinks = nil
	if err := ValidateBookListView(v); err != nil {
		t.Fatal(err)
	}
}

func TestNativeBookListDeniedSanitizesDefaultAndCustom(t *testing.T) {
	for _, custom := range []bool{false, true} {
		v := fixtureBookListView()
		v.Outcome = BookListDenied
		v.Message = "QA denied"
		if custom {
			v.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `{{template "native-page-body" .Page}}`, `{{template "native-page-body" .Page}}<aside>{{.Page.SID}}{{.Page.ClassName}}{{range .Page.Posts}}{{.ID}}{{end}}</aside>`, 1)}
		}
		var b bytes.Buffer
		if err := RenderBookList(&b, v); err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"QA-only-SID", "QA forum", "QA <reader>", "QA top advertisement", "QA page 2 / 7", `data-post-id="`, `name="page"`} {
			if strings.Contains(b.String(), private) {
				t.Fatalf("denied page leaked %s", private)
			}
		}
		if !strings.Contains(b.String(), "QA denied") {
			t.Fatal("missing real denial")
		}
	}
}

func TestNativeBookListRawRequestRedirectAndFailureAtomicity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := httptest.NewRequest(http.MethodGet, BookListPath+"?key=%E4%B8%AD%E6%96%87&type=days&action=search&page=3", nil)
	f, err := NewBookListFrontend(bookListServiceFunc(func(ctx context.Context, got *http.Request) (BookListResult, error) {
		if got != r || ctx != r.Context() {
			t.Fatal("original request replaced")
		}
		return BookListResult{Status: 200, View: fixtureBookListView()}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := f.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	for _, status := range []int{302, 303} {
		f, _ := NewBookListFrontend(bookListServiceFunc(func(context.Context, *http.Request) (BookListResult, error) {
			return BookListResult{Status: status, RedirectURL: "/waplogin.html?siteid=1000", SetCookies: []string{"SID=QA; Path=/; HttpOnly"}}, nil
		}))
		engine := gin.New()
		_ = f.RegisterNativeRoutes(engine)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest("GET", BookListPath, nil))
		if w.Code != status || w.Header().Get("Location") == "" {
			t.Fatal("typed redirect failed")
		}
	}
	bad := fixtureBookListView()
	bad.State = ""
	for _, result := range []BookListResult{{Status: 200, View: bad, SetCookies: []string{"SID=QA; Path=/"}}, {Status: 403, View: fixtureBookListView(), SetCookies: []string{"SID=QA; Path=/"}}, {Status: 302, View: fixtureBookListView(), RedirectURL: "/waplogin.html"}, {Status: 302, RedirectURL: "/waplogin.aspx"}, {Status: 200, View: fixtureBookListView(), SetCookies: []string{"SID=QA\r\nLocation: /"}}} {
		f, _ := NewBookListFrontend(bookListServiceFunc(func(context.Context, *http.Request) (BookListResult, error) { return result, nil }))
		engine := gin.New()
		_ = f.RegisterNativeRoutes(engine)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest("GET", BookListPath, nil))
		if w.Code != 503 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
			t.Fatal("invalid result emitted side-effect headers")
		}
	}
	f, _ = NewBookListFrontend(bookListServiceFunc(func(context.Context, *http.Request) (BookListResult, error) {
		return BookListResult{}, errors.New("query unavailable")
	}))
	engine = gin.New()
	_ = f.RegisterNativeRoutes(engine)
	w = httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest("GET", BookListPath, nil))
	if w.Code != 503 {
		t.Fatal("missing query became an empty success")
	}
}

func TestNativeBookListCombinedRegistrationRequiresAllServices(t *testing.T) {
	l := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) {
		return LoginResult{Status: 200, View: fixtureLoginView()}, nil
	})
	s := searchServiceFunc(func(context.Context, *http.Request) (SearchResult, error) {
		return SearchResult{Status: 200, View: fixtureSearchView()}, nil
	})
	m := myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) {
		return MyFileResult{Status: 200, View: fixtureMyFileView()}, nil
	})
	o := logoutServiceFunc(func(context.Context, *http.Request) (LogoutResult, error) {
		return LogoutResult{}, errors.New("not a real logout fixture")
	})
	b := bookListServiceFunc(func(context.Context, *http.Request) (BookListResult, error) {
		return BookListResult{Status: 200, View: fixtureBookListView()}, nil
	})
	var nilList bookListServiceFunc
	if _, err := NewBookListFrontend(nilList); err == nil {
		t.Fatal("typed nil accepted")
	}
	if _, err := NewMemberForumFrontend(l, s, m, o, nil); err == nil {
		t.Fatal("missing list service invented")
	}
	f, err := NewMemberForumFrontend(l, s, m, o, b)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.GET("/existing.html", func(c *gin.Context) { c.Status(204) })
	if err := f.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{SearchPath, BookListPath, BookListStylesheetPath, StylesheetPath, MyFileStylesheetPath} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("registered page/resource missing %s: %d", path, w.Code)
		}
	}
	conflict := gin.New()
	conflict.GET(BookListPath, func(c *gin.Context) { c.Status(204) })
	before := len(conflict.Routes())
	if err := f.RegisterNativeRoutes(conflict); err == nil || len(conflict.Routes()) != before {
		t.Fatal("conflicting batch partially registered")
	}
	standalone, err := NewForumFrontend(s, b)
	if err != nil {
		t.Fatal(err)
	}
	if err := standalone.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
}

func TestNativeBookListCompactJumpStyles(t *testing.T) {
	css, err := bookListAssets.ReadFile("assets/book-list.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		".kl-book-list-reference .kl-book-pagination .pg > form { display: inline-flex; align-items: center; gap: 4px; max-width: 100%; margin: 0; }",
		".kl-book-list-reference .kl-book-pagination .pg > form [name=page]:not([type=hidden]) { flex: 0 1 64px; width: 64px; min-width: 0; margin: 0; }",
		".kl-book-list-reference .kl-book-pagination .pg > form button, .kl-book-list-reference .kl-book-pagination .pg > form input[type=submit] { flex: 0 0 auto; width: auto; margin: 0; }",
	} {
		if !strings.Contains(string(css), rule) {
			t.Fatal("page jump lost scoped compact group styles")
		}
	}
	var body bytes.Buffer
	if err := RenderBookList(&body, fixtureBookListView()); err != nil ||
		!strings.Contains(body.String(), BookListStylesheetPath+"?v="+BookListStylesheetVersion) ||
		!strings.Contains(body.String(), `name="page"`) ||
		!strings.Contains(body.String(), `method="get"`) {
		t.Fatal("compact page jump lost the real GET form or stylesheet revision", err)
	}
}

func TestNativeBookListConcurrentRenderingDoesNotMutateView(t *testing.T) {
	v := fixtureBookListView()
	v.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
	wanted := fixtureBookListView()
	wanted.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
	var wg sync.WaitGroup
	failures := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); var b bytes.Buffer; failures <- RenderBookList(&b, v) }()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(v, wanted) {
		t.Fatal("renderer mutated provider state")
	}
}
