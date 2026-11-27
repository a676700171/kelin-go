package frontend

import (
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// SOURCE_NOT_RUN: these are presentation fixtures, not real mailbox queries.
func findIDTemplateDocument(t *testing.T, source string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func findIDTemplateAttribute(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func findIDTemplateFindNodes(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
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

func findIDTemplateElement(t *testing.T, root *html.Node, key, value string) *html.Node {
	t.Helper()
	nodes := findIDTemplateFindNodes(root, func(node *html.Node) bool {
		return node.Type == html.ElementNode && findIDTemplateAttribute(node, key) == value
	})
	if len(nodes) != 1 {
		t.Fatalf("expected one %s=%q node, found %d", key, value, len(nodes))
	}
	return nodes[0]
}

func findIDTemplateText(root *html.Node) string {
	var text strings.Builder
	for _, node := range findIDTemplateFindNodes(root, func(node *html.Node) bool { return node.Type == html.TextNode }) {
		text.WriteString(node.Data)
	}
	return text.String()
}

func findIDTemplateSlotCount(root *html.Node, slot string) int {
	return len(findIDTemplateFindNodes(root, func(node *html.Node) bool {
		return node.Type == html.ElementNode && findIDTemplateAttribute(node, "data-find-id-slot") == slot
	}))
}

func TestFindIDTemplatePreservesOriginalAdmittedForm(t *testing.T) {
	for _, outcome := range []FindIDOutcome{FindIDForm, FindIDRequired, FindIDNotFound} {
		t.Run(string(outcome), func(t *testing.T) {
			view := findIDTemplateFixture()
			view.Outcome = outcome
			if outcome != FindIDForm {
				view.Message = "Actual admitted query outcome."
			}
			doc := findIDTemplateDocument(t, renderFindIDTemplateFixture(t, view))
			form := findIDTemplateElement(t, doc, "data-find-id-slot", "form")
			if findIDTemplateAttribute(form, "action") != FindIDPath || findIDTemplateAttribute(form, "method") != "post" || findIDTemplateAttribute(form, "accept-charset") != "utf-8" {
				t.Fatal("native query form changed its POST target or charset")
			}
			var visible []string
			var hidden []NativeHiddenField
			for _, node := range findIDTemplateFindNodes(form, func(node *html.Node) bool {
				return node.Type == html.ElementNode && (node.Data == "input" || node.Data == "select" || node.Data == "button" || node.Data == "textarea")
			}) {
				name := findIDTemplateAttribute(node, "name")
				if findIDTemplateAttribute(node, "type") == "hidden" {
					hidden = append(hidden, NativeHiddenField{Name: name, Value: findIDTemplateAttribute(node, "value")})
				} else {
					visible = append(visible, name)
				}
				for _, attr := range node.Attr {
					if attr.Key == "required" || attr.Key == "maxlength" || attr.Key == "pattern" {
						t.Fatalf("template invented browser validation %s", attr.Key)
					}
				}
			}
			if !reflect.DeepEqual(visible, []string{"txtEmail", "btnQuery"}) || !reflect.DeepEqual(hidden, view.Form.HiddenFields) {
				t.Fatalf("query controls reordered or invented: %v / %v", visible, hidden)
			}
			for _, field := range hidden {
				if field.Name == "classid" {
					t.Fatal("query form invented hidden classid")
				}
			}
			email := findIDTemplateElement(t, form, "name", "txtEmail")
			if findIDTemplateAttribute(email, "id") != "txtEmail" || findIDTemplateAttribute(email, "type") != "text" || findIDTemplateAttribute(email, "inputmode") != "email" || findIDTemplateAttribute(email, "value") != view.Form.Email {
				t.Fatal("original text email control changed")
			}
			submit := findIDTemplateElement(t, form, "name", "btnQuery")
			if findIDTemplateAttribute(submit, "type") != "submit" || findIDTemplateAttribute(submit, "id") != "btnQuery" || strings.TrimSpace(findIDTemplateAttribute(submit, "value")) == "" {
				t.Fatal("original btnQuery submit omitted")
			}
			if findIDTemplateSlotCount(doc, "result") != 0 {
				t.Fatal("nonconfirmed query fabricated an ID result")
			}
		})
	}
}

func TestFindIDTemplateConfirmedResultAppearsOnceAndRespectsAdmission(t *testing.T) {
	for _, admitted := range []bool{false, true} {
		t.Run(map[bool]string{false: "without-form", true: "admitted-form"}[admitted], func(t *testing.T) {
			view := findIDTemplateFixture()
			view.Outcome, view.Message = FindIDQueryConfirmed, "Actual confirmed query outcome."
			view.Receipt = &FindIDQueryReceipt{ResultText: "Approved public result: 102 / 205 / 102", QueryConfirmed: true}
			if !admitted {
				view.Form = nil
			}
			source := renderFindIDTemplateFixture(t, view)
			doc := findIDTemplateDocument(t, source)
			result := findIDTemplateElement(t, doc, "data-find-id-slot", "result")
			if findIDTemplateAttribute(result, "id") != "lblResult" || findIDTemplateText(result) != view.Receipt.ResultText || strings.Count(findIDTemplateText(doc), view.Receipt.ResultText) != 1 {
				t.Fatal("public result was repeated, reordered, deduplicated or truncated")
			}
			if findIDTemplateSlotCount(doc, "form") != map[bool]int{false: 0, true: 1}[admitted] {
				t.Fatal("confirmed query invented or removed service form admission")
			}
			if strings.Contains(strings.ToLower(source), "http-equiv=\"refresh\"") {
				t.Fatal("query result invented an automatic replay/redirect")
			}
			if findIDTemplateSlotCount(doc, "return") != 0 {
				t.Fatal("default confirmed query gained navigation absent from the reference")
			}
		})
	}
}

func TestFindIDTemplateEscapesTextAndStripsSafeOutcomePrivateData(t *testing.T) {
	view := findIDTemplateFixture()
	view.Form.Email, view.Message = `email"><script>input</script>`, `message <img src=x onerror=alert(1)>`
	source := renderFindIDTemplateFixture(t, view)
	doc := findIDTemplateDocument(t, source)
	if findIDTemplateAttribute(findIDTemplateElement(t, doc, "name", "txtEmail"), "value") != view.Form.Email || !strings.Contains(findIDTemplateText(doc), view.Message) || strings.Contains(source, "<script>") || strings.Contains(source, "<img src=x") {
		t.Fatal("email or message text was lost or executed")
	}
	view.Outcome, view.Message, view.Form = FindIDQueryConfirmed, "Actual public query confirmation.", nil
	view.Receipt = &FindIDQueryReceipt{ResultText: "First public line <script>result</script>\nLast & complete line", QueryConfirmed: true}
	source = renderFindIDTemplateFixture(t, view)
	doc = findIDTemplateDocument(t, source)
	if findIDTemplateText(findIDTemplateElement(t, doc, "data-find-id-slot", "result")) != view.Receipt.ResultText || strings.Contains(source, "<script>") {
		t.Fatal("public result text was truncated or became markup")
	}
	for _, outcome := range []FindIDOutcome{FindIDDenied, FindIDPending, FindIDReviewRequired} {
		t.Run(string(outcome), func(t *testing.T) {
			view := findIDTemplateFixture()
			view.Outcome, view.Message = outcome, "Safe real query outcome."
			view.Form.Email = "PRIVATE_EMAIL"
			view.Receipt = &FindIDQueryReceipt{ResultText: "PRIVATE_RESULT", QueryConfirmed: true}
			view.CustomLayout = &NativePageLayout{Template: "PRIVATE_INVALID_CUSTOM"}
			source := renderFindIDTemplateFixture(t, view)
			doc := findIDTemplateDocument(t, source)
			if strings.Contains(source, "PRIVATE_") || findIDTemplateSlotCount(doc, "form") != 0 || findIDTemplateSlotCount(doc, "result") != 0 || findIDTemplateSlotCount(doc, "receipt") != 0 {
				t.Fatal("safe outcome exposed private query input/result or retry form")
			}
			findIDTemplateElement(t, doc, "data-find-id-slot", "message")
			findIDTemplateElement(t, doc, "data-find-id-slot", "return")
			findIDTemplateElement(t, doc, "class", "kl-native-footer")
		})
	}
}

func TestFindIDTemplateCustomChromeReturnsAndCompactFlowAsset(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "custom"}[custom], func(t *testing.T) {
			view := findIDTemplateFixture()
			view.Outcome, view.Message = FindIDQueryConfirmed, "Actual admitted public query result."
			view.Receipt = &FindIDQueryReceipt{ResultText: "Complete approved public result.", QueryConfirmed: true}
			if custom {
				view.CustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native">{{template "native-header" .Layout}}<div data-find-id-custom="1">{{template "native-page-body" .Page}}</div>{{template "native-footer" .Layout}}</body></html>`}
			}
			source := renderFindIDTemplateFixture(t, view)
			doc := findIDTemplateDocument(t, source)
			main := findIDTemplateElement(t, doc, "data-native-slot", "body")
			if findIDTemplateAttribute(main, "data-find-id-outcome") != string(view.Outcome) {
				t.Fatal("query QA outcome marker changed")
			}
			for _, slot := range []string{"form", "receipt", "result"} {
				findIDTemplateElement(t, doc, "data-find-id-slot", slot)
			}
			if custom {
				findIDTemplateElement(t, doc, "data-find-id-slot", "return")
				for _, link := range view.ReturnLinks {
					node := findIDTemplateElement(t, doc, "data-find-id-link", link.Key)
					if !strings.Contains(findIDTemplateText(node), link.Label) {
						t.Fatal("safe return label was omitted")
					}
					if link.URL == "" {
						if node.Data != "span" || findIDTemplateAttribute(node, "aria-disabled") != "true" || !strings.Contains(findIDTemplateText(node), link.PendingReason) {
							t.Fatal("unavailable return became a fake capability")
						}
					} else if node.Data != "a" || findIDTemplateAttribute(node, "href") != link.URL {
						t.Fatal("real safe return URL changed")
					}
				}
				for _, class := range []string{"kl-native-header", "kl-native-search", "kl-native-footer"} {
					findIDTemplateElement(t, doc, "class", class)
				}
			} else if findIDTemplateSlotCount(doc, "return") != 0 || strings.Contains(source, `data-native-slot="header"`) || strings.Contains(source, `data-native-slot="footer"`) {
				t.Fatal("default FindID must keep the reference independent document")
			}
			if strings.Contains(source, `data-find-id-custom="1"`) != custom || !strings.Contains(source, FindIDStylesheetPath+"?v="+FindIDStylesheetVersion) {
				t.Fatal("complete custom shell or query stylesheet missing")
			}
			if nodes := findIDTemplateFindNodes(doc, func(node *html.Node) bool {
				return node.Type == html.ElementNode && node.Data == "input" && (findIDTemplateAttribute(node, "type") == "password" || findIDTemplateAttribute(node, "name") == "codecheck" || findIDTemplateAttribute(node, "name") == "token")
			}); len(nodes) != 0 {
				t.Fatal("ID lookup invented password, captcha or reset-token controls")
			}
		})
	}
	asset, err := findIDAssets.ReadFile("assets/find-id.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(asset)
	for _, marker := range []string{`.kl-native .kl-find-id input[type="text"]`, `.kl-native .kl-find-id input[type="submit"]`, "min-height: 32px;", "height: 32px;", "max-width: 100%;", "overflow-wrap: anywhere;", "white-space: pre-wrap;"} {
		if !strings.Contains(css, marker) {
			t.Errorf("compact flowing CSS contract missing: %q", marker)
		}
	}
	if !strings.Contains(css, "width: 346px;") || !strings.Contains(css, "width: 90%;") || !strings.Contains(css, "padding: 24px;") || !strings.Contains(css, "background: #4CAF50;") {
		t.Fatal("FindID reference dimensions, padding or green button were lost")
	}
	for _, forbidden := range []string{"460px", "position: absolute", "margin-left: -", "margin-top: -", "overflow: hidden", "white-space: nowrap"} {
		if strings.Contains(css, forbidden) {
			t.Errorf("legacy clipping geometry was copied: %q", forbidden)
		}
	}
}
