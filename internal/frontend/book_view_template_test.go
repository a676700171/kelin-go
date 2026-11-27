package frontend

import (
	"bytes"
	"html/template"
	"strings"
	"testing"
)

func bookViewTemplateFixture() BookViewView {
	link := func(key, label, target string) BookListLink {
		return BookListLink{Key: key, Label: label, URL: target}
	}
	pending := func(key, label string) BookListLink {
		return BookListLink{Key: key, Label: label, PendingReason: "Native action pending"}
	}
	author := BookViewAuthor{
		ID: "42", Nickname: "QA <author>", Color: "336699", Signature: "QA <signature>",
		Avatar: &BookViewImage{URL: "/NetImages/avatar.gif", Alt: "QA avatar"},
		Icons:  []BookViewImage{{URL: "/NetImages/online.gif", Alt: "QA online"}},
		Fields: []BookViewField{{Key: "identity", Label: "Identity", Text: "QA member"}, {Key: "level", Label: "Level", Text: "QA level"}, {Key: "honor", Label: "Honor", Link: ptrBookViewTemplateLink(pending("medal", "QA medal"))}},
		Links:  []BookListLink{pending("blog", "QA blog"), pending("album", "QA album")},
	}
	return BookViewView{
		PageContext: PageContext{SiteID: "1000", ClassID: "12", Lang: "0", SiteName: "QA forum"},
		Outcome:     BookViewReady, ID: "101", Title: "QA <title>", Date: "QA post date", Views: "314", ClassName: "QA class",
		ClassLink: ptrBookViewTemplateLink(link("class", "QA class", "/bbs/book_list.html?siteid=1000&classid=12")),
		Message:   "QA recycle notice",
		Metadata: []BookViewField{
			{Key: "topic", Label: "Topic", Link: ptrBookViewTemplateLink(pending("topic", "QA topic"))},
			{Key: "bounty", Label: "Bounty", Text: "QA bounty"},
			{Key: "gift", Label: "Gift", Text: "QA gift"},
			{Key: "reward", Label: "Reward", Text: "QA post reward"},
		},
		Body:       &BookViewContent{HTML: "<p>QA main body</p>"},
		BodyLinks:  []BookListLink{pending("body-next", "QA body next")},
		Vote:       &BookViewVote{Title: "QA vote", Message: "QA vote pending", Options: []BookViewVoteOption{{ID: "7", Sequence: "1", Title: "QA vote option", Count: "9", Action: pending("vote-seven", "QA vote seven")}}},
		LockReason: "QA lock note", LockMore: ptrBookViewTemplateLink(pending("lock-more", "QA lock more")),
		Author:             &author,
		Actions:            []BookListLink{pending("favorite", "QA favorite"), pending("report", "QA report")},
		PreviousNext:       []BookListLink{link("previous", "QA previous", "/bbs/view.html?siteid=1000&classid=12&id=88&lpage=3"), link("next", "QA next", "/bbs/view.html?siteid=1000&classid=12&id=209&lpage=3")},
		ReplyPendingReason: "QA reply unavailable",
		ReplyState:         BookViewRepliesRecords,
		ReplySummary:       "QA actual latest replies",
		Replies: []BookViewReply{{
			ID: "205", Floor: "8F", Date: "QA reply date", Reward: "QA reply reward", Author: author,
			Content:     &BookViewContent{HTML: "<p>QA reply body</p>"},
			Attachments: ptrBookViewTemplateLink(pending("attachments", "QA attachments")), Actions: []BookListLink{pending("reply-quote", "QA quote")},
		}},
		ReplyPageLinks: []BookListLink{pending("reply-page", "QA reply page")},
		ReplyTools:     []BookListLink{pending("reply-all", "QA all replies"), pending("author-only", "QA author only")},
		ReturnLinks:    []BookListLink{link("return", "QA return", "/bbs/book_list.html?action=search&siteid=1000&classid=12&type=title&key=test&page=3&getTotal=17")},
		TopAd:          &BookListFragment{Template: "<p>QA top ad</p>"},
		BottomAd:       &BookListFragment{Template: "<p>QA bottom ad</p>"},
		FooterNote:     &BookListFragment{Template: "<p>QA footer note</p>"},
	}
}

func ptrBookViewTemplateLink(link BookListLink) *BookListLink { return &link }

