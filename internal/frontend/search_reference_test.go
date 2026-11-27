package frontend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func searchReferenceNodes(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var nodes []*html.Node
	searchWalk(root, func(n *html.Node) {
		if match(n) {
			nodes = append(nodes, n)
		}
	})
	return nodes
}

func searchReferenceClass(n *html.Node, class string) bool {
	for _, value := range strings.Fields(searchNodeAttr(n, "class")) {
		if value == class {
			return true
		}
	}
	return false
}

func searchReferenceText(root *html.Node) string {
	var text strings.Builder
	searchWalk(root, func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
	})
	return strings.TrimSpace(text.String())
}

func searchReferenceTree(t *testing.T, view SearchView) (*html.Node, string) {
	t.Helper()
	var body bytes.Buffer
	if err := RenderSearch(&body, view); err != nil {
		t.Fatal(err)
	}
	root, err := html.Parse(strings.NewReader(body.String()))
	if err != nil {
		t.Fatal(err)
	}
	return root, body.String()
}

func TestNativeSearchReferenceOriginalContainerAndControlOrder(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := fixtureSearchView()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		root, body := searchReferenceTree(t, view)
		if strings.Contains(body, "kl-native-card") || strings.Contains(body, "kl-native-search-page") {
			t.Fatal("search form retained the redesigned card/460px shell")
		}
		main := searchReferenceNodes(root, func(n *html.Node) bool {
			return n.Data == "main" && searchReferenceClass(n, "kl-native-search-reference") && searchNodeAttr(n, "data-native-slot") == "body"
		})
		if len(main) != 1 {
			t.Fatal("search reference scope/body slot missing or duplicated")
		}
		if len(searchReferenceNodes(main[0], func(n *html.Node) bool { return searchReferenceClass(n, "mains") })) != 1 {
			t.Fatal("actual selected skin's mains wrapper missing or duplicated")
		}
		forms := searchReferenceNodes(main[0], func(n *html.Node) bool { return n.Data == "form" })
		if len(forms) != 1 {
			t.Fatal("search form missing or duplicated")
		}
		form := forms[0]
		var classes []string
		for child := form.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode {
				classes = append(classes, searchNodeAttr(child, "class"))
			}
		}
		if !reflect.DeepEqual(classes, []string{"subtitle", "content", "btBox"}) {
			t.Fatalf("original form containers/order changed: %v", classes)
		}
		var controls []string
		for _, n := range searchReferenceNodes(form, func(n *html.Node) bool { return n.Data == "input" || n.Data == "select" }) {
			if searchNodeAttr(n, "type") == "submit" {
				if searchNodeAttr(n, "class") != "btn" || searchNodeAttr(n, "name") != "" {
					t.Fatal("submit lost original btn skin or added a request field")
				}
				controls = append(controls, "submit")
			} else {
				controls = append(controls, searchNodeAttr(n, "name"))
			}
		}
		if !reflect.DeepEqual(controls, []string{"key", "type", "submit", "action", "siteid", "classid", "sid"}) {
			t.Fatalf("original visible/hidden field order changed: %v", controls)
		}
		returns := searchReferenceNodes(form, func(n *html.Node) bool { return searchReferenceClass(n, "bt2") })
		if len(returns) != 1 || len(searchReferenceNodes(returns[0], func(n *html.Node) bool { return n.Data == "a" })) != 2 {
			t.Fatal("both original returns must remain inside the form's bt2")
		}
		key := searchReferenceNodes(form, func(n *html.Node) bool { return n.Data == "input" && searchNodeAttr(n, "name") == "key" })
		if len(key) != 1 || searchNodeAttr(key[0], "class") != "" || searchNodeAttr(key[0], "value") != "" {
			t.Fatal("native keyword input acquired a guessed width class/value")
		}
	}
}

func TestNativeSearchReferenceFixedBodyLabelsAndLocalizedDocumentTitle(t *testing.T) {
	for lang, documentTitle := range map[string]string{"0": "\u5e16\u5b50\u641c\u7d22", "1": "\u8cbc\u5b50\u641c\u7d22", "2": "Search"} {
		view := fixtureSearchView()
		view.Lang = lang
		root, _ := searchReferenceTree(t, view)
		titles := searchReferenceNodes(root, func(n *html.Node) bool { return n.Data == "title" })
		if len(titles) != 1 || !strings.HasPrefix(searchReferenceText(titles[0]), documentTitle) {
			t.Fatal("showTop language title was conflated with the fixed HTML body title")
		}
		form := searchReferenceNodes(root, func(n *html.Node) bool { return n.Data == "form" })[0]
		for _, expected := range []string{"\u8bba\u575b\u641c\u7d22", "\u8bf7\u8f93\u5165\u5173\u952e\u5b57\uff1a", "\u9009\u62e9\u641c\u7d22\u9879\uff1a", "\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u9996\u9875"} {
			if !strings.Contains(searchReferenceText(form), expected) {
				t.Fatalf("fixed latest HTML body label changed: %q", expected)
			}
		}
		var values, labels []string
		for _, option := range searchReferenceNodes(form, func(n *html.Node) bool { return n.Data == "option" }) {
			values = append(values, searchNodeAttr(option, "value"))
			labels = append(labels, searchReferenceText(option))
		}
		if !reflect.DeepEqual(values, []string{"title", "author", "pub", "days"}) || !reflect.DeepEqual(labels, []string{"\u5e16\u5b50\u6807\u9898", "\u5e16\u5b50\u4f5c\u8005", "\u4f1a\u5458ID", "N\u5929\u524d(\u4e0a\u9762\u8f93\u5165\u5929\u6570)"}) {
			t.Fatal("four original GET modes or their fixed visible labels changed")
		}
	}
}

