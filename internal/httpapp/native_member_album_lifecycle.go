package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func (s NativeMemberAlbumService) run(ctx context.Context, r *http.Request, kind frontend.MemberAlbumKind) (result frontend.MemberAlbumResult, err error) {
	result, _, err = s.runResponse(ctx, r, kind, nil)
	return result, err
}
func (s NativeMemberAlbumService) runResponse(ctx context.Context, r *http.Request, kind frontend.MemberAlbumKind, writer http.ResponseWriter) (result frontend.MemberAlbumResult, handled bool, err error) {
	if ctx == nil || r == nil {
		return result, false, auth.ErrNativeMemberAlbum
	}
	r = r.Clone(ctx)
	f, cleanup, e := s.open(ctx, r, kind)
	var response *nativeAlbumResponseWriter
	if writer != nil {
		response = &nativeAlbumResponseWriter{ResponseWriter: writer}
		f.responseWriter = response
	}
	failure := func(e error) error {
		if f.progress == nil {
			return e
		}
		f.progress.Cause = e
		for _, receipt := range f.progress.Receipts {
			f.progress.RetryForbidden = f.progress.RetryForbidden || receipt.Attempted
		}
		return f.progress
	}
	defer func() {
		if response != nil {
			handled = response.written
		}
		err = errors.Join(err, cleanup())
		if err != nil {
			err = failure(err)
		}
		if s.Observe != nil && f.progress != nil {
			visits := slices.Clone(f.progress.Visits)
			for i := range visits {
				visits[i].Receipts = slices.Clone(visits[i].Receipts)
			}
			s.Observe(NativeMemberAlbumObservation{Kind: kind, Path: f.path, Receipts: slices.Clone(f.progress.Receipts), Visits: visits, SwallowedImageErrors: slices.Clone(f.progress.SwallowedImageErrors), RetryForbidden: f.progress.RetryForbidden, Cause: err})
		}
	}()
	if e != nil {
		return result, false, e
	}
	if f.page.access != NativeMemberLoginAllowed {
		result, e = nativeAlbumUnavailable(f, frontend.MemberAlbumDenied, f.page.message)
		return result, false, e
	}
	if f.continuationActor != 0 && f.continuationActor != f.scope.ActorID {
		return result, false, auth.ErrNativeMemberAlbumOwner
	}
	if nativeAlbumNeedsPassword(kind) {
		terminal, e := s.password(ctx, r, &f)
		if e != nil {
			return result, false, e
		}
		if terminal != nil {
			return *terminal, false, nil
		}
	}
	if nativeAlbumOwnerPage(kind) && f.scope.ActorID <= 0 {
		return nativeAlbumLogin(f), false, nil
	}
	f.progress.Stage = "original page dispatch"
	view, e := s.dispatch(ctx, r, &f)
	if e != nil {
		var terminal *nativeAlbumTerminal
		if errors.As(e, &terminal) {
			return terminal.Result, false, nil
		}
		return result, false, e
	}
	if response != nil && response.written {
		return result, true, nil
	}
	f.progress.Stage = "native original page validation"
	if e := frontend.ValidateMemberAlbumView(view); e != nil {
		return result, false, e
	}
	return frontend.MemberAlbumResult{Status: http.StatusOK, View: view, SetCookies: slices.Clone(f.cookies)}, false, nil
}

