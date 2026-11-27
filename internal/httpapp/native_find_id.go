package httpapp

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeFindIDDependencies = errors.New("native FindID dependencies or request admission unavailable")

type NativeFindIDStore interface {
	FindNativeMemberIDs(context.Context, int64, string) ([]int64, error)
}

type NativeFindIDService struct {
	Pages    NativeFindIDPageSource
	Sessions *ASPNETSessionStore
	Store    NativeFindIDStore
}

type NativeFindIDError struct {
	Stage string
	Cause error
}

func (e *NativeFindIDError) Error() string { return "native FindID failed at " + e.Stage }
func (e *NativeFindIDError) Unwrap() error { return e.Cause }

var _ frontend.FindIDPageService = (*NativeFindIDService)(nil)

func nativeFindIDValues(r *http.Request) (legacy.RequestValues, error) {
	if r == nil || r.URL == nil || r.URL.Path != frontend.FindIDPath || r.Method != http.MethodGet && r.Method != http.MethodPost || len(r.URL.RawQuery) > 32768 {
		return legacy.RequestValues{}, ErrNativeFindIDDependencies
	}
	var body []byte
	if r.Method == http.MethodPost {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/x-www-form-urlencoded" {
			return legacy.RequestValues{}, ErrNativeFindIDDependencies
		}
		if r.Body != nil {
			body, err = io.ReadAll(io.LimitReader(r.Body, 32769))
			if err != nil || len(body) > 32768 {
				return legacy.RequestValues{}, ErrNativeFindIDDependencies
			}
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return legacy.RequestValues{}, err
	}
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "sid": true, "csrf": true, "txtemail": true, "btnquery": true,
		"ver": true, "cs": true, "lang": true, "myua": true, "width": true, "c": true, "needpassword": true, "tj": true}
	seen := make(map[string]bool)
	for _, group := range []legacy.Values{values.Query, values.Form} {
		for _, field := range group {
			name := strings.ToLower(field.Name.String())
			if field.Name == nil || !allowed[name] || seen[name] || len(field.Value) > 4096 {
				return legacy.RequestValues{}, ErrNativeFindIDDependencies
			}
			seen[name] = true
		}
	}
	return values, nil
}

