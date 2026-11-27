package httpapp

import (
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"kelin-go/internal/frontend"
)

// Read only the original public partner/footer regions. Account UBB, stored
// scripts, event handlers and unrelated anchors never become display values.
func nativeMemberFooterPresentation(down, siteID string, displayURL func(string, string) (string, error)) (*frontend.NativeFooterPresentation, error) {
	nodes, err := nativeHeaderParseSource(down)
	if err != nil {
		return nil, err
	}
	footers := nativeHeaderFind(nodes, func(n *html.Node) bool {
		return n.Type == html.ElementNode && (n.Data == "footet" || n.Data == "footer")
	})
	if len(footers) == 0 {
		partners := nativeHeaderFind(nodes, func(n *html.Node) bool {
			return n.Type == html.ElementNode && (nativeHeaderHasClass(n, "tabBox") || nativeHeaderHasClass(n, "hang"))
		})
		if len(partners) != 0 {
			return nil, nativeHeaderParseError("partner source exists without a public footer")
		}
		return nil, nil
	}
	if len(footers) != 1 {
		return nil, nativeHeaderParseError("ambiguous public footer")
	}
	result := &frontend.NativeFooterPresentation{}
	boxes := nativeHeaderFind(nodes, func(n *html.Node) bool {
		return n.Type == html.ElementNode && nativeHeaderHasClass(n, "tabBox")
	})
	partners := nativeHeaderFind(nodes, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "ul" && nativeHeaderHasClass(n, "hang")
	})
	if len(boxes) > 1 || len(partners) > 1 || len(boxes) != len(partners) {
		return nil, nativeHeaderParseError("missing or ambiguous partner regions")
	}
	readLinks := func(region *html.Node) ([]frontend.NativePublicDisplayLink, error) {
		var links []frontend.NativePublicDisplayLink
		for _, anchor := range nativeHeaderFind([]*html.Node{region}, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "a"
		}) {
			link, err := nativeFooterPublicAnchor(anchor, siteID, displayURL)
			if err != nil {
				return nil, err
			}
			links = append(links, link)
		}
		return links, nil
	}
	if len(boxes) == 1 {
		headings := nativeHeaderFind([]*html.Node{boxes[0]}, func(n *html.Node) bool {
			return n.Type == html.ElementNode && nativeHeaderHasClass(n, "hd")
		})
		if len(headings) != 1 {
			return nil, nativeHeaderParseError("ambiguous partner heading")
		}
		labels := nativeHeaderFind([]*html.Node{headings[0]}, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "span"
		})
		icons := nativeHeaderFind([]*html.Node{headings[0]}, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "i" && nativeHeaderHasClass(n, "title-ico")
		})
		if len(labels) != 1 || len(icons) > 1 {
			return nil, nativeHeaderParseError("ambiguous partner label or icon")
		}
		result.PartnerTitle = nativeHeaderPlainText(labels[0])
		if len(icons) == 1 {
			result.PartnerIcon = nativeHeaderPlainText(icons[0])
		}
		result.PartnerTools, err = readLinks(headings[0])
		if err != nil {
			return nil, err
		}
		result.Partners, err = readLinks(partners[0])
		if err != nil {
			return nil, err
		}
	}
	regions := nativeHeaderFind([]*html.Node{footers[0]}, func(n *html.Node) bool {
		return n.Type == html.ElementNode && nativeHeaderHasClass(n, "xk_quandi")
	})
	if len(regions) != 1 {
		return nil, nativeHeaderParseError("missing or ambiguous copyright region")
	}
	headings := nativeHeaderFind(regions, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "h1" })
	paragraphs := nativeHeaderFind(regions, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "p" })
	if len(headings) != 1 || len(paragraphs) != 1 {
		return nil, nativeHeaderParseError("missing or ambiguous footer links/copyright")
	}
	result.Links, err = readLinks(headings[0])
	if err != nil {
		return nil, err
	}
	var readCopyright func(*html.Node) error
	readCopyright = func(n *html.Node) error {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "template") {
			return nil
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			link, err := nativeFooterPublicAnchor(n, siteID, displayURL)
			if err != nil {
				return err
			}
			result.Copyright = append(result.Copyright, frontend.NativeFooterPart{Link: &link})
			return nil
		}
		if n.Type == html.TextNode {
			text := strings.Join(strings.Fields(n.Data), " ")
			if text != "" {
				if strings.TrimLeftFunc(n.Data, unicode.IsSpace) != n.Data {
					text = " " + text
				}
				if strings.TrimRightFunc(n.Data, unicode.IsSpace) != n.Data {
					text += " "
				}
				result.Copyright = append(result.Copyright, frontend.NativeFooterPart{Text: text})
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := readCopyright(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := readCopyright(paragraphs[0]); err != nil {
		return nil, err
	}
	if err := frontend.ValidateNativeFooterPresentation(result, siteID); err != nil {
		return nil, nativeHeaderParseError(err.Error())
	}
	return result, nil
}

func nativeFooterPublicAnchor(anchor *html.Node, siteID string, displayURL func(string, string) (string, error)) (frontend.NativePublicDisplayLink, error) {
	var link frontend.NativePublicDisplayLink
	if nativeHeaderRepeatedAttribute(anchor, "href") || nativeHeaderRepeatedAttribute(anchor, "target") {
		return link, nativeHeaderParseError("ambiguous footer target")
	}
	link.Label = nativeHeaderPlainText(anchor)
	href, err := nativeHomepageContextAttribute("href", nativeLayoutAttribute(anchor, "href"), map[string]string{"siteid": siteID})
	if err != nil || link.Label == "" || nativeHomepageUBB.MatchString(link.Label) {
		return link, nativeHeaderParseError("invalid footer display value")
	}
	u, err := url.Parse(href)
	if err != nil {
		return link, nativeHeaderParseError("invalid footer URL")
	}
	if u.Scheme != "" || u.Host != "" {
		link.URL, link.External = href, true
	} else {
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return link, nativeHeaderParseError("invalid footer query")
		}
		hasSID := false
		for name := range query {
			hasSID = hasSID || strings.EqualFold(name, "sid")
		}
		if hasSID {
			if displayURL == nil {
				return link, nativeHeaderParseError("public display mode is unbound")
			}
			link.URL, err = displayURL(href, siteID)
		} else {
			link.URL, link.PendingReason, err = nativeHeaderPublicTarget(href, siteID)
		}
		if err != nil {
			return link, err
		}
	}
	if link.URL != "" {
		// The original malformed style="target=..." is not a target attribute.
		link.Target = nativeLayoutAttribute(anchor, "target")
	}
	return link, nil
}
