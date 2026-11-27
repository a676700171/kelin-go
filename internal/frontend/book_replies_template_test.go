package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

func bookRepliesTemplateFixture() BookRepliesView {
	original := "/bbs/book_list.html?action=search&siteid=1000&classid=9&type=title&key=test&page=3&getTotal=20"
	topic := "/bbs/view.html?siteid=1000&classid=9&id=101&lpage=3&return=" + url.QueryEscape(original)
	query := "/bbs/book_re.html?action=class&siteid=1000&classid=9&id=101&lpage=3&return=" + url.QueryEscape(original)
	link := func(key, label, target string) BookListLink {
		return BookListLink{Key: key, Label: label, URL: target}
	}
	view := BookRepliesView{
		PageContext: PageContext{SiteID: "1000", ClassID: "9", Lang: "0", SiteName: "QA forum"},
		Outcome:     BookViewReady, PostID: "101", PostTitle: "QA <topic title>", ClassName: "QA class", Sort: BookRepliesLatest,
		OriginalQueryURL: original,
		State:            BookViewRepliesRecords, ReplySummary: "QA current real rows", ReplyPendingReason: "QA writing is not implemented",
		Page: 1, Pages: 2, Size: 10, Total: 20, StoredReplyCount: "22", CountMessage: "QA stored count differs from actual count", PageSummary: "QA page 1 / 2",
		TopToolbar: []BookListLink{
			link("earliest", "QA earliest", query+"&page=1&ot=1"),
			link("author", "QA topic author", query+"&page=1&ot=0&mainuserid=42"),
			link("topic", "QA top topic", topic),
			link("refresh", "QA refresh", query+"&page=1&ot=0"),
		},
		PageLinks: []BookListLink{link("next", "QA next page", query+"&page=2&ot=0")},
		PageJump: &BookRepliesPageJump{ActionURL: BookRepliesPath, PageLabel: "QA page", SubmitLabel: "QA jump", Hidden: map[string]string{
			"action": "class", "siteid": "1000", "classid": "9", "id": "101", "lpage": "3", "ot": "0", "getTotal": "20", "return": original,
		}},
		ReturnLinks: []BookListLink{link("topic", "QA return topic", topic), link("query", "QA return query", original)},
		TopAd:       &BookListFragment{Template: "<p>QA top advertisement</p>"},
		BottomAd:    &BookListFragment{Template: "<p>QA bottom advertisement</p>"},
		FooterNote:  &BookListFragment{Template: "<p>QA original footer note</p>"},
	}
	for i, floor := range []string{"QA pinned floor", "QA provided floor B", "QA provided floor C", "QA provided floor D", "QA provided floor E", "QA provided floor F", "QA provided floor G"} {
		id := []string{"201", "205", "207", "208", "210", "211", "215"}[i]
		author := BookViewAuthor{ID: "42", Nickname: "QA <nickname>", Color: "336699", Signature: "QA <signature>",
			Avatar: &BookViewImage{URL: "/NetImages/avatar.gif", Alt: "QA 50px avatar"},
			Icons:  []BookViewImage{{URL: "/Template/default/useinfo/mr.png", Alt: "QA online icon"}},
			Fields: []BookViewField{{Key: "identity", Label: "Identity", Text: "QA member"}},
			Links:  []BookListLink{{Key: "profile", Label: "QA profile", PendingReason: "Native profile pending"}},
		}
		attachment := BookListLink{Key: "attachments", Label: "QA two attachments", PendingReason: "Native attachment read pending"}
		view.Rows = append(view.Rows, BookRepliesRow{Pinned: i == 0, BookViewReply: BookViewReply{
			ID: id, Floor: floor, Date: "11-16 02:00", Reward: "13", Author: author, Content: &BookViewContent{HTML: "<p>QA reply " + id + " body</p>"}, Attachments: &attachment,
			Actions: []BookListLink{{Key: "reply", Label: "QA reply action", PendingReason: "Native reply write pending"}, link("only-author", "QA only this author", query+"&page=1&ot=0&mainuserid=42")},
		}})
	}
	return view
}

