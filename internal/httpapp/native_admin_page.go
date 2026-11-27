package httpapp

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var errNativeAdminRequest = errors.New("native admin request is malformed or unavailable")

// The native opener shares Session mechanics, not a LegacyFlow or Page runtime.
func openNativeAdminPage(sessions *ASPNETSessionStore, r *http.Request) (*adminPageContext, error) {
	if sessions == nil || r == nil || r.URL == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
		return nil, errNativeAdminRequest
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return nil, errNativeAdminRequest
		}
	}
	for _, input := range []string{r.URL.RawQuery, string(body)} {
		values, err := url.ParseQuery(input)
		if err != nil {
			return nil, errNativeAdminRequest
		}
		keys := make(map[string]bool, len(values))
		for key, items := range values {
			folded := strings.ToLower(key)
			if !utf8.ValidString(key) || keys[folded] || len(items) != 1 || !utf8.ValidString(items[0]) {
				return nil, errNativeAdminRequest
			}
			keys[folded] = true
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return nil, err
	}
	var cookieValue *string
	var count int
	for _, cookie := range r.Cookies() {
		if cookie.Name == ASPNETSessionCookieName {
			count++
			value := cookie.Value
			cookieValue = &value
		}
	}
	if count > 1 {
		return nil, errNativeAdminRequest
	}
	session, emit, err := sessions.Open(cookieValue)
	if err != nil {
		return nil, err
	}
	return &adminPageContext{values: values, session: session, emitSessionCookie: emit}, nil
}

func nativeAdminMethod(r *http.Request, methods ...string) (Response, bool) {
	for _, method := range methods {
		if r != nil && r.Method == method {
			return Response{}, true
		}
	}
	return Response{Status: http.StatusMethodNotAllowed, Header: http.Header{"Allow": {strings.Join(methods, ", ")}, "Cache-Control": {"no-store"}}}, false
}
