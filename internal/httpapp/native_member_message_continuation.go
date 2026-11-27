package httpapp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeMessageContinuation struct {
	Path, Method, RawQuery, SiteID, ClassID, SID, CSRF string
	Actor                                              int64
	Values                                             legacy.RequestValues
}

func nativeMessageContinuationKey(nonce string) string {
	return "NativeMemberMessages:Password:" + nonce
}
func nativeMessageDraftQuery(raw string) (string, error) {
	parts := strings.Split(raw, "&")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		key, _, _ := strings.Cut(part, "=")
		name, e := legacy.URLDecode([]byte(key), "utf-8")
		if e != nil {
			return "", e
		}
		if strings.EqualFold(name.String(), "needpassword") || strings.EqualFold(name.String(), "continuation") {
			continue
		}
		out = append(out, part)
	}
	return strings.Join(out, "&"), nil
}
func nativeMessageWithoutPassword(values legacy.Values) legacy.Values {
	result := make(legacy.Values, 0, len(values))
	for _, item := range values {
		if item.Name != nil && (strings.EqualFold(item.Name.String(), "needpassword") || strings.EqualFold(item.Name.String(), "continuation")) {
			continue
		}
		result = append(result, legacy.Parameter{Name: slices.Clone(item.Name), Value: slices.Clone(item.Value)})
	}
	return result
}

// Restore the immutable UTF-16 draft before the sole common-page resolution.
// Only the password comes from the continuation POST; IDs/actions/body remain
// the original request and are never round-tripped through HTML hidden fields.
func nativeMessageRestoreContinuation(r *http.Request, p *nativeMessagePage) error {
	nonce, e := nativeMessageSingle(p.values.Form, "continuation", true)
	if e != nil {
		return e
	}
	if len(nonce) == 0 {
		return nil
	}
	if r.Method != http.MethodPost || r.URL.RawQuery != "" || len(nonce) != 64 {
		return auth.ErrNativeMemberMessage
	}
	if _, e := hex.DecodeString(nonce.String()); e != nil {
		return auth.ErrNativeMemberMessage
	}
	allowed := map[string]bool{"action": true, "continuation": true, "csrf": true, "needpassword": true, "siteid": true, "classid": true, "sid": true}
	for _, item := range p.values.Form {
		if item.Name == nil || !allowed[strings.ToLower(item.Name.String())] {
			return auth.ErrNativeMemberMessage
		}
	}
	action, e := nativeMessageSingle(p.values.Form, "action", true)
	if e != nil || action.String() != "resume" {
		return auth.ErrNativeMemberMessage
	}
	stored, ok := p.session.GetString(nativeMessageContinuationKey(nonce.String()))
	if !ok || stored == "" {
		return auth.ErrNativeMemberMessage
	}
	var draft nativeMessageContinuation
	if e := json.Unmarshal([]byte(stored), &draft); e != nil {
		return auth.ErrNativeMemberMessage
	}
	if draft.Path != r.URL.Path || draft.Method != http.MethodGet && draft.Method != http.MethodPost || draft.CSRF == "" || draft.Actor <= 0 {
		return auth.ErrNativeMemberMessage
	}
	for _, pair := range []struct{ key, expected string }{{"siteid", draft.SiteID}, {"classid", draft.ClassID}, {"sid", draft.SID}, {"csrf", draft.CSRF}} {
		value, e := nativeMessageSingle(p.values.Form, pair.key, true)
		if e != nil || subtle.ConstantTimeCompare([]byte(value.String()), []byte(pair.expected)) != 1 {
			return auth.ErrNativeMemberMessage
		}
	}
	password, e := nativeMessageSingle(p.values.Form, "needpassword", true)
	if e != nil {
		return e
	}
	p.values = draft.Values
	p.values.Form = append(nativeMessageWithoutPassword(p.values.Form), legacy.Parameter{Name: legacy.TextFromString("needpassword"), Value: slices.Clone(password)})
	p.continuation = nonce.String()
	p.continuationActor = draft.Actor
	r.Method = draft.Method
	copyURL := *r.URL
	copyURL.RawQuery = draft.RawQuery
	r.URL = &copyURL
	return nil
}

func nativeMessagePasswordPrompt(r *http.Request, p *nativeMessagePage, outcome auth.NativeMemberPasswordGateOutcome) (frontend.MemberMessageResult, error) {
	if r == nil || r.URL == nil || p.scope.UserID <= 0 {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	nonce := p.continuation
	var draft nativeMessageContinuation
	if nonce != "" {
		stored, ok := p.session.GetString(nativeMessageContinuationKey(nonce))
		if !ok || stored == "" || json.Unmarshal([]byte(stored), &draft) != nil {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
	} else {
		random := make([]byte, 64)
		if _, e := rand.Read(random); e != nil {
			return frontend.MemberMessageResult{}, e
		}
		nonce = hex.EncodeToString(random[:32])
		query, e := nativeMessageDraftQuery(r.URL.RawQuery)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		draft = nativeMessageContinuation{Path: r.URL.Path, Method: r.Method, RawQuery: query, SiteID: p.page.context.SiteID, ClassID: p.page.context.ClassID, SID: p.page.context.SID, CSRF: hex.EncodeToString(random[32:]), Actor: p.scope.UserID, Values: legacy.RequestValues{Query: nativeMessageWithoutPassword(p.values.Query), Form: nativeMessageWithoutPassword(p.values.Form)}}
		encoded, e := json.Marshal(draft)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if !p.session.SetString(nativeMessageContinuationKey(nonce), string(encoded)) {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		p.continuation = nonce
		p.continuationActor = p.scope.UserID
	}
	view := nativeMessageBaseView(*p)
	// Slot 53 precedes original backurl processing: do not advertise an invalid
	// empty back link merely to satisfy the chrome at this earlier terminal.
	if p.back == "" {
		view.ReturnLinks = nil
	}
	view.Outcome = frontend.MemberMessageOutcome("PASSWORD_REQUIRED")
	if outcome == auth.NativeMemberPasswordRejected {
		view.Outcome = frontend.MemberMessageOutcome("PASSWORD_REJECTED")
	}
	view.PasswordPrompt = &frontend.MemberPasswordPrompt{FormActionURL: draft.Path, ClientIP: p.page.ip, ShowDisableHint: textIsNativeMyFileAdmin(p.page.envelope.Identity.Member.Record().ManagerLevel), HiddenFields: []frontend.NativeHiddenField{{Name: "siteid", Value: draft.SiteID}, {Name: "classid", Value: draft.ClassID}, {Name: "sid", Value: draft.SID}, {Name: "csrf", Value: draft.CSRF}, {Name: "action", Value: "resume"}, {Name: "continuation", Value: nonce}}}
	return nativeMessageRendered(*p, view)
}

func nativeMessageConsumeContinuation(p *nativeMessagePage) error {
	if p.continuation == "" {
		return nil
	}
	if !p.session.SetString(nativeMessageContinuationKey(p.continuation), "") {
		return auth.ErrNativeMemberMessage
	}
	p.continuation = ""
	p.continuationActor = 0
	return nil
}
