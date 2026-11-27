package httpapp

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// These legacy shared-chrome anchors are rewritten only when the corresponding
// native GET owner is present in the route snapshot supplied by the caller.
var nativeWAPLinkSharedNavigationPaths = map[string]string{
	"/waplogin.aspx":  frontend.LoginPath,
	"/wapindex.aspx":  frontend.HomepagePath,
	"/link/list.aspx": NativeWAPLinkColumnPath,
}

func nativeWAPLinkSharedNavigationTargets(routes []gin.RouteInfo) map[string]string {
	registered := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		if route.Method == "GET" {
			registered[route.Path] = struct{}{}
		}
	}
	targets := make(map[string]string, len(nativeWAPLinkSharedNavigationPaths))
	for source, target := range nativeWAPLinkSharedNavigationPaths {
		if _, ok := registered[target]; ok {
			targets[source] = target
		}
	}
	return targets
}

// Rewrite only same-origin, registered legacy navigation hrefs in anchor start
// tags. Forms and all unrelated markup remain byte-for-byte unchanged.
func rewriteNativeWAPLinkSharedNavigationHTML(source legacy.Text, w *auth.WAPWMLContext, routes []gin.RouteInfo) legacy.Text {
	if source == nil || w == nil {
		return source
	}
	targets := nativeWAPLinkSharedNavigationTargets(routes)
	if len(targets) == 0 {
		return source
	}
	input := source.String()
	tokenizer := html.NewTokenizer(strings.NewReader(input))
	var output strings.Builder
	output.Grow(len(input))
	offset, changed := 0, false
	for {
		kind := tokenizer.Next()
		raw := tokenizer.Raw()
		if len(raw) == 0 {
			break
		}
		start := offset
		offset += len(raw)
		var replacement string
		if kind == html.StartTagToken {
			name, hasAttr := tokenizer.TagName()
			if strings.EqualFold(string(name), "a") {
				var href []byte
				hrefs := 0
				for hasAttr {
					key, value, moreAttr := tokenizer.TagAttr()
					hasAttr = moreAttr
					if strings.EqualFold(string(key), "href") {
						hrefs++
						href = value
					}
				}
				if hrefs == 1 && href != nil {
					if target, ok := nativeWAPLinkSharedNavigationTarget(string(href), w, targets); ok {
						replacement = nativeWAPLinkChromeReplaceHref([]byte(input[start:offset]), target)
					}
				}
			}
		}
		if replacement != "" {
			output.WriteString(replacement)
			changed = true
		} else {
			output.WriteString(input[start:offset])
		}
		if kind == html.ErrorToken {
			break
		}
	}
	if offset < len(input) {
		output.WriteString(input[offset:])
	}
	if !changed {
		return source
	}
	return legacy.TextFromString(output.String())
}

func nativeWAPLinkSharedNavigationTarget(value string, w *auth.WAPWMLContext, targets map[string]string) (string, bool) {
	if w == nil || strings.ContainsAny(value, "\\\r\n\t\x00") {
		return "", false
	}
	target, err := url.Parse(value)
	if err != nil || target.User != nil || target.Opaque != "" || target.RawPath != "" {
		return "", false
	}
	relative := target.Scheme == "" && target.Host == ""
	if !relative {
		if target.Scheme == "" || target.Host == "" || strings.HasPrefix(value, "//") {
			return "", false
		}
		base, err := url.Parse(w.HTTPStart.String())
		if err != nil || base.Scheme == "" || base.Host == "" || base.User != nil ||
			!strings.EqualFold(base.Scheme, target.Scheme) || !nativeWAPLinkChromeSameAuthority(base, target) {
			return "", false
		}
	}
	path := target.Path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	var native string
	for legacyPath, registeredPath := range targets {
		if strings.EqualFold(path, legacyPath) {
			native = registeredPath
			break
		}
	}
	if native == "" {
		return "", false
	}
	if native == frontend.LoginPath {
		query, ok := nativeWAPLinkLoginNavigationQuery(target.RawQuery, targets["/wapindex.aspx"])
		if !ok {
			return "", false
		}
		target.RawQuery = query
	}
	target.Path = native
	target.RawPath = ""
	return target.String(), true
}

// Login performs a second URL decode before validating its return target.
// Replace just one known backurl value without re-encoding the other fields.
func nativeWAPLinkLoginNavigationQuery(query, homepage string) (string, bool) {
	parts := strings.Split(query, "&")
	found := false
	for i, part := range parts {
		key, value, named := strings.Cut(part, "=")
		if !named {
			continue
		}
		name, err := legacy.URLDecode([]byte(key), "utf-8")
		if err != nil {
			return "", false
		}
		if !strings.EqualFold(name.String(), "backurl") {
			continue
		}
		if found || homepage != frontend.HomepagePath {
			return "", false
		}
		found = true
		decoded, err := legacy.URLDecode([]byte(value), "utf-8")
		if err != nil {
			return "", false
		}
		decoded, err = legacy.URLDecode([]byte(decoded.String()), "utf-8")
		if err != nil {
			return "", false
		}
		back := strings.ReplaceAll(decoded.String(), "&amp;", "&")
		path, nested, hasQuery := strings.Cut(back, "?")
		if !hasQuery || !strings.EqualFold(strings.TrimPrefix(path, "/"), "wapindex.aspx") ||
			!nativeWAPLinkLoginHomepageQuery(nested) {
			return "", false
		}
		parts[i] = key + "=" + url.QueryEscape(homepage+"?"+nested)
	}
	return strings.Join(parts, "&"), true
}

func nativeWAPLinkLoginHomepageQuery(query string) bool {
	hasSite, hasClass := false, false
	for _, part := range strings.Split(query, "&") {
		name, value, named := strings.Cut(part, "=")
		if !named || value == "" || strings.Trim(value, "0123456789") != "" {
			return false
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return false
		}
		switch {
		case name == "siteid" && !hasSite && n > 0:
			hasSite = true
		case name == "classid" && !hasClass:
			hasClass = true
		default:
			return false
		}
	}
	return hasSite
}
