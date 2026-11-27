package frontend

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"strings"
	"text/template/parse"

	"golang.org/x/net/html"
)

// Template is a migrated Go template definition, never a rendered legacy page.
// A nil layout selects the default shell; an invalid non-nil layout fails closed.
type NativePageLayout struct {
	Template string
}

type nativeLayoutData struct {
	Layout     pageLayout
	Page       any
	RefreshURL string
}

const (
	customTemplateName = "native-custom-document"
	maxLayoutSource    = 256 << 10
	maxLayoutOutput    = 2 << 20
)

var nativeSlots = map[string]string{
	"native-page-head": ".", "native-header": ".Layout",
	"native-page-meta": ".", "native-page-styles": ".",
	"native-page-body": ".Page", "native-footer": ".Layout",
}

type layoutBuffer struct{ bytes.Buffer }

func (b *layoutBuffer) Write(p []byte) (int, error) {
	if len(p) > maxLayoutOutput-b.Len() {
		return 0, errors.New("native layout output exceeds display limit")
	}
	return b.Buffer.Write(p)
}

func renderNativeLayout(w io.Writer, base *template.Template, name string, custom *NativePageLayout, data nativeLayoutData) error {
	defaultTemplate, err := base.Clone()
	if err != nil {
		return err
	}
	var defaultBody layoutBuffer
	if err := defaultTemplate.ExecuteTemplate(&defaultBody, name, data.Page); err != nil {
		return err
	}
	if custom == nil {
		_, err := w.Write(defaultBody.Bytes())
		return err
	}
	compiled, err := compileNativeLayout(base, custom.Template)
	if err != nil {
		return err
	}
	var body layoutBuffer
	if err := compiled.ExecuteTemplate(&body, customTemplateName, data); err != nil {
		return fmt.Errorf("native custom layout render: %w", err)
	}
	if err := validateLayoutDocument(body.Bytes(), defaultBody.Bytes(), data); err != nil {
		return err
	}
	_, err = w.Write(body.Bytes())
	return err
}