func renderBookRepliesTemplateFixture(t *testing.T, view BookRepliesView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderBookReplies(&body, view); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func TestBookRepliesTemplateCompleteDefaultAndCustomTail(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := bookRepliesTemplateFixture()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-qa-replies-shell="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
		}
		output := renderBookRepliesTemplateFixture(t, view)
		position := -1
		for _, marker := range []string{"QA top advertisement", `data-replies-slot="heading"`, "QA earliest", "QA topic author", "QA top topic", "QA refresh", "QA writing is not implemented", `data-replies-slot="records"`, `data-replies-slot="pagination"`, "QA bottom advertisement", "QA return topic", "QA return query", "QA original footer note", `data-native-slot="footer"`} {
			next := strings.Index(output, marker)
			if next <= position {
				t.Fatalf("missing or reordered %q, custom=%v", marker, custom)
			}
			position = next
		}
		for _, marker := range []string{"QA &lt;topic title&gt;", "QA &lt;nickname&gt;", "QA &lt;signature&gt;", "QA member", "QA online icon", "QA 50px avatar", `width="50" height="50" loading="lazy"`, "QA two attachments", "QA stored count differs from actual count", `class="kl-replies-reward"`, BookRepliesStylesheetPath} {
			if !strings.Contains(output, marker) {
				t.Fatalf("missing actual row/display element %q", marker)
			}
		}
		if strings.Count(output, `data-native-slot="body"`) != 1 || strings.Count(output, `data-native-slot="footer"`) != 1 || strings.Count(output, `class="kl-native-search"`) != 1 || strings.Contains(output, "<nickname>") || strings.Contains(output, `.aspx`) {
			t.Fatal("chrome/body duplicated, raw author or legacy route present")
		}
	}
	view := bookRepliesTemplateFixture()
	view.ReturnLinks = nil
	view.DownNavigation = &BookListFragment{Template: `<p><a href="/bbs/view.html?siteid=1000&amp;classid=9&amp;id=101&amp;lpage=3&amp;return=` + url.QueryEscape(view.OriginalQueryURL) + `">QA down topic</a> <a href="` + strings.ReplaceAll(view.OriginalQueryURL, "&", "&amp;") + `">QA down query</a></p>`}
	output := renderBookRepliesTemplateFixture(t, view)
	if strings.Index(output, "QA bottom advertisement") > strings.Index(output, "QA down topic") || strings.Index(output, "QA down query") > strings.Index(output, "QA original footer note") || strings.Contains(output, `data-replies-slot="return"`) {
		t.Fatal("original down/return tail duplicated or truncated")
	}
}

func TestBookRepliesTemplatePreservesProviderRowsAndFloors(t *testing.T) {
	view := bookRepliesTemplateFixture()
	output := renderBookRepliesTemplateFixture(t, view)
	if strings.Count(output, `data-reply-id="`) != len(view.Rows) || len(view.Rows) <= 5 {
		t.Fatal("reply list inherited the detail five-row limit")
	}
	position := -1
	for _, row := range view.Rows {
		next := strings.Index(output, `data-reply-id="`+row.ID+`"`)
		if next <= position || !strings.Contains(output, ">"+row.Floor+"</span>") || !strings.Contains(output, "QA reply "+row.ID+" body") {
			t.Fatalf("provider row/floor %s was changed or reordered", row.ID)
		}
		position = next
	}
	if !strings.Contains(output, `data-reply-id="201" data-pinned="true"`) || !strings.Contains(output, `data-reply-id="205" data-pinned="false"`) {
		t.Fatal("provider pinned state was not preserved")
	}
}

func TestBookRepliesTemplateCanonicalGetJumpAndOnlyAuthor(t *testing.T) {
	view := bookRepliesTemplateFixture()
	output := renderBookRepliesTemplateFixture(t, view)
	for _, marker := range []string{`action="/bbs/book_re.html" method="get"`, `type="number" name="page" min="1" max="2" value="1" required`, "QA jump", `data-link-key="only-author"`, "mainuserid=42"} {
		if !strings.Contains(output, marker) {
			t.Fatalf("missing native read-only query element %q", marker)
		}
	}
	position := -1
	for _, key := range []string{"action", "classid", "getTotal", "id", "lpage", "ot", "return", "siteid"} {
		next := strings.Index(output, `type="hidden" name="`+key+`"`)
		if next <= position {
			t.Fatalf("hidden read-only keys are not canonical at %s", key)
		}
		position = next
	}
	for _, forbidden := range []string{`method="post"`, `name="sid"`, `name="csrf"`, `name="content"`, `name="reply"`, "<textarea", `type="password"`} {
		if strings.Contains(output, forbidden) {
			t.Fatalf("read-only view activated or reflected %q", forbidden)
		}
	}
	if strings.Count(output, `name="page"`) != 1 || strings.Count(output, "<form ") != 1 {
		t.Fatal("GET jump contains duplicate page or write forms")
	}
}

