package httpapp

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func nativeAdminForumReplyEditDisplayFixture() NativeAdminForumReplyEditPresentation {
	return NativeAdminForumReplyEditPresentation{SiteID: 1, ActorID: 1000, BookID: "00037", ClassID: "+7", Content: "raw &amp; [b]reply[/b]", Token: "fixture-only-csrf", ReturnURL: "/bbs/guestlist.html?classid=%2B7", LoadTime: "0.5", Found: true}
}

func nativeAdminForumReplyEditDisplayRender(t *testing.T, p NativeAdminForumReplyEditPresentation) string {
	t.Helper()
	body, err := NewNativeAdminForumReplyEditDisplayPresenter()(p)
	if err != nil || body == "" {
		t.Fatalf("valid original editor failed: %v", err)
	}
	return body
}

func nativeAdminForumReplyEditDisplayNodes(t *testing.T, body string) map[string]*html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	result := make(map[string]*html.Node)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for _, a := range n.Attr {
			if a.Key == "id" {
				if result[a.Val] != nil {
					t.Fatalf("duplicate actual ID: %s", a.Val)
				}
				result[a.Val] = n
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	return result
}

func nativeAdminForumReplyEditDisplayAttr(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nativeAdminForumReplyEditDisplayHasAttr(n *html.Node, key string) bool {
	if n == nil {
		return false
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func nativeAdminForumReplyEditDisplayAssertUsable(t *testing.T, nodes map[string]*html.Node) {
	t.Helper()
	for _, id := range []string{"bt_ok", "Button1", "FreeTextBox1"} {
		if nodes[id] == nil || nativeAdminForumReplyEditDisplayHasAttr(nodes[id], "disabled") || nativeAdminForumReplyEditDisplayHasAttr(nodes[id], "readonly") {
			t.Fatal("original editor/save/return was removed or disabled", id)
		}
	}
}

func TestNativeAdminForumReplyEditDisplayOriginalStructureAndControls(t *testing.T) {
	body := nativeAdminForumReplyEditDisplayRender(t, nativeAdminForumReplyEditDisplayFixture())
	nodes := nativeAdminForumReplyEditDisplayNodes(t, body)
	for _, fragment := range []string{"/NetCSS/style.css", "/NetImages/main_title_01.gif", "/NetImages/main_title_02.gif", "/NetImages/main_title_03.gif", "/NetImages/i08.gif", `class="TABLE6"`, `class="column"`, `class="fh3"`, "height:274px;width:614px", "\u7f16\u8f91\u56de\u590d\u5185\u5bb9", "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a0.5"} {
		if !strings.Contains(body, fragment) {
			t.Fatal("original layout/control missing", fragment)
		}
	}
	if nodes["FreeTextBox1"] == nil || nodes["FreeTextBox1"].Data != "textarea" || nativeAdminForumReplyEditDisplayAttr(nodes["FreeTextBox1"], "name") != "FreeTextBox1" {
		t.Fatal("original plain TextBox replaced with a rich/post editor")
	}
	for _, pair := range [][2]string{{"bt_ok", "save"}, {"Button1", "return"}} {
		button := nodes[pair[0]]
		if button == nil || button.Data != "input" || nativeAdminForumReplyEditDisplayAttr(button, "type") != "submit" || nativeAdminForumReplyEditDisplayAttr(button, "name") != "" || nativeAdminForumReplyEditDisplayAttr(button, "value") != nativeAdminForumReplyEditDisplayLabel(pair[1]) || nativeAdminForumReplyEditDisplayAttr(button, "class") != "bt" {
			t.Fatal("native original submit event lost", pair)
		}
	}
	if strings.Index(body, `id="bt_ok"`) >= strings.Index(body, `id="Button1"`) || strings.Contains(body, "contenteditable") || strings.Contains(body, "__VIEWSTATE") || strings.Contains(body, ".aspx") {
		t.Fatal("original control order or native-only boundary changed")
	}
}

func TestNativeAdminForumReplyEditDisplayQueryUsesReplyIDAndOriginalReturn(t *testing.T) {
	p := nativeAdminForumReplyEditDisplayFixture()
	body := nativeAdminForumReplyEditDisplayRender(t, p)
	nodes := nativeAdminForumReplyEditDisplayNodes(t, body)
	u, err := url.Parse(nativeAdminForumReplyEditDisplayAttr(nodes["form1"], "action"))
	if err != nil || u.Path != "/bbs/admin_modifyUser.html" || u.Query().Get("bookid") != p.BookID || u.Query().Get("classid") != p.ClassID || len(u.Query()) != 2 {
		t.Fatal("selected original reply/return IDs normalized or replaced")
	}
	if strings.Contains(body, `name="bookid"`) || strings.Contains(body, `name="classid"`) || strings.Contains(body, "history.go") {
		t.Fatal("posted ID or unrelated browser-history return invented")
	}
	if nativeAdminForumReplyEditDisplayAttr(nodes["csrf"], "name") != "csrf" || nativeAdminForumReplyEditDisplayAttr(nodes["csrf"], "value") != p.Token || strings.Count(body, `name="csrf"`) != 1 || strings.Contains(u.RawQuery, p.Token) {
		t.Fatal("unique body-only CSRF lost")
	}
}

func TestNativeAdminForumReplyEditDisplayPlainTextareaPreservesContent(t *testing.T) {
	for _, content := range []string{"", "[b]raw[/b] &amp; &quot;", "</textarea><script>alert(1)</script>", "\nleading", "\r\nleading\r\nsecond", "\rleading\nsecond", "  untouched  ", "\u4e2d\u6587 $ &&"} {
		p := nativeAdminForumReplyEditDisplayFixture()
		p.Content = content
		body := nativeAdminForumReplyEditDisplayRender(t, p)
		nodes := nativeAdminForumReplyEditDisplayNodes(t, body)
		var text strings.Builder
		for n := nodes["FreeTextBox1"].FirstChild; n != nil; n = n.NextSibling {
			if n.Type != html.TextNode {
				t.Fatal("textarea content became active markup")
			}
			text.WriteString(n.Data)
		}
		// The HTML parser normalizes newlines; the source string is never edited.
		want := strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
		if text.String() != want || p.Content != content {
			t.Fatalf("original raw textarea changed: got %q want %q", text.String(), want)
		}
	}
}

func TestNativeAdminForumReplyEditDisplayMissingBlankRowKeepsSaveAndReturn(t *testing.T) {
	for _, id := range []string{"", "9999"} {
		p := nativeAdminForumReplyEditDisplayFixture()
		p.BookID, p.Found, p.Content = id, false, ""
		body := nativeAdminForumReplyEditDisplayRender(t, p)
		nodes := nativeAdminForumReplyEditDisplayNodes(t, body)
		nativeAdminForumReplyEditDisplayAssertUsable(t, nodes)
	}
}

func TestNativeAdminForumReplyEditDisplayHonestWarningsAndFailure(t *testing.T) {
	p := nativeAdminForumReplyEditDisplayFixture()
	p.ScopeWarning = "\u4f60\u6ca1\u6709\u6743\u9650\uff01"
	p.Message = "unconfirmed <write> & failure"
	body := nativeAdminForumReplyEditDisplayRender(t, p)
	if !strings.Contains(body, "\u4f60\u6ca1\u6709\u6743\u9650\uff01") || !strings.Contains(body, `data-reply-edit-saved="false"`) || !strings.Contains(body, "unconfirmed &lt;write&gt; &amp; failure") {
		t.Fatal("scope warning changed admission or failure became success/markup")
	}
	nativeAdminForumReplyEditDisplayAssertUsable(t, nativeAdminForumReplyEditDisplayNodes(t, body))
	p.Saved, p.Message = true, "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01"
	if !strings.Contains(nativeAdminForumReplyEditDisplayRender(t, p), `data-reply-edit-saved="true"`) {
		t.Fatal("confirmed backend message not presented")
	}
}

func TestNativeAdminForumReplyEditDisplayNativeActionIsNotButtonCaption(t *testing.T) {
	body := nativeAdminForumReplyEditDisplayRender(t, nativeAdminForumReplyEditDisplayFixture())
	nodes := nativeAdminForumReplyEditDisplayNodes(t, body)
	action := nodes["native-reply-edit-action"]
	if nativeAdminForumReplyEditDisplayAttr(action, "name") != "action" || nativeAdminForumReplyEditDisplayAttr(action, "type") != "hidden" || nativeAdminForumReplyEditDisplayAttr(action, "value") != "" || nativeAdminForumReplyEditDisplayAttr(action, "disabled") != "disabled" || strings.Count(body, `name="action"`) != 1 {
		t.Fatal("button caption was substituted for the exact native event")
	}
	if strings.Contains(body, "fetch(") || strings.Contains(body, "requestSubmit(") || strings.Contains(body, "__doPostBack") {
		t.Fatal("second request or WebForms event protocol added")
	}
}

func TestNativeAdminForumReplyEditDisplayReturnTransportScriptContract(t *testing.T) {
	// Source assertions only; the separate Node tests execute DOM doubles.
	for _, fragment := range []string{"event.submitter", "submitter.id === 'bt_ok'", "submitter.id === 'Button1'", "action.value = command", "action.disabled = false", "content.disabled = command === 'return'", "event.preventDefault()"} {
		if !strings.Contains(nativeAdminForumReplyEditDisplayJS, fragment) {
			t.Fatal("original single-submit/save/return transport missing", fragment)
		}
	}
	for _, forbidden := range []string{"content.value =", ".trim(", "decode", "encode", "form.action =", "fetch(", "requestSubmit("} {
		if strings.Contains(nativeAdminForumReplyEditDisplayJS, forbidden) {
			t.Fatal("original raw content/action or one-request boundary changed", forbidden)
		}
	}
}

func TestNativeAdminForumReplyEditDisplayRejectsSingleInvalidInputNoPartialBody(t *testing.T) {
	for _, change := range []func(*NativeAdminForumReplyEditPresentation){
		func(p *NativeAdminForumReplyEditPresentation) { p.SiteID = 0 },
		func(p *NativeAdminForumReplyEditPresentation) { p.ActorID = 0 },
		func(p *NativeAdminForumReplyEditPresentation) { p.Token = "" },
		func(p *NativeAdminForumReplyEditPresentation) { p.Token += "\x00" },
		func(p *NativeAdminForumReplyEditPresentation) { p.Content = "\xff" },
		func(p *NativeAdminForumReplyEditPresentation) { p.BookID = "1&parent=2" },
		func(p *NativeAdminForumReplyEditPresentation) { p.ClassID = "1?sid=private" },
		func(p *NativeAdminForumReplyEditPresentation) { p.ReturnURL = "/bbs/viewUser.html?bookid=7" },
		func(p *NativeAdminForumReplyEditPresentation) { p.ReturnURL += "&sid=private" },
		func(p *NativeAdminForumReplyEditPresentation) { p.Saved = true },
		func(p *NativeAdminForumReplyEditPresentation) {
			p.Message = "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01"
		},
		func(p *NativeAdminForumReplyEditPresentation) { p.ScopeWarning = "invented admission" },
		func(p *NativeAdminForumReplyEditPresentation) { p.BookID = "" },
	} {
		p := nativeAdminForumReplyEditDisplayFixture()
		nativeAdminForumReplyEditDisplayRender(t, p)
		change(&p)
		body, err := NewNativeAdminForumReplyEditDisplayPresenter()(p)
		if err == nil || len(bytes.TrimSpace([]byte(body))) != 0 {
			t.Fatal("invalid projection accepted or wrote a partial private body")
		}
	}
}
