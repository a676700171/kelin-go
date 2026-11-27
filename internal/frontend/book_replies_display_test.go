package frontend

import (
	"bytes"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestBookRepliesNativeAuthorProfilePreservesOriginalPlacement(t *testing.T) {
	view := bookRepliesTemplateFixture()
	profile := "/bbs/userinfo.html?siteid=1000&touserid=42"
	for i := range view.Rows {
		view.Rows[i].Author.Links = []BookListLink{{Key: "profile", Label: "Actual profile", URL: profile}}
	}
	before := CloneBookRepliesView(view)
	output := renderBookRepliesTemplateFixture(t, view)
	doc := bookRepliesOriginalDocument(t, output)
	rows := bookRepliesOriginalNodes(doc.slots["body"], func(n *html.Node) bool { return nodeAttr(n, "data-reply-id") != "" })
	if len(rows) != len(view.Rows) {
		t.Fatal("native profile changed original row count")
	}
	for _, row := range rows {
		links := bookRepliesOriginalNodes(row, func(n *html.Node) bool { return n.Data == "a" && nodeAttr(n, "href") == profile })
		if len(links) != 2 || len(bookRepliesOriginalNodes(row, func(n *html.Node) bool { return n.Data == "table" })) != 1 {
			t.Fatal("native profile lost original avatar/nickname anchors or table placement")
		}
	}
	if !reflect.DeepEqual(view, before) {
		t.Fatal("profile rendering mutated producer facts")
	}
}

func TestBookRepliesNativeAuthorProfileRejectsNonOriginalBoundary(t *testing.T) {
	view := bookRepliesTemplateFixture()
	for _, target := range []string{
		"/bbs/userinfo.html?siteid=1001&touserid=42", "/bbs/userinfo.html?siteid=1000&touserid=43",
		"/bbs/userinfo.html?siteid=1000&touserid=0", "/bbs/userinfo.html?siteid=1000&touserid=042",
		"/bbs/userinfo.html?siteid=1000&touserid=-1", "/bbs/userinfo.html?siteid=1000&touserid=42&sid=private",
		"/bbs/userinfo.html?siteid=1000&touserid=42&%73id=private", "/bbs/userinfo.html?siteid=1000&touserid=42&action=delete",
		"/bbs/userinfo.html?siteid=1000&touserid=42&backurl=/admin/index.html",
		"/bbs/userinfo.html?siteid=1000&touserid=42&touserid=42", "/bbs/userinfo.html?siteid=1000&touserid=42#profile",
		"/bbs/%75serinfo.html?siteid=1000&touserid=42", "/bbs/userinfo.aspx?siteid=1000&touserid=42",
		"/wapuserinfo.html?siteid=1000&touserid=42", "https://example.test/bbs/userinfo.html?siteid=1000&touserid=42",
		"//example.test/bbs/userinfo.html?siteid=1000&touserid=42",
	} {
		t.Run(target, func(t *testing.T) {
			author := cloneBookViewAuthor(view.Rows[0].Author)
			author.Links = []BookListLink{{Key: "profile", Label: "Actual profile", URL: target}}
			if err := validateBookRepliesAuthor(author, view); err == nil {
				t.Fatal("non-original author profile admitted")
			}
		})
	}
	author := cloneBookViewAuthor(view.Rows[0].Author)
	link := BookListLink{Key: "profile", Label: "Actual profile", URL: "/bbs/userinfo.html?siteid=1000&touserid=42"}
	author.Links = []BookListLink{link, link}
	if err := validateBookRepliesAuthor(author, view); err == nil {
		t.Fatal("duplicate author navigation key admitted")
	}
	author.Links = nil
	author.Fields = []BookViewField{{Key: "profile", Label: "Profile", Link: &link}}
	if err := validateBookRepliesAuthor(author, view); err == nil {
		t.Fatal("narrow Author.Links permission widened author Fields")
	}
}

func bookRepliesOriginalQuoteFixture() string {
	return `<div class="huifu">@<a href="/bbs/userinfo.html?siteid=1000&amp;touserid=99">member&lt;name&gt;</a>` +
		"\uff1aoriginal quoted text" + `<span class="right">#8</span></div><p>actual reply</p>`
}

func TestBookRepliesOriginalQuotePreservesMarkupAndReadTarget(t *testing.T) {
	view := bookRepliesTemplateFixture()
	content := &BookViewContent{HTML: bookRepliesOriginalQuoteFixture()}
	before := *content
	output, err := renderBookRepliesContextContent(content, view)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`<div class="huifu">@<a href=`, `touserid=99`, `member&lt;name&gt;`, `<span class="right">#8</span></div>`, `<p>actual reply</p>`} {
		if !strings.Contains(string(output), marker) {
			t.Fatalf("original quote lost %s", marker)
		}
	}
	if *content != before || strings.Contains(string(output), "kl-native-card") || strings.Contains(string(output), "style=") {
		t.Fatal("quote was mutated or redesigned")
	}
	view.Rows[0].Content = content
	view.TopAd = &BookListFragment{Template: content.HTML}
	full := renderBookRepliesTemplateFixture(t, view)
	if strings.Count(full, `<div class="huifu">`) != 2 {
		t.Fatal("row and original display fragment do not share the native quote boundary")
	}
}

