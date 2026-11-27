package render

import (
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"

	nethtml "golang.org/x/net/html"
)

func nativeOriginalDisplayNodes(root *nethtml.Node, match func(*nethtml.Node) bool) []*nethtml.Node {
	var nodes []*nethtml.Node
	var walk func(*nethtml.Node)
	walk = func(node *nethtml.Node) {
		if match(node) {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return nodes
}

func nativeOriginalDisplayAttr(node *nethtml.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func nativeOriginalDisplayText(root *nethtml.Node) string {
	var out strings.Builder
	for _, node := range nativeOriginalDisplayNodes(root, func(n *nethtml.Node) bool { return n.Type == nethtml.TextNode }) {
		out.WriteString(node.Data)
	}
	return out.String()
}

func nativeOriginalDisplayDocument(t *testing.T, body string) *nethtml.Node {
	t.Helper()
	doc, err := nethtml.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func nativeOriginalDisplayOne(t *testing.T, root *nethtml.Node, attr, value string) *nethtml.Node {
	t.Helper()
	nodes := nativeOriginalDisplayNodes(root, func(n *nethtml.Node) bool {
		return n.Type == nethtml.ElementNode && nativeOriginalDisplayAttr(n, attr) == value
	})
	if len(nodes) != 1 {
		t.Fatalf("expected one %s=%q, found %d", attr, value, len(nodes))
	}
	return nodes[0]
}

func nativeOriginalDisplayPosition(t *testing.T, root, target *nethtml.Node) int {
	t.Helper()
	for i, node := range nativeOriginalDisplayNodes(root, func(*nethtml.Node) bool { return true }) {
		if node == target {
			return i
		}
	}
	t.Fatal("original display node missing")
	return -1
}

func nativeOriginalDisplayControls(form *nethtml.Node) []string {
	var result []string
	for _, n := range nativeOriginalDisplayNodes(form, func(n *nethtml.Node) bool {
		return n.Type == nethtml.ElementNode && (n.Data == "input" || n.Data == "textarea" || n.Data == "select" || n.Data == "button")
	}) {
		result = append(result, n.Data+":"+nativeOriginalDisplayAttr(n, "type")+":"+nativeOriginalDisplayAttr(n, "name"))
	}
	return result
}

func nativeOriginalDisplayCharPage(kind string) AdminNativeCharReplacePage {
	return AdminNativeCharReplacePage{
		Kind: kind, SiteID: "1000", Token: "fixture-real-csrf", ContextPage: 2,
		Loaded: true, Num: 2, BatchRows: []int{1, 2},
		Record: repository.NativeCharReplaceRecord{
			Rule:     auth.NativeCharReplaceRule{ID: 4, SiteID: 1000, Old: legacy.TextFromString("literal &lt;<old>"), New: legacy.TextFromString("literal &amp;<new>")},
			Revision: strings.Repeat("a", 64),
		},
	}
}

func TestNativeAdminOriginalCharHeadTitleAndBodySubtitle(t *testing.T) {
	for _, tc := range []struct{ kind, title, subtitle string }{
		{"list", "\u66ff\u6362\u5b57\u7b26\u7ba1\u7406", "\u66ff\u6362\u5b57\u7b26\u7ba1\u7406"},
		{"add", "\u65b0\u589e\u5185\u5bb9", "\u65b0\u589e\u64cd\u4f5c"},
		{"mod", "\u4fee\u6539\u5185\u5bb9", "\u4fee\u6539\u64cd\u4f5c"},
		{"del", "\u5220\u9664\u8bb0\u5f55", "\u5220\u9664\u64cd\u4f5c"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			doc := nativeOriginalDisplayDocument(t, NativeAdminCharReplace(nativeOriginalDisplayCharPage(tc.kind)))
			titles := nativeOriginalDisplayNodes(doc, func(n *nethtml.Node) bool { return n.Type == nethtml.ElementNode && n.Data == "title" })
			if len(titles) != 1 || nativeOriginalDisplayText(titles[0]) != tc.title {
				t.Fatal("original showTop title was replaced by body subtitle")
			}
			main := nativeOriginalDisplayOne(t, doc, "class", "native-char-replace")
			if nativeOriginalDisplayText(nativeOriginalDisplayOne(t, main, "class", "subtitle")) != tc.subtitle {
				t.Fatal("original body subtitle changed")
			}
		})
	}
}

func TestNativeAdminOriginalCharErrorAndResultPlacement(t *testing.T) {
	for _, kind := range []string{"add", "mod"} {
		for _, loaded := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: "-unloaded", true: "-loaded"}[loaded], func(t *testing.T) {
				page := nativeOriginalDisplayCharPage(kind)
				page.Loaded, page.Error, page.Saved, page.Required = loaded, "Complete <provider> error & details", true, true
				page.Results = []NativeCharReplaceBulkResult{{Index: 1, Saved: true}, {Index: 2, Required: true}}
				body := NativeAdminCharReplace(page)
				doc := nativeOriginalDisplayDocument(t, body)
				main := nativeOriginalDisplayOne(t, doc, "class", "native-char-replace")
				tips := nativeOriginalDisplayNodes(main, func(n *nethtml.Node) bool {
					return n.Type == nethtml.ElementNode && nativeOriginalDisplayAttr(n, "class") == "tip"
				})
				if len(tips) != 1 || !strings.Contains(nativeOriginalDisplayText(tips[0]), page.Error) || strings.Contains(body, "<provider>") {
					t.Fatal("original error/result split, lost, or became executable markup")
				}
				if nativeOriginalDisplayPosition(t, main, nativeOriginalDisplayOne(t, main, "class", "subtitle")) >= nativeOriginalDisplayPosition(t, main, tips[0]) {
					t.Fatal("result tip moved before subtitle")
				}
				forms := nativeOriginalDisplayNodes(main, func(n *nethtml.Node) bool { return n.Type == nethtml.ElementNode && n.Data == "form" })
				want := 0
				if loaded {
					want = 1
					if kind == "add" {
						want = 2
					}
				}
				if len(forms) != want {
					t.Fatal("display changed existing Loaded/error/retry semantics")
				}
				if kind == "add" && (!strings.Contains(body, "NO.1 Success!") || !strings.Contains(body, "NO.2 Failure")) {
					t.Fatal("partial confirmed bulk results disappeared")
				}
				if kind == "mod" && strings.Contains(body, nativeCharReplaceCaption("modok")) != loaded {
					t.Fatal("display changed existing Loaded-bound result semantics")
				}
			})
		}
	}
	page := nativeOriginalDisplayCharPage("list")
	page.Error = "Complete list error"
	page.Top = []NativeCharReplaceLink{{Label: "Actual top", URL: "/admin/charreplace/list.html?page=1"}}
	page.Bottom = []NativeCharReplaceLink{{Label: "Actual bottom", URL: "/admin/charreplace/list.html?page=3"}}
	doc := nativeOriginalDisplayDocument(t, NativeAdminCharReplace(page))
	main := nativeOriginalDisplayOne(t, doc, "class", "native-char-replace")
	parent := nativeOriginalDisplayOne(t, main, "class", "btBox")
	var errorNode *nethtml.Node
	for _, n := range nativeOriginalDisplayNodes(main, func(n *nethtml.Node) bool {
		return n.Type == nethtml.ElementNode && nativeOriginalDisplayAttr(n, "class") == "tip"
	}) {
		if nativeOriginalDisplayText(n) == page.Error {
			errorNode = n
		}
	}
	if errorNode == nil || nativeOriginalDisplayPosition(t, main, parent) >= nativeOriginalDisplayPosition(t, main, errorNode) {
		t.Fatal("list ERROR lost original position after return menu")
	}
	for _, link := range append(page.Top, page.Bottom...) {
		n := nativeOriginalDisplayOne(t, main, "href", link.URL)
		if nativeOriginalDisplayText(n) != link.Label || nativeOriginalDisplayPosition(t, main, n) >= nativeOriginalDisplayPosition(t, main, parent) {
			t.Fatal("original navigation producer order or label changed")
		}
	}
}

