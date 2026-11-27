package httpapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeMemberMessageStore interface {
	ReadMessage(context.Context, auth.NativeMemberMessageScope, int64) (*auth.WAPMessageRecord, error)
	ReadMessagePage(context.Context, repository.NativeMemberMessageQuery) (repository.NativeMemberMessagePage, error)
	ReadMessageDialogue(context.Context, auth.NativeMemberMessageScope, int64, int64) ([]repository.NativeMemberMessageRecord, error)
	MarkMessageRead(context.Context, auth.NativeMemberMessageScope, int64) (auth.NativeMemberMessageReceipt, error)
	SaveMessage(context.Context, auth.NativeMemberMessageScope, int64) (auth.NativeMemberMessageReceipt, error)
	DeleteMessages(context.Context, repository.NativeMemberMessageDelete) (auth.NativeMemberMessageReceipt, error)
	MessageClassAdmin(context.Context, auth.NativeMemberMessageScope) (bool, error)
	MessageImports(context.Context, auth.NativeMemberMessageScope, string) (legacy.Text, error)
	MessageRecipientExists(context.Context, auth.NativeMemberMessageScope, legacy.Text) (bool, error)
	MessageRecipientBlocked(context.Context, auth.NativeMemberMessageScope, legacy.Text) (bool, error)
	MessageCountToday(context.Context, auth.NativeMemberMessageScope) (int64, error)
	MessageElapsed(context.Context, auth.NativeMemberMessageScope, string) (int64, error)
	MessageLocked(context.Context, auth.NativeMemberMessageScope) (int64, error)
	InsertMessage(context.Context, auth.NativeMemberMessageScope, *auth.WAPMessageRecord, bool) (auth.NativeMemberMessageReceipt, error)
	ProgressMessageAction7(context.Context, auth.NativeMemberMessageScope) (auth.NativeMemberMessageReceipt, error)
	CountMessageCompletedActions(context.Context, auth.NativeMemberMessageScope) (int64, error)
	RewardMessageAction(context.Context, auth.NativeMemberMessageScope, int64, int64) (auth.NativeMemberMessageReceipt, error)
	MessageActionBankLog(context.Context, auth.NativeMemberMessageScope, int64, string, string, string, string) (auth.NativeMemberMessageReceipt, error)
	MessageStorageReady() bool
}
type NativeMemberMessageCodeStore interface {
	ReadMessageCode(context.Context, auth.NativeMemberMessageScope, legacy.Text) (legacy.Text, error)
}
type NativeMemberMessageUAStore interface {
	ReadMessageUA(context.Context, auth.NativeMemberMessageScope, legacy.Text) (*auth.NativeMemberMessageUARecord, error)
}
type NativeMemberMessageService struct {
	Pages        NativeMemberPages
	Sessions     *ASPNETSessionStore
	Visits       *NativeMemberVisitExecutor
	Store        NativeMemberMessageStore
	PasswordGate auth.NativeMemberPasswordGate
	// Must be backed by actual installed same-site native profile routes,
	// including guest0 when that branch is advertised. A readiness bool is not
	// proof that the route/main service really exists.
	ProfileURL func(site, actor, back string) (string, error)
	// Actual configured site filesystem root (source wml.parameter1), supplied
	// by main. Nil is allowed only when no admitted content needs readhtm.
	StaticFiles *os.Root
	Codes       NativeMemberMessageCodeStore
	UAs         NativeMemberMessageUAStore
	// Parent binds the actual native common root (current main uses "/").
	HTTPStart legacy.Text
	Now       func() (time.Time, error)
}
type NativeMemberMessageError struct {
	Stage                                 string
	Common                                NativeMemberCommonResult
	Receipts                              []auth.NativeMemberMessageReceipt
	Visits                                []NativeMemberVisitResult
	SessionContentWritten, RetryForbidden bool
	DiagnosticRendered                    bool
	Cause                                 error
}

