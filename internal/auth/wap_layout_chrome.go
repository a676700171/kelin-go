package auth

import (
	"kelin-go/internal/legacy"
	"slices"
)

// The unified presentation also uses the restored HTML shell for WAP2. Only
// this local eligibility check sees a copy; the live version/SID is unchanged.
func unwrapWAPPageLayoutChrome(source legacy.Text, w *WAPWMLContext, allHTML bool) legacy.Text {
	if allHTML && w != nil && textEqual(w.Ver, "2") {
		copy := *w
		copy.Ver = legacy.TextFromString("3")
		return unwrapWAPLayoutChrome(source, &copy)
	}
	return unwrapWAPLayoutChrome(source, w)
}

// PageWap wraps global chrome in sysad. A restored HTML header/footer can span
// the page body, so that extra closing div would close the template's main early.
// Only unwrap a single generated outer shell; never strip ordinary template divs.
func unwrapWAPLayoutChrome(source legacy.Text, w *WAPWMLContext) legacy.Text {
	text := legacy.TextFromString
	if w == nil || !(textEqual(w.Ver, "3") || textEqual(w.Ver, "4") || textEqual(w.Ver, "5")) {
		return source
	}
	prefix, suffix := text("[div=sysad"), text("[/div]")
	if len(source) < len(prefix)+len(suffix)+1 || !slices.Equal(source[:len(prefix)], prefix) || !slices.Equal(source[len(source)-len(suffix):], suffix) {
		return source
	}
	at := len(prefix)
	for at < len(source) && source[at] >= '0' && source[at] <= '9' {
		at++
	}
	if at >= len(source) || source[at] != ']' {
		return source
	}
	body := source[at+1 : len(source)-len(suffix)]
	for i := 0; i+len(prefix) <= len(body); i++ {
		if slices.Equal(body[i:i+len(prefix)], prefix) {
			return source
		}
	}
	open := text("[div=")
	depth := 1
	for i := at + 1; i < len(source); i++ {
		if i+len(open) <= len(source) && slices.Equal(source[i:i+len(open)], open) {
			end := i + len(open)
			for end < len(source) && source[end] != ']' {
				end++
			}
			if end == len(source) {
				return source
			}
			depth++
			i = end
		} else if i+len(suffix) <= len(source) && slices.Equal(source[i:i+len(suffix)], suffix) {
			depth--
			if depth == 0 {
				if i == len(source)-len(suffix) {
					return body
				}
				return source
			}
			i += len(suffix) - 1
		}
	}
	return source
}
