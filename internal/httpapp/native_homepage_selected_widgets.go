package httpapp

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/frontend"
)

var nativeHomepageForumSEO = regexp.MustCompile(`^/bbslist-([0-9]+)-([0-9]+)\.html$`)

// Convert a stored list reference, not an incoming route alias. The real list
// registrar still performs its own selected-class, license and access checks.
func nativeHomepageForumStoredTarget(value string, page frontend.PageContext) (string, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" ||
		u.RawPath != "" || u.Fragment != "" || strings.ContainsAny(value, "\\\r\n\x00") {
		return "", ErrNativeHomepagePending
	}
	path := "/" + strings.TrimPrefix(u.Path, "/")
	match := nativeHomepageForumSEO.FindStringSubmatch(path)
	if match == nil && !strings.EqualFold(path, "/bbs/book_list.aspx") && path != frontend.BookListPath {
		return "", ErrNativeHomepagePending
	}
	raw, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", ErrNativeHomepagePending
	}
	q := url.Values{}
	for key, values := range raw {
		key = strings.ToLower(key)
		if len(values) != 1 || q.Has(key) {
			return "", ErrNativeHomepagePending
		}
		switch key {
		case "siteid", "classid", "sid", "page", "gettotal", "action", "type", "key":
		default:
			return "", ErrNativeHomepagePending
		}
		q.Set(key, values[0])
	}
	site, siteErr := strconv.ParseInt(page.SiteID, 10, 64)
	if siteErr != nil || site <= 0 || strconv.FormatInt(site, 10) != page.SiteID || q.Get("siteid") != "" && q.Get("siteid") != page.SiteID {
		return "", ErrNativeHomepagePending
	}
	q.Set("siteid", page.SiteID)
	if sid := q.Get("sid"); sid != "" && (sid != page.SID || page.Navigation == nil || page.Navigation.State != frontend.NativeAccountMember) {
		return "", ErrNativeHomepagePending
	}
	if match != nil {
		for i, key := range []string{"classid", "page"} {
			n, parseErr := strconv.ParseInt(match[i+1], 10, 64)
			if parseErr != nil || n < 0 || key == "page" && n == 0 || strconv.FormatInt(n, 10) != match[i+1] || q.Get(key) != "" && q.Get(key) != match[i+1] {
				return "", ErrNativeHomepagePending
			}
			q.Set(key, match[i+1])
		}
	}
	target := frontend.BookListPath + "?" + q.Encode()
	if _, err := frontend.NativePageURL(target); err != nil {
		return "", err
	}
	return target, nil
}

// The only embedded frame is the actual selected definition's reviewed widget.
// Forecast content remains the HTTPS provider's live response, not generated data.
func nativeHomepageReviewedWeather(n *html.Node) (string, bool) {
	if n == nil || n.Type != html.ElementNode || n.Data != "iframe" || n.Parent == nil || n.Parent.Data != "y" || n.Parent.Parent == nil || n.Parent.Parent.Data != "div" {
		return "", false
	}
	parentClass := false
	for _, class := range strings.Fields(nativeLayoutAttribute(n.Parent.Parent, "class")) {
		parentClass = parentClass || class == "xk_t1"
	}
	if !parentClass || n.FirstChild != nil {
		return "", false
	}
	expected := map[string]string{"allowtransparency": "true", "frameborder": "0", "width": "105", "height": "29", "scrolling": "no"}
	seen := make(map[string]bool)
	var source string
	for _, attr := range n.Attr {
		if seen[attr.Key] {
			return "", false
		}
		seen[attr.Key] = true
		if attr.Key == "src" {
			source = attr.Val
		} else if attr.Key == "referrerpolicy" {
			if attr.Val != "no-referrer" {
				return "", false
			}
		} else if value, ok := expected[attr.Key]; !ok || attr.Val != value {
			return "", false
		}
	}
	for key := range expected {
		if !seen[key] {
			return "", false
		}
	}
	for child := n.Parent.FirstChild; child != nil; child = child.NextSibling {
		if child != n && child.Type != html.CommentNode && (child.Type != html.TextNode || strings.TrimSpace(child.Data) != "") {
			return "", false
		}
	}
	if strings.ContainsAny(source, "\\\r\n\t\x00") {
		return "", false
	}
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host != "tianqi.2345.com" || u.User != nil || u.Opaque != "" ||
		u.Path != "/plugin/widget/index.htm" || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return "", false
	}
	query, err := url.ParseQuery(u.RawQuery)
	values := map[string]string{"s": "3", "z": "3", "t": "1", "v": "0", "d": "3", "bd": "0", "k": "", "f": "", "q": "1", "e": "1", "a": "1", "c": "59287", "w": "105", "h": "29", "align": "center"}
	if err != nil || len(query) != len(values) {
		return "", false
	}
	for key, value := range values {
		if len(query[key]) != 1 || query.Get(key) != value {
			return "", false
		}
	}
	u.Scheme = "https"
	return u.String(), true
}