func compileNativeLayout(base *template.Template, source string) (*template.Template, error) {
	if strings.TrimSpace(source) == "" || len(source) > maxLayoutSource {
		return nil, errors.New("native custom layout definition is empty or too large")
	}
	lower := strings.ToLower(source)
	if strings.Contains(lower, ".aspx") || strings.Contains(lower, "<%") {
		return nil, errors.New("native custom layout still contains legacy page syntax")
	}
	custom, err := template.New(customTemplateName).Parse(source)
	if err != nil {
		return nil, fmt.Errorf("native custom layout parse: %w", err)
	}
	counts := make(map[string]int)
	dependencies := make(map[string][]string)
	for _, t := range custom.Templates() {
		if base.Lookup(t.Name()) != nil {
			return nil, errors.New("native custom layout overrides a protected template")
		}
		if err := walkLayoutTree(t.Tree.Root, func(call *parse.TemplateNode) error {
			if argument, ok := nativeSlots[call.Name]; ok {
				if call.Pipe == nil || call.Pipe.String() != argument {
					return errors.New("native custom slot has an incorrect data argument")
				}
				counts[call.Name]++
				return nil
			}
			if base.Lookup(call.Name) != nil || custom.Lookup(call.Name) == nil {
				return errors.New("native custom layout calls an unavailable or protected template")
			}
			dependencies[t.Name()] = append(dependencies[t.Name()], call.Name)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	legacyHead := counts["native-page-head"] == 1 && counts["native-page-meta"] == 0 && counts["native-page-styles"] == 0
	migratedHead := counts["native-page-head"] == 0 && counts["native-page-meta"] == 1 && counts["native-page-styles"] == 1
	if !legacyHead && !migratedHead {
		return nil, errors.New("native custom layout requires one compatible native head slot set")
	}
	for name := range nativeSlots {
		if name == "native-page-head" || name == "native-page-meta" || name == "native-page-styles" {
			continue
		}
		if counts[name] != 1 {
			return nil, fmt.Errorf("native custom layout requires exactly one %s call", name)
		}
	}
	visited := make(map[string]int)
	var visit func(string) error
	visit = func(name string) error {
		if visited[name] == 1 {
			return errors.New("native custom layout has recursive partials")
		}
		if visited[name] == 2 {
			return nil
		}
		visited[name] = 1
		for _, next := range dependencies[name] {
			if err := visit(next); err != nil {
				return err
			}
		}
		visited[name] = 2
		return nil
	}
	for _, t := range custom.Templates() {
		if err := visit(t.Name()); err != nil {
			return nil, err
		}
	}
	// Clone before parsing so a site's definition cannot mutate shared templates.
	compiled, err := base.Clone()
	if err != nil {
		return nil, err
	}
	for _, t := range custom.Templates() {
		if _, err := compiled.AddParseTree(t.Name(), t.Tree); err != nil {
			return nil, err
		}
	}
	return compiled, nil
}

func walkLayoutTree(node parse.Node, call func(*parse.TemplateNode) error) error {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *parse.ListNode:
		if n != nil {
			for _, child := range n.Nodes {
				if err := walkLayoutTree(child, call); err != nil {
					return err
				}
			}
		}
	case *parse.TemplateNode:
		return call(n)
	case *parse.IfNode:
		if err := walkLayoutTree(n.List, call); err != nil {
			return err
		}
		return walkLayoutTree(n.ElseList, call)
	case *parse.RangeNode:
		if err := walkLayoutTree(n.List, call); err != nil {
			return err
		}
		return walkLayoutTree(n.ElseList, call)
	case *parse.WithNode:
		if err := walkLayoutTree(n.List, call); err != nil {
			return err
		}
		return walkLayoutTree(n.ElseList, call)
	}
	return nil
}

type layoutDocument struct {
	root, head, body *html.Node
	slots            map[string]*html.Node
	order            []string
}

func readLayoutDocument(value []byte, externalFooterLinks ...map[string]bool) (layoutDocument, error) {
	var footerLinks map[string]bool
	if len(externalFooterLinks) != 0 {
		footerLinks = externalFooterLinks[0]
	}
	return readLayoutDocumentWithDownloads(value, footerLinks, nil)
}

func readLayoutDocumentWithDownloads(value []byte, footerLinks map[string]bool, downloads nativeLayoutDownloadLedger, partnerInContent ...bool) (layoutDocument, error) {
	allowPartnerBody := len(partnerInContent) == 1 && partnerInContent[0]
	// The parser repairs malformed documents, so count explicit document tags first.
	starts, ends := make(map[string]int), make(map[string]int)
	doctypes := 0
	z := html.NewTokenizer(bytes.NewReader(value))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return layoutDocument{}, z.Err()
			}
			break
		}
		token := z.Token()
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken:
			starts[token.Data]++
		case html.EndTagToken:
			ends[token.Data]++
		case html.DoctypeToken:
			if token.Data != "html" {
				return layoutDocument{}, errors.New("native custom layout requires an HTML doctype")
			}
			doctypes++
		}
	}
	for _, tag := range []string{"html", "head", "body"} {
		if starts[tag] != 1 || ends[tag] != 1 {
			return layoutDocument{}, errors.New("native custom layout requires one complete HTML document")
		}
	}
	if doctypes != 1 {
		return layoutDocument{}, errors.New("native custom layout requires one HTML doctype")
	}
	root, err := html.Parse(bytes.NewReader(value))
	if err != nil {
		return layoutDocument{}, err
	}
	doc := layoutDocument{slots: make(map[string]*html.Node)}
	ids := make(map[string]bool)
	protectedClasses := map[string]int{"kl-native-header": 0, "kl-native-main": 0, "kl-native-footer": 0, "kl-native-search": 0}
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "html":
				doc.root = n
			case "head":
				doc.head = n
			case "body":
				doc.body = n
			}
			if id := nodeAttr(n, "id"); id != "" {
				if ids[id] {
					return errors.New("native custom layout duplicates a document element ID")
				}
				ids[id] = true
			}
			for class := range protectedClasses {
				if nodeClass(n, class) {
					protectedClasses[class]++
				}
			}
			if n.Data == "base" {
				return errors.New("native custom layout cannot replace native URL resolution")
			}
			if n.Data == "meta" && (strings.EqualFold(nodeAttr(n, "http-equiv"), "refresh") || nodeAttr(n, "charset") != "" || strings.EqualFold(nodeAttr(n, "name"), "viewport")) && n.Parent != doc.head {
				return errors.New("native document metadata must stay in the shared head")
			}
			if slot := nodeAttr(n, "data-native-slot"); slot != "" {
				if doc.slots[slot] != nil || (slot != "header" && slot != "body" && slot != "footer") {
					return errors.New("native custom layout duplicates or invents protected content")
				}
				doc.slots[slot] = n
				doc.order = append(doc.order, slot)
			}
			if err := validateLayoutURLsWithDownloads(n, footerLinks, downloads, allowPartnerBody); err != nil {
				return err
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return layoutDocument{}, err
	}
	for _, count := range protectedClasses {
		if count != 1 {
			return layoutDocument{}, errors.New("native custom layout duplicates or omits protected presentation classes")
		}
	}
	if !downloads.complete() {
		return layoutDocument{}, errors.New("native custom layout omitted an approved download node")
	}
	return doc, nil
}

