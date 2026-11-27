package frontend

import (
	"errors"
	"html/template"
	"io"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/legacy"
)

func memberMessageCloneFinalView(source MemberMessageView) MemberMessageView {
	view := source
	cloneLink := func(source *MemberMessageLink) *MemberMessageLink {
		if source == nil {
			return nil
		}
		copy := *source
		return &copy
	}
	if source.Terminal != nil {
		copy := *source.Terminal
		copy.Continue = cloneLink(source.Terminal.Continue)
		view.Terminal = &copy
	}
	if source.Diagnostic != nil {
		copy := *source.Diagnostic
		copy.Continue = cloneLink(source.Diagnostic.Continue)
		view.Diagnostic = &copy
	}
	if source.List != nil {
		copy := *source.List
		view.List = &copy
	}
	if source.Detail != nil {
		copy := *source.Detail
		view.Detail = &copy
	}
	return view
}

func memberMessageOriginalPositiveID(value string) bool {
	if !bookViewContentText(value) {
		return false
	}
	n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
	return err == nil && n > 0
}

func memberMessageValidateCompose(compose *MemberMessageCompose, page PageContext) error {
	if compose == nil {
		return errors.New("member message original compose form is missing")
	}
	if err := MemberMessageValidateForm(compose.Form, page, false); err != nil {
		return err
	}
	if err := MemberMessageValidateLinks(compose.Imports, page); err != nil {
		return err
	}
	for _, link := range compose.Imports {
		if link.Key != "all" && link.Key != "admin" && link.Key != "friend" {
			return errors.New("member message import capability is not original")
		}
		if link.URL != "" {
			if err := MemberMessageURL(link.URL, page, MemberMessageComposePath); err != nil {
				return err
			}
			target, _ := url.Parse(link.URL)
			if target.Query().Get("who") != link.Key {
				return errors.New("member message import target differs")
			}
		}
	}
	return nil
}

func memberMessageDiagnosticHTML(value string) (template.HTML, error) {
	if value == "" || len(value) > maxBookViewContentSource || !bookViewContentText(value) {
		return "", errors.New("member message source diagnostic text is invalid")
	}
	z := html.NewTokenizer(strings.NewReader(value))
	z.SetMaxBuf(maxBookViewContentSource)
	consumed := 0
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		raw := string(z.Raw())
		consumed += len(raw)
		token := z.Token()
		switch kind {
		case html.TextToken:
			if !bookViewContentText(token.Data) || strings.ContainsAny(raw, "<>") {
				return "", errors.New("member message diagnostic text is not escaped")
			}
		case html.SelfClosingTagToken:
			if token.Data != "br" || len(token.Attr) != 0 || raw != "<br/>" {
				return "", errors.New("member message diagnostic contains a non-source element")
			}
		default:
			return "", errors.New("member message diagnostic contains active or ambiguous markup")
		}
	}
	if z.Err() != io.EOF || consumed != len(value) {
		return "", errors.New("member message diagnostic token is truncated")
	}
	return template.HTML(value), nil
}

func memberMessageValidateDiagnostic(view MemberMessageView) error {
	d := view.Diagnostic
	if d == nil || view.Receipt != nil || view.PasswordPrompt != nil || view.Terminal != nil {
		return errors.New("member message source error has no isolated diagnostic")
	}
	if err := MemberMessageText(d.Info, d.Operation, d.Placement); err != nil {
		return err
	}
	if _, err := memberMessageDiagnosticHTML(d.HTML); err != nil {
		return err
	}
	switch d.Operation {
	case "send":
		if view.Kind != MemberMessageComposeKind || d.Placement != "before-info" || view.List != nil || view.Detail != nil || view.Delete != nil {
			return errors.New("member message send diagnostic placement/private slots differ")
		}
		if d.Info == "OK" {
			if view.Compose != nil || d.Continue == nil {
				return errors.New("member message retained INFO=OK carries a form or loses its original Continue")
			}
			if err := MemberMessageRequiredText(view.Message); err != nil {
				return err
			}
			if err := MemberMessageValidateLink(*d.Continue, view.PageContext, true, MemberMessageDetailPath, MemberMessageListPath); err != nil {
				return err
			}
		} else {
			if d.Continue != nil {
				return errors.New("member message unsuccessful diagnostic fabricates Continue")
			}
			if err := memberMessageValidateCompose(view.Compose, view.PageContext); err != nil {
				return err
			}
		}
	case "list":
		if view.Kind != MemberMessageListKind || d.Placement != "after-page" || d.Info != "" || d.Continue != nil || view.Compose != nil || view.Detail != nil || view.Delete != nil {
			return errors.New("member message list diagnostic placement/private slots differ")
		}
		if err := MemberMessageValidateList(view.List, view.PageContext); err != nil {
			return err
		}
	default:
		return errors.New("member message source diagnostic operation is not original")
	}
	return nil
}

