package httpapp

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var restoredDefaultShellCSS = [...]string{
	"/Template/default/default.css",
	"/css/orange.css",
	"/Template/starry_sky/static/css/starry-sky.css",
}

// Restore the installed shell's dependencies, not a database skin selection.
// The original Top still owns metadata, conversion, errors and side effects.
func wrapRestoredDefaultShellTop(enabled bool, top func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)) func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
	if !enabled || top == nil {
		return top
	}
	return func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		out, err := top(title, w)
		if err != nil {
			return out, err
		}
		return restoreDefaultShellCSSHead(out, w), nil
	}
}

func restoreDefaultShellCSSHead(top legacy.Text, w *auth.WAPWMLContext) legacy.Text {
	if w == nil || w.SiteID.String() != "1000" || w.CS == nil || w.CSS == nil || w.Ver == nil || w.Ver.String() == "1" {
		return top
	}
	selection := w.CS.Trim()
	if len(selection) != 0 && selection.String() != "0" || len(w.CSS.Trim()) != 0 {
		return top
	}
	text := top.String()
	z := html.NewTokenizer(bytes.NewBufferString(text))
	headAt, bodyAt, offset, heads, headEnds, bodies, documents := -1, -1, 0, 0, 0, 0, 0
	header, main, inHead := false, false, false
	var present [len(restoredDefaultShellCSS)]bool
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		start := offset
		offset += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken && kind != html.EndTagToken {
			continue
		}
		token := z.Token()
		if kind == html.StartTagToken && token.Data == "html" {
			documents++
		}
		if kind == html.StartTagToken && token.Data == "body" {
			bodies++
			bodyAt = start
		}
		if token.Data == "head" {
			if kind == html.StartTagToken {
				heads++
				inHead = true
			} else if kind == html.EndTagToken {
				headEnds++
				headAt, inHead = start, false
			}
		}
		if kind == html.EndTagToken {
			continue
		}
		var id, class, href, rel string
		for _, attr := range token.Attr {
			switch attr.Key {
			case "id":
				id = attr.Val
			case "class":
				class = attr.Val
			case "href":
				href = attr.Val
			case "rel":
				rel = attr.Val
			}
		}
		header = header || bodyAt >= 0 && token.Data == "header" && id == "header" && restoredCSSHasWord(class, "header")
		main = main || bodyAt >= 0 && token.Data == "div" && id == "main" && restoredCSSHasWord(class, "main") && restoredCSSHasWord(class, "aside-left")
		if inHead && token.Data == "link" && restoredCSSHasWord(strings.ToLower(rel), "stylesheet") {
			asset, err := url.Parse(href)
			if err != nil {
				continue
			}
			if asset.Host != "" {
				origin, err := url.Parse(w.HTTPStart.String())
				if err != nil || !strings.EqualFold(asset.Host, origin.Host) {
					continue
				}
			}
			for i, path := range restoredDefaultShellCSS {
				present[i] = present[i] || strings.EqualFold(asset.Path, path)
			}
		}
	}
	if documents != 1 || heads != 1 || headEnds != 1 || bodies != 1 || headAt < 0 || bodyAt < headAt || !header || !main {
		return top
	}
	var links strings.Builder
	for i, path := range restoredDefaultShellCSS {
		if !present[i] {
			links.WriteString("<link rel=\"stylesheet\" href=\"")
			links.WriteString(path)
			links.WriteString("\" type=\"text/css\" />\r\n")
		}
	}
	if links.Len() == 0 {
		return top
	}
	// Only the insertion is encoded. Original UTF-16, including lone
	// surrogates, remains byte-for-byte in the two untouched slices.
	at := len(legacy.TextFromString(text[:headAt]))
	insert := legacy.TextFromString(links.String())
	out := make(legacy.Text, 0, len(top)+len(insert))
	out = append(out, top[:at]...)
	out = append(out, insert...)
	return append(out, top[at:]...)
}

func restoredCSSHasWord(value, word string) bool {
	for _, part := range strings.Fields(value) {
		if part == word {
			return true
		}
	}
	return false
}
