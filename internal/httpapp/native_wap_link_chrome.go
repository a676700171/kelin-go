package httpapp

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// bindNativeWAPLinkChrome scopes legacy shared-chrome URL conversion to the
// public registrar that owns these exact GET routes. Other page compositions
// continue using the original Top and Down callbacks unchanged.
func (f LegacyFlow) bindNativeWAPLinkChrome(base auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	if f.WAPReferenceNativePageURL == nil {
		return base
	}
	top, down := base.Page.Top, base.Page.Down
	base.Page.Top = func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if top == nil {
			return nil, auth.ErrWAPMessagePending
		}
		out, err := top(title, w)
		if err != nil {
			return out, err
		}
		return f.WAPLinkChromeOwner.rewrite(rewriteNativeWAPLinkChromeHTML(out, w), w), nil
	}
	base.Page.Down = func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if down == nil {
			return nil, auth.ErrWAPMessagePending
		}
		out, err := down(w)
		if err != nil {
			return out, err
		}
		return f.WAPLinkChromeOwner.rewrite(rewriteNativeWAPLinkChromeHTML(out, w), w), nil
	}
	return base
}

// These are the only known read-only anchor targets emitted by the shared
// site chrome that are owned by the native friend-link registrar.
var nativeWAPLinkChromeGETPaths = map[string]string{
	"/link/index.aspx":       NativeWAPLinkIndexPath,
	"/link/book_search.aspx": NativeWAPLinkSearchPath,
	"/link/book_list.aspx":   NativeWAPLinkListPath,
}

// rewriteNativeWAPLinkChromeHTML changes only href values on parsed anchor
// start tags. Forms, scripts, external links, and all unrelated markup remain
// byte-for-byte unchanged.
func rewriteNativeWAPLinkChromeHTML(source legacy.Text, w *auth.WAPWMLContext) legacy.Text {
	if source == nil || w == nil {
		return source
	}
	input := source.String()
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
					target, ok := nativeWAPLinkChromeTarget(string(href), w)
					if ok {
						// TagName/TagAttr normalize the tokenizer's backing buffer.
						// Preserve the original tag bytes outside the href value.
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

func nativeWAPLinkChromeTarget(value string, w *auth.WAPWMLContext) (string, bool) {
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
			!strings.EqualFold(base.Scheme, target.Scheme) ||
			!nativeWAPLinkChromeSameAuthority(base, target) {
			return "", false
		}
	}
	path := target.Path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	var native string
	for legacyPath, nativePath := range nativeWAPLinkChromeGETPaths {
		if strings.EqualFold(path, legacyPath) {
			native = nativePath
			break
		}
	}
	if native == "" {
		return "", false
	}
	target.Path = native
	target.RawPath = ""
	return target.String(), true
}

func nativeWAPLinkChromeSameAuthority(a, b *url.URL) bool {
	if !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		switch strings.ToLower(u.Scheme) {
		case "http":
			return "80"
		case "https":
			return "443"
		default:
			return ""
		}
	}
	return port(a) == port(b)
}

func nativeWAPLinkChromeReplaceHref(raw []byte, value string) string {
	start, end, quote, ok := nativeWAPLinkChromeHrefValue(raw)
	if !ok {
		return ""
	}
	var escaped strings.Builder
	for _, r := range value {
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

// Return the byte span of one quoted href value without reserializing the tag.
func nativeWAPLinkChromeHrefValue(raw []byte) (int, int, byte, bool) {
	if len(raw) < 4 || raw[0] != '<' {
		return 0, 0, 0, false
	}
	i := 1
	for i < len(raw) && !nativeWAPLinkChromeSpace(raw[i]) && raw[i] != '>' && raw[i] != '/' {
		i++
	}
	found := 0
	valueStart, valueEnd, quote := 0, 0, byte(0)
	for i < len(raw) {
		for i < len(raw) && nativeWAPLinkChromeSpace(raw[i]) {
			i++
		}
		if i >= len(raw) || raw[i] == '>' || raw[i] == '/' {
			break
		}
		nameStart := i
		for i < len(raw) && !nativeWAPLinkChromeSpace(raw[i]) && raw[i] != '=' && raw[i] != '>' && raw[i] != '/' {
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
		if q == '"' || q == '\'' {
			i++
			from := i
			for i < len(raw) && raw[i] != q {
				i++
			}
			if i >= len(raw) {
				return 0, 0, 0, false
			}
			if strings.EqualFold(string(name), "href") {
				found++
				valueStart, valueEnd, quote = from, i, q
			}
			i++
		} else {
			from := i
			for i < len(raw) && !nativeWAPLinkChromeSpace(raw[i]) && raw[i] != '>' {
				i++
			}
			if strings.EqualFold(string(name), "href") {
				found++
				return 0, 0, 0, false
			}
			if i == from {
				return 0, 0, 0, false
			}
		}
	}
	return valueStart, valueEnd, quote, found == 1
}

func nativeWAPLinkChromeSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}
