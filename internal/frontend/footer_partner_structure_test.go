package frontend

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func partnerFooterAttribute(n *html.Node, key string) string {
	for _, attribute := range n.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}

func partnerFooterHasClass(n *html.Node, class string) bool {
	for _, value := range strings.Fields(partnerFooterAttribute(n, "class")) {
		if value == class {
			return true
		}
	}
	return false
}

func partnerFooterFind(n *html.Node, predicate func(*html.Node) bool) []*html.Node {
	var result []*html.Node
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.ElementNode && predicate(current) {
			result = append(result, current)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return result
}

func partnerFooterElementChildren(n *html.Node) []*html.Node {
	var result []*html.Node
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode {
			result = append(result, child)
		}
	}
	return result
}

func partnerFooterText(n *html.Node) string {
	var result strings.Builder
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.TextNode {
			result.WriteString(current.Data)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return strings.TrimSpace(result.String())
}

func TestNativeFooterPartnersUseOriginalUnconstrainedChildren(t *testing.T) {
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "custom"
		}
		t.Run(name, func(t *testing.T) {
			view := fixtureLoginView()
			view.Presentation = LoginGeneral
			view.Footer = fixtureNativeFooter()
			// Duplicate labels are original ordered display entries, not a set.
			view.Footer.Partners = append(view.Footer.Partners, view.Footer.Partners[0])
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureCustomLayout}
			}
			var output bytes.Buffer
			if err := RenderLogin(&output, view); err != nil {
				t.Fatal(err)
			}
			document, err := html.Parse(bytes.NewReader(output.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			slots := partnerFooterFind(document, func(n *html.Node) bool {
				return partnerFooterAttribute(n, "data-native-slot") == "footer"
			})
			partners := partnerFooterFind(document, func(n *html.Node) bool {
				return partnerFooterHasClass(n, "kl-native-reference-partners")
			})
			if len(slots) != 1 || len(partners) != 1 || partners[0].Parent != slots[0] {
				t.Fatal("partners must remain directly inside the single protected footer slot")
			}
			children := partnerFooterElementChildren(partners[0])
			if len(children) != 2 || !partnerFooterHasClass(children[0], "tabBox") ||
				children[1].Data != "ul" || !partnerFooterHasClass(children[1], "hang") {
				t.Fatal("the original tabBox and hang must be direct siblings, without a new mains wrapper")
			}
			for current := partners[0]; current != nil; current = current.Parent {
				if current.Data == "main" || partnerFooterHasClass(current, "mains") {
					t.Fatal("shared partner footer was placed inside the page's constrained content")
				}
			}
			if len(partnerFooterFind(partners[0], func(n *html.Node) bool {
				return partnerFooterHasClass(n, "mains")
			})) != 0 {
				t.Fatal("partner descendants reintroduced the 720px mains constraint")
			}
			rows := partnerFooterElementChildren(children[1])
			if len(rows) != len(view.Footer.Partners) {
				t.Fatal("partner order/count changed")
			}
			for index, row := range rows {
				if row.Data != "li" || partnerFooterText(row) != view.Footer.Partners[index].Label {
					t.Fatal("partner labels, escaping, duplicate entries or order changed")
				}
			}
			footerChildren := partnerFooterElementChildren(slots[0])
			if len(footerChildren) != 2 || footerChildren[0] != partners[0] ||
				footerChildren[1].Data != "footer" || !partnerFooterHasClass(footerChildren[1], "xk_quandibg") {
				t.Fatal("partners and the original copyright footer must share their protected slot in order")
			}
			copyright := partnerFooterElementChildren(footerChildren[1])
			if len(copyright) != 1 || !partnerFooterHasClass(copyright[0], "xk_quandi") {
				t.Fatal("the copyright inner 720px structure must not be widened or removed")
			}
			search := partnerFooterFind(document, func(n *html.Node) bool {
				return partnerFooterHasClass(n, "kl-native-search")
			})
			if len(search) != 1 || search[0].Data != "a" || partnerFooterAttribute(search[0], "href") == "" {
				t.Fatal("authorized shared public search navigation was removed")
			}
		})
	}
}

func TestNativeFooterAbsentPartnersDoNotInventAFullWidthGroup(t *testing.T) {
	view := fixtureLoginView()
	view.Presentation = LoginGeneral
	view.Footer = fixtureNativeFooter()
	view.Footer.PartnerTitle, view.Footer.PartnerIcon = "", ""
	view.Footer.Partners, view.Footer.PartnerTools = nil, nil
	var output bytes.Buffer
	if err := RenderLogin(&output, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "kl-native-reference-partners") ||
		strings.Count(output.String(), `data-native-slot="footer"`) != 1 ||
		!strings.Contains(output.String(), `class="xk_quandi"`) {
		t.Fatal("empty original partner data must preserve copyright without inventing a group")
	}
}