func TestBookRepliesTemplateDeniedStateStripsPrivateRows(t *testing.T) {
	for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewPending, BookViewNotFound} {
		view := bookRepliesTemplateFixture()
		view.Outcome, view.Message = state, "QA safe common rejection"
		view.PostTitle = "PRIVATE POST TITLE"
		view.Rows[0].Author.Nickname = "PRIVATE AUTHOR"
		view.Rows[0].Content = &BookViewContent{HTML: "<p>PRIVATE BODY</p>"}
		output := renderBookRepliesTemplateFixture(t, view)
		for _, forbidden := range []string{"PRIVATE", `data-reply-id="`, `data-replies-slot="records"`, `data-replies-slot="counts"`, `data-replies-slot="pagination"`, "QA top advertisement", "QA original footer note", "<form ", "<button"} {
			if strings.Contains(output, forbidden) {
				t.Fatalf("state %s exposed private element %q", state, forbidden)
			}
		}
		if !strings.Contains(output, "QA safe common rejection") || !strings.Contains(output, "QA return topic") || !strings.Contains(output, "QA return query") || !strings.Contains(output, `data-post-id=""`) {
			t.Fatal("safe state lost its explanation or typed returns")
		}
	}
}

func TestBookRepliesTemplateEmptyPendingAndFilterAreExplicit(t *testing.T) {
	for _, state := range []BookViewReplyState{BookViewRepliesEmpty, BookViewRepliesPending} {
		view := bookRepliesTemplateFixture()
		view.State, view.Rows, view.ReplyMessage = state, nil, "QA real reply source state"
		view.Page, view.Pages, view.Total, view.PageSummary = 1, 1, 0, "QA page 1 / 1"
		view.PageLinks, view.PageJump = nil, nil
		view.FilterAuthorID, view.FilterAuthorLabel = "42", "QA selected author"
		output := renderBookRepliesTemplateFixture(t, view)
		for _, marker := range []string{`data-reply-state="` + string(state) + `"`, `data-filter-author-id="42"`, "QA selected author", "QA real reply source state", "QA writing is not implemented"} {
			if !strings.Contains(output, marker) {
				t.Fatalf("missing explicit filtered source state %q", marker)
			}
		}
		if strings.Contains(output, `data-reply-id="`) || strings.Contains(output, "<form ") || strings.Contains(output, "<button") {
			t.Fatal("empty/pending source invented rows or write capability")
		}
	}
	output := renderBookRepliesTemplateFixture(t, bookRepliesTemplateFixture())
	if !strings.Contains(output, `class="urlbtn kl-view-pending kl-replies-pending" data-link-key="reply" aria-disabled="true"`) || !strings.Contains(output, `class="kl-view-pending kl-replies-pending" data-link-key="attachments" aria-disabled="true"`) {
		t.Fatal("missing noninteractive write/attachment capability explanation")
	}
}

func TestBookRepliesTemplateScopedCompactResponsiveCSS(t *testing.T) {
	css, err := bookRepliesAssets.ReadFile("assets/book-replies.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		".kl-native .kl-book-replies", "table-layout: fixed", "width: 50px; height: 50px", "padding-left: 5px",
		"height: 32px", "min-width: 0", "max-width: 100%", "overflow-wrap: anywhere", "flex-wrap: wrap",
		"white-space: pre-wrap", "overflow-x: auto", "@media (max-width: 480px)",
		".kl-native .kl-book-replies .kl-replies-jump { display: inline-flex; flex-wrap: nowrap; align-items: center; gap: 4px; min-width: 0; max-width: 100%; margin: 0; }",
		".kl-native .kl-book-replies .kl-replies-jump input[type=number] { flex: 0 1 64px; width: 64px; min-width: 0; margin: 0; }",
		".kl-native .kl-book-replies .kl-replies-jump button[type=submit], .kl-native .kl-book-replies .kl-replies-jump input[type=submit] { flex: 0 0 auto; width: auto; margin: 0; }",
	} {
		if !strings.Contains(string(css), rule) {
			t.Fatalf("missing own compact/responsive rule %q", rule)
		}
	}
	if strings.Contains(string(css), "#header") || strings.Contains(string(css), ".kl-native-search") || strings.Contains(string(css), "grid-template-columns:") || strings.Contains(string(css), "width: 400%") {
		t.Fatal("reply-list draft changed shared chrome or introduced fixed overflow geometry")
	}
	if strings.Contains(string(css), ".kl-replies-jump { display: flex; flex-wrap: wrap;") || strings.Contains(string(css), "width: 76px") {
		t.Fatal("reply-list jump still relies on width-only wrapping controls")
	}
	output := renderBookRepliesTemplateFixture(t, bookRepliesTemplateFixture())
	position := -1
	for _, marker := range []string{`class="kl-replies-jump"`, `for="book-replies-page">QA page</label>`, `id="book-replies-page" type="number" name="page"`, `type="submit">QA jump</button>`} {
		next := strings.Index(output, marker)
		if next <= position {
			t.Fatalf("compact jump changed its normal label/input/submit order at %q", marker)
		}
		position = next
	}
}