func memberMessageValidatePaginationFallback(list *MemberMessageList, page PageContext) error {
	if list.PaginationFallbackText == "" {
		return nil
	}
	if list.Pagination != nil || len(list.PageLinks) != 0 {
		return errors.New("member message raw pagination fallback mixes pager slots")
	}
	if err := MemberMessageURL(list.PaginationFallbackText, page, MemberMessageListPath); err != nil {
		return err
	}
	u, _ := url.Parse(list.PaginationFallbackText)
	q := u.Query()
	allowed := map[string]bool{"siteid": true, "classid": true, "types": true, "issystem": true, "page": true, "backurl": true, "action": true, "key": true, "gettotal": true, "sid": true}
	for name := range q {
		if !allowed[name] {
			return errors.New("member message pagination fallback contains a non-source request field")
		}
	}
	if q.Get("classid") != page.ClassID || q.Get("types") != list.Types || q.Get("issystem") != list.IsSystem || q.Get("action") != "class" || q.Get("gettotal") != list.Total {
		return errors.New("member message pagination fallback replaces original list context")
	}
	for _, name := range []string{"page", "backurl", "key"} {
		if len(q[name]) != 1 {
			return errors.New("member message raw pagination fallback context is incomplete")
		}
	}
	if _, err := memberMessageSignedNumber(q.Get("page")); err != nil {
		return err
	}
	for _, field := range list.Search.HiddenFields {
		if field.Name == "backurl" && field.Value != q.Get("backurl") {
			return errors.New("member message pagination fallback changes source return")
		}
	}
	return nil
}

// The backend supplies one whole-conversation ToWML result. Validate all tokens
// before HTML5 repair, so the parser cannot discard a failed control as success.
func memberMessageConversationHTML(value string, page PageContext) (template.HTML, error) {
	if len(value) > maxBookViewContentSource || !bookViewContentText(value) || strings.Contains(value, "<%") {
		return "", ErrBookViewContent
	}
	z := html.NewTokenizer(strings.NewReader(value))
	z.SetMaxBuf(maxBookViewContentSource)
	ids := map[string]bool{}
	consumed, nodes := 0, 0
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		consumed += len(z.Raw())
		nodes++
		token := z.Token()
		if nodes > maxBookViewContentNodes {
			return "", ErrBookViewContent
		}
		switch kind {
		case html.TextToken:
			if !bookViewContentText(token.Data) {
				return "", ErrBookViewContent
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			node := &html.Node{Type: html.ElementNode, Data: token.Data, DataAtom: atom.Lookup([]byte(token.Data)), Attr: token.Attr}
			if err := validateBookViewContentElement(node, ids); err != nil {
				return "", err
			}
			if kind == html.SelfClosingTagToken && node.Data != "br" && node.Data != "hr" && node.Data != "img" {
				return "", ErrBookViewContent
			}
			for _, attr := range node.Attr {
				if attr.Key == "href" && !strings.HasPrefix(attr.Val, "#") {
					u, err := url.Parse(attr.Val)
					if err != nil {
						return "", err
					}
					if u.Scheme == "" && u.Host == "" {
						if err := MemberMessageURL(attr.Val, page); err != nil {
							return "", err
						}
					}
				}
			}
		case html.EndTagToken:
			if !bookViewContentElements[token.Data] || len(token.Attr) != 0 {
				return "", ErrBookViewContent
			}
		default:
			return "", ErrBookViewContent
		}
	}
	if z.Err() != io.EOF || consumed != len(value) {
		return "", ErrBookViewContent
	}
	parts, err := html.ParseFragment(strings.NewReader(value), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	var repaired strings.Builder
	for _, part := range parts {
		if err := html.Render(&repaired, part); err != nil {
			return "", err
		}
	}
	return RenderBookViewContent(&BookViewContent{HTML: repaired.String()})
}