func (e *NativeMemberMessageError) Error() string {
	return "native member message failed at " + e.Stage
}
func (e *NativeMemberMessageError) Unwrap() error { return e.Cause }
func (e *NativeMemberMessageError) MemberMessageDiagnosticRendered() bool {
	return e != nil && e.DiagnosticRendered
}

type nativeMessagePage struct {
	page                                                    nativeMemberResolvedPage
	values                                                  legacy.RequestValues
	session                                                 *ASPNETSession
	scope                                                   auth.NativeMemberMessageScope
	kind                                                    frontend.MemberMessageKind
	back, types, system, pageText, action, idText, toIDText string
	id, toID                                                int64
	systemQuery                                             *string
	cookies                                                 []string
	progress                                                *NativeMemberMessageError
	composeInput                                            *nativeMessageComposeInput
	continuation                                            string
	continuationActor                                       int64
}
type nativeMessageComposeInput struct{ Title, Content, Recipients, Who legacy.Text }

var _ NativeMemberMessageStore = repository.NativeMemberMessageRepository{}
var _ NativeMemberMessageCodeStore = repository.NativeMemberMessageRepository{}
var _ NativeMemberMessageUAStore = repository.NativeMemberMessageRepository{}
var _ frontend.MemberMessagePageService = NativeMemberMessageService{}