func nativeFindIDEmailValid(email string) bool {
	if email == "" || len(email) > 254 || !utf8.ValidString(email) || strings.TrimSpace(email) != email {
		return false
	}
	for _, r := range email {
		if unicode.IsControl(r) {
			return false
		}
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Name != "" || address.Address != email {
		return false
	}
	at := strings.LastIndexByte(email, '@')
	return at > 0 && at <= 64 && at < len(email)-1
}

func (s *NativeFindIDService) LoadFindIDPage(ctx context.Context, r *http.Request) (result frontend.FindIDResult, err error) {
	stage := "dependencies"
	defer func() {
		if err == nil {
			err = frontend.ValidateFindIDView(result.View)
		}
		if err != nil {
			err = &NativeFindIDError{Stage: stage, Cause: err}
			result = frontend.FindIDResult{}
		}
	}()
	if s == nil || ctx == nil || nativeMemberLoginMissing(s.Pages) || s.Sessions == nil || nativeMemberLoginMissing(s.Store) {
		return result, ErrNativeFindIDDependencies
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	stage = "request"
	values, err := nativeFindIDValues(r)
	if err != nil {
		return result, err
	}
	var current *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		current = &cookie.Value
	} else if !errors.Is(cookieErr, http.ErrNoCookie) {
		return result, cookieErr
	}
	session, emit, err := s.Sessions.Open(current)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	stage = "read-only native page admission"
	page, err := s.Pages.PrepareNativeFindIDPage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	if page.SiteID <= 0 || page.Context.SiteID != strconv.FormatInt(page.SiteID, 10) || page.Context.ClassID == "" || page.Context.SID != "" {
		return result, ErrNativeFindIDDependencies
	}
	result = frontend.FindIDResult{Status: http.StatusOK, View: frontend.FindIDView{PageContext: frontend.ClonePageContext(page.Context), Outcome: frontend.FindIDForm, CustomLayout: page.CustomLayout}, SetCookies: slices.Clone(page.SetCookies)}
	if emit {
		cookie, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return result, err
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	query := url.Values{"siteid": {page.Context.SiteID}, "classid": {page.Context.ClassID}}.Encode()
	result.View.ReturnLinks = []frontend.BookListLink{
		{Key: "login", Label: "\u8fd4\u56de\u767b\u5f55", URL: frontend.LoginPath + "?" + query},
		{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: "/wapindex.html?" + query},
		{Key: "recovery", Label: "\u627e\u56de\u5bc6\u7801", URL: frontend.PasswordRecoveryPath + "?" + query},
	}
	denied := func(message string) (frontend.FindIDResult, error) {
		result.Status = http.StatusForbidden
		result.View = frontend.FindIDView{PageContext: result.View.PageContext, Outcome: frontend.FindIDDenied, Message: message, ReturnLinks: result.View.ReturnLinks}
		return result, nil
	}
	if page.Access == NativeMemberLoginDenied {
		message := page.DenialMessage
		if strings.TrimSpace(message) == "" {
			message = "\u672c\u7ad9\u6682\u4e0d\u5141\u8bb8\u6b64\u8bf7\u6c42\u3002"
		}
		return denied(message)
	}
	if page.Access != NativeMemberLoginAllowed || !nativeMemberLoginSessionPresent(session) {
		return result, ErrNativeFindIDDependencies
	}
	// Only the real resolved site enters both SQL and the Session token key.
	// Original FindID has no hidden classid, so the query does not bind a class.
	key := "NativeFindID:CSRF:" + page.Context.SiteID
	form := func(outcome frontend.FindIDOutcome, email, message string) (frontend.FindIDResult, error) {
		token, err := nativeRecoveryCSRF(session, key, true)
		if err != nil {
			return result, err
		}
		result.View.Outcome, result.View.Message = outcome, message
		result.View.Form = &frontend.FindIDManualForm{ActionURL: frontend.FindIDPath, Email: email, HiddenFields: []frontend.NativeHiddenField{
			{Name: "siteid", Value: page.Context.SiteID}, {Name: "sid", Value: ""}, {Name: "action", Value: "query"}, {Name: "csrf", Value: token},
		}}
		return result, nil
	}
	if r.Method == http.MethodGet && values.Query.Get("action").String() == "" {
		return form(frontend.FindIDForm, "", "")
	}
	stage = "native form and site/Session CSRF binding"
	if r.Method != http.MethodPost || values.Form.Get("action").String() != "query" {
		return denied("\u8bf7\u6c42\u65b9\u5f0f\u65e0\u6548\u3002")
	}
	for name, want := range map[string]string{"siteid": page.Context.SiteID, "sid": ""} {
		field := values.Form.Get(name)
		if field == nil || field.String() != want {
			return denied("\u8868\u5355\u4e0a\u4e0b\u6587\u5df2\u5931\u6548\u3002")
		}
	}
	expected, err := nativeRecoveryCSRF(session, key, false)
	actual := values.Form.Get("csrf").String()
	if err != nil || len(expected) != 64 || subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return denied("\u8868\u5355\u6821\u9a8c\u5df2\u5931\u6548\u3002")
	}
	if !session.SetString(key, "") {
		return result, ErrNativeFindIDDependencies
	}
	// Do not trim, lowercase, SQL-filter or HTML-filter the lookup parameter.
	// Syntax checks do not change it; the DB's own email collation chooses matches.
	email := values.Form.Get("txtEmail").String()
	if strings.TrimSpace(email) == "" {
		return form(frontend.FindIDRequired, email, "* \u90ae\u7bb1\u5730\u5740\u4e0d\u80fd\u4e3a\u7a7a\uff01")
	}
	if !nativeFindIDEmailValid(email) {
		result.Status = http.StatusUnprocessableEntity
		echo := email
		for _, r := range echo {
			if unicode.IsControl(r) {
				echo = ""
				break
			}
		}
		return form(frontend.FindIDRequired, echo, "* \u8bf7\u8f93\u5165\u6709\u6548\u7684\u90ae\u7bb1\u5730\u5740\uff01")
	}
	stage = "site-local read-only mailbox query"
	ids, err := s.Store.FindNativeMemberIDs(ctx, page.SiteID, email)
	if err != nil {
		return result, err
	}
	if len(ids) == 0 {
		return form(frontend.FindIDNotFound, email, "* \u8be5\u90ae\u7bb1\u6ca1\u6709\u6ce8\u518c\u8bb0\u5f55\uff01")
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	texts := make([]string, len(ids))
	for i, id := range ids {
		if id <= 0 {
			return result, ErrNativeFindIDDependencies
		}
		texts[i] = strconv.FormatInt(id, 10)
	}
	if result, err = form(frontend.FindIDQueryConfirmed, email, "* \u67e5\u8be2\u6210\u529f\uff01"); err != nil {
		return result, err
	}
	result.View.Receipt = &frontend.FindIDQueryReceipt{ResultText: strings.Join(texts, " / "), QueryConfirmed: true}
	return result, nil
}