func TestNativeSearchReferenceStylesheetDefaultCustomAndCallerImmutability(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := fixtureSearchView()
		view.Stylesheets = []string{"/Template/default/default.css", "/css/orange.css"}
		view.InlineCSS = []string{".subtitle{line-height:38px}"}
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		stylesheets, inline := append([]string(nil), view.Stylesheets...), append([]string(nil), view.InlineCSS...)
		_, body := searchReferenceTree(t, view)
		if strings.Count(body, SearchStylesheetPath+"?v="+SearchStylesheetVersion) != 1 || !strings.Contains(body, view.InlineCSS[0]) {
			t.Fatal("reference CSS or selected inline style was lost/duplicated in a configurable shell")
		}
		if !reflect.DeepEqual(view.Stylesheets, stylesheets) || !reflect.DeepEqual(view.InlineCSS, inline) {
			t.Fatal("search rendering mutated caller presentation context")
		}
	}
}

func TestNativeSearchReferenceCompactCSSIsScopedAndDoesNotReplaceSkin(t *testing.T) {
	data, err := searchAssets.ReadFile("assets/search.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, line := range strings.Split(css, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "/*") && !strings.HasPrefix(line, "#main.kl-native-search-reference") && !strings.HasPrefix(line, ".kl-native-search-reference") {
			t.Fatal("search structural CSS escaped its owned page scope")
		}
	}
	for _, marker := range []string{"max-width: none", "#key { width: auto; }", "height: 32px !important", "input.btn[type=\"submit\"]", ".btn[type=\"submit\"] { width: 100%; }", ".bt2 > a", "width: 50%"} {
		if !strings.Contains(css, marker) {
			t.Fatalf("missing search original-width/compact contract: %q", marker)
		}
	}
	for _, forbidden := range []string{"460px", "background:", "background-color:", "background-image:", "color:", "border-radius:", "textarea", "checkbox", "radio", "[multiple]", "font-size:", "min-height: 42px"} {
		if strings.Contains(css, forbidden) {
			t.Fatalf("search CSS redesigned a skin or unrelated control: %q", forbidden)
		}
	}
}

func TestNativeSearchReferenceStylesheetReadOnlyRouteAndCollisionAtomicity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	calls := 0
	f, err := NewSearchFrontend(searchServiceFunc(func(context.Context, *http.Request) (SearchResult, error) {
		calls++
		return SearchResult{Status: http.StatusOK, View: fixtureSearchView()}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	registered := 0
	for _, route := range r.Routes() {
		if route.Path == SearchStylesheetPath {
			registered++
			if route.Method != http.MethodGet {
				t.Fatal("search stylesheet acquired a write method")
			}
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, SearchStylesheetPath+"?v=test", nil))
	css, _ := searchAssets.ReadFile("assets/search.css")
	if registered != 1 || w.Code != http.StatusOK || w.Body.String() != string(css) || w.Header().Get("Content-Type") != "text/css; charset=utf-8" || w.Header().Get("Cache-Control") != "no-cache" || calls != 0 {
		t.Fatal("owned CSS route failed or invoked the real page service")
	}
	conflict := gin.New()
	conflict.GET(SearchStylesheetPath, func(*gin.Context) {})
	if err := f.RegisterNativeRoutes(conflict); err == nil || len(conflict.Routes()) != 1 {
		t.Fatal("CSS collision left a partial search registration")
	}
}

func TestNativeSearchReferenceDeniedNoFormOrSensitiveContext(t *testing.T) {
	view := fixtureSearchView()
	view.Outcome, view.Message = SearchDenied, "PUBLIC SEARCH DENIAL"
	view.SID, view.ClassID = "PRIVATE-SID", "PRIVATE-CLASS"
	view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
	root, body := searchReferenceTree(t, view)
	if strings.Contains(body, "PRIVATE-") || len(searchReferenceNodes(root, func(n *html.Node) bool { return n.Data == "form" })) != 0 || !strings.Contains(body, view.Message) {
		t.Fatal("reference denied body resurrected a form or sensitive context")
	}
}