func TestNativeAdminOriginalCharFormControlABIAndRawRows(t *testing.T) {
	doc := nativeOriginalDisplayDocument(t, NativeAdminCharReplace(nativeOriginalDisplayCharPage("add")))
	get, post := nativeOriginalDisplayOne(t, doc, "name", "g1"), nativeOriginalDisplayOne(t, doc, "name", "gt")
	wantGet := []string{"input:text:num", "input:hidden:action", "input:hidden:classid", "input:hidden:siteid", "input:hidden:page", "input:submit:bt"}
	wantPost := []string{"textarea::oldchar", "textarea::newchar", "textarea::oldchar", "textarea::newchar", "input:hidden:action", "input:hidden:classid", "input:hidden:siteid", "input:hidden:page", "input:hidden:csrf", "input:submit:bt"}
	if nativeOriginalDisplayAttr(get, "method") != "get" || nativeOriginalDisplayAttr(post, "method") != "post" ||
		!reflect.DeepEqual(nativeOriginalDisplayControls(get), wantGet) || !reflect.DeepEqual(nativeOriginalDisplayControls(post), wantPost) {
		t.Fatal("repeated pair order or native context/method ABI changed")
	}
	for _, n := range nativeOriginalDisplayNodes(post, func(n *nethtml.Node) bool { return n.Type == nethtml.ElementNode && n.Data == "textarea" }) {
		if nativeOriginalDisplayAttr(n, "rows") != "5" || nativeOriginalDisplayAttr(n, "style") != "width:100%" || nativeOriginalDisplayText(n) != "" {
			t.Fatal("bulk add lost original native rows or invented previous input")
		}
	}
	mod := nativeOriginalDisplayCharPage("mod")
	doc = nativeOriginalDisplayDocument(t, NativeAdminCharReplace(mod))
	form := nativeOriginalDisplayOne(t, doc, "name", "go")
	wantMod := []string{"textarea::oldchar", "textarea::newchar", "input:hidden:action", "input:hidden:id", "input:hidden:classid", "input:hidden:siteid", "input:hidden:page", "input:hidden:csrf", "input:hidden:revision", "input:submit:bt"}
	if !reflect.DeepEqual(nativeOriginalDisplayControls(form), wantMod) {
		t.Fatal("modification form ABI changed")
	}
	for name, value := range map[string]string{"oldchar": mod.Record.Rule.Old.String(), "newchar": mod.Record.Rule.New.String()} {
		n := nativeOriginalDisplayOne(t, form, "name", name)
		if nativeOriginalDisplayText(n) != value || nativeOriginalDisplayAttr(n, "rows") != "5" {
			t.Fatal("raw data was decoded, reinterpreted or lost native rows")
		}
	}
	del := nativeOriginalDisplayCharPage("del")
	doc = nativeOriginalDisplayDocument(t, NativeAdminCharReplace(del))
	forms := nativeOriginalDisplayNodes(doc, func(n *nethtml.Node) bool { return n.Type == nethtml.ElementNode && n.Data == "form" })
	if len(forms) != 1 || nativeOriginalDisplayAttr(forms[0], "method") != "post" ||
		nativeOriginalDisplayAttr(nativeOriginalDisplayOne(t, forms[0], "name", "action"), "value") != "godel" ||
		nativeOriginalDisplayAttr(nativeOriginalDisplayOne(t, forms[0], "name", "csrf"), "value") != del.Token ||
		nativeOriginalDisplayAttr(nativeOriginalDisplayOne(t, forms[0], "name", "revision"), "value") != del.Record.Revision {
		t.Fatal("original delete wording restored unsafe GET or lost native proofs")
	}
}

