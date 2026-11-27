package frontend

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"strings"
	"text/template/parse"

	"golang.org/x/net/html"
)

const clanTerminalDocumentName = "clan-original-terminal-document"

const clanTerminalDefaultTemplate = `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}{{if .RefreshContent}}<meta http-equiv="refresh" content="{{.RefreshContent}}">{{end}}</head><body class="kl-native">{{template "native-header" .Layout}}<main id="main" class="kl-native-main" data-native-slot="body" data-clan-terminal="{{index .Values "terminalKind"}}">{{.Body}}</main>{{template "native-footer" .Layout}}</body></html>`

// Pure preparation, no request/gate/source-engine execution. A complete source
// document must already have been migrated by the one original producer chain.
// This snapshot is fixed before Claim and cannot be derived from its output.
func PrepareClanTerminalDocument(v ClanTerminalView, source ClanTerminalDocument) (*ClanTerminalDocument, error) {
	if err := clanTerminalProjection(v); err != nil {
		return nil, err
	}
	d := CloneClanTerminalDocument(&source)
	if err := validateClanTerminalDocumentData(d); err != nil {
		return nil, err
	}
	if d.Original != nil {
		if err := validateClanOriginalBody(v, d.Original.Body); err != nil {
			return nil, err
		}
		return d, nil
	}
	if _, err := compileClanTerminalDocument(d.Template); err != nil {
		return nil, err
	}
	return d, nil
}

// Frontend-owned native wrapper for original DIRECT modes only. WEB must supply
// its complete source-prepared document; this builder cannot replace a shell.
func PrepareClanTerminalDefaultDocument(v ClanTerminalView, inheritedRefresh string) (*ClanTerminalDocument, error) {
	if v.Source == nil || v.Source.Mode != ClanTipDirect && v.Source.Mode != ClanPasswordDirect {
		return nil, errors.New("clan default builder cannot replace an original WEB shell")
	}
	return PrepareClanTerminalDocument(v, ClanTerminalDocument{
		Template:       clanTerminalDefaultTemplate,
		Values:         map[string]string{"terminalKind": string(v.Kind)},
		RefreshContent: inheritedRefresh,
	})
}

func compileClanTerminalDocument(source string) (*template.Template, error) {
	if !clanTerminalText(source) || strings.TrimSpace(source) == "" || strings.Contains(strings.ToLower(source), ".aspx") || strings.Contains(source, "<%") {
		return nil, errors.New("clan complete migrated terminal document missing")
	}
	base, err := template.New("layout.html").Funcs(template.FuncMap{"index": homepageIndex}).ParseFS(files, "templates/layout.html")
	if err != nil {
		return nil, err
	}
	custom, err := template.New(clanTerminalDocumentName).Funcs(template.FuncMap{"index": homepageIndex}).Option("missingkey=error").Parse(source)
	if err != nil {
		return nil, err
	}
	slots := map[string]string{"native-page-head": ".", "native-header": ".Layout", "native-footer": ".Layout"}
	counts := map[string]int{}
	for _, t := range custom.Templates() {
		if base.Lookup(t.Name()) != nil {
			return nil, errors.New("clan terminal overrides protected template")
		}
		if err := walkLayoutTree(t.Tree.Root, func(call *parse.TemplateNode) error {
			want, ok := slots[call.Name]
			if !ok || call.Pipe == nil || call.Pipe.String() != want {
				return errors.New("clan terminal has non-chrome or altered template call")
			}
			counts[call.Name]++
			return nil
		}); err != nil {
			return nil, err
		}
	}
	for name := range slots {
		if counts[name] != 1 {
			return nil, fmt.Errorf("clan terminal requires exactly one %s", name)
		}
	}
	for _, t := range custom.Templates() {
		if _, err := base.AddParseTree(t.Name(), t.Tree); err != nil {
			return nil, err
		}
	}
	return base.Option("missingkey=error"), nil
}

func validateClanTerminalDocumentData(d *ClanTerminalDocument) error {
	if d != nil && d.Original != nil {
		return validateClanOriginalTerminalDocument(d)
	}
	if d == nil || !clanTerminalText(d.Template) || d.Template == "" || clanTerminalRefresh(d.RefreshContent) != nil {
		return errors.New("clan terminal complete document/data missing")
	}
	if len(d.Values) > 10000 || len(d.Lists) > 10000 {
		return errors.New("clan terminal document collections exceed limit")
	}
	for name, value := range d.Values {
		if name == "" || !clanTerminalText(name) || !clanTerminalText(value) || clanTerminalCredential(name) {
			return errors.New("clan terminal invalid document value")
		}
	}
	for name, items := range d.Lists {
		if name == "" || !clanTerminalText(name) || len(items) > 10000 || clanTerminalCredential(name) {
			return errors.New("clan terminal invalid document list")
		}
		for _, item := range items {
			for _, value := range []string{item.Key, item.Label, item.Detail, item.URL, item.ExternalURL, item.PendingReason, item.ImageURL, item.ImageAlt} {
				if !clanTerminalText(value) {
					return errors.New("clan terminal invalid document list text")
				}
			}
		}
	}
	return nil
}