func validateLayoutDocument(value, baseline []byte, data nativeLayoutData) error {
	allowPartnerBody := data.Layout.PartnerInContent
	if allowPartnerBody {
		home, ok := data.Page.(homepageTemplateData)
		if !ok || !home.Ready || !home.PartnerInContent || !home.Layout.PartnerInContent {
			return errors.New("native layout partner placement is not a ready homepage")
		}
	}
	footerLinks, err := validatedNativeExternalFooterLinks(data.Layout.Footer, data.Layout.SiteID)
	if err != nil {
		return err
	}
	downloads, err := nativeLayoutBaselineDownloads(baseline, data)
	if err != nil {
		return err
	}
	// Approvals come only from validated DTOs and the actual protected baseline.
	expected, err := readLayoutDocumentWithDownloads(baseline, footerLinks, downloads.copy(), allowPartnerBody)
	if err != nil {
		return err
	}
	doc, err := readLayoutDocumentWithDownloads(value, footerLinks, downloads.copy(), allowPartnerBody)
	if err != nil {
		return err
	}
	if nodeAttr(doc.root, "lang") != data.Layout.HTMLLang || nodeAttr(doc.root, "data-kelin-unified") != "1" || !nodeClass(doc.body, "kl-native") {
		return errors.New("native custom layout is missing shared language or styling markers")
	}
	if nodeClass(expected.body, "kl-native--main-login") && !nodeClass(doc.body, "kl-native--main-login") {
		return errors.New("native main login layout is missing its styling marker")
	}
	if strings.Join(doc.order, ",") != "header,body,footer" {
		return errors.New("native custom layout rearranges protected page content")
	}
	if allowPartnerBody && (!nativeHomepagePartnerLayoutValid(expected) || !nativeHomepagePartnerLayoutValid(doc)) {
		return errors.New("native custom layout duplicates or moves protected homepage partners")
	}
	for _, name := range []string{"header", "body", "footer"} {
		actual, want := doc.slots[name], expected.slots[name]
		if actual == nil || want == nil || renderHTMLNode(actual) != renderHTMLNode(want) {
			return fmt.Errorf("native custom layout lost or altered complete %s content", name)
		}
		foundBody := false
		for n := actual; n != nil; n = n.Parent {
			if explicitlyHidden(n) || n.Type == html.ElementNode && (n.Data == "template" || n.Data == "noscript") {
				return errors.New("native custom content is inside an inactive or hidden container")
			}
			if n == doc.body {
				foundBody = true
			}
		}
		if !foundBody {
			return errors.New("native custom content is outside the document body")
		}
	}
	actualHead, wantedHead := significantChildren(doc.head), significantChildren(expected.head)
	legacyHead := false
	for start := 0; start+len(wantedHead) <= len(actualHead); start++ {
		match := true
		for i, want := range wantedHead {
			if renderHTMLNode(actualHead[start+i]) != renderHTMLNode(want) {
				match = false
				break
			}
		}
		if match {
			legacyHead = true
			break
		}
	}
	if !legacyHead {
		styleStart := len(wantedHead)
		for i, node := range wantedHead {
			if node.Type == html.ElementNode && (node.Data == "link" || node.Data == "style" || node.Data == "script") {
				styleStart = i
				break
			}
		}
		metaCount, styleCount := styleStart, len(wantedHead)-styleStart
		if metaCount+styleCount > len(actualHead) {
			return errors.New("native custom layout is missing complete shared head")
		}
		for i := 0; i < metaCount; i++ {
			if renderHTMLNode(actualHead[i]) != renderHTMLNode(wantedHead[i]) {
				return errors.New("native custom layout altered shared head metadata")
			}
		}
		for i := 0; i < styleCount; i++ {
			actual := actualHead[len(actualHead)-styleCount+i]
			if renderHTMLNode(actual) != renderHTMLNode(wantedHead[styleStart+i]) {
				return errors.New("native custom layout altered shared head styles")
			}
		}
	}
	for _, want := range wantedHead {
		key, count := renderHTMLNode(want), 0
		for _, actual := range actualHead {
			if renderHTMLNode(actual) == key {
				count++
			}
		}
		if count != 1 {
			return errors.New("native custom layout duplicated shared head resources")
		}
	}
	counts := func(nodes []*html.Node) map[string]int {
		result := make(map[string]int)
		for _, n := range nodes {
			if n.Type != html.ElementNode {
				continue
			}
			switch {
			case n.Data == "title":
				result["title"]++
			case n.Data == "base":
				result["base"]++
			case n.Data == "meta" && nodeAttr(n, "charset") != "":
				result["charset"]++
			case n.Data == "meta" && strings.EqualFold(nodeAttr(n, "name"), "viewport"):
				result["viewport"]++
			case n.Data == "meta" && strings.EqualFold(nodeAttr(n, "http-equiv"), "refresh"):
				result["refresh"]++
			}
		}
		return result
	}
	actualCounts, expectedCounts := counts(actualHead), counts(wantedHead)
	for _, key := range []string{"title", "base", "charset", "viewport", "refresh"} {
		if actualCounts[key] != expectedCounts[key] {
			return errors.New("native custom layout overrides shared document or redirect metadata")
		}
	}
	return nil
}

