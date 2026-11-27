package httpapp

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Rewrite only the shared header's exact search form, and only when its native
// GET owner is present in the route snapshot supplied by the caller.
func rewriteNativeWAPLinkHeaderSearchHTML(source legacy.Text, w *auth.WAPWMLContext, routes []gin.RouteInfo) legacy.Text {
	if source == nil || w == nil || !nativeWAPLinkHeaderSearchGETRegistered(routes) {
		return source
	}
	input := source.String()
	if nativeWAPLinkHeaderSearchFormCount(input) != 1 {
		return source
	}
	tokenizer := html.NewTokenizer(strings.NewReader(input))
	var output strings.Builder
	output.Grow(len(input))
	offset := 0
	changed := false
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
			if strings.EqualFold(string(name), "form") {
				attrs := make([][2]string, 0, 8)
				duplicate := false
				for hasAttr {
					key, value, moreAttr := tokenizer.TagAttr()
					hasAttr = moreAttr
					for _, old := range attrs {
						if strings.EqualFold(old[0], string(key)) {
							duplicate = true
						}
					}
					attrs = append(attrs, [2]string{string(key), string(value)})
				}
				id, ids := "", 0
				method, methods := "", 0
				action, actions := "", 0
				for _, attr := range attrs {
					switch {
					case strings.EqualFold(attr[0], "id"):
						ids++
						id = attr[1]
					case strings.EqualFold(attr[0], "method"):
						methods++
						method = attr[1]
					case strings.EqualFold(attr[0], "action"):
						actions++
						action = attr[1]
					}
				}
				if ids == 1 && id == "search-form" && !duplicate && methods == 1 &&
					strings.EqualFold(method, "get") && actions == 1 {
					if target, ok := nativeWAPLinkHeaderSearchTarget(action, w); ok {
						replacement = nativeWAPLinkHeaderSearchReplaceAction([]byte(input[start:offset]), target)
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

func nativeWAPLinkHeaderSearchFormCount(source string) int {
	tokenizer := html.NewTokenizer(strings.NewReader(source))
	count := 0
	for {
		kind := tokenizer.Next()
		if kind == html.StartTagToken {
			name, hasAttr := tokenizer.TagName()
			if strings.EqualFold(string(name), "form") {
				for hasAttr {
					key, value, moreAttr := tokenizer.TagAttr()
					hasAttr = moreAttr
					if strings.EqualFold(string(key), "id") && string(value) == "search-form" {
						count++
					}
				}
			}
		}
		if kind == html.ErrorToken {
			return count
		}
	}
}

func nativeWAPLinkHeaderSearchGETRegistered(routes []gin.RouteInfo) bool {
	for _, route := range routes {
		if route.Method == "GET" && route.Path == frontend.SearchPath {
			return true
		}
	}
	return false
}

func nativeWAPLinkHeaderSearchTarget(value string, w *auth.WAPWMLContext) (string, bool) {
	if w == nil || strings.ContainsAny(value, "\\\r\n\t\x00") {
		return "", false
	}
	target, err := url.Parse(value)
	if err != nil || target.User != nil || target.Opaque != "" || target.RawPath != "" ||
		target.Path != "/bbs/book_search.aspx" || target.EscapedPath() != "/bbs/book_search.aspx" {
		return "", false
	}
	if target.Scheme == "" && target.Host == "" {
		if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
			return "", false
		}
	} else {
		if target.Scheme == "" || target.Host == "" || strings.HasPrefix(value, "//") {
			return "", false
		}
		base, err := url.Parse(w.HTTPStart.String())
		if err != nil || base.Scheme == "" || base.Host == "" || base.User != nil ||
			!strings.EqualFold(base.Scheme, target.Scheme) || !nativeWAPLinkChromeSameAuthority(base, target) {
			return "", false
		}
	}
	target.Path = frontend.SearchPath
	target.RawPath = ""
	return target.String(), true
}

func nativeWAPLinkHeaderSearchReplaceAction(raw []byte, target string) string {
	start, end, quote, ok := nativeWAPLinkHeaderSearchActionValue(raw)
	if !ok {
		return ""
	}
	if quote != '"' && quote != '\'' {
		return ""
	}
	var escaped strings.Builder
	for _, r := range target {
		switch r {
		case '&':
			escaped.WriteString("&amp;")
		case '<':
			escaped.WriteString("&lt;")
		case '"':
			if quote == '"' {
				escaped.WriteString("&quot;")
			} else {
				escaped.WriteRune(r)
			}
		case '\'':
			if quote == '\'' {
				escaped.WriteString("&#39;")
			} else {
				escaped.WriteRune(r)
			}
		default:
			escaped.WriteRune(r)
		}
	}
	var result strings.Builder
	result.Grow(len(raw) + escaped.Len())
	result.Write(raw[:start])
	result.WriteString(escaped.String())
	result.Write(raw[end:])
	return result.String()
}

func nativeWAPLinkHeaderSearchActionValue(raw []byte) (int, int, byte, bool) {
	if len(raw) < 4 || raw[0] != '<' {
		return 0, 0, 0, false
	}
	i := 1
	for i < len(raw) && !nativeWAPLinkChromeSpace(raw[i]) && raw[i] != '>' && raw[i] != '/' {
		i++
	}
	found, valueStart, valueEnd, quote := 0, 0, 0, byte(0)
	for i < len(raw) {
		for i < len(raw) && nativeWAPLinkChromeSpace(raw[i]) {
			i++
		}
		if i >= len(raw) || raw[i] == '>' {
			break
		}
		nameStart := i
		for i < len(raw) && !nativeWAPLinkChromeSpace(raw[i]) && raw[i] != '=' && raw[i] != '>' {
			i++
		}
		if i == nameStart {
			return 0, 0, 0, false
		}
		name := raw[nameStart:i]
		for i < len(raw) && nativeWAPLinkChromeSpace(raw[i]) {
			i++
		}
		if i >= len(raw) || raw[i] != '=' {
			continue
		}
		i++
		for i < len(raw) && nativeWAPLinkChromeSpace(raw[i]) {
			i++
		}
		if i >= len(raw) {
			return 0, 0, 0, false
		}
		q := raw[i]
		if q != '"' && q != '\'' {
			from := i
			for i < len(raw) && !nativeWAPLinkChromeSpace(raw[i]) && raw[i] != '>' {
				i++
			}
			if strings.EqualFold(string(name), "action") || i == from {
				return 0, 0, 0, false
			}
			continue
		}
		i++
		from := i
		for i < len(raw) && raw[i] != q {
			i++
		}
		if i >= len(raw) {
			return 0, 0, 0, false
		}
		if strings.EqualFold(string(name), "action") {
			found++
			valueStart, valueEnd, quote = from, i, q
		}
		i++
	}
	return valueStart, valueEnd, quote, found == 1
}