// Raw source can retain .aspx/WML syntax but cannot retain credential values.
func inspectClanTerminalCredentialURL(target string, depth int) error {
	if depth > 3 || !clanTerminalText(target) {
		return errors.New("clan raw terminal credential URL nesting invalid")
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
		if clanTerminalCredential(name) {
			return errors.New("clan raw terminal URL reflects credential field")
		}
		if strings.EqualFold(name, "backurl") || strings.EqualFold(name, "return") {
			for _, value := range values {
				if err := inspectClanTerminalCredentialURL(value, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func inspectClanTerminalSource(source string) error {
	z := html.NewTokenizer(strings.NewReader(source))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		seen := map[string]bool{}
		attrs := map[string]string{}
		for _, a := range t.Attr {
			if seen[a.Key] {
				return errors.New("clan terminal source repeats attributes")
			}
			seen[a.Key], attrs[a.Key] = true, a.Val
			if a.Key == "href" || a.Key == "action" || a.Key == "src" {
				if err := inspectClanTerminalCredentialURL(a.Val, 0); err != nil {
					return err
				}
			}
		}
		if t.Data == "input" || t.Data == "postfield" {
			name, value := attrs["name"], attrs["value"]
			if strings.EqualFold(attrs["type"], "password") && (name != "needpassword" || value != "") {
				return errors.New("clan terminal source contains a prefilled/foreign password")
			}
			if clanTerminalCredential(name) {
				allowed := name == "needpassword" && (t.Data == "input" && attrs["type"] == "password" && value == "" || t.Data == "postfield" && value == "$(needpassword)")
				if !allowed {
					return errors.New("clan terminal source reflects credential control")
				}
			}
		}
		if t.Data == "meta" && strings.EqualFold(attrs["http-equiv"], "refresh") {
			if _, target, ok := strings.Cut(attrs["content"], ";url="); ok {
				if err := inspectClanTerminalCredentialURL(target, 0); err != nil {
					return err
				}
			}
		}
	}
	if z.Err() != io.EOF {
		return z.Err()
	}
	return nil
}

func renderClanTerminalDocument(v ClanTerminalView, d *ClanTerminalDocument) ([]byte, pageLayout, error) {
	if d != nil && d.Original != nil {
		return renderClanOriginalTerminalDocument(v, d)
	}
	if err := validateClanTerminalDocumentData(d); err != nil {
		return nil, pageLayout{}, err
	}
	t, err := compileClanTerminalDocument(d.Template)
	if err != nil {
		return nil, pageLayout{}, err
	}
	layout, err := newPageLayout(v.PageContext, v.Title)
	if err != nil {
		return nil, pageLayout{}, err
	}
	body, err := clanTerminalBody(v)
	if err != nil {
		return nil, pageLayout{}, err
	}
	var out layoutBuffer
	data := clanTerminalDisplay{Layout: layout, Context: ClonePageContext(v.PageContext), Values: d.Values, Lists: d.Lists, Body: template.HTML(body), RefreshContent: d.RefreshContent}
	if err := t.ExecuteTemplate(&out, clanTerminalDocumentName, data); err != nil {
		return nil, pageLayout{}, err
	}
	return out.Bytes(), layout, nil
}

// Strip only the exact inherited source-owned meta from a validation COPY.
func clanTerminalValidationCopy(value []byte, layout pageLayout, refresh string) ([]byte, layoutDocument, error) {
	if err := clanTerminalRefresh(refresh); err != nil {
		return nil, layoutDocument{}, err
	}
	if err := inspectClanTerminalSource(string(value)); err != nil {
		return nil, layoutDocument{}, err
	}
	footer, err := validatedNativeExternalFooterLinks(layout.Footer, layout.SiteID)
	if err != nil {
		return nil, layoutDocument{}, err
	}
	doc, err := readLayoutDocument(value, footer)
	if err != nil {
		return nil, layoutDocument{}, err
	}
	// Retain the COMPLETE original tree for source/claim equality. Only the
	// second independent parse is stripped for the unchanged shared guard.
	original, err := readLayoutDocument(value, footer)
	if err != nil {
		return nil, layoutDocument{}, err
	}
	count := 0
	for n := doc.head.FirstChild; n != nil; {
		next := n.NextSibling
		if n.Type == html.ElementNode && n.Data == "meta" && strings.EqualFold(nodeAttr(n, "http-equiv"), "refresh") {
			if refresh == "" || nodeAttr(n, "content") != refresh {
				return nil, layoutDocument{}, errors.New("clan terminal refresh was invented/changed")
			}
			children := significantChildren(doc.head)
			if len(n.Attr) != 2 || len(children) == 0 || children[len(children)-1] != n {
				return nil, layoutDocument{}, errors.New("clan source refresh attributes/head position changed")
			}
			count++
			doc.head.RemoveChild(n)
		}
		n = next
	}
	if refresh != "" && count != 1 || refresh == "" && count != 0 {
		return nil, layoutDocument{}, errors.New("clan terminal inherited refresh missing/repeated")
	}
	return []byte("<!doctype html>" + renderHTMLNode(doc.root)), original, nil
}

func clanTerminalLedger(root *html.Node) []string {
	var result []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "form" || n.Data == "input" || n.Data == "button" || n.Data == "select" || n.Data == "textarea" || nodeClass(n, "subtitle") || nodeClass(n, "tip") || nodeClass(n, "ipline") || nodeClass(n, "btBox") {
				result = append(result, renderHTMLNode(n))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return result
}

func clanTerminalCloneNode(n *html.Node) *html.Node {
	c := &html.Node{Type: n.Type, DataAtom: n.DataAtom, Data: n.Data, Namespace: n.Namespace, Attr: append([]html.Attribute(nil), n.Attr...)}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		c.AppendChild(clanTerminalCloneNode(child))
	}
	return c
}

func validateClanTerminalExpected(value []byte, v ClanTerminalView, layout pageLayout, refresh string) error {
	if v.Source != nil && v.Source.ExpectedDocument != nil && v.Source.ExpectedDocument.Original != nil {
		return validateClanOriginalExpected(value, v, refresh)
	}
	clean, doc, err := clanTerminalValidationCopy(value, layout, refresh)
	if err != nil {
		return err
	}
	main := doc.slots["body"]
	if main == nil || main.Data != "main" || nodeAttr(main, "id") != "main" || nodeAttr(main, "data-clan-terminal") != string(v.Kind) {
		return errors.New("clan source expectation lacks actual terminal main")
	}
	canonical := &ClanTerminalDocument{Template: clanTerminalDefaultTemplate, Values: map[string]string{"terminalKind": string(v.Kind)}}
	base, _, err := renderClanTerminalDocument(v, canonical)
	if err != nil {
		return err
	}
	_, want, err := clanTerminalValidationCopy(base, layout, "")
	if err != nil {
		return err
	}
	if strings.Join(clanTerminalLedger(main), "\x00") != strings.Join(clanTerminalLedger(want.slots["body"]), "\x00") {
		return errors.New("clan source expectation changed exact tip/form/IP/home controls")
	}
	if v.Source.Mode == ClanTipDirect || v.Source.Mode == ClanPasswordDirect {
		if renderHTMLNode(main) != renderHTMLNode(want.slots["body"]) {
			return errors.New("clan DIRECT terminal differs from original full body")
		}
	}
	// This DOM is SOURCE EXPECTATION, fixed before Claim, never actual output.
	old := want.slots["body"]
	old.Parent.InsertBefore(clanTerminalCloneNode(main), old)
	old.Parent.RemoveChild(old)
	baseline := []byte("<!doctype html>" + renderHTMLNode(want.root))
	if err := validateLayoutDocument(clean, baseline, nativeLayoutData{Layout: layout}); err != nil {
		return err
	}
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode && n.Data == "script" {
			found := false
			for _, s := range significantChildren(want.head) {
				if renderHTMLNode(n) == renderHTMLNode(s) {
					found = true
				}
			}
			if !found || n.Parent != doc.head {
				return errors.New("clan terminal source expectation adds active script")
			}
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "form", "input", "button", "textarea", "select":
				owned := false
				for p := n; p != nil; p = p.Parent {
					if p == main || p == doc.slots["header"] || p == doc.slots["footer"] {
						owned = true
					}
				}
				if !owned {
					return errors.New("clan terminal control outside protected source slots")
				}
			}
			for _, a := range n.Attr {
				if strings.HasPrefix(strings.ToLower(a.Key), "on") {
					return errors.New("clan terminal source expectation adds event handler")
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(doc.root)
}

func validateClanTerminalClaim(value, expected []byte, v ClanTerminalView, layout pageLayout, refresh string) error {
	if v.Source != nil && v.Source.ExpectedDocument != nil && v.Source.ExpectedDocument.Original != nil {
		return validateClanOriginalClaim(value, expected, v, refresh)
	}
	actual, got, err := clanTerminalValidationCopy(value, layout, refresh)
	if err != nil {
		return err
	}
	baseline, want, err := clanTerminalValidationCopy(expected, layout, refresh)
	if err != nil {
		return err
	}
	if err := validateLayoutDocument(actual, baseline, nativeLayoutData{Layout: layout}); err != nil {
		return err
	}
	if renderHTMLNode(got.root) != renderHTMLNode(want.root) {
		return errors.New("clan actual complete document differs from pre-claim source expectation")
	}
	return nil
}