func nodeAttr(n *html.Node, key string) string {
	if n != nil {
		for _, attr := range n.Attr {
			if attr.Key == key {
				return attr.Val
			}
		}
	}
	return ""
}

func nodeClass(n *html.Node, value string) bool {
	for _, class := range strings.Fields(nodeAttr(n, "class")) {
		if class == value {
			return true
		}
	}
	return false
}

func renderHTMLNode(n *html.Node) string {
	var b bytes.Buffer
	_ = html.Render(&b, n)
	return b.String()
}

func significantChildren(n *html.Node) []*html.Node {
	var children []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.CommentNode || c.Type == html.TextNode && strings.TrimSpace(c.Data) == "" {
			continue
		}
		children = append(children, c)
	}
	return children
}

func explicitlyHidden(n *html.Node) bool {
	for _, attr := range n.Attr {
		if attr.Key == "hidden" || attr.Key == "inert" || attr.Key == "aria-hidden" && strings.EqualFold(attr.Val, "true") {
			return true
		}
	}
	for _, declaration := range strings.Split(nodeAttr(n, "style"), ";") {
		parts := strings.SplitN(declaration, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(strings.Split(strings.ToLower(parts[1]), "!")[0])
		if key == "display" && value == "none" || key == "visibility" && (value == "hidden" || value == "collapse") {
			return true
		}
	}
	return false
}

func validateLayoutURLs(n *html.Node, externalFooterLinks ...map[string]bool) error {
	var footerLinks map[string]bool
	if len(externalFooterLinks) != 0 {
		footerLinks = externalFooterLinks[0]
	}
	return validateLayoutURLsWithDownloads(n, footerLinks, nil)
}

func validateLayoutURLsWithDownloads(n *html.Node, footerLinks map[string]bool, downloads nativeLayoutDownloadLedger, partnerInContent ...bool) error {
	if n.Data == "script" && (strings.Contains(strings.ToLower(nodeAttr(n, "language")), "c#") || strings.Contains(strings.ToLower(nodeAttr(n, "type")), "csharp")) {
		return errors.New("native custom layout still contains a server-side script")
	}
	for _, attr := range n.Attr {
		if attr.Key == "runat" && strings.EqualFold(attr.Val, "server") {
			return errors.New("native custom layout still contains server-side markup")
		}
		if attr.Key != "href" && attr.Key != "action" && attr.Key != "src" && attr.Key != "srcset" {
			continue
		}
		if n.Data == "a" && attr.Key == "href" && footerLinks[attr.Val] &&
			(nativeNodeWithinFooter(n) || len(partnerInContent) == 1 && partnerInContent[0] && nativeNodeWithinHomepagePartners(n)) {
			continue
		}
		if layoutURLHasLegacyTarget(attr.Val) {
			return errors.New("native custom layout contains a legacy URL")
		}
		if (n.Data == "a" || n.Data == "area") && attr.Key == "href" {
			if strings.HasPrefix(attr.Val, "#") {
				continue
			}
			if _, err := NativePageURL(attr.Val); err != nil {
				if n.Data == "a" && downloads.consume(n) {
					continue
				}
				return err
			}
		}
		if n.Data == "form" && attr.Key == "action" {
			if _, err := NativePageURL(attr.Val); err != nil {
				return err
			}
		}
	}
	return nil
}

func layoutURLHasLegacyTarget(value string) bool {
	containsLegacy := func(value string) bool {
		for i := 0; i < 4; i++ {
			if strings.Contains(strings.ToLower(value), ".aspx") {
				return true
			}
			next, err := url.PathUnescape(value)
			if err != nil || next == value {
				break
			}
			value = next
		}
		return false
	}
	u, err := url.Parse(value)
	if err != nil {
		return containsLegacy(value)
	}
	if containsLegacy(u.EscapedPath()) {
		return true
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return containsLegacy(u.RawQuery)
	}
	for key, values := range query {
		// Decode parameters separately: decoding the whole URL would turn an
		// encoded '&' or '#' in a search term into a new navigation component.
		if u.Scheme == "" && u.Host == "" && u.Path == BookListPath && query.Get("action") == "search" && key == "key" {
			continue
		}
		if u.Scheme == "" && u.Host == "" && u.Path == BookRepliesPath && key == "return" {
			// Validate the entire typed read URL before treating nested search
			// text as data. Other paths and query values retain the old checks.
			if len(values) != 1 || !bookRepliesReadURL(value, query.Get("siteid"), query.Get("id")) {
				return true
			}
			continue
		}
		if u.Scheme == "" && u.Host == "" && u.Path == BookViewPath && key == "return" {
			if len(values) != 1 || !bookViewReturnURL(values[0], query.Get("siteid")) {
				return true
			}
			continue
		}
		for _, value := range values {
			if containsLegacy(value) {
				return true
			}
		}
	}
	return false
}
