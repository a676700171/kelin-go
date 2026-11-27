package auth

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/legacy"
)

func retiredWAPVersionHref(href string) bool {
	u, err := url.Parse(href)
	if err != nil || !strings.EqualFold(strings.TrimLeft(u.Path, "/"), "wapindex.aspx") {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	var sidValues []string
	for name, values := range query {
		if strings.EqualFold(name, "sid") {
			sidValues = append(sidValues, values...)
		}
	}
	if len(sidValues) != 1 {
		return false
	}
	parts := strings.Split(sidValues[0], "-")
	return len(parts) >= 6 && len(parts[1]) == 1 && parts[1][0] >= '1' && parts[1][0] <= '4'
}

func retiredWAPVersionLabel(label string) bool {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "\u7701\u6d41\u7248", "\u666e\u901a", "\u666e\u901a\u7248", "\u5f69\u7248", "\u7535\u8111", "\u7535\u8111\u7248", "\u7b80\u7248", "wap1.0", "wap 1.0", "wap2.0", "wap 2.0":
		return true
	}
	return false
}

// Remove only recognizable retired navigation links from database layouts.
// Tokenization locates spans; retained bytes/UTF-16 units are never reserialized.
// Post converters do not opt into this display-only policy.
func KeepLatestWAPLayoutLinks(source legacy.Text) legacy.Text {
	encoded, positions := wapUBBRegexInput(source)
	z := html.NewTokenizer(strings.NewReader(encoded))
	start, cursor, kept := -1, 0, 0
	var label strings.Builder
	var out legacy.Text
	removed := false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		from := cursor
		cursor += len(z.Raw())
		token := z.Token()
		switch kind {
		case html.StartTagToken:
			if token.Data == "a" {
				// A malformed nested anchor invalidates the earlier candidate.
				start = -1
				label.Reset()
				href, hrefCount := "", 0
				for _, attr := range token.Attr {
					if attr.Key == "href" {
						href, hrefCount = attr.Val, hrefCount+1
					}
				}
				if hrefCount == 1 && retiredWAPVersionHref(href) {
					start = from
				}
			}
		case html.TextToken:
			if start >= 0 {
				label.WriteString(token.Data)
			}
		case html.EndTagToken:
			if token.Data == "a" && start >= 0 {
				if retiredWAPVersionLabel(label.String()) {
					out = append(out, source[positions[kept]:positions[start]]...)
					kept, removed = cursor, true
				}
				start = -1
			}
		}
	}
	if !removed {
		return source
	}
	return append(out, source[positions[kept]:]...)
}