func nativeAlbumNeedsPassword(kind frontend.MemberAlbumKind) bool {
	switch kind {
	case frontend.MemberAlbumEdit, frontend.MemberAlbumMove, frontend.MemberAlbumDelete, frontend.MemberAlbumCategories, frontend.MemberAlbumCategoryEdit, frontend.MemberAlbumCategoryDelete:
		return true
	}
	return false
}
func nativeAlbumOwnerPage(kind frontend.MemberAlbumKind) bool {
	return nativeAlbumNeedsPassword(kind) || kind == frontend.MemberAlbumUpload
}
func nativeAlbumUnavailable(f nativeAlbumFrame, outcome frontend.MemberAlbumOutcome, message string) (frontend.MemberAlbumResult, error) {
	view := f.base
	view.Outcome = outcome
	view.Message = message
	if strings.TrimSpace(message) == "" {
		view.Message = "\u6682\u65f6\u65e0\u6cd5\u6253\u5f00\u6b64\u76f8\u518c\u9875\u9762\u3002"
	}
	view.Admission, view.Receipt, view.PasswordPrompt = nil, nil, nil
	view.CustomLayout = nil
	view.Info = ""
	view.Overview, view.List, view.Detail, view.Editor, view.Categories, view.Replies = nil, nil, nil, nil, nil, nil
	view.TopAd, view.BottomAd = nil, nil
	view.Confirmation = nil
	view.BackURL = "/wapindex.html?" + url.Values{"siteid": {view.SiteID}}.Encode()
	view.ReturnLinks = []frontend.BookListLink{{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: view.BackURL}}
	if e := frontend.ValidateMemberAlbumView(view); e != nil {
		return frontend.MemberAlbumResult{}, e
	}
	status := http.StatusForbidden
	if outcome == frontend.MemberAlbumNotFound {
		status = http.StatusNotFound
	} else if outcome == frontend.MemberAlbumPending {
		status = http.StatusServiceUnavailable
	}
	return frontend.MemberAlbumResult{Status: status, View: view, SetCookies: slices.Clone(f.cookies)}, nil
}
func nativeAlbumLogin(f nativeAlbumFrame) frontend.MemberAlbumResult {
	back := f.link(f.path, "back", "back", url.Values{"id": {f.base.RecordID}, "smalltypeid": {f.base.SmallTypeID}, "lpage": {f.base.OriginalPage}}).URL
	return frontend.MemberAlbumResult{Status: http.StatusFound, SetCookies: slices.Clone(f.cookies), RedirectURL: "/waplogin.html?" + url.Values{"siteid": {f.base.SiteID}, "backurl": {back}}.Encode()}
}