func TestBookRepliesOriginalQuoteRejectsExpandedMarkupAtomically(t *testing.T) {
	source := bookRepliesOriginalQuoteFixture()
	for _, input := range []string{
		strings.Replace(source, `class="huifu"`, `class="huifu arbitrary"`, 1),
		strings.Replace(source, `class="huifu"`, `class="huifu" style="color:red"`, 1),
		strings.Replace(source, `class="huifu"`, `class="huifu" id="quote"`, 1),
		strings.Replace(source, `class="right"`, `class="right arbitrary"`, 1),
		strings.Replace(source, `class="right"`, `class="right" style="color:red"`, 1),
		strings.Replace(source, `#8`, `#-8`, 1), strings.Replace(source, `#8`, `<b>#8</b>`, 1),
		strings.Replace(source, `</span></div>`, `</span>tail</div>`, 1),
		strings.Replace(source, `>@<a`, `>prefix@<a`, 1),
		strings.Replace(source, `touserid=99`, `touserid=99&amp;sid=private`, 1),
		strings.Replace(source, `siteid=1000`, `siteid=1001`, 1),
		strings.Replace(source, `/bbs/userinfo.html`, `https://example.test/bbs/userinfo.html`, 1),
		strings.Replace(source, `href=`, `onclick="alert(1)" href=`, 1),
		strings.Replace(source, `href=`, `class="arbitrary" href=`, 1),
		strings.Replace(source, `member&lt;name&gt;`, `<b>member</b>`, 1),
		strings.Replace(source, `<div`, `<script>alert(1)</script><div`, 1),
		`<span class="right">#8</span>`,
	} {
		t.Run(input, func(t *testing.T) {
			view := bookRepliesTemplateFixture()
			value, err := renderBookRepliesContextContent(&BookViewContent{HTML: input}, view)
			if err == nil || value != "" {
				t.Fatal("expanded quote was accepted or leaked partial content")
			}
			view.Rows[0].Content = &BookViewContent{HTML: input}
			var body bytes.Buffer
			if err := RenderBookReplies(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("invalid row quote leaked partial original page")
			}
			view.Rows[0].Content = &BookViewContent{HTML: "<p>safe</p>"}
			view.TopAd = &BookListFragment{Template: input}
			if err := RenderBookReplies(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("invalid display fragment quote leaked partial original page")
			}
		})
	}
}

func TestBookRepliesContextRetainsApprovedOriginalAvatar320Boundary(t *testing.T) {
	for _, source := range []string{
		`<img src="/NetImages/avatar.gif" alt="` + "\u5934\u50cf" + `" style="max-width:320;max-height:320;">`,
		`<img src="/NetImages/avatar.gif" style="max-width:320;max-height:320;" alt="` + "\u5934\u50cf" + `">`,
	} {
		content := &BookViewContent{HTML: source}
		value, err := renderBookRepliesContextContent(content, bookRepliesTemplateFixture())
		if err != nil || !strings.Contains(string(value), `style="max-width:320;max-height:320;"`) || content.HTML != source {
			t.Fatal("reply-local sanitizer lost the approved exact avatar320 tuple", err)
		}
		for _, expanded := range []string{
			strings.Replace(source, `max-width:320;`, `max-width:320px;`, 1),
			strings.Replace(source, `<img `, `<img title="extra" `, 1),
		} {
			value, err := renderBookRepliesContextContent(&BookViewContent{HTML: expanded}, bookRepliesTemplateFixture())
			if err == nil || value != "" {
				t.Fatal("reply-local sanitizer widened avatar320 attributes or style")
			}
		}
	}
}

func TestBookRepliesProfileFragmentDoesNotAllowPrivateOrExtraQueries(t *testing.T) {
	for _, suffix := range []string{"&sid=private", "&action=delete", "&backurl=/admin/index.html"} {
		view := bookRepliesTemplateFixture()
		profile := "/bbs/userinfo.html?siteid=1000&touserid=42" + suffix
		view.TopAd = &BookListFragment{Template: `<a href="` + strings.ReplaceAll(profile, "&", "&amp;") + `">profile</a>`}
		var output bytes.Buffer
		if err := RenderBookReplies(&output, view); err == nil || output.Len() != 0 {
			t.Fatal("profile display fragment widened native query permission")
		}
	}
	if bookRepliesProfileURL("/bbs/userinfo.html?"+url.Values{"siteid": {"1000"}, "touserid": {"99"}}.Encode(), "1000", "42") {
		t.Fatal("profile target became an unbound authenticated author")
	}
}
