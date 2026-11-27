package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func bookRepliesOriginalNodes(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && match(node) {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return nodes
}

func bookRepliesOriginalOne(t *testing.T, root *html.Node, key, value string) *html.Node {
	t.Helper()
	nodes := bookRepliesOriginalNodes(root, func(node *html.Node) bool { return nodeAttr(node, key) == value })
	if len(nodes) != 1 {
		t.Fatalf("original node %s=%q count=%d", key, value, len(nodes))
	}
	return nodes[0]
}

func bookRepliesOriginalDocument(t *testing.T, output string) layoutDocument {
	t.Helper()
	doc, err := readLayoutDocument([]byte(output))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestBookRepliesOriginalLayoutKeepsSourceOrderAndNoReadyCard(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, custom := range []bool{false, true} {
			view := bookRepliesTemplateFixture()
			view.Lang, view.Header = lang, fixtureNativeHeader()
			view.Stylesheets = []string{"/Template/default/default.css"}
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			before := CloneBookRepliesView(view)
			output := renderBookRepliesTemplateFixture(t, view)
			doc := bookRepliesOriginalDocument(t, output)
			body := doc.slots["body"]
			if body == nil || !nodeClass(body, "kl-book-replies--reference") {
				t.Fatal("ready reply list lost its original body skin")
			}
			for _, class := range []string{"kl-native-card", "kl-replies-author-id"} {
				if len(bookRepliesOriginalNodes(body, func(n *html.Node) bool { return nodeClass(n, class) })) != 0 {
					t.Fatalf("ready reply list regained redesigned %s", class)
				}
			}
			if len(bookRepliesOriginalNodes(body, func(n *html.Node) bool { return n.Data == "h1" })) != 0 {
				t.Fatal("ready reply list introduced a topic h1/author-ID summary")
			}
			heading := bookRepliesOriginalOne(t, body, "data-replies-slot", "heading")
			if !nodeClass(heading, "kl-native-visually-hidden") || !strings.Contains(bookRepliesNodeText(heading), view.PostTitle) {
				t.Fatal("actual topic/query context was removed instead of retained accessibly")
			}
			top := bookRepliesOriginalOne(t, body, "data-replies-slot", "top-tools")
			groups := bookRepliesOriginalNodes(top, func(n *html.Node) bool { return nodeClass(n, "bt4") })
			if !nodeClass(top, "btBox") || len(groups) != 1 || len(bookRepliesOriginalNodes(groups[0], func(n *html.Node) bool { return n.Data == "a" })) != 4 {
				t.Fatal("original top btBox/bt4 four read actions changed")
			}
			comments := bookRepliesOriginalOne(t, body, "id", "comments")
			post := bookRepliesOriginalOne(t, comments, "id", "comment-post")
			titles := bookRepliesOriginalNodes(post, func(n *html.Node) bool { return n.Data == "h3" })
			publish := map[string]string{"0": "\u53d1\u8868\u56de\u590d", "1": "\u767c\u8868\u56de\u8986", "2": "Publish reply"}
			if !nodeClass(comments.Parent, "pj") || len(titles) != 1 || strings.TrimSpace(bookRepliesNodeText(titles[0])) != publish[lang] ||
				len(bookRepliesOriginalNodes(post, func(n *html.Node) bool {
					return n.Data == "form" || n.Data == "input" || n.Data == "textarea" || n.Data == "button"
				})) != 0 {
				t.Fatal("comments lost its original placement or invented a write form")
			}
			position := -1
			for _, marker := range []string{`data-replies-slot="top-tools"`, `id="comments"`, `id="bbsrelist"`, `data-replies-slot="pagination"`, "QA bottom advertisement", `data-replies-slot="return"`, "QA original footer note"} {
				next := strings.Index(output, marker)
				if next <= position {
					t.Fatalf("original reply-list section order changed at %q", marker)
				}
				position = next
			}
			bottom := bookRepliesOriginalOne(t, body, "data-replies-slot", "return")
			if !nodeClass(bottom, "btBox") || len(bookRepliesOriginalNodes(bottom, func(n *html.Node) bool { return nodeClass(n, "bt2") })) != 1 {
				t.Fatal("original bottom btBox/bt2 was replaced")
			}
			for _, slot := range []string{"header", "body", "footer"} {
				if strings.Count(output, `data-native-slot="`+slot+`"`) != 1 {
					t.Fatalf("protected slot duplicated or omitted: %s", slot)
				}
			}
			if !reflect.DeepEqual(view, before) || strings.Contains(output, "<nickname>") || strings.Contains(output, "<signature>") {
				t.Fatal("original projection mutated the provider or lost escaping")
			}
		}
	}
}

func TestBookRepliesOriginalRowsUseProvidedFloorsDatesAndIcons(t *testing.T) {
	for _, language := range []struct{ lang, sofa, third string }{
		{"0", "\u6c99\u53d1", "\u5730\u677f"}, {"1", "\u6c99\u767c", "\u5730\u677f"}, {"2", "1F", "3F"},
	} {
		view := bookRepliesTemplateFixture()
		view.Lang = language.lang
		view.Rows[0].Floor = "204"
		view.Rows[1].Floor, view.Rows[1].Date = "1", "2026-11-16 12:34:56"
		view.Rows[2].Floor, view.Rows[2].Date = "3", "2026-02-30 12:34:56"
		view.Rows[3].Floor = "017"
		view.Rows[1].Author.Icons = []BookViewImage{
			{URL: "/Template/default/useinfo/miss-off.png", Alt: "QA supplied sex icon"},
			{URL: "/NetImages/badge.gif", Alt: "QA supplied unrelated icon"},
		}
		view.Rows[0].Author.Avatar = nil
		before := CloneBookRepliesView(view)
		output := renderBookRepliesTemplateFixture(t, view)
		doc := bookRepliesOriginalDocument(t, output)
		list := bookRepliesOriginalOne(t, doc.slots["body"], "id", "bbsrelist")
		rows := bookRepliesOriginalNodes(list, func(n *html.Node) bool { return nodeAttr(n, "data-reply-id") != "" })
		if len(rows) != len(view.Rows) || len(rows) <= 5 {
			t.Fatal("original reply list lost rows or adopted detail's five-row limit")
		}
		for index, row := range rows {
			class := "line4"
			if index%2 != 0 {
				class = "line5"
			}
			if !nodeClass(row, class) || nodeAttr(row, "data-reply-id") != view.Rows[index].ID || nodeAttr(row, "data-reply-floor") != view.Rows[index].Floor {
				t.Fatal("original alternating row changed producer order, pin displacement, or raw floor")
			}
			tables := bookRepliesOriginalNodes(row, func(n *html.Node) bool { return nodeClass(n, "kl-replies-table") })
			cells := bookRepliesOriginalNodes(row, func(n *html.Node) bool { return n.Data == "td" })
			if len(tables) != 1 || len(cells) != 2 || !nodeClass(cells[0], "kl-replies-avatar-column") || !nodeClass(cells[1], "kl-replies-row-main") {
				t.Fatal("reply row lost its original left avatar/floor and right content table")
			}
		}
		for index, expected := range map[int]string{0: "204", 1: language.sofa, 2: language.third, 3: "017"} {
			floors := bookRepliesOriginalNodes(rows[index], func(n *html.Node) bool { return nodeClass(n, "kl-replies-floor") })
			if len(floors) != 1 || strings.TrimSpace(bookRepliesNodeText(floors[0])) != expected {
				t.Fatal("provided floor was recomputed from row index/count/ID or an unknown value was guessed")
			}
		}
		for index, expected := range map[int]string{1: "11-16 12:34", 2: "2026-02-30 12:34:56"} {
			times := bookRepliesOriginalNodes(rows[index], func(n *html.Node) bool { return n.Data == "time" })
			if len(times) != 1 || !nodeClass(times[0], "right") || bookRepliesNodeText(times[0]) != expected || nodeAttr(times[0], "data-reply-date") != view.Rows[index].Date {
				t.Fatal("reply date changed timezone/raw source or guessed an invalid calendar value")
			}
		}
		icons := bookRepliesOriginalNodes(rows[1], func(n *html.Node) bool { return nodeClass(n, "kl-replies-author-icon") })
		if len(icons) != 2 || !nodeClass(icons[0], "Sex") || nodeClass(icons[1], "Sex") ||
			nodeAttr(icons[0], "src") != view.Rows[1].Author.Icons[0].URL || nodeAttr(icons[1], "src") != view.Rows[1].Author.Icons[1].URL {
			t.Fatal("source-proven sex icon hooks changed generic icons, order, or actual URLs")
		}
		if len(bookRepliesOriginalNodes(rows[0], func(n *html.Node) bool { return nodeClass(n, "kl-replies-avatar") })) != 0 || !reflect.DeepEqual(view, before) {
			t.Fatal("renderer fabricated a missing avatar or mutated producer state")
		}
	}
}

func TestBookRepliesOriginalMissingCapabilitiesStayPendingAndReadOnly(t *testing.T) {
	view := bookRepliesTemplateFixture()
	before := CloneBookRepliesView(view)
	doc := bookRepliesOriginalDocument(t, renderBookRepliesTemplateFixture(t, view))
	forms := bookRepliesOriginalNodes(doc.slots["body"], func(n *html.Node) bool { return n.Data == "form" })
	if len(forms) != 1 || nodeAttr(forms[0], "method") != "get" || nodeAttr(forms[0], "action") != BookRepliesPath {
		t.Fatal("missing SubmitService became a form or changed the actual GET jump")
	}
	for _, key := range []string{"reply", "attachments", "profile"} {
		nodes := bookRepliesOriginalNodes(doc.slots["body"], func(n *html.Node) bool { return nodeAttr(n, "data-link-key") == key })
		if len(nodes) == 0 {
			t.Fatalf("missing %s capability was deleted instead of explained", key)
		}
		for _, node := range nodes {
			if node.Data != "span" || nodeAttr(node, "aria-disabled") != "true" {
				t.Fatalf("missing %s capability became an active link", key)
			}
		}
	}
	if !reflect.DeepEqual(view, before) {
		t.Fatal("pending original capabilities mutated producer facts")
	}

	// An admitted same-site author profile is a read capability, not a write action.
	admitted := bookRepliesTemplateFixture()
	profile := BookListLink{Key: "profile", Label: "Actual author profile", URL: "/bbs/userinfo.html?siteid=1000&touserid=42"}
	admitted.Rows[0].Author.Links[0] = profile
	admittedBefore := CloneBookRepliesView(admitted)
	var admittedOutput bytes.Buffer
	if err := RenderBookReplies(&admittedOutput, admitted); err != nil || admittedOutput.Len() == 0 || !reflect.DeepEqual(admitted, admittedBefore) {
		t.Fatalf("original same-site author profile was rejected or mutated: %v", err)
	}
	admittedDoc := bookRepliesOriginalDocument(t, admittedOutput.String())
	row := bookRepliesOriginalOne(t, admittedDoc.slots["body"], "data-reply-id", admitted.Rows[0].ID)
	links := bookRepliesOriginalNodes(row, func(n *html.Node) bool {
		return n.Data == "a" && nodeAttr(n, "href") == profile.URL
	})
	if len(links) != 2 {
		t.Fatal("admitted profile lost original avatar/nickname anchors")
	}

	for _, change := range []func(*BookRepliesView){
		func(v *BookRepliesView) {
			v.Rows[0].Actions[0] = BookListLink{Key: "delete", Label: "Must remain blocked", URL: "/bbs/book_re_del.html?siteid=1000&classid=9&id=101&reid=201"}
		},
		func(v *BookRepliesView) {
			v.Rows[0].Author.Links[0] = BookListLink{Key: "profile", Label: "Wrong author must remain blocked", URL: "/bbs/userinfo.html?siteid=1000&touserid=43"}
		},
		func(v *BookRepliesView) {
			v.Rows[0].Author.Links[0] = BookListLink{Key: "profile", Label: "Wrong site must remain blocked", URL: "/bbs/userinfo.html?siteid=1001&touserid=42"}
		},
		func(v *BookRepliesView) {
			v.Rows[0].Author.Links[0] = BookListLink{Key: "profile", Label: "Private query must remain blocked", URL: "/bbs/userinfo.html?siteid=1000&touserid=42&sid=private"}
		},
		func(v *BookRepliesView) {
			v.Rows[0].Author.Links[0] = BookListLink{Key: "profile", Label: "Encoded private query must remain blocked", URL: "/bbs/userinfo.html?siteid=1000&touserid=42&%73id=private"}
		},
		func(v *BookRepliesView) {
			v.Rows[0].Author.Links[0] = BookListLink{Key: "profile", Label: "Duplicate query must remain blocked", URL: "/bbs/userinfo.html?siteid=1000&touserid=42&touserid=42"}
		},
		func(v *BookRepliesView) {
			v.Rows[0].Author.Links = []BookListLink{profile, profile}
		},
	} {
		blocked := bookRepliesTemplateFixture()
		change(&blocked)
		blockedBefore := CloneBookRepliesView(blocked)
		var output bytes.Buffer
		if err := RenderBookReplies(&output, blocked); err == nil || output.Len() != 0 || !reflect.DeepEqual(blocked, blockedBefore) {
			t.Fatal("original display bypassed the existing same-site read-only capability validation")
		}
	}
}

func TestBookRepliesOriginalControlIDsStayProtectedAndAtomic(t *testing.T) {
	for _, id := range []string{"comments", "comment-post", "bbsrelist", "COMMENTS", "book-replies-page"} {
		for _, fragment := range []bool{false, true} {
			view := bookRepliesTemplateFixture()
			markup := `<p id="` + id + `">Cannot override original controls</p>`
			if fragment {
				view.TopAd = &BookListFragment{Template: markup}
			} else {
				view.Rows[0].Content = &BookViewContent{HTML: markup}
			}
			before := CloneBookRepliesView(view)
			var output bytes.Buffer
			if err := RenderBookReplies(&output, view); err == nil || output.Len() != 0 || !reflect.DeepEqual(view, before) {
				t.Fatalf("source %s bypassed protected original IDs, partial output, or clone boundary", id)
			}
		}
	}
}

func TestBookRepliesOriginalNonReadyPreservesAdmittedMemberShell(t *testing.T) {
	for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewPending, BookViewNotFound} {
		view := bookRepliesTemplateFixture()
		view.PageContext = fixtureNativeHeaderMemberPage()
		view.Outcome, view.Message = state, "QA safe original gate"
		view.PostTitle = "PRIVATE REPLY TOPIC"
		view.Rows[0].Author.Nickname = "PRIVATE REPLY AUTHOR"
		view.CustomLayout = &NativePageLayout{Template: "INVALID PRIVATE CUSTOM BODY"}
		before := CloneBookRepliesView(view)
		output := renderBookRepliesTemplateFixture(t, view)
		doc := bookRepliesOriginalDocument(t, output)
		body := doc.slots["body"]
		if nodeClass(body, "kl-book-replies--reference") || strings.Contains(renderHTMLNode(body), "PRIVATE") ||
			len(bookRepliesOriginalNodes(body, func(n *html.Node) bool {
				return n.Data == "form" || nodeAttr(n, "id") == "comments" || nodeAttr(n, "id") == "bbsrelist"
			})) != 0 {
			t.Fatal("non-ready body resurrected a private original list/editor/custom layout")
		}
		if !strings.Contains(renderHTMLNode(body), "QA safe original gate") || !strings.Contains(renderHTMLNode(body), "QA return topic") ||
			!strings.Contains(renderHTMLNode(doc.slots["header"]), "data-header-member") || !reflect.DeepEqual(view, before) {
			t.Fatal("safe rejection lost its real returns/admitted member shell or changed the producer")
		}
		public := view.PageContext
		public.SID, public.ClassID = "", ""
		bookViewPublicMemberAssertPublicHeaderSIDContract(t, output, public)
	}
}
