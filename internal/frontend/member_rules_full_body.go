package frontend

import (
	"errors"
	"html/template"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// This is a page body, never a document shell or a raw template program.
// Its definition/values have already crossed the backend's one-call ToWML.
func memberRulesFormattedLevelBody(v MemberLevelRulesView) (template.HTML, error) {
	if v.FormattedBody == nil {
		return "", nil
	}
	if v.Outcome != RankRulesReady || v.SourceVersion == "1" || v.CustomLayout != nil {
		return "", errors.New("formatted level body is only the regular modern branch")
	}
	value, err := renderBookListFragment(v.FormattedBody, v.PageContext)
	if err != nil {
		return "", err
	}
	allowed := map[string]bool{
		"div": true, "p": true, "span": true, "font": true, "b": true, "strong": true, "i": true, "em": true,
		"u": true, "s": true, "strike": true, "small": true, "big": true, "br": true, "sub": true, "sup": true,
		"img": true, "a": true, "hr": true, "ul": true, "ol": true, "li": true, "table": true, "tbody": true,
		"thead": true, "tfoot": true, "tr": true, "td": true, "th": true, "caption": true, "blockquote": true,
		"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "pre": true, "code": true,
		"form": true, "input": true, "button": true, "label": true, "select": true, "option": true, "textarea": true,
	}
	nodes, err := html.ParseFragment(strings.NewReader(string(value)), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	expected := make(map[string]RankRulesLink, 5)
	for _, link := range v.Related {
		expected[link.Key] = link
	}
	expected[v.Return.Key] = v.Return
	seen := make(map[string]int, 5)
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			if !allowed[n.Data] {
				return errors.New("formatted level body contains an unsupported active tag")
			}
			for _, attr := range n.Attr {
				if strings.HasPrefix(attr.Key, "on") || attr.Key == "srcdoc" || attr.Key == "formaction" || attr.Key == "srcset" {
					return errors.New("formatted level body contains an executable attribute")
				}
				if attr.Key == "style" {
					if err := ValidateNativeInlineCSS(attr.Val); err != nil {
						return err
					}
				}
				if n.Data == "img" && attr.Key == "src" {
					if err := memberRulesImageCheck(MemberRulesImageSection{Rows: []MemberRulesImageRow{{Range: "body", Image: MemberRulesImage{URL: attr.Val}}}}); err != nil {
						return err
					}
				}
			}
			if key := nodeAttr(n, "data-link-key"); key != "" {
				link, ok := expected[key]
				if !ok {
					return errors.New("formatted level body invented a protected rule control")
				}
				seen[key]++
				if link.URL != "" {
					if n.Data != "a" || nodeAttr(n, "href") != link.URL {
						return errors.New("formatted level body changed an installed rule target")
					}
				} else if n.Data != "span" || nodeAttr(n, "aria-disabled") != "true" || nodeAttr(n, "href") != "" {
					return errors.New("formatted level body activated a pending rule target")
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
	for _, n := range nodes {
		if err := walk(n); err != nil {
			return "", err
		}
	}
	for key := range expected {
		if seen[key] != 1 {
			return "", errors.New("formatted level body lost or duplicated an original rule control")
		}
	}
	return value, nil
}
