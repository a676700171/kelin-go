package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativePasswordRecoveryDependencies = errors.New("native password recovery dependencies or admission unavailable")

type NativePasswordRecoveryStore interface {
	Request(context.Context, int64, string, string, string) (repository.NativePasswordRecoveryMutation, error)
	Reset(context.Context, int64, string, string, string) (repository.NativePasswordRecoveryMutation, error)
}

type NativePasswordRecoveryService struct {
	Pages             NativePasswordRecoveryPageSource
	Sessions          *ASPNETSessionStore
	Storage           NativePasswordRecoveryStore
	Mail              NativePasswordRecoveryMailer
	Nonce             func() (int, error)
	RegistrationReady bool
	FindIDReady       bool
}

type NativePasswordRecoveryError struct {
	Stage    string
	Mutation repository.NativePasswordRecoveryMutation
	Cause    error
}

func (e *NativePasswordRecoveryError) Error() string {
	return "native password recovery failed at " + e.Stage
}
func (e *NativePasswordRecoveryError) Unwrap() error { return e.Cause }

var _ frontend.PasswordRecoveryPageService = NativePasswordRecoveryService{}
var _ NativePasswordRecoveryStore = repository.NativePasswordRecoveryRepository{}

func (s NativePasswordRecoveryService) ready() bool {
	return !nativeMemberLoginMissing(s.Pages) && s.Sessions != nil && !nativeMemberLoginMissing(s.Storage) && !nativeMemberLoginMissing(s.Mail) && s.Nonce != nil
}

func nativeRecoveryValues(r *http.Request) (legacy.RequestValues, error) {
	if r == nil || r.URL == nil || r.Method != http.MethodGet && r.Method != http.MethodPost || len(r.URL.RawQuery) > 32768 {
		return legacy.RequestValues{}, ErrNativePasswordRecoveryDependencies
	}
	var body []byte
	if r.Method == http.MethodPost {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/x-www-form-urlencoded" {
			return legacy.RequestValues{}, ErrNativePasswordRecoveryDependencies
		}
		if r.Body != nil {
			body, err = io.ReadAll(io.LimitReader(r.Body, 32769))
			if err != nil || len(body) > 32768 {
				return legacy.RequestValues{}, ErrNativePasswordRecoveryDependencies
			}
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return legacy.RequestValues{}, err
	}
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "sid": true, "csrf": true, "totype": true, "toname": true, "toemail": true, "rank": true,
		"ver": true, "cs": true, "lang": true, "myua": true, "width": true, "c": true, "needpassword": true, "tj": true}
	seen := make(map[string]bool)
	for _, group := range []legacy.Values{values.Query, values.Form} {
		for _, field := range group {
			name := strings.ToLower(field.Name.String())
			if field.Name == nil || !allowed[name] || seen[name] || len(field.Value) > 4096 {
				return legacy.RequestValues{}, ErrNativePasswordRecoveryDependencies
			}
			seen[name] = true
			if r.Method == http.MethodPost && name == "rank" {
				return legacy.RequestValues{}, ErrNativePasswordRecoveryDependencies
			}
		}
	}
	return values, nil
}

func nativeRecoveryVariant(r *http.Request) (frontend.PasswordRecoveryVariant, string, error) {
	if r == nil || r.URL == nil || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return "", "", ErrNativePasswordRecoveryDependencies
	}
	u, err := url.Parse("http://" + r.Host)
	if err != nil || u.Host != r.Host || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || nativeMemberLoginValidateHost(u, r.Host) != nil {
		return "", "", ErrNativePasswordRecoveryDependencies
	}
	if r.URL.Path == frontend.PasswordRecoveryGeneralPath {
		return frontend.PasswordRecoveryGeneral, "", nil
	}
	if r.URL.Path != frontend.PasswordRecoveryPath {
		return "", "", ErrNativePasswordRecoveryDependencies
	}
	if nativeMemberMainLoginHost(u) {
		return frontend.PasswordRecoveryMain, "", nil
	}
	if r.Method == http.MethodGet {
		target := frontend.PasswordRecoveryGeneralPath
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		return frontend.PasswordRecoveryGeneral, target, nil
	}
	// Preserve the already-submitted body; the original Host redirect must not
	// replay it or discard its effects. Subsequent forms use the general route.
	return frontend.PasswordRecoveryGeneral, "", nil
}

