package httpapp

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var errNativeAdminUserRequestMalformed = errors.New("native user management request is malformed")

const nativeAdminUserReadTokenProofKey = "NativeAdminUserRead:TokenProof"

// The original row checkbox is the only repeated control on this page.
// This does not widen the shared native admin transport opener.
func openNativeAdminUserReadPage(sessions *ASPNETSessionStore, r *http.Request) (*adminPageContext, error) {
	if sessions == nil {
		return nil, errNativeAdminRequest
	}
	malformed := func() (*adminPageContext, error) {
		return nil, errors.Join(errNativeAdminRequest, errNativeAdminUserRequestMalformed)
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
		seen := map[string]bool{}
		for name, items := range values {
			folded := strings.ToLower(name)
			multiple := input.form && folded == "chkselect"
			if !utf8.ValidString(name) || len(items) == 0 || !multiple && (seen[folded] || len(items) != 1) {
				return malformed()
			}
			for _, item := range items {
				if !utf8.ValidString(item) {
					return malformed()
				}
			}
			seen[folded] = true
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return malformed()
	}
	var cookieValue *string
	count := 0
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

func nativeAdminUserMalformedResponse() Response {
	return Response{Status: http.StatusBadRequest, Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Cache-Control": {"no-store"}}, Body: []byte("Invalid user request.")}
}

func nativeAdminUserReadBindTokens(page *adminPageContext) error {
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return errNativeAdminReads
	}
	bound, _ := page.session.GetString(nativeAdminUserReadTokenProofKey)
	if bound == proof {
		return nil
	}
	for _, key := range []string{"NativeAdminUserRead:CSRF", nativeAdminUserBulkLockCSRF, nativeAdminUserBulkLockReservation, nativeAdminUserBulkLockFlashKey, nativeAdminUserDeleteCSRF, nativeAdminUserDeleteReservation, nativeAdminUserDeleteFlashKey} {
		if !page.session.SetString(key, "") {
			return errNativeAdminReads
		}
	}
	if !page.session.SetString(nativeAdminUserReadTokenProofKey, proof) {
		return errNativeAdminReads
	}
	return nil
}

// Strip only the inert selection/sentinel controls on a genuine read event.
// Search values, including QQ, are kept for the existing one-pass input filter.
func nativeAdminUserReadValues(values legacy.RequestValues, method string) (legacy.RequestValues, error) {
	fail := func() (legacy.RequestValues, error) { return legacy.RequestValues{}, errNativeAdminReads }
	if method == http.MethodPost && len(values.Query) != 0 {
		return fail()
	}
	out := legacy.RequestValues{Query: make(legacy.Values, 0, len(values.Query)), Form: make(legacy.Values, 0, len(values.Form))}
	for _, group := range []struct {
		values legacy.Values
		form   bool
	}{{values.Query, false}, {values.Form, true}} {
		seen := map[string]bool{}
		for _, field := range group.values {
			name := strings.ToLower(field.Name.String())
			allowed := name == "bt_go" || name == "bt_dosearch"
			for _, key := range nativeAdminUserBulkQueryFields {
				allowed = allowed || strings.EqualFold(name, key)
			}
			// Preserve existing ignored GET scope hints, never use them as proof.
			allowed = allowed || !group.form && (name == "siteid" || name == "userid" || name == "super")
			allowed = allowed || group.form && (name == "csrf" || name == "commandtype" || name == "hidhangbiaoshis" || name == "chkselect" || name == "chkall")
			if !allowed || seen[name] && !(group.form && name == "chkselect") {
				return fail()
			}
			seen[name] = true
			if name == "commandtype" {
				if len(field.Value) != 0 {
					return fail()
				}
				continue
			}
			if group.form && (name == "hidhangbiaoshis" || name == "chkselect" || name == "chkall") {
				continue
			}
			copy := legacy.Parameter{Name: slices.Clone(field.Name), Value: slices.Clone(field.Value)}
			if group.form {
				out.Form = append(out.Form, copy)
			} else {
				out.Query = append(out.Query, copy)
			}
		}
	}
	goEvent, searchEvent := nativeAdminUserReadControl(out, "bt_go") != nil, nativeAdminUserReadControl(out, "bt_DoSearch") != nil
	if goEvent && searchEvent || method == http.MethodPost && !goEvent && !searchEvent {
		return fail()
	}
	// Existing native sorting consumes Query; preserve original POST sort fields
	// there as well without changing their raw values or trusting scope inputs.
	for _, name := range []string{"sort", "direction"} {
		if value := out.Form.Get(name); value != nil {
			out.Query = append(out.Query, legacy.Parameter{Name: legacy.TextFromString(name), Value: slices.Clone(value)})
		}
	}
	return out, nil
}

func nativeAdminUserReadControl(values legacy.RequestValues, name string) legacy.Text {
	if value := values.Form.Get(name); value != nil {
		return value
	}
	return values.Query.Get(name)
}

func nativeAdminUserReadGoValues(values legacy.RequestValues) error {
	if nativeAdminUserReadControl(values, "bt_go") == nil {
		return nil
	}
	for _, name := range []string{"tb_page", "tb_pagecount"} {
		value := nativeAdminUserReadControl(values, name)
		n, err := legacy.ParseInt64(value.Trim().String())
		if value == nil || len(value.Trim()) == 0 || err != nil || n < 1 || n > 2147483647 {
			return errNativeAdminReads
		}
	}
	return nil
}