func nativeMessagePath(kind frontend.MemberMessageKind) string {
	switch kind {
	case frontend.MemberMessageListKind:
		return frontend.MemberMessageListPath
	case frontend.MemberMessageComposeKind:
		return frontend.MemberMessageComposePath
	case frontend.MemberMessageDetailKind:
		return frontend.MemberMessageDetailPath
	case frontend.MemberMessageDeleteKind:
		return frontend.MemberMessageDeletePath
	}
	return ""
}
func nativeMessageSingle(values legacy.Values, key string, empty bool) (legacy.Text, error) {
	count := 0
	for _, p := range values {
		if p.Name != nil && strings.EqualFold(p.Name.String(), key) {
			count++
		}
	}
	if count > 1 {
		return nil, auth.ErrNativeMemberMessage
	}
	value := values.Get(key)
	if value == nil && empty {
		return legacy.Text{}, nil
	}
	return value, nil
}
func nativeMessageRequest(r *http.Request) (legacy.RequestValues, error) {
	if r == nil || r.URL == nil || len(r.URL.RawQuery) > 4<<20 {
		return legacy.RequestValues{}, auth.ErrNativeMemberMessage
	}
	var body []byte
	if r.Method == http.MethodPost {
		media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || media != "application/x-www-form-urlencoded" || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
			return legacy.RequestValues{}, auth.ErrNativeMemberMessage
		}
		if r.Body != nil {
			body, e = io.ReadAll(io.LimitReader(r.Body, (4<<20)+1))
			if e != nil {
				return legacy.RequestValues{}, e
			}
			if len(body) > 4<<20 {
				return legacy.RequestValues{}, auth.ErrNativeMemberMessage
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
	} else if r.Method != http.MethodGet {
		return legacy.RequestValues{}, auth.ErrNativeMemberMessage
	}
	values, e := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if e != nil {
		return values, e
	}
	allowed := map[string]bool{"action": true, "continuation": true, "siteid": true, "classid": true, "sid": true, "csrf": true, "ver": true, "cs": true, "lang": true, "myua": true, "width": true, "_k": true, "_qr": true, "types": true, "issystem": true, "page": true, "gettotal": true, "key": true, "backurl": true, "id": true, "toid": true, "who": true, "touseridlist": true, "touserid": true, "title": true, "content": true, "needpw": true, "needpassword": true, "isclose": true, "r": true, "g": true, "go": true, "c": true, "n": true}
	for _, set := range []legacy.Values{values.Query, values.Form} {
		seen := map[string]bool{}
		for _, item := range set {
			key := strings.ToLower(item.Name.String())
			if item.Name == nil || !allowed[key] || seen[key] {
				return values, auth.ErrNativeMemberMessage
			}
			seen[key] = true
		}
	}
	for key := range allowed {
		f, e := nativeMessageSingle(values.Form, key, false)
		if e != nil {
			return values, e
		}
		q, e := nativeMessageSingle(values.Query, key, false)
		if e != nil {
			return values, e
		}
		if len(f) > 0 && len(q) > 0 && !slices.Equal(f, q) {
			return values, auth.ErrNativeMemberMessage
		}
	}
	return values, nil
}
func (p *nativeMessagePage) read(key string) (legacy.Text, error) {
	return legacy.NativeMemberRequestValue(p.values, key, p.page.filter)
}
func nativeMessageLang(value, lang string) string {
	parts := strings.Split(value, "|")
	index, e := strconv.Atoi(lang)
	if e != nil || index < 0 || index >= len(parts) {
		index = min(2, len(parts)-1)
	}
	return parts[index]
}
func nativeMessageBack(value string, site, sid string) (string, error) {
	value = strings.ReplaceAll(value, "&amp;", "&")
	u, e := url.Parse(value)
	if e != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(value, "\x00\r\n\\") {
		return "", auth.ErrNativeMemberMessage
	}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	allowed := []string{frontend.MyFilePath, "/wapindex.html", frontend.MemberMessageListPath, frontend.MemberMessageDetailPath, "/bbs/userinfo.html", "/bbs/book_list.html", "/bbs/view.html"}
	if !slices.Contains(allowed, u.Path) {
		return "", auth.ErrNativeMemberMessage
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return "", e
	}
	if q.Get("siteid") != site {
		return "", auth.ErrNativeMemberMessage
	}
	for key, values := range q {
		if len(values) != 1 || strings.EqualFold(key, "sid") && (key != "sid" || values[0] != sid) || strings.EqualFold(key, "needpassword") || strings.EqualFold(key, "content") {
			return "", auth.ErrNativeMemberMessage
		}
	}
	u.RawQuery = q.Encode()
	value = u.String()
	if e := frontend.MemberMessageURL(value, frontend.PageContext{SiteID: site, SID: sid}); e != nil {
		return "", e
	}
	return value, nil
}
func (s NativeMemberMessageService) prepare(ctx context.Context, r *http.Request, kind frontend.MemberMessageKind) (p nativeMessagePage, cleanup func(), err error) {
	cleanup = func() {}
	p.kind = kind
	p.progress = &NativeMemberMessageError{Stage: "native common admission"}
	if ctx == nil || r == nil || r.URL == nil || nativeMessagePath(kind) == "" || r.URL.Path != nativeMessagePath(kind) || s.Sessions == nil || nativeMemberLoginMissing(s.Store) || !s.Store.MessageStorageReady() {
		return p, cleanup, auth.ErrNativeMemberMessage
	}
	p.values, err = nativeMessageRequest(r)
	if err != nil {
		return p, cleanup, err
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	} else if !errors.Is(e, http.ErrNoCookie) {
		return p, cleanup, e
	}
	session, emit, e := s.Sessions.Open(cookie)
	if e != nil {
		return p, cleanup, e
	}
	p.session = session
	cleanup = session.LockRequest()
	if e := nativeMessageRestoreContinuation(r, &p); e != nil {
		return p, cleanup, e
	}
	p.page, err = s.Pages.resolve(ctx, r, p.values, session, NativeMemberLayoutView)
	p.progress.Common = p.page.effects
	p.progress.RetryForbidden = p.page.effects.RetryForbidden
	if err != nil {
		return p, cleanup, err
	}
	p.cookies = slices.Clone(p.page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return p, cleanup, e
		}
		p.cookies = append(p.cookies, header)
	}
	if err := nativeMemberLoginCookies(p.cookies); err != nil {
		return p, cleanup, err
	}
	if p.page.envelope.Site == nil {
		return p, cleanup, auth.ErrNativeMemberMessage
	}
	p.scope.SiteID = p.page.envelope.Site.SiteID
	p.scope.ClassID, e = strconv.ParseInt(p.page.context.ClassID, 10, 64)
	if e != nil || p.scope.ClassID < 0 {
		return p, cleanup, auth.ErrNativeMemberMessage
	}
	if p.page.user != nil {
		p.scope.UserID = p.page.user.UserID
	}
	if p.continuation != "" && p.scope.UserID != p.continuationActor {
		return p, cleanup, auth.ErrNativeMemberMessage
	}
	return p, cleanup, nil
}
func (s NativeMemberMessageService) identify(p *nativeMessagePage) error {
	p.progress.Stage = "latest message request fields"
	for _, item := range []struct {
		key string
		out *string
	}{{"types", &p.types}, {"issystem", &p.system}, {"page", &p.pageText}, {"action", &p.action}, {"id", &p.idText}, {"toid", &p.toIDText}} {
		value, e := p.read(item.key)
		if e != nil {
			return e
		}
		*item.out = value.String()
	}
	if p.kind == frontend.MemberMessageComposeKind {
		value, e := nativeMessageSingle(p.values.Form, "action", true)
		if e != nil {
			return e
		}
		p.action = value.String()
	}
	if p.types == "" {
		p.types = "0"
	}
	if p.kind == frontend.MemberMessageListKind && p.system == "" {
		p.system = "0"
	}
	if p.kind == frontend.MemberMessageDetailKind || p.kind == frontend.MemberMessageDeleteKind {
		for _, item := range []struct {
			key string
			out *string
		}{{"types", &p.types}, {"page", &p.pageText}, {"id", &p.idText}} {
			value, e := nativeMessageSingle(p.values.Query, item.key, true)
			if e != nil {
				return e
			}
			*item.out = value.String()
		}
	}
	if p.kind == frontend.MemberMessageDeleteKind {
		raw, e := nativeMessageSingle(p.values.Query, "issystem", false)
		if e != nil {
			return e
		}
		if raw != nil {
			text := raw.String()
			p.systemQuery = &text
			p.system = text
		} else {
			p.systemQuery = nil
			p.system = ""
		}
	}
	if p.kind != frontend.MemberMessageComposeKind {
		for _, item := range []struct {
			text   *string
			number *int64
		}{{&p.idText, &p.id}, {&p.toIDText, &p.toID}} {
			numeric, e := auth.NativeMemberMessageIsNumeric(legacy.TextFromString(*item.text))
			if e != nil {
				return e
			}
			if numeric {
				*item.number, e = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(*item.text))
				if e != nil || *item.number < 0 {
					return auth.ErrNativeMemberMessage
				}
			} else {
				*item.number = 0
			}
		}
	}
	if p.kind == frontend.MemberMessageDetailKind {
		value, e := auth.NativeMemberMessageNumeric(p.system)
		if e != nil {
			return e
		}
		p.system = value
	}
	return nil
}
func nativeMessageVerifyMember(p nativeMessagePage) error {
	if p.page.user == nil {
		return auth.ErrNativeMemberMessage
	}
	identity := p.page.envelope.Identity
	if identity.Outcome != auth.NativeMemberIdentityConfirmed || identity.Member == nil {
		return auth.ErrNativeMemberMessage
	}
	member := identity.Member.Record()
	if member.SiteID != p.scope.SiteID || member.UserID != p.scope.UserID || p.page.user.SiteID != p.scope.SiteID {
		return auth.ErrNativeMemberMessage
	}
	return nil
}
func (s NativeMemberMessageService) back(p *nativeMessagePage) error {
	value, e := nativeMessageSingle(p.values.Query, "backurl", false)
	if e != nil {
		return e
	}
	if len(value) == 0 {
		value, e = nativeMessageSingle(p.values.Form, "backurl", false)
		if e != nil {
			return e
		}
	}
	if len(value) == 0 {
		value = legacy.TextFromString(frontend.MyFilePath + "?siteid=" + p.page.context.SiteID)
	}
	value, e = p.page.filter.ToHtm(value)
	if e != nil {
		return e
	}
	value, e = legacy.ReferenceURLDecode(value)
	if e != nil {
		return e
	}
	value, e = auth.AdminLayoutURLtoWAP(value)
	if e != nil {
		return e
	}
	p.back, e = nativeMessageBack(value.String(), p.page.context.SiteID, p.page.context.SID)
	return e
}
func nativeMessageURL(p nativeMessagePage, path string, extra url.Values) string {
	q := url.Values{"siteid": {p.page.context.SiteID}, "classid": {p.page.context.ClassID}, "types": {p.types}, "issystem": {p.system}, "page": {p.pageText}, "backurl": {p.back}}
	for key, values := range extra {
		q[key] = slices.Clone(values)
	}
	return path + "?" + q.Encode()
}
func nativeMessageLink(p nativeMessagePage, key, label, path string, extra url.Values) frontend.MemberMessageLink {
	return frontend.MemberMessageLink{Key: key, Label: label, URL: nativeMessageURL(p, path, extra)}
}
func nativeMessageTokenKey(p nativeMessagePage, operation string) string {
	systemPresence := ""
	if p.kind == frontend.MemberMessageDeleteKind {
		systemPresence = "absent"
		if p.systemQuery != nil {
			systemPresence = "present:" + *p.systemQuery
		}
	}
	hash := sha256.Sum256([]byte(p.back + "\x00" + p.types + "\x00" + p.system + "\x00" + p.pageText + "\x00" + p.idText + "\x00" + p.toIDText + "\x00" + systemPresence))
	return "NativeMemberMessages:CSRF:" + p.page.context.SiteID + ":" + p.page.context.ClassID + ":" + strconv.FormatInt(p.scope.UserID, 10) + ":" + operation + ":" + hex.EncodeToString(hash[:])
}
func nativeMessageToken(p nativeMessagePage, operation string, create bool) (string, error) {
	key := nativeMessageTokenKey(p, operation)
	pending, _ := p.session.GetString(key + ":pending")
	if pending != "" {
		return "", auth.ErrNativeMemberMessage
	}
	value, _ := p.session.GetString(key)
	if value != "" || !create {
		return value, nil
	}
	random := make([]byte, 32)
	if _, e := rand.Read(random); e != nil {
		return "", e
	}
	value = hex.EncodeToString(random)
	if !p.session.SetString(key, value) {
		return "", auth.ErrNativeMemberMessage
	}
	return value, nil
}
func nativeMessageCheckToken(p nativeMessagePage, operation string, get bool) error {
	set := p.values.Form
	if get {
		set = p.values.Query
	}
	supplied, e := nativeMessageSingle(set, "csrf", true)
	if e != nil {
		return e
	}
	expected, e := nativeMessageToken(p, operation, false)
	if e != nil {
		return e
	}
	if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(supplied.String())) != 1 {
		return auth.ErrNativeMemberMessage
	}
	if !get {
		sid, e := nativeMessageSingle(p.values.Form, "sid", true)
		if e != nil || sid.String() != p.page.context.SID || len(sid) == 0 {
			return auth.ErrNativeMemberMessage
		}
	}
	return nil
}
func nativeMessageConsumeToken(p nativeMessagePage, operation string) error {
	key := nativeMessageTokenKey(p, operation)
	if !p.session.SetString(key, "") || !p.session.SetString(key+":pending", "") {
		return auth.ErrNativeMemberMessage
	}
	return nil
}
func nativeMessageFailure(p nativeMessagePage, cause error) error {
	p.progress.Cause = cause
	for _, r := range p.progress.Receipts {
		p.progress.RetryForbidden = p.progress.RetryForbidden || r.Attempted
	}
	return p.progress
}
func (p *nativeMessagePage) receipt(receipt auth.NativeMemberMessageReceipt, cause error) error {
	p.progress.Receipts = append(p.progress.Receipts, receipt)
	p.progress.RetryForbidden = p.progress.RetryForbidden || receipt.Attempted
	if cause != nil {
		return cause
	}
	if !receipt.Confirmed || !receipt.Noop && !receipt.ReadbackConfirmed {
		return auth.ErrNativeMemberMessage
	}
	return nil
}
func nativeMessageBaseView(p nativeMessagePage) frontend.MemberMessageView {
	view := frontend.MemberMessageView{PageContext: p.page.context, Kind: p.kind, CustomLayout: p.page.layout}
	back := frontend.MemberMessageLink{Key: "back", Label: "\u8fd4\u56de\u6e90\u6765\u9875", URL: p.back}
	home := frontend.MemberMessageLink{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: "/wapindex.html?" + url.Values{"siteid": {p.page.context.SiteID}}.Encode()}
	switch p.kind {
	case frontend.MemberMessageListKind:
		view.ReturnLinks = []frontend.MemberMessageLink{back, home}
	case frontend.MemberMessageComposeKind:
		home.URL = "/wapindex.html?" + url.Values{"siteid": {p.page.context.SiteID}, "classid": {p.page.context.ClassID}}.Encode()
		view.ReturnLinks = []frontend.MemberMessageLink{nativeMessageLink(p, "return-parent", "\u8fd4\u56de\u4e0a\u7ea7", frontend.MemberMessageListPath, url.Values{"action": {"class"}}), back, nativeMessageLink(p, "return-list", nativeMessageLang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", p.page.context.Lang), frontend.MemberMessageListPath, url.Values{"action": {"class"}}), home}
		view.ReturnLinks[3].Label = nativeMessageLang("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9875|Back to index", p.page.context.Lang)
	case frontend.MemberMessageDeleteKind:
		view.ReturnLinks = []frontend.MemberMessageLink{nativeMessageLink(p, "return-parent", "\u8fd4\u56de\u4e0a\u7ea7", frontend.MemberMessageListPath, nil)}
	// Latest detail has only its own header/DeleteLinks/ViewLinks, no global
	// return block. An added footer would change the original page controls.
	case frontend.MemberMessageDetailKind:
	}
	return view
}
func nativeMessageOutcome(p nativeMessagePage, kind frontend.MemberMessageOutcome, message string) (frontend.MemberMessageResult, error) {
	view := nativeMessageBaseView(p)
	view.Outcome, view.Message = kind, message
	status := http.StatusOK
	switch kind {
	case frontend.MemberMessageDenied:
		status = http.StatusForbidden
	case frontend.MemberMessageNotFound:
		status = http.StatusNotFound
	case frontend.MemberMessagePending:
		status = http.StatusServiceUnavailable
	case frontend.MemberMessageReviewRequired:
		status = http.StatusConflict
	}
	if status != http.StatusOK {
		view.ReturnLinks = []frontend.MemberMessageLink{{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: "/wapindex.html?" + url.Values{"siteid": {p.page.context.SiteID}}.Encode()}}
	}
	return frontend.MemberMessageResult{Status: status, View: view, SetCookies: p.cookies}, nil
}
func nativeMessageLogin(p nativeMessagePage, back string) frontend.MemberMessageResult {
	q := url.Values{"siteid": {p.page.context.SiteID}, "classid": {p.page.context.ClassID}, "backurl": {back}}
	return frontend.MemberMessageResult{Status: http.StatusFound, RedirectURL: frontend.LoginPath + "?" + q.Encode(), SetCookies: p.cookies}
}