func nativeRecoveryCSRF(session *ASPNETSession, key string, issue bool) (string, error) {
	if !nativeMemberLoginSessionPresent(session) {
		return "", ErrNativePasswordRecoveryDependencies
	}
	if !issue {
		token, _ := session.GetString(key)
		return token, nil
	}
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(bytes[:])
	if !session.SetString(key, token) {
		return "", ErrNativePasswordRecoveryDependencies
	}
	return token, nil
}

func (s NativePasswordRecoveryService) LoadPasswordRecoveryPage(ctx context.Context, r *http.Request) (result frontend.PasswordRecoveryResult, err error) {
	progress := &NativePasswordRecoveryError{Stage: "dependencies"}
	defer func() {
		if err == nil && result.RedirectURL == "" {
			err = frontend.ValidatePasswordRecoveryView(result.View)
		}
		if err != nil {
			progress.Cause = err
			err = progress
			result = frontend.PasswordRecoveryResult{}
		}
	}()
	if ctx == nil || !s.ready() {
		return result, ErrNativePasswordRecoveryDependencies
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	variant, redirect, err := nativeRecoveryVariant(r)
	if err != nil {
		return result, err
	}
	if redirect != "" {
		if _, err := frontend.NativePageURL(redirect); err != nil {
			return result, err
		}
		return frontend.PasswordRecoveryResult{Status: http.StatusFound, RedirectURL: redirect}, nil
	}
	progress.Stage = "request"
	values, err := nativeRecoveryValues(r)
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
	progress.Stage = "shared native page admission"
	page, err := s.Pages.PrepareNativePasswordRecoveryPage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	if page.SiteID <= 0 || page.Context.SiteID != strconv.FormatInt(page.SiteID, 10) || page.Context.ClassID == "" || page.Context.SID != "" {
		return result, ErrNativePasswordRecoveryDependencies
	}
	result = frontend.PasswordRecoveryResult{Status: http.StatusOK, View: frontend.PasswordRecoveryView{PageContext: frontend.ClonePageContext(page.Context), Variant: variant, Outcome: frontend.PasswordRecoveryForm, CustomLayout: page.CustomLayout}, SetCookies: slices.Clone(page.SetCookies)}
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
	result.View.ReturnLinks = []frontend.BookListLink{{Key: "login", Label: "\u8fd4\u56de\u767b\u5f55", URL: frontend.LoginPath + "?" + query}, {Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: "/?" + query}}
	safe := func(outcome frontend.PasswordRecoveryOutcome, status int, message string) frontend.PasswordRecoveryResult {
		result.Status = status
		result.View = frontend.PasswordRecoveryView{PageContext: result.View.PageContext, Variant: variant, Outcome: outcome, Message: message, ReturnLinks: result.View.ReturnLinks}
		if outcome == frontend.PasswordRecoveryExpired {
			result.View.CustomLayout = page.CustomLayout
		}
		return result
	}
	if page.Access == NativeMemberLoginDenied {
		message := page.DenialMessage
		if strings.TrimSpace(message) == "" {
			message = "\u672c\u7ad9\u6682\u4e0d\u5141\u8bb8\u6b64\u8bf7\u6c42\u3002"
		}
		return safe(frontend.PasswordRecoveryDenied, http.StatusForbidden, message), nil
	}
	if page.Access != NativeMemberLoginAllowed {
		return result, ErrNativePasswordRecoveryDependencies
	}
	if !nativeMemberLoginSessionPresent(session) {
		return result, ErrNativePasswordRecoveryDependencies
	}
	read := func(name string) (string, error) {
		value, err := legacy.NativeMemberRequestValue(values, name, page.Filter)
		return value.String(), err
	}
	action, err := read("action")
	if err != nil {
		return result, err
	}
	formPath := frontend.PasswordRecoveryPath
	if variant == frontend.PasswordRecoveryGeneral {
		formPath = frontend.PasswordRecoveryGeneralPath
	}
	key := "NativePasswordRecovery:CSRF:" + formPath + ":" + query
	form := func(outcome frontend.PasswordRecoveryOutcome, name, email, identityType, message string) (frontend.PasswordRecoveryResult, error) {
		token, err := nativeRecoveryCSRF(session, key, true)
		if err != nil {
			return result, err
		}
		path := frontend.PasswordRecoveryPath
		if variant == frontend.PasswordRecoveryGeneral {
			path = frontend.PasswordRecoveryGeneralPath
		}
		hidden := []frontend.NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "siteid", Value: page.Context.SiteID}, {Name: "classid", Value: page.Context.ClassID}, {Name: "sid", Value: ""}, {Name: "csrf", Value: token}}
		if variant == frontend.PasswordRecoveryMain {
			identityType = "0"
			hidden = append(hidden, frontend.NativeHiddenField{Name: "totype", Value: "0"})
		}
		result.View.Outcome, result.View.Message = outcome, message
		result.View.Form = &frontend.PasswordRecoveryManualForm{ActionURL: path, HiddenFields: hidden, IdentityType: identityType, Identity: name, Email: email}
		result.View.FindID = &frontend.BookListLink{Key: "find-id", Label: "\u627e\u56deID", PendingReason: "\u67e5\u8be2\u529f\u80fd\u5f85\u63a5\u5165"}
		if s.FindIDReady {
			result.View.FindID.URL = frontend.FindIDPath + "?" + query
			result.View.FindID.PendingReason = ""
		}
		result.View.Registration = &frontend.BookListLink{Key: "registration", Label: "\u77ed\u4fe1\u6ce8\u518c\u8bf4\u660e", PendingReason: "\u6ce8\u518c\u529f\u80fd\u5f85\u63a5\u5165"}
		if s.RegistrationReady {
			result.View.Registration.URL = "/wapreg.html?" + query
			result.View.Registration.PendingReason = ""
		}
		return result, nil
	}
	if action == "" && r.Method == http.MethodGet {
		return form(frontend.PasswordRecoveryForm, "", "", "0", "")
	}
	if action == "gomod" && r.Method == http.MethodPost {
		progress.Stage = "native POST/CSRF binding"
		for name, want := range map[string]string{"siteid": page.Context.SiteID, "classid": page.Context.ClassID, "sid": ""} {
			got, e := read(name)
			if e != nil || got != want {
				return safe(frontend.PasswordRecoveryDenied, http.StatusForbidden, "\u8868\u5355\u4e0a\u4e0b\u6587\u5df2\u5931\u6548\u3002"), nil
			}
		}
		expected, e := nativeRecoveryCSRF(session, key, false)
		actual := values.Form.Get("csrf").String()
		if e != nil || len(expected) != 64 || subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
			return safe(frontend.PasswordRecoveryDenied, http.StatusForbidden, "\u8868\u5355\u6821\u9a8c\u5df2\u5931\u6548\u3002"), nil
		}
		if !session.SetString(key, "") {
			return result, ErrNativePasswordRecoveryDependencies
		}
		identityType, e := read("totype")
		if e != nil {
			return result, e
		}
		if identityType != "0" && identityType != "1" || variant == frontend.PasswordRecoveryMain && identityType != "0" {
			return safe(frontend.PasswordRecoveryDenied, http.StatusForbidden, "\u67e5\u8be2\u65b9\u5f0f\u65e0\u6548\u3002"), nil
		}
		name, e := read("toname")
		if e != nil {
			return result, e
		}
		email, e := read("toemail")
		if e != nil {
			return result, e
		}
		if len(legacy.TextFromString(name).Trim()) == 0 || len(legacy.TextFromString(email).Trim()) == 0 {
			return form(frontend.PasswordRecoveryRequired, name, email, identityType, "\u8bf7\u8f93\u5165\u5e10\u53f7\u548c\u90ae\u7bb1\u3002")
		}
		if identityType == "0" {
			numeric, e := legacy.CLRIsNumericZhCN(legacy.TextFromString(name))
			if e != nil {
				return result, e
			}
			if !numeric {
				name = "0"
			}
		}
		progress.Stage = "site-local match and original SID write"
		mutation, e := s.Storage.Request(ctx, page.SiteID, identityType, name, email)
		progress.Mutation = mutation
		progress.Mutation.Token = ""
		if e != nil || mutation.Attempted && !mutation.Confirmed {
			return safe(frontend.PasswordRecoveryReviewRequired, http.StatusConflict, "\u627e\u56de\u8bf7\u6c42\u7684\u5199\u5165\u7ed3\u679c\u9700\u8981\u6838\u5bf9\uff0c\u8bf7\u52ff\u91cd\u590d\u63d0\u4ea4\u3002"), nil
		}
		if !mutation.Matched && !mutation.Attempted {
			return form(frontend.PasswordRecoveryNotFound, name, email, identityType, "\u6ca1\u6709\u627e\u5230\u5339\u914d\u7684\u5e10\u53f7\u548c\u90ae\u7bb1\u3002")
		}
		if !mutation.Matched || !mutation.Attempted || !mutation.Confirmed || mutation.Affected <= 0 {
			return safe(frontend.PasswordRecoveryReviewRequired, http.StatusConflict, "\u627e\u56de\u8bf7\u6c42\u7684\u5199\u5165\u7ed3\u679c\u9700\u8981\u6838\u5bf9\u3002"), nil
		}
		mail, e := nativeRecoveryMail(r, page, email, name, mutation.Token, "")
		if e != nil {
			return safe(frontend.PasswordRecoveryReviewRequired, http.StatusConflict, "\u627e\u56de\u8bf7\u6c42\u5df2\u5199\u5165\uff0c\u90ae\u4ef6\u8fde\u63a5\u9700\u8981\u6838\u5bf9\u3002"), nil
		}
		progress.Stage = "recovery mail after SID mutation"
		state, e := s.Mail.SendNativePasswordRecoveryMail(ctx, mail)
		if e != nil && state != frontend.PasswordRecoveryMailNotAttempted {
			state = frontend.PasswordRecoveryMailUnknown
		}
		if state == frontend.PasswordRecoveryMailNotAttempted {
			return safe(frontend.PasswordRecoveryReviewRequired, http.StatusConflict, "\u627e\u56de\u8bf7\u6c42\u5df2\u5199\u5165\uff0c\u4f46\u90ae\u4ef6\u672a\u5c1d\u8bd5\u53d1\u9001\uff1b\u8bf7\u52ff\u91cd\u590d\u63d0\u4ea4\u3002"), nil
		}
		result.View.Form, result.View.FindID, result.View.Registration = nil, nil, nil
		result.View.Outcome, result.View.Message = frontend.PasswordRecoveryMailAttempted, "\u627e\u56de\u8bf7\u6c42\u5df2\u5904\u7406\uff0c\u8bf7\u6838\u5bf9\u90ae\u4ef6\u72b6\u6001\u3002"
		result.View.Receipt = &frontend.PasswordRecoveryReceipt{RecipientEmail: email, Status: nativeRecoveryMailStatus(state), MailState: state}
		return result, nil
	}
	if action == "show" && r.Method == http.MethodGet {
		rank, e := read("rank")
		if e != nil {
			return result, e
		}
		email, e := read("toemail")
		if e != nil {
			return result, e
		}
		if len(legacy.TextFromString(rank)) != 16 {
			return safe(frontend.PasswordRecoveryExpired, http.StatusOK, "\u6ca1\u6709\u627e\u5230\u5339\u914d\u7684\u627e\u56de\u8bf7\u6c42\u3002"), nil
		}
		nonce, e := s.Nonce()
		if e != nil || nonce < 5000 || nonce >= 99999 {
			return result, ErrNativePasswordRecoveryDependencies
		}
		password := strconv.Itoa(nonce)
		mail, e := nativeRecoveryMail(r, page, email, "", "", password)
		if e != nil {
			return result, e
		}
		progress.Stage = "site-local rank/email match and original password write"
		mutation, e := s.Storage.Reset(ctx, page.SiteID, rank, email, legacy.MD5(password))
		progress.Mutation = mutation
		progress.Mutation.Token = ""
		if e != nil || mutation.Attempted && !mutation.Confirmed {
			return safe(frontend.PasswordRecoveryReviewRequired, http.StatusConflict, "\u5bc6\u7801\u5199\u5165\u7ed3\u679c\u9700\u8981\u6838\u5bf9\uff0c\u8bf7\u52ff\u5237\u65b0\u91cd\u8bd5\u3002"), nil
		}
		if !mutation.Matched && !mutation.Attempted {
			return safe(frontend.PasswordRecoveryExpired, http.StatusOK, "\u6ca1\u6709\u627e\u5230\u5339\u914d\u7684\u627e\u56de\u8bf7\u6c42\u3002"), nil
		}
		if !mutation.Matched || !mutation.Attempted || !mutation.Confirmed || mutation.Affected <= 0 {
			return safe(frontend.PasswordRecoveryReviewRequired, http.StatusConflict, "\u5bc6\u7801\u5199\u5165\u7ed3\u679c\u9700\u8981\u6838\u5bf9\u3002"), nil
		}
		progress.Stage = "password mail after reset"
		state, e := s.Mail.SendNativePasswordRecoveryMail(ctx, mail)
		if e != nil && state != frontend.PasswordRecoveryMailNotAttempted {
			state = frontend.PasswordRecoveryMailUnknown
		}
		result.View.Outcome, result.View.Message = frontend.PasswordRecoveryResetConfirmed, "\u5bc6\u7801\u91cd\u7f6e\u5df2\u786e\u8ba4\uff0c\u8bf7\u6838\u5bf9\u90ae\u4ef6\u72b6\u6001\u3002"
		result.View.Receipt = &frontend.PasswordRecoveryReceipt{RecipientEmail: email, Status: nativeRecoveryMailStatus(state), MailState: state, ResetConfirmed: true}
		return result, nil
	}
	return safe(frontend.PasswordRecoveryDenied, http.StatusForbidden, "\u8bf7\u6c42\u65b9\u5f0f\u65e0\u6548\u3002"), nil
}

func nativeRecoveryMailStatus(state frontend.PasswordRecoveryMailState) string {
	switch state {
	case frontend.PasswordRecoveryMailSent:
		return "\u90ae\u4ef6\u63d0\u4ea4\u5df2\u786e\u8ba4\u3002"
	case frontend.PasswordRecoveryMailFailed:
		return "\u90ae\u4ef6\u53d1\u9001\u5931\u8d25\uff0c\u5df2\u5b8c\u6210\u7684\u5199\u5165\u4e0d\u4f1a\u64a4\u9500\u3002"
	case frontend.PasswordRecoveryMailNotAttempted:
		return "\u90ae\u4ef6\u672a\u5c1d\u8bd5\u53d1\u9001\u3002"
	default:
		return "\u90ae\u4ef6\u7ed3\u679c\u672a\u786e\u8ba4\uff0c\u8bf7\u52ff\u5237\u65b0\u91cd\u8bd5\u3002"
	}
}
