package httpapp

import (
	"crypto/sha256"
	"fmt"
	"io"
	"reflect"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const nativeHomepagePlacementOrigin = "data-native-placement-origin"

// Fragment parsing closes original cross-fragment ancestors. Retain the exact
// once-translated sources and parse them together only for placement metadata.
func nativeHomepagePartnerInContent(page nativeMemberResolvedPage, contentSources []string) (bool, error) {
	footer := page.context.Footer
	if footer == nil || footer.PartnerTitle == "" && len(footer.PartnerTools)+len(footer.Partners) == 0 {
		return false, nil
	}
	fail := func(reason string) (bool, error) {
		return false, fmt.Errorf("%w: partner placement %s", ErrNativeHomepagePending, reason)
	}
	chrome := page.chrome
	if !reflect.DeepEqual(footer, chrome.Footer) ||
		!strings.EqualFold(chrome.TopSHA256, fmt.Sprintf("%x", sha256.Sum256([]byte(chrome.TopSource)))) ||
		!strings.EqualFold(chrome.DownSHA256, fmt.Sprintf("%x", sha256.Sum256([]byte(chrome.DownSource)))) {
		return fail("does not match selected chrome sources")
	}
	projected, err := nativeMemberFooterPresentation(chrome.DownSource, page.context.SiteID, NativePublicDisplayModeURL)
	if err != nil || !reflect.DeepEqual(projected, footer) {
		return fail("does not match the selected footer projection")
	}
	sources := make([]string, 0, len(contentSources)+2)
	sources = append(sources, chrome.TopSource)
	sources = append(sources, contentSources...)
	sources = append(sources, chrome.DownSource)
	nodes, err := nativeHomepagePlacementParse(sources)
	if err != nil {
		return false, err
	}
	boxes := nativeHeaderFind(nodes, func(n *html.Node) bool {
		return n.Type == html.ElementNode && nativeLayoutAttribute(n, nativeHomepagePlacementOrigin) == "down" && nativeHeaderHasClass(n, "tabBox")
	})
	grids := nativeHeaderFind(nodes, func(n *html.Node) bool {
		return n.Type == html.ElementNode && nativeLayoutAttribute(n, nativeHomepagePlacementOrigin) == "down" && n.Data == "ul" && nativeHeaderHasClass(n, "hang")
	})
	copyright := nativeHeaderFind(nodes, func(n *html.Node) bool {
		return n.Type == html.ElementNode && nativeLayoutAttribute(n, nativeHomepagePlacementOrigin) == "down" && nativeHeaderHasClass(n, "xk_quandi")
	})
	if len(boxes) != 1 || len(grids) != 1 || len(copyright) != 1 {
		return fail("has missing or ambiguous original regions")
	}
	box, grid := boxes[0], grids[0]
	if nativeLayoutAttribute(box, nativeHomepagePlacementOrigin) != "down" ||
		nativeLayoutAttribute(grid, nativeHomepagePlacementOrigin) != "down" ||
		nativeLayoutAttribute(copyright[0], nativeHomepagePlacementOrigin) != "down" ||
		box.Parent != grid.Parent || nativeHomepagePlacementNext(box) != grid ||
		!nativeHomepagePlacementActive(box) || !nativeHomepagePlacementActive(grid) || !nativeHomepagePlacementActive(copyright[0]) {
		return fail("is not one active selected sibling pair")
	}
	for parent := box.Parent; parent != nil; parent = parent.Parent {
		if nativeLayoutAttribute(parent, nativeHomepagePlacementOrigin) != "content" || !nativeHomepagePlacementContainer(parent) {
			continue
		}
		if !nativeHomepagePlacementContains(parent, copyright[0]) {
			return true, nil
		}
	}
	return false, nil
}

// The private provenance attribute exists only in this parse, never in output.
// Parser-created nodes and native display wrappers cannot supply provenance.
func nativeHomepagePlacementParse(sources []string) ([]*html.Node, error) {
	var combined strings.Builder
	ends := make([]int, len(sources))
	for i, source := range sources {
		if strings.Contains(strings.ToLower(source), nativeHomepagePlacementOrigin) {
			return nil, fmt.Errorf("%w: reserved placement source attribute", ErrNativeHomepagePending)
		}
		combined.WriteString(source)
		ends[i] = combined.Len()
	}
	var marked strings.Builder
	z := html.NewTokenizer(strings.NewReader(combined.String()))
	offset, fragment := 0, 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return nil, z.Err()
			}
			break
		}
		raw := string(z.Raw())
		for fragment < len(ends)-1 && offset >= ends[fragment] {
			fragment++
		}
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			if offset+len(raw) > ends[fragment] {
				return nil, fmt.Errorf("%w: incomplete source placement tag", ErrNativeHomepagePending)
			}
			token := z.Token()
			origin := "content"
			if fragment == 0 {
				origin = "top"
			} else if fragment == len(ends)-1 {
				origin = "down"
			}
			token.Attr = append(token.Attr, html.Attribute{Key: nativeHomepagePlacementOrigin, Val: origin})
			marked.WriteString(token.String())
		} else {
			marked.WriteString(raw)
		}
		offset += len(raw)
	}
	return html.ParseFragment(strings.NewReader(marked.String()), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
}