func TestNativeAdminOriginalInfoControlsAndBoundCapabilityAreUnchanged(t *testing.T) {
	for _, bound := range []bool{false, true} {
		page := nativeSiteInfoRenderPage()
		page.CharReplaceBound, page.Error = bound, "Provider error does not define a new write capability"
		doc := nativeOriginalDisplayDocument(t, NativeAdminSiteInfo(page))
		form := nativeOriginalDisplayOne(t, doc, "name", "f")
		want := []string{"input:text:sitename", "input:text:sitemoneyname", "input:text:MaxPerPage_Default", "input:text:MaxPerPage_Content", "input:text:MaxFileSize", "input:text:UpFileType", "input:text:charfilter", "input:text:UAFilter", "input:text:IPFilter", "textarea::MailServer", "input:text:MailServerPassWord", "select::sitetype", "input:hidden:action", "input:hidden:csrf", "input:hidden:revision", "input:submit:g"}
		if !reflect.DeepEqual(nativeOriginalDisplayControls(form), want) || nativeOriginalDisplayAttr(form, "action") != "/admin/siteinfo.html" {
			t.Fatal("Info field/order/proofs or existing CanSave semantics changed")
		}
		mail := nativeOriginalDisplayOne(t, form, "name", "MailServer")
		if nativeOriginalDisplayAttr(mail, "rows") != "6" || nativeOriginalDisplayAttr(mail, "style") != "width:100%" {
			t.Fatal("registration message lost original six-row textarea")
		}
		for name, attrs := range map[string]map[string]string{
			"MaxPerPage_Default": {"maxlength": "3", "size": "5", "format": "*N"},
			"MaxPerPage_Content": {"maxlength": "5", "size": "5", "format": "*N"},
			"MaxFileSize":        {"maxlength": "9", "format": "*N"},
			"MailServerPassWord": {"type": "text", "format": "*m"},
		} {
			n := nativeOriginalDisplayOne(t, form, "name", name)
			for attr, value := range attrs {
				if nativeOriginalDisplayAttr(n, attr) != value {
					t.Fatal("original Info attribute changed", name, attr)
				}
			}
		}
		links := nativeOriginalDisplayNodes(doc, func(n *nethtml.Node) bool {
			return n.Type == nethtml.ElementNode && nativeOriginalDisplayAttr(n, "href") == "/admin/charreplace/list.html"
		})
		if len(links) != map[bool]int{false: 0, true: 1}[bound] {
			t.Fatal("replacement capability invented or removed")
		}
	}
}

