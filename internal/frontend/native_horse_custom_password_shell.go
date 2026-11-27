package frontend

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"strings"
	"text/template/parse"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const horsePasswordDocumentName = "horse-converted-password-document"

func validateHorsePasswordShellSource(v HorseTerminalView) error {
	s := v.CustomPasswordShell
	if s == nil {
		return nil
	}
	if v.Kind != HorseTerminalPassword || (v.SourceVersion != "3" && v.SourceVersion != "4") || v.Password == nil || v.CustomLayout != nil {
		return errors.New("horse custom password shell has mixed/default terminal branch")
	}
	if !s.SourceConfirmed || strings.TrimSpace(s.RawInput) == "" || len(s.RawInput) > maxLayoutSource || !utf8.ValidString(s.RawInput) {
		return errors.New("horse complete original password shell source missing")
	}
	// Inspect only; original spelling/bytes remain the exact claim key.
	z := html.NewTokenizer(strings.NewReader(s.RawInput))
	for k := z.Next(); k != html.ErrorToken; k = z.Next() {
		if k != html.StartTagToken && k != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		seen := make(map[string]bool)
		for _, a := range t.Attr {
			if t.Data == "input" && seen[a.Key] {
				return errors.New("horse raw custom password input repeats attributes")
			}
			seen[a.Key] = true
			if a.Key == "href" || a.Key == "action" || a.Key == "src" {
				if err := horsePasswordShellCredentialURL(a.Val); err != nil {
					return err
				}
			}
		}
		if t.Data == "meta" {
			refresh := false
			var contents []string
			for _, a := range t.Attr {
				if a.Key == "http-equiv" && strings.EqualFold(a.Val, "refresh") {
					refresh = true
				}
				if a.Key == "content" {
					contents = append(contents, a.Val)
				}
			}
			if refresh {
				for _, content := range contents {
					if _, target, ok := strings.Cut(content, ";url="); ok {
						// Original raw .aspx targets are allowed here; credentials are not.
						if err := horsePasswordShellCredentialURL(target); err != nil {
							return err
						}
					}
				}
			}
		}
		if t.Data != "input" {
			continue
		}
		name, typ, value := "", "", ""
		for _, a := range t.Attr {
			switch a.Key {
			case "name":
				name = a.Val
			case "type":
				typ = a.Val
			case "value":
				value = a.Val
			}
		}
		if strings.EqualFold(typ, "password") {
			if name != "needpassword" || value != "" {
				return errors.New("horse raw custom password contains submitted credential")
			}
		} else if horsePasswordShellCredentialName(name) {
			return errors.New("horse raw custom shell hidden credential")
		}
	}
	if z.Err() != io.EOF {
		return z.Err()
	}
	return nil
}

func horsePasswordShellCredentialName(name string) bool {
	switch strings.ToLower(name) {
	case "n", "needpassword", "password", "passwd", "logpass":
		return true
	}
	return false
}

func horsePasswordShellCredentialURL(target string) error {
	return horsePasswordShellCredentialURLDepth(target, 0)
}