func renderBookViewTemplateFixture(t *testing.T, view BookViewView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderBookView(&body, view); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func TestBookViewTemplateCompleteOrderAndEscaping(t *testing.T) {
	view := bookViewTemplateFixture()
	for _, custom := range []bool{false, true} {
		if custom {
			view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-qa-book-shell="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
		}
		output := renderBookViewTemplateFixture(t, view)
		previous := -1
		for _, marker := range []string{"QA top ad", "QA recycle notice", `data-view-slot="heading"`, `data-view-slot="metadata"`, `data-view-slot="content"`, `data-view-slot="body-links"`, `data-view-slot="vote"`, `data-view-slot="lock"`, `data-view-slot="author"`, `data-view-slot="actions"`, `data-view-slot="previous-next"`, `data-view-slot="reply-entry"`, `data-view-slot="replies"`, `data-view-slot="reply-pages"`, `data-view-slot="reply-tools"`, "QA bottom ad", `data-view-slot="return"`, "QA footer note"} {
			index := strings.Index(output, marker)
			if index <= previous {
				t.Fatalf("missing or reordered %q, custom=%v", marker, custom)
			}
			previous = index
		}
		for _, marker := range []string{"QA &lt;title&gt;", "QA &lt;author&gt;", "QA &lt;signature&gt;", "QA avatar", "QA online", "QA member", "QA level", "QA medal", "QA blog", "QA album", "QA bounty", "QA gift", "QA post reward", "QA vote option", "QA vote seven", "QA main body", "QA reply body", "QA reply reward", "QA attachments", "QA quote", ">8F<", `data-vote-id="7"`, `data-reply-id="205"`, `data-view-outcome="READY"`, `data-post-id="101"`, `data-view-content="body"`, `data-tools="return"`, BookViewStylesheetPath} {
			if !strings.Contains(output, marker) {
				t.Fatalf("missing complete detail item %q", marker)
			}
		}
		if strings.Count(output, `data-native-slot="body"`) != 1 || strings.Count(output, `class="kl-native-search"`) != 1 || strings.Count(output, "<svg ") != 1 || strings.Contains(output, ".aspx") || strings.Contains(output, "<author>") {
			t.Fatal("body/header/search duplicated, historical URL or unescaped author")
		}
	}
}

func TestBookViewTemplateNativeFormsAndSortedHidden(t *testing.T) {
	form := &BookViewForm{
		ActionURL: "/bbs/view.html?siteid=1000&classid=12&id=101", SubmitLabel: "QA native submit", Message: "QA native form",
		Hidden:       map[string]string{"siteid": "1000", "lpage": "3", "id": "101", "csrf": "test-only", "classid": "12", "action": "reply"},
		ContentLabel: "QA content", SecretLabel: "QA secret", SendMessageLabel: "QA notify", Tools: []BookListLink{{Key: "emoji", Label: "QA emoji", PendingReason: "Native emoji pending"}},
	}
	for _, confirmation := range []bool{false, true} {
		view := bookViewTemplateFixture()
		if confirmation {
			view = BookViewView{PageContext: view.PageContext, ID: view.ID, Outcome: BookViewConfirm, Message: "QA confirmation", ReturnLinks: view.ReturnLinks, Confirmation: form}
		} else {
			view.ReplyForm, view.ReplyPendingReason = form, ""
		}
		output := renderBookViewTemplateFixture(t, view)
		for _, marker := range []string{`method="post"`, `action="/bbs/view.html?siteid=1000&amp;classid=12&amp;id=101"`, `id="book-view-content" name="content" rows="5"`, `type="text" name="secret"`, `type="checkbox" name="sendmsg" value="1"`, "QA native submit", "QA emoji"} {
			if !strings.Contains(output, marker) {
				t.Fatalf("missing native form item %q", marker)
			}
		}
		previous := -1
		for _, key := range []string{"action", "classid", "csrf", "id", "lpage", "siteid"} {
			index := strings.Index(output, `type="hidden" name="`+key+`"`)
			if index <= previous {
				t.Fatalf("hidden fields not sorted at %q", key)
			}
			previous = index
		}
		if strings.Count(output, "<form ") != 1 || strings.Contains(output, `method="get"`) || strings.Contains(output, `href=""`) {
			t.Fatal("native form duplicated or inactive action became interactive")
		}
	}
}

func TestBookViewTemplatePendingActionsAreNotInteractive(t *testing.T) {
	output := renderBookViewTemplateFixture(t, bookViewTemplateFixture())
	for _, key := range []string{"topic", "medal", "blog", "album", "body-next", "vote-seven", "lock-more", "favorite", "report", "attachments", "reply-quote", "reply-page", "reply-all", "author-only"} {
		if !strings.Contains(output, `class="kl-view-pending" data-link-key="`+key+`" aria-disabled="true"`) || strings.Contains(output, `<a href="" data-link-key="`+key+`"`) {
			t.Fatalf("pending action %q became interactive", key)
		}
	}
	if strings.Contains(output, "<form ") {
		t.Fatal("pending reply capability rendered an active form")
	}
	for _, button := range bookViewOriginalNodes(t, output, "button") {
		if nodeAttr(button, "type") != "button" || !bookViewOriginalHasAttr(button, "hidden") ||
			(nodeAttr(button, "data-view-toggle") != "author" && nodeAttr(button, "data-view-toggle") != "more") {
			t.Fatal("pending capability rendered a button other than a hidden display-only toggle")
		}
	}
}

func TestBookViewTemplateLocalizedLabels(t *testing.T) {
	for _, language := range []struct{ lang, author, replies, views string }{
		{"0", "\u697c\u4e3b", "\u6700\u65b0\u56de\u590d", "\u4eba\u6c14"},
		{"1", "\u6a13\u4e3b", "\u6700\u65b0\u56de\u8986", "\u4eba\u6c23"},
		{"2", "Author", "Latest replies", "Popularity"},
	} {
		view := bookViewTemplateFixture()
		view.Lang = language.lang
		output := renderBookViewTemplateFixture(t, view)
		for _, label := range []string{language.author, language.replies, language.views} {
			if !strings.Contains(output, label) {
				t.Fatalf("language %s lost label %q", language.lang, label)
			}
		}
	}
}

func TestBookViewTemplateDeniedStatesHaveNoPrivateSlots(t *testing.T) {
	for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewPending, BookViewNotFound} {
		view := BookViewView{PageContext: PageContext{SiteID: "1000", Lang: "0"}, Outcome: state, Message: "QA safe state", ReturnLinks: []BookListLink{{Key: "return", Label: "QA safe return", URL: "/bbs/book_list.html?siteid=1000&page=3"}}}
		if state == BookViewLocked {
			view.LockReason = "QA safe lock reason"
		}
		output := renderBookViewTemplateFixture(t, view)
		for _, forbidden := range []string{`data-view-slot="content"`, `data-view-slot="author"`, `data-view-slot="replies"`, `data-view-slot="vote"`, "<form ", "<textarea", "<button"} {
			if strings.Contains(output, forbidden) {
				t.Fatalf("state %s exposed %q", state, forbidden)
			}
		}
		if !strings.Contains(output, "QA safe state") || !strings.Contains(output, "QA safe return") || !strings.Contains(output, `class="kl-native-search"`) {
			t.Fatal("safe state lost its explanation, return or common search")
		}
	}
}