func TestNativeAdminOriginalDisplayStylesCompactWithoutNewShell(t *testing.T) {
	for _, page := range []string{NativeAdminSiteInfo(nativeSiteInfoRenderPage()), NativeAdminCharReplace(nativeOriginalDisplayCharPage("add"))} {
		doc := nativeOriginalDisplayDocument(t, page)
		styles := nativeOriginalDisplayNodes(doc, func(n *nethtml.Node) bool { return n.Type == nethtml.ElementNode && n.Data == "style" })
		if len(styles) != 1 || nativeOriginalDisplayText(styles[0]) != nativeAdminOriginalDisplayStyles {
			t.Fatal("compact style absent, duplicated or changed")
		}
	}
	for _, marker := range []string{".native-site-info input[type=\"text\"]", ".native-char-replace input[type=\"text\"]", "input[type=\"submit\"]", "min-height: 32px;", "height: 32px;", "height: auto;", "width: auto;", "max-width: 100%;", "overflow-wrap: anywhere;"} {
		if !strings.Contains(nativeAdminOriginalDisplayStyles, marker) {
			t.Fatal("compact/natural-row style missing", marker)
		}
	}
	for _, invented := range []string{"540px", "720px", "960px", "display: grid", "overflow-x: hidden", "white-space: nowrap", "input[type=\"hidden\"]", ".kl-native-header", ".mains"} {
		if strings.Contains(nativeAdminOriginalDisplayStyles, invented) {
			t.Fatal("display invented chrome/card width or clipped content", invented)
		}
	}
}