func nativeHomepagePlacementNext(n *html.Node) *html.Node {
	for next := n.NextSibling; next != nil; next = next.NextSibling {
		if next.Type == html.CommentNode || next.Type == html.TextNode && strings.TrimSpace(next.Data) == "" {
			continue
		}
		return next
	}
	return nil
}

func nativeHomepagePlacementContains(parent, child *html.Node) bool {
	for n := child; n != nil; n = n.Parent {
		if n == parent {
			return true
		}
	}
	return false
}

func nativeHomepagePlacementContainer(n *html.Node) bool {
	if nativeHomepagePlacementSynthetic(n) {
		return false
	}
	switch n.Data {
	case "section", "div", "center", "table", "td", "th", "ul", "ol", "li", "p", "form", "fieldset":
		return true
	}
	return false
}

func nativeHomepagePlacementSynthetic(n *html.Node) bool {
	for _, attr := range n.Attr {
		if attr.Key == "data-native-slot" {
			return true
		}
	}
	for _, class := range strings.Fields(nativeLayoutAttribute(n, "class")) {
		if class == "native-site-index" || class == "kl-homepage-content" || class == "kl-native" || strings.HasPrefix(class, "kl-native-") {
			return true
		}
	}
	return false
}

func nativeHomepagePlacementActive(n *html.Node) bool {
	for ; n != nil; n = n.Parent {
		if nativeHomepagePlacementSynthetic(n) {
			return false
		}
		switch n.Data {
		case "script", "style", "template", "noscript":
			return false
		}
		for _, attr := range n.Attr {
			if attr.Key == "hidden" || attr.Key == "inert" || attr.Key == "aria-hidden" && strings.EqualFold(attr.Val, "true") {
				return false
			}
		}
		style := nativeLayoutAttribute(n, "style")
		// CSS comments can split the hiding property/value. Escaped spellings
		// cannot prove an active region without a CSS evaluator.
		if strings.Contains(style, "\\") {
			return false
		}
		for strings.Contains(style, "/*") {
			start := strings.Index(style, "/*")
			end := strings.Index(style[start+2:], "*/")
			if end < 0 {
				return false
			}
			style = style[:start] + style[start+2+end+2:]
		}
		for _, declaration := range strings.Split(style, ";") {
			parts := strings.SplitN(declaration, ":", 2)
			if len(parts) != 2 {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(parts[0]))
			value := strings.TrimSpace(strings.Split(strings.ToLower(parts[1]), "!")[0])
			if key == "display" && value == "none" || key == "visibility" && (value == "hidden" || value == "collapse") {
				return false
			}
		}
	}
	return true
}
