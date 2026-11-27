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

var errNativeAdminGlobalForumMalformed = errors.New("native global forum request is malformed")

// Only this page's original checkbox list is multivalued. Other native admin
// openers retain their single-value transport contract.
func openNativeAdminGlobalForumPage(sessions *ASPNETSessionStore, r *http.Request) (*adminPageContext, error) {
	if sessions == nil {
		return nil, errNativeAdminRequest
	}
	malformed := func() (*adminPageContext, error) {
		return nil, errors.Join(errNativeAdminRequest, errNativeAdminGlobalForumMalformed)
	}
	if r == nil || r.URL == nil || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return malformed()
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return malformed()
		}
	}
	for _, input := range []struct {
		raw  string
		form bool
	}{{r.URL.RawQuery, false}, {string(body), true}} {
		values, err := url.ParseQuery(input.raw)
		if err != nil {
			return malformed()
		}
		keys := make(map[string]bool, len(values))
		for key, items := range values {
			folded := strings.ToLower(key)
			multiple := input.form && folded == "chkselect"
			if !utf8.ValidString(key) || len(items) == 0 || !multiple && (keys[folded] || len(items) != 1) {
				return malformed()
			}
			for _, value := range items {
				if !utf8.ValidString(value) {
					return malformed()
				}
			}
			keys[folded] = true
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return malformed()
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
		return malformed()
	}
	session, emit, err := sessions.Open(cookieValue)
	if err != nil {
		return nil, err
	}
	return &adminPageContext{values: values, session: session, emitSessionCookie: emit}, nil
}

func nativeAdminGlobalForumMalformedResponse() Response {
	return Response{Status: http.StatusBadRequest, Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Cache-Control": {"no-store"}}, Body: []byte("Invalid forum request.")}
}
