package frontend

import (
	"errors"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// This is one reviewed display provider, not permission to embed stored frames.
func homepageWeatherSourceURL(value string) bool {
	if len(value) > 2048 || strings.ContainsAny(value, "\\\r\n\t\x00") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Host != "tianqi.2345.com" ||
		u.User != nil || u.Opaque != "" || u.Path != "/plugin/widget/index.htm" ||
		u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	expected := map[string]string{"s": "3", "z": "3", "t": "1", "v": "0", "d": "3", "bd": "0",
		"k": "", "f": "", "q": "1", "e": "1", "a": "1", "c": "59287", "w": "105", "h": "29", "align": "center"}
	if err != nil || len(query) != len(expected) {
		return false
	}
	for key, value := range expected {
		values := query[key]
		if len(values) != 1 || values[0] != value {
			return false
		}
	}
	return true
}

func validateHomepageWeatherFrame(n *html.Node) error {
	invalid := errors.New("homepage weather frame must match the reviewed HTTPS display contract")
	if n == nil || n.Type != html.ElementNode || n.Data != "iframe" || n.Parent == nil ||
		n.Parent.Data != "y" || n.Parent.Parent == nil || n.Parent.Parent.Data != "div" {
		return invalid
	}
	matchedParent := false
	for _, class := range strings.Fields(nodeAttr(n.Parent.Parent, "class")) {
		matchedParent = matchedParent || class == "xk_t1"
	}
	if !matchedParent {
		return invalid
	}
	expected := map[string]string{"allowtransparency": "true", "frameborder": "0", "width": "105",
		"height": "29", "scrolling": "no", "referrerpolicy": "no-referrer"}
	seen := make(map[string]bool)
	for _, attr := range n.Attr {
		if seen[attr.Key] {
			return invalid
		}
		seen[attr.Key] = true
		if attr.Key == "src" {
			if !homepageWeatherSourceURL(attr.Val) {
				return invalid
			}
		} else if value, ok := expected[attr.Key]; !ok || attr.Val != value {
			return invalid
		}
	}
	if len(seen) != len(expected)+1 || !seen["src"] {
		return invalid
	}
	for sibling := n.Parent.FirstChild; sibling != nil; sibling = sibling.NextSibling {
		if sibling != n && sibling.Type != html.CommentNode &&
			(sibling.Type != html.TextNode || strings.TrimSpace(sibling.Data) != "") {
			return invalid
		}
	}
	if n.FirstChild != nil {
		return invalid
	}
	return nil
}