func (s NativeMemberAlbumService) password(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (*frontend.MemberAlbumResult, error) {
	if ctx == nil {
		return nil, auth.ErrNativeMemberAlbum
	}
	input := auth.NativeMemberPasswordGateInput{Submitted: legacy.Text{}}
	if member := f.page.envelope.Identity.Member; member != nil {
		input.Identity = member.PasswordIdentity()
		if input.Identity == nil {
			return nil, auth.ErrNativeMemberAlbum
		}
		if c, e := r.Cookie("GET" + input.Identity.UserIDText.String()); e == nil {
			input.Cookie = &auth.NativeMemberPasswordCookie{Name: c.Name, Value: legacy.TextFromString(c.Value)}
		} else if !errors.Is(e, http.ErrNoCookie) {
			return nil, e
		}
	}
	submitted, e := f.get("needpassword")
	if e != nil {
		return nil, e
	}
	input.Submitted = submitted
	decision, e := s.Gate.Evaluate(input)
	if e != nil {
		return nil, e
	}
	if write := decision.CookieWrite; write != nil {
		header := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if e := nativeMemberLoginCookies([]string{header}); e != nil {
			return nil, e
		}
		f.cookies = append(f.cookies, header)
	}
	switch decision.Outcome {
	case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
		if f.continuation != "" {
			if !f.session.SetString(nativeAlbumContinuationKey(f.continuation), "") {
				return nil, auth.ErrNativeMemberAlbum
			}
			f.continuation = ""
			f.continuationActor = 0
		}
		return nil, nil
	case auth.NativeMemberPasswordLoginRequired:
		result := nativeAlbumLogin(*f)
		return &result, nil
	case auth.NativeMemberPasswordRequired, auth.NativeMemberPasswordRejected:
		result, e := nativeAlbumPasswordPrompt(r, f, decision.Outcome)
		return &result, e
	default:
		return nil, auth.ErrNativeMemberAlbum
	}
}

type nativeAlbumContinuation struct {
	Path, Method, RawQuery, SiteID, ClassID, SID, CSRF string
	Actor                                              int64
	Values                                             legacy.RequestValues
}

func nativeAlbumContinuationKey(nonce string) string { return "NativeMemberAlbum:Password:" + nonce }
func nativeAlbumWithoutPassword(values legacy.Values) legacy.Values {
	out := make(legacy.Values, 0, len(values))
	for _, item := range values {
		if item.Name == nil {
			return nil
		}
		name := strings.ToLower(item.Name.String())
		if name == "needpassword" || name == "continuation" {
			continue
		}
		out = append(out, legacy.Parameter{Name: slices.Clone(item.Name), Value: slices.Clone(item.Value)})
	}
	return out
}
func nativeAlbumSingle(values legacy.Values, name string) (legacy.Text, error) {
	count := 0
	var value legacy.Text
	for _, item := range values {
		if item.Name == nil {
			return nil, auth.ErrNativeMemberAlbum
		}
		if strings.EqualFold(item.Name.String(), name) {
			count++
			value = slices.Clone(item.Value)
		}
	}
	if count > 1 {
		return nil, auth.ErrNativeMemberAlbum
	}
	if count == 0 {
		return legacy.Text{}, nil
	}
	return value, nil
}
func nativeAlbumRestoreContinuation(r *http.Request, f *nativeAlbumFrame) error {
	nonce, e := nativeAlbumSingle(f.values.Form, "continuation")
	if e != nil || len(nonce) == 0 {
		return e
	}
	if r.Method != http.MethodPost || r.URL.RawQuery != "" || len(nonce) != 64 {
		return auth.ErrNativeMemberAlbum
	}
	if _, e := hex.DecodeString(nonce.String()); e != nil {
		return auth.ErrNativeMemberAlbum
	}
	allowed := map[string]bool{"action": true, "continuation": true, "csrf": true, "needpassword": true, "siteid": true, "classid": true, "sid": true, "go": true}
	for _, item := range f.values.Form {
		if item.Name == nil || !allowed[strings.ToLower(item.Name.String())] {
			return auth.ErrNativeMemberAlbum
		}
	}
	action, e := nativeAlbumSingle(f.values.Form, "action")
	if e != nil || action.String() != "resume" {
		return auth.ErrNativeMemberAlbum
	}
	encoded, ok := f.session.GetString(nativeAlbumContinuationKey(nonce.String()))
	if !ok || encoded == "" {
		return auth.ErrNativeMemberAlbum
	}
	var draft nativeAlbumContinuation
	if json.Unmarshal([]byte(encoded), &draft) != nil || draft.Path != r.URL.Path || draft.Actor <= 0 || draft.CSRF == "" || draft.Method != http.MethodGet && draft.Method != http.MethodPost {
		return auth.ErrNativeMemberAlbum
	}
	for _, pair := range []struct{ name, value string }{{"siteid", draft.SiteID}, {"classid", draft.ClassID}, {"sid", draft.SID}, {"csrf", draft.CSRF}} {
		value, e := nativeAlbumSingle(f.values.Form, pair.name)
		if e != nil || subtle.ConstantTimeCompare([]byte(value.String()), []byte(pair.value)) != 1 {
			return auth.ErrNativeMemberAlbum
		}
	}
	password, e := nativeAlbumSingle(f.values.Form, "needpassword")
	if e != nil {
		return e
	}
	f.values = draft.Values
	f.values.Form = append(nativeAlbumWithoutPassword(f.values.Form), legacy.Parameter{Name: legacy.TextFromString("needpassword"), Value: password})
	f.continuation, f.continuationActor = nonce.String(), draft.Actor
	r.Method = draft.Method
	u := *r.URL
	u.RawQuery = draft.RawQuery
	r.URL = &u
	return nil
}
func nativeAlbumPasswordPrompt(r *http.Request, f *nativeAlbumFrame, outcome auth.NativeMemberPasswordGateOutcome) (frontend.MemberAlbumResult, error) {
	if r == nil || r.URL == nil || f.scope.ActorID <= 0 {
		return frontend.MemberAlbumResult{}, auth.ErrNativeMemberAlbum
	}
	nonce := f.continuation
	var draft nativeAlbumContinuation
	if nonce != "" {
		encoded, ok := f.session.GetString(nativeAlbumContinuationKey(nonce))
		if !ok || encoded == "" || json.Unmarshal([]byte(encoded), &draft) != nil {
			return frontend.MemberAlbumResult{}, auth.ErrNativeMemberAlbum
		}
	} else {
		random := make([]byte, 64)
		if _, e := rand.Read(random); e != nil {
			return frontend.MemberAlbumResult{}, e
		}
		nonce = hex.EncodeToString(random[:32])
		parts := strings.Split(r.URL.RawQuery, "&")
		query := []string{}
		for _, part := range parts {
			key, _, _ := strings.Cut(part, "=")
			decoded, e := url.QueryUnescape(key)
			if e != nil {
				return frontend.MemberAlbumResult{}, e
			}
			if !strings.EqualFold(decoded, "needpassword") && !strings.EqualFold(decoded, "continuation") {
				query = append(query, part)
			}
		}
		draft = nativeAlbumContinuation{Path: f.path, Method: r.Method, RawQuery: strings.Join(query, "&"), SiteID: f.base.SiteID, ClassID: f.base.ClassID, SID: f.base.SID, CSRF: hex.EncodeToString(random[32:]), Actor: f.scope.ActorID, Values: legacy.RequestValues{Query: nativeAlbumWithoutPassword(f.values.Query), Form: nativeAlbumWithoutPassword(f.values.Form)}}
		encoded, e := json.Marshal(draft)
		if e != nil {
			return frontend.MemberAlbumResult{}, e
		}
		if !f.session.SetString(nativeAlbumContinuationKey(nonce), string(encoded)) {
			return frontend.MemberAlbumResult{}, auth.ErrNativeMemberAlbum
		}
		f.continuation = nonce
		f.continuationActor = f.scope.ActorID
	}
	view := f.base
	view.Admission = nil
	view.CustomLayout = nil
	view.Outcome = frontend.MemberAlbumPasswordRequired
	if outcome == auth.NativeMemberPasswordRejected {
		view.Outcome = frontend.MemberAlbumPasswordRejected
	}
	view.PasswordPrompt = &frontend.MemberPasswordPrompt{FormActionURL: draft.Path, ClientIP: f.page.ip, ShowDisableHint: textIsNativeMyFileAdmin(f.page.envelope.Identity.Member.Record().ManagerLevel), HiddenFields: []frontend.NativeHiddenField{{Name: "siteid", Value: draft.SiteID}, {Name: "classid", Value: draft.ClassID}, {Name: "sid", Value: draft.SID}, {Name: "csrf", Value: draft.CSRF}, {Name: "action", Value: "resume"}, {Name: "continuation", Value: nonce}}}
	if e := frontend.ValidateMemberAlbumView(view); e != nil {
		return frontend.MemberAlbumResult{}, e
	}
	return frontend.MemberAlbumResult{Status: http.StatusOK, View: view, SetCookies: slices.Clone(f.cookies)}, nil
}

func (s NativeMemberAlbumService) visit(ctx context.Context, r *http.Request, f *nativeAlbumFrame, action legacy.Text) error {
	if s.Visits == nil {
		return auth.ErrNativeMemberAlbum
	}
	frame, e := s.Pages.VisitFrame(ctx, r, f.values, f.session, f.page, action, legacy.TextFromString(f.base.Title))
	if e != nil {
		return e
	}
	receipt, e := s.Visits.ExecuteVisit(ctx, frame)
	f.progress.Visits = append(f.progress.Visits, receipt)
	f.progress.RetryForbidden = f.progress.RetryForbidden || receipt.RetryForbidden
	return e
}