func horsePasswordShellCredentialURLDepth(target string, depth int) error {
	if depth > 2 {
		return errors.New("horse custom password URL nesting exceeds limit")
	}
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for name, values := range q {
		if horsePasswordShellCredentialName(name) {
			return errors.New("horse custom password URL contains credential field")
		}
		if strings.EqualFold(name, "backurl") {
			for _, value := range values {
				if err := horsePasswordShellCredentialURLDepth(value, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func CloneHorsePasswordShellDocument(source *HorsePasswordShellDocument) *HorsePasswordShellDocument {
	if source == nil {
		return nil
	}
	c := horseCloneContent(&HomepageContent{Template: source.Template, Values: source.Values, Lists: source.Lists})
	return &HorsePasswordShellDocument{Template: c.Template, Values: c.Values, Lists: c.Lists, RefreshContent: source.RefreshContent}
}

type horsePasswordShellData struct {
	Layout         pageLayout
	Context        PageContext
	Values         map[string]string
	Lists          map[string][]HomepageItem
	RefreshURL     string
	RefreshContent string
}

func compileHorsePasswordShell(source string) (*template.Template, error) {
	if strings.TrimSpace(source) == "" || len(source) > maxLayoutSource || !utf8.ValidString(source) || strings.Contains(strings.ToLower(source), ".aspx") || strings.Contains(source, "<%") {
		return nil, errors.New("horse password shell must be a complete migrated Go document")
	}
	custom, err := template.New(horsePasswordDocumentName).Funcs(template.FuncMap{"index": homepageIndex}).Option("missingkey=error").Parse(source)
	if err != nil {
		return nil, err
	}
	calls := map[string]string{"native-page-head": ".", "native-header": ".Layout", "native-footer": ".Layout"}
	counts := make(map[string]int)
	for _, t := range custom.Templates() {
		if horseTerminalTemplate.Lookup(t.Name()) != nil {
			return nil, errors.New("horse password shell overrides protected template")
		}
		if err := walkLayoutTree(t.Tree.Root, func(call *parse.TemplateNode) error {
			arg, ok := calls[call.Name]
			if !ok || call.Pipe == nil || call.Pipe.String() != arg {
				return errors.New("horse password shell has non-chrome template call")
			}
			counts[call.Name]++
			return nil
		}); err != nil {
			return nil, err
		}
	}
	for name := range calls {
		if counts[name] != 1 {
			return nil, fmt.Errorf("horse password shell requires one %s", name)
		}
	}
	compiled, err := horseTerminalTemplate.Clone()
	if err != nil {
		return nil, err
	}
	compiled = compiled.Funcs(template.FuncMap{"index": homepageIndex}).Option("missingkey=error")
	for _, t := range custom.Templates() {
		if _, err := compiled.AddParseTree(t.Name(), t.Tree); err != nil {
			return nil, err
		}
	}
	return compiled, nil
}

func validateHorsePasswordShellData(d *HorsePasswordShellDocument) error {
	if d == nil {
		return errors.New("horse password shell converter omitted complete document")
	}
	if err := validateHorsePasswordShellRefreshContent(d.RefreshContent); err != nil {
		return err
	}
	for name, value := range d.Values {
		if name == "" || !horseText(name) || !horseText(value) {
			return errors.New("horse password shell invalid value")
		}
	}
	for name, items := range d.Lists {
		if name == "" || !horseText(name) || len(items) > 10000 {
			return errors.New("horse password shell invalid list")
		}
		seen := make(map[string]bool)
		for _, item := range items {
			if item.Key == "" || seen[item.Key] || strings.TrimSpace(item.Label) == "" {
				return errors.New("horse password shell invalid list identity")
			}
			seen[item.Key] = true
			for _, value := range []string{item.Key, item.Label, item.Detail, item.URL, item.ExternalURL, item.PendingReason, item.ImageURL, item.ImageAlt} {
				if !horseText(value) {
					return errors.New("horse password shell invalid list value")
				}
			}
		}
	}
	return nil
}

// RefreshContent is already resolved and converted by the original producer.
// Check it without normalizing the timer, URL spelling, query order, or SID.
func validateHorsePasswordShellRefreshContent(content string) error {
	if content == "" {
		return nil
	}
	if !horseText(content) {
		return errors.New("horse password shell invalid refresh content")
	}
	for _, r := range content {
		if unicode.IsControl(r) {
			return errors.New("horse password shell refresh contains control characters")
		}
	}
	timer, target, ok := strings.Cut(content, ";url=")
	if !ok || timer == "" || target == "" {
		return errors.New("horse password shell incomplete original refresh content")
	}
	if strings.Contains(target, "\\") {
		return errors.New("horse password shell refresh contains a browser-ambiguous URL")
	}
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	if u.User != nil || u.Opaque != "" || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" || u.Scheme != "" && u.Host == "" || u.Scheme == "" && u.Host != "" {
		return errors.New("horse password shell unsafe refresh URL")
	}
	if layoutURLHasLegacyTarget(target) {
		return errors.New("horse password shell refresh contains a legacy URL")
	}
	return horsePasswordShellCredentialURL(target)
}

// Converted display text is authoritative from the claimed complete document;
// typed submission authority stays identical to the original terminal ledger.
func validateHorsePasswordShellControls(main *html.Node, v HorseTerminalView) error {
	if main == nil || main.Data != "main" || nodeAttr(main, "id") != "main" || nodeAttr(main, "data-horse-terminal") != string(v.Kind) {
		return errors.New("horse password shell lost actual terminal main")
	}
	var forms []*html.Node
	var inputs []*html.Node
	classes := make(map[string]int)
	homeCount := 0
	var ipLine *html.Node
	var walk func(*html.Node, *html.Node) error
	walk = func(n, form *html.Node) error {
		if n.Type == html.ElementNode {
			for _, class := range []string{"subtitle", "tip", "content", "ipline", "btBox"} {
				if nodeClass(n, class) {
					classes[class]++
				}
			}
			if nodeClass(n, "ipline") {
				ipLine = n
			}
			if v.Home.Bound && n.Data == "a" && nodeAttr(n, "href") == v.Home.URL || !v.Home.Bound && n.Data == "span" && nodeAttr(n, "data-native-pending") == string(v.Home.PendingReason) {
				homeCount++
			}
			if explicitlyHidden(n) || n.Data == "template" || n.Data == "noscript" {
				return errors.New("horse password shell hides converted presentation")
			}
			if n.Data == "form" {
				if form != nil {
					return errors.New("horse password shell nested form")
				}
				forms = append(forms, n)
				form = n
			}
			switch n.Data {
			case "input":
				if form == nil {
					return errors.New("horse password shell input outside original form")
				}
				inputs = append(inputs, n)
			case "button", "select", "textarea", "go", "postfield", "anchor":
				return errors.New("horse password shell added/legacy submission controls")
			}
			for _, a := range n.Attr {
				if (n.Data == "form" || n.Data == "input") && strings.HasPrefix(strings.ToLower(a.Key), "on") {
					return errors.New("horse password shell added control event authority")
				}
				if n.Data == "input" && strings.EqualFold(nodeAttr(n, "type"), "password") && strings.EqualFold(a.Key, "readonly") {
					return errors.New("horse password shell made original password readonly")
				}
				if a.Key == "formaction" || a.Key == "formmethod" || a.Key == "form" || a.Key == "disabled" {
					return errors.New("horse password shell altered control authority")
				}
				if a.Key == "href" || a.Key == "action" || a.Key == "src" {
					if err := horsePasswordShellCredentialURL(a.Val); err != nil {
						return err
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child, form); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(main, nil); err != nil {
		return err
	}
	for _, class := range []string{"subtitle", "tip", "content", "ipline", "btBox"} {
		if classes[class] != 1 {
			return errors.New("horse password shell omitted/duplicated converted presentation section")
		}
	}
	var text strings.Builder
	var collectText func(*html.Node)
	collectText = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collectText(child)
		}
	}
	collectText(ipLine)
	if homeCount != 1 || !strings.Contains(text.String(), v.Password.ClientIP) {
		return errors.New("horse password shell lost original IP/home presentation")
	}
	p := v.Password
	if len(forms) != 1 || nodeAttr(forms[0], "name") != "go" || nodeAttr(forms[0], "action") != p.ActionURL || !strings.EqualFold(nodeAttr(forms[0], "method"), "post") || nodeAttr(forms[0], "target") != "" || nodeAttr(forms[0], "enctype") != "" {
		return errors.New("horse password shell changed original form")
	}
	if len(inputs) != len(p.QueryFields)+3 {
		return errors.New("horse password shell changed ordered control count")
	}
	first, last := inputs[0], inputs[len(inputs)-1]
	if nodeAttr(first, "type") != "password" || nodeAttr(first, "name") != "needpassword" || nodeAttr(first, "value") != "" || nodeAttr(first, "class") != "txt" {
		return errors.New("horse password shell changed empty original password control")
	}
	for i, field := range p.QueryFields {
		n := inputs[i+1]
		if nodeAttr(n, "type") != "hidden" || nodeAttr(n, "name") != field.Name || nodeAttr(n, "value") != field.Value {
			return errors.New("horse password shell changed query control order/value")
		}
	}
	sid := inputs[len(inputs)-2]
	if nodeAttr(sid, "type") != "hidden" || nodeAttr(sid, "name") != "sid" || nodeAttr(sid, "value") != v.SID {
		return errors.New("horse password shell changed separately appended SID")
	}
	if nodeAttr(last, "type") != "submit" || nodeAttr(last, "name") != "go" || nodeAttr(last, "class") != "btn" || strings.TrimSpace(nodeAttr(last, "value")) == "" {
		return errors.New("horse password shell changed original submit control")
	}
	return nil
}

// Use the actual complete converted main as its body ledger. The optional
// conversion-owned refresh has a separate exact typed ledger; all other chrome,
// metadata, resources, and controls retain the unmodified shared guard.
func validateHorsePasswordShellDocument(body, baseline []byte, v HorseTerminalView, layout pageLayout) error {
	return validateHorsePasswordShellDocumentWithRefresh(body, baseline, v, layout, "")
}

func validateHorsePasswordShellDocumentWithRefresh(body, baseline []byte, v HorseTerminalView, layout pageLayout, refreshContent string) error {
	if err := validateHorsePasswordShellRefreshContent(refreshContent); err != nil {
		return err
	}
	z := html.NewTokenizer(strings.NewReader(string(body)))
	for k := z.Next(); k != html.ErrorToken; k = z.Next() {
		if k != html.StartTagToken && k != html.SelfClosingTagToken {
			continue
		}
		seen := make(map[string]bool)
		for _, a := range z.Token().Attr {
			if seen[a.Key] {
				return errors.New("horse converted password document repeats attributes")
			}
			seen[a.Key] = true
		}
	}
	if z.Err() != io.EOF {
		return z.Err()
	}
	footer, err := validatedNativeExternalFooterLinks(layout.Footer, layout.SiteID)
	if err != nil {
		return err
	}
	doc, err := readLayoutDocument(body, footer)
	if err != nil {
		return err
	}
	if err := horseMainMarkers(body, 1); err != nil {
		return err
	}
	main := doc.slots["body"]
	if err := validateHorsePasswordShellControls(main, v); err != nil {
		return err
	}
	var outside func(*html.Node) error
	outside = func(n *html.Node) error {
		if n == main || n == doc.slots["header"] || n == doc.slots["footer"] {
			return nil
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "form", "input", "button", "select", "textarea", "go", "postfield", "anchor":
				return errors.New("horse password shell added controls outside protected content")
			}
			for _, a := range n.Attr {
				if a.Key == "href" || a.Key == "action" || a.Key == "src" {
					if err := horsePasswordShellCredentialURL(a.Val); err != nil {
						return err
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := outside(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := outside(doc.root); err != nil {
		return err
	}
	expected, err := readLayoutDocument(baseline, footer)
	if err != nil {
		return err
	}
	validationBody, err := horsePasswordShellRefreshValidationBody(body, doc, expected, refreshContent)
	if err != nil {
		return err
	}
	old := expected.slots["body"]
	if old == nil || old.Parent == nil {
		return errors.New("horse password shell original baseline missing main")
	}
	main.Parent.RemoveChild(main)
	old.Parent.InsertBefore(main, old)
	old.Parent.RemoveChild(old)
	root := expected.root
	for root.Parent != nil {
		root = root.Parent
	}
	var ledger layoutBuffer
	if err := html.Render(&ledger, root); err != nil {
		return err
	}
	return validateLayoutDocument(validationBody, ledger.Bytes(), nativeLayoutData{Layout: layout})
}

// The parsed document is a private validation copy, never the output bytes.
// Extract only the one previously verified owned refresh; do not move, copy,
// or authorize any other head resource from the actual document.
func horsePasswordShellRefreshValidationBody(body []byte, doc, expected layoutDocument, content string) ([]byte, error) {
	var refresh *html.Node
	count := 0
	for n := doc.head.FirstChild; n != nil; n = n.NextSibling {
		if n.Type == html.ElementNode && n.Data == "meta" && strings.EqualFold(nodeAttr(n, "http-equiv"), "refresh") {
			refresh = n
			count++
		}
	}
	if content == "" {
		if count != 0 {
			return nil, errors.New("horse password shell refresh has no original typed claim")
		}
		return body, nil
	}
	if count != 1 || refresh == nil || refresh.Parent != doc.head || len(refresh.Attr) != 2 || nodeAttr(refresh, "http-equiv") != "refresh" || nodeAttr(refresh, "content") != content {
		return nil, errors.New("horse password shell refresh differs from original typed claim")
	}
	for _, attr := range refresh.Attr {
		if attr.Namespace != "" || attr.Key != "http-equiv" && attr.Key != "content" {
			return nil, errors.New("horse password shell refresh adds metadata authority")
		}
	}
	actualHead, wantedHead := significantChildren(doc.head), significantChildren(expected.head)
	if len(wantedHead) == 0 {
		return nil, errors.New("horse password shell original baseline missing shared head")
	}
	start, refreshIndex := -1, -1
	for i, n := range actualHead {
		if n == refresh {
			refreshIndex = i
		}
		if renderHTMLNode(n) == renderHTMLNode(wantedHead[0]) {
			if start != -1 {
				return nil, errors.New("horse password shell duplicates shared head")
			}
			start = i
		}
	}
	if start < 0 || start+len(wantedHead) > refreshIndex {
		return nil, errors.New("horse password shell refresh interrupts or precedes shared head")
	}
	for i, want := range wantedHead {
		if renderHTMLNode(actualHead[start+i]) != renderHTMLNode(want) {
			return nil, errors.New("horse password shell refresh cannot authorize altered shared head")
		}
	}
	doc.head.RemoveChild(refresh)
	root := doc.root
	for root.Parent != nil {
		root = root.Parent
	}
	var validation layoutBuffer
	if err := html.Render(&validation, root); err != nil {
		return nil, err
	}
	return validation.Bytes(), nil
}

func RenderHorseTerminalWithShell(w io.Writer, ctx context.Context, source HorseTerminalView, service HorsePageService) error {
	if w == nil || ctx == nil {
		return errors.New("horse terminal writer/context required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if source.CustomPasswordShell == nil {
		return RenderHorseTerminal(w, source)
	}
	if err := ValidateHorseTerminalView(source); err != nil {
		return err
	}
	v := CloneHorseTerminalView(source)
	converter, ok := service.(HorsePasswordShellService)
	if !ok || nativeServiceMissing(service) || nativeServiceMissing(converter) {
		return errors.New("horse original custom password converter required")
	}
	claimed, err := converter.ConvertHorseCustomPasswordShell(ctx, v.Page, horseClonePageContext(v.PageContext), v.CustomPasswordShell.RawInput)
	if err != nil {
		return err
	}
	d := CloneHorsePasswordShellDocument(claimed)
	if err := validateHorsePasswordShellData(d); err != nil {
		return err
	}
	t, err := compileHorsePasswordShell(d.Template)
	if err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, horseTerminalTitle(v))
	if err != nil {
		return err
	}
	var body layoutBuffer
	if err := t.ExecuteTemplate(&body, horsePasswordDocumentName, horsePasswordShellData{Layout: layout, Context: v.PageContext, Values: d.Values, Lists: d.Lists, RefreshContent: d.RefreshContent}); err != nil {
		return err
	}
	before := CloneHorseTerminalView(v)
	before.CustomPasswordShell = nil
	var baseline layoutBuffer
	if err := RenderHorseTerminal(&baseline, before); err != nil {
		return err
	}
	if err := validateHorsePasswordShellDocumentWithRefresh(body.Bytes(), baseline.Bytes(), v, layout, d.RefreshContent); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = w.Write(body.Bytes())
	return err
}
