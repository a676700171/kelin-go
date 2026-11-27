package auth

import "kelin-go/internal/legacy"

type WAPRequestCookie struct {
	Name, Value legacy.Text
}

// FindWAPRequestCookie also returns the first matching container's original
// name, allowing an HTTP adapter to retain that cookie's reference identity.
func FindWAPRequestCookie(header, name legacy.Text) (WAPRequestCookie, bool) {
	for _, cookie := range parseSIDCookies(header) {
		if equalCookieName(cookie.name, name) {
			return WAPRequestCookie{Name: cookie.name, Value: cookie.value}, true
		}
	}
	return WAPRequestCookie{}, false
}

// WAPRequestCookieValue exposes only the already-observed System.Web request
// name/value parser. The caller still owns header decoding and HTTP validation.
func WAPRequestCookieValue(header, name legacy.Text) (legacy.Text, bool) {
	cookie, exists := FindWAPRequestCookie(header, name)
	return cookie.Value, exists
}