func TestBookViewTemplateGuardsStalePrivateTemplateData(t *testing.T) {
	layout, err := newPageLayout(PageContext{SiteID: "1000", Lang: "0"}, "QA safe title")
	if err != nil {
		t.Fatal(err)
	}
	data := struct {
		BookViewView
		Layout                                              pageLayout
		Ready                                               bool
		Labels                                              map[string]string
		BodyHTML, TopHTML, BottomHTML, FooterHTML, DownHTML template.HTML
	}{BookViewView: bookViewTemplateFixture(), Layout: layout, Labels: map[string]string{"PageTitle": "QA safe title"}, BodyHTML: "PRIVATE BODY", TopHTML: "PRIVATE TOP", BottomHTML: "PRIVATE BOTTOM", FooterHTML: "PRIVATE FOOTER", DownHTML: "PRIVATE DOWN"}
	data.Outcome, data.Message = BookViewLocked, "QA lock state"
	parsed, err := template.ParseFS(files, "templates/layout.html", "templates/book_view.html")
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	if err := parsed.ExecuteTemplate(&body, "book_view.html", data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "QA lock state") || !strings.Contains(body.String(), `data-post-id=""`) {
		t.Fatal("locked template did not render the actual safe state")
	}
	for _, forbidden := range []string{"PRIVATE", "QA &lt;title&gt;", "QA &lt;author&gt;", "QA reply body", `data-view-slot="content"`, `data-view-slot="replies"`} {
		if strings.Contains(body.String(), forbidden) {
			t.Fatalf("locked template leaked stale %q", forbidden)
		}
	}
}

func TestBookViewTemplateReplyStatesAndDownFooter(t *testing.T) {
	for _, state := range []BookViewReplyState{BookViewRepliesEmpty, BookViewRepliesPending} {
		view := bookViewTemplateFixture()
		view.Replies, view.ReplyState, view.ReplyMessage = nil, state, "QA actual reply state"
		view.DownNavigation = &BookListFragment{Template: "<p>QA real down navigation</p>"}
		view.ReturnLinks = nil
		output := renderBookViewTemplateFixture(t, view)
		if !strings.Contains(output, `data-reply-state="`+string(state)+`"`) || !strings.Contains(output, "QA actual reply state") || strings.Contains(output, `data-reply-id="`) {
			t.Fatal("reply state rendered fake records")
		}
		if strings.Index(output, "QA bottom ad") > strings.Index(output, "QA real down navigation") || strings.Index(output, "QA real down navigation") > strings.Index(output, "QA footer note") || strings.Contains(output, `data-view-slot="return"`) {
			t.Fatal("down navigation lost its original footer order or was duplicated")
		}
	}
}

func TestBookViewTemplateScopedCompactAndResponsiveCSS(t *testing.T) {
	css, err := bookViewAssets.ReadFile("assets/book-view.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{".kl-native main.kl-native-main.kl-book-view--reference", "height: 32px", "min-width: 0", "overflow-wrap: anywhere", "max-width: 100%", "table-layout: fixed", "width: 50px", "max-width: 720px", "background: #f9f8f8", "box-shadow: 0 7px 17px #ccc", "@media (max-width: 480px)", "white-space: pre-wrap", "overflow-x: auto", "min-height: 100px !important", "height: auto !important", "resize: vertical"} {
		if !strings.Contains(string(css), rule) {
			t.Fatalf("missing compact/responsive rule %q", rule)
		}
	}
	if strings.Contains(string(css), "#header") || strings.Contains(string(css), ".kl-native-search") || strings.Contains(string(css), "width: 400%") {
		t.Fatal("detail CSS changed the common header or introduced fixed sliding geometry")
	}
}
