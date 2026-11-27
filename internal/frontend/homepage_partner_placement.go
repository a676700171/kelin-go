package frontend

import (
	"html/template"
	"strings"

	"golang.org/x/net/html"
)

func homepageContentHasPartnerSection(content template.HTML) bool {
	tokens := html.NewTokenizer(strings.NewReader(string(content)))
	for kind := tokens.Next(); kind != html.ErrorToken; kind = tokens.Next() {
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := tokens.Token()
		for _, attr := range token.Attr {
			if attr.Key == "class" {
				for _, class := range strings.Fields(attr.Val) {
					if class == "kl-native-reference-partners" {
						return true
					}
				}
			}
		}
	}
	return false
}

// This is the sole new external-link location. The complete protected body is
// still compared with its generated baseline by validateLayoutDocument.
func nativeNodeWithinHomepagePartners(n *html.Node) bool {
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if parent.Data != "section" || !nodeClass(parent, "kl-native-reference-partners") {
			continue
		}
		content := parent.Parent
		if content == nil || !nodeClass(content, "kl-homepage-content") {
			return false
		}
		body := content.Parent
		return body != nil && nodeClass(body, "kl-native-main") && nodeAttr(body, "data-native-slot") == "body"
	}
	return false
}

func nativeHomepagePartnerLayoutValid(document layoutDocument) bool {
	count := 0
	var section *html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && nodeClass(n, "kl-native-reference-partners") {
			count++
			section = n
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(document.root)
	return count == 1 && section.Data == "section" && section.Parent != nil &&
		nodeClass(section.Parent, "kl-homepage-content") && section.Parent.Parent == document.slots["body"]
}
