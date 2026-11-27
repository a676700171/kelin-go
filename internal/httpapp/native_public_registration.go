package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeRegistrationPage struct {
	Context                    frontend.PageContext
	Site                       *auth.SiteInfo
	Filter                     legacy.NativeMemberInputFilter
	Access                     NativeMemberLoginAccess
	DenialMessage, IP          string
	IncomingUserID             int64
	Referral                   legacy.Text
	Ver, CS, Lang, MyUA, Width legacy.Text
	SetCookies                 []string
	CustomLayout               *frontend.NativePageLayout
}

type NativeRegistrationPageSource interface {
	PrepareNativeRegistrationPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeRegistrationPage, error)
}

type NativeRegistrationStore interface {
	auth.NativeRegistrationChecks
	ReadNativeRegistrationPolicy(context.Context, int64) (auth.NativeRegistrationPolicy, error)
	CheckNativeRegistrationCapabilities(context.Context, repository.RegistrationInput, *auth.SiteInfo, bool) error
	CreateNativeRegistration(context.Context, repository.RegistrationInput, *auth.SiteInfo, bool) (repository.NativeRegistrationWriteResult, error)
	CheckNativeRegistrationActivationCapabilities(context.Context) error
	ActivateNativeRegistration(context.Context, int64, int64, legacy.Text) (repository.NativeRegistrationActivation, error)
}

type NativeRegistrationActivationPresenter interface {
	// Current unique frontend ABI has no activation outcome. A real terminal
	// presenter must be bound before mutation; creation OK is never a fallback.
	PresentNativeRegistrationActivation(context.Context, frontend.PageContext, repository.NativeRegistrationActivation) (frontend.RegistrationResult, error)
}

type NativeRegistrationSMSProvider interface {
	ReadNativeRegistrationSMS(context.Context, auth.NativeRegistrationPolicy, frontend.PageContext, legacy.Text, string) (*frontend.RegistrationSMSDisplay, error)
}

type NativeRegistrationService struct {
	Pages      NativeRegistrationPageSource
	Store      NativeRegistrationStore
	Sessions   *ASPNETSessionStore
	Settings   *legacy.AppSettings
	Matching   auth.WAPCultureSteps
	Captcha    NativeRegistrationCaptcha
	Mailer     NativeRegistrationMailer
	SIDStore   NativeMemberLoginSIDStore
	Activation NativeRegistrationActivationPresenter
	SMS        NativeRegistrationSMSProvider
	Nonce      func() (int, error)
	Now        func() time.Time
}

type NativeRegistrationError struct {
	Stage                                      string
	Writes                                     repository.NativeRegistrationWriteResult
	Activation                                 repository.NativeRegistrationActivation
	SIDConfirmed, SessionChanged, CSRFConsumed bool
	Cause                                      error
}

func (e *NativeRegistrationError) Error() string { return "native registration failed at " + e.Stage }
func (e *NativeRegistrationError) Unwrap() error { return e.Cause }

var _ frontend.RegistrationPageService = NativeRegistrationService{}
var _ NativeRegistrationStore = repository.NativeRegistrationDirectStore{}

func (s NativeRegistrationService) LoadRegistrationPage(ctx context.Context, r *http.Request) (result frontend.RegistrationResult, err error) {
	progress := &NativeRegistrationError{Stage: "request"}
	defer func() {
		if err == nil && result.RedirectURL == "" {
			err = frontend.ValidateRegistrationView(result.View)
		}
		if err != nil {
			progress.Cause = err
			err = progress
			result = frontend.RegistrationResult{}
		}
	}()
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != frontend.RegistrationPath || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return result, auth.ErrNativeRegistrationPending
	}
	if nativeMemberLoginMissing(s.Pages) || s.Sessions == nil {
		return result, auth.ErrNativeRegistrationPending
	}
	values, err := nativePublicRegistrationRequest(r)
	if err != nil {
		return result, err
	}
	var sessionID *string
	if cookie, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		sessionID = &cookie.Value
	}
	session, emit, err := s.Sessions.Open(sessionID)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	progress.Stage = "common native admission and Visit"
	page, err := s.Pages.PrepareNativeRegistrationPage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	if page.Site == nil || page.Site.SiteID <= 0 || page.Site.UserID != page.Site.SiteID || page.Context.SiteID != strconv.FormatInt(page.Site.SiteID, 10) {
		return result, auth.ErrNativeRegistrationPending
	}
	public := frontend.ClonePageContext(page.Context)
	public.SID = ""
	public.Navigation, err = PlanNativeMemberNavigation(public, false)
	if err != nil {
		return result, err
	}
	result = frontend.RegistrationResult{Status: http.StatusServiceUnavailable, View: frontend.RegistrationView{PageContext: public, Outcome: frontend.RegistrationPending, Message: "\u6ce8\u518c\u4f9d\u8d56\u5c1a\u672a\u5b8c\u6574\u7ed1\u5b9a", ReturnLinks: nativeRegistrationReturnLinks(public)}, SetCookies: append([]string(nil), page.SetCookies...)}
	if emit {
		cookie, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return result, e
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	if page.Access != NativeMemberLoginAllowed {
		result.Status = http.StatusForbidden
		result.View.Outcome, result.View.Message = frontend.RegistrationDenied, page.DenialMessage
		return result, nil
	}
	if nativeMemberLoginMissing(s.Store) || s.Settings == nil {
		return result, nil
	}
	progress.Stage = "selected latest registration policy"
	policy, err := s.Store.ReadNativeRegistrationPolicy(ctx, page.Site.SiteID)
	if err != nil {
		return result, err
	}
	action, err := legacy.NativeMemberRequestValue(values, "action", page.Filter)
	if err != nil {
		return result, err
	}
	// Original activation precedes manual/override/closed mode gates.
	if action.String() == "checkuser" {
		if nativeMemberLoginMissing(s.Activation) {
			return result, nil
		}
		if err := s.Store.CheckNativeRegistrationActivationCapabilities(ctx); err != nil {
			return result, err
		}
		idText, e := legacy.NativeMemberRequestValue(values, "touserid", page.Filter)
		if e != nil {
			return result, e
		}
		numeric, e := legacy.CLRIsNumericZhCN(idText)
		if e != nil {
			return result, e
		}
		id := int64(0)
		if numeric {
			id, e = legacy.ParseCLRInt64ZhCN(idText)
			if e != nil {
				return result, e
			}
		}
		code, e := legacy.NativeMemberRequestValue(values, "checkcode", page.Filter)
		if e != nil {
			return result, e
		}
		progress.Stage = "native activation"
		progress.Activation, e = s.Store.ActivateNativeRegistration(ctx, page.Site.SiteID, id, code)
		if e != nil {
			return result, e
		}
		activation, e := s.Activation.PresentNativeRegistrationActivation(ctx, public, progress.Activation)
		if e != nil {
			return result, e
		}
		if activation.View.SiteID != public.SiteID || activation.View.SID != "" || activation.View.Outcome == frontend.RegistrationCreated || activation.View.Receipt != nil || activation.View.Form != nil || activation.RedirectURL != "" {
			return result, auth.ErrNativeRegistrationPending
		}
		activation.SetCookies = append(result.SetCookies, activation.SetCookies...)
		if err := nativeMemberLoginCookies(activation.SetCookies); err != nil {
			return result, err
		}
		return activation, nil
	}
	if action.String() != "" && action.String() != "goadd" {
		result.Status = http.StatusForbidden
		result.View.Outcome, result.View.Message = frontend.RegistrationDenied, "\u6ce8\u518c\u8bf7\u6c42\u65e0\u6548"
		return result, nil
	}
	policy, err = s.registrationSettings(policy)
	if err != nil {
		return result, err
	}
	result.View.Mode, result.View.SMSOverride, result.View.Remark = strconv.FormatInt(policy.Mode, 10), policy.SMSOverride != "", policy.Remark
	manual := policy.SMSOverride == "" && (policy.Mode == 0 || policy.Mode == 3 || policy.Mode == 4 || policy.Mode == 5)
	if policy.Mode == 2 {
		result.Status = http.StatusOK
		result.View.Outcome, result.View.Message = frontend.RegistrationClosed, "\u672c\u7ad9\u6682\u65f6\u5173\u95ed\u6ce8\u518c"
		return result, nil
	}
	if policy.Mode < 0 || policy.Mode > 5 {
		return result, nil
	}
	if manual && (s.Matching.IndexOf == nil || nativeMemberLoginMissing(s.Captcha)) {
		return result, nil
	}
	if manual && policy.Mode != 5 && (s.Nonce == nil || s.Now == nil) {
		return result, nil
	}
	if manual && policy.Mode != 5 && nativeMemberLoginMissing(s.SIDStore) {
		return result, nil
	}
	if manual {
		target, e := nativeRegistrationAutoTarget(page)
		if e != nil {
			return result, e
		}
		if (policy.Mode == 5 || target == "") && (nativeMemberLoginMissing(s.Mailer) || !s.Mailer.RegistrationMailReady()) {
			return result, nil
		}
	}
	if manual && !s.Captcha.RegistrationCaptchaReady(policy) {
		return result, nil
	}
	if manual && policy.Mode == 5 && nativeMemberLoginMissing(s.Activation) {
		return result, nil
	}
	if (policy.SMSOverride != "" || policy.Mode == 1 || policy.Mode == 3) && nativeMemberLoginMissing(s.SMS) {
		return result, nil
	}
	input, err := auth.PrepareNativeRegistration(values, page.Filter)
	if err != nil {
		return result, err
	}
	input.Referral = page.Referral
	if input.Referral == nil {
		input.Referral = legacy.TextFromString("")
	}
	if action.String() == "goadd" {
		if r.Method != http.MethodPost {
			result.Status = http.StatusForbidden
			result.View.Outcome, result.View.Message = frontend.RegistrationDenied, "\u8bf7\u4f7f\u7528\u6ce8\u518c\u8868\u5355\u63d0\u4ea4"
			return result, nil
		}
		if !nativeRegistrationCSRFValid(session, public, values.Form.Get("csrf").String()) {
			result.Status = http.StatusForbidden
			result.View.Outcome, result.View.Message = frontend.RegistrationDenied, "\u6ce8\u518c\u8868\u5355\u5df2\u5931\u6548"
			return result, nil
		}
		if values.Form.Get("siteid").String() != public.SiteID || values.Form.Get("classid").String() != public.ClassID || values.Form.Get("sid").String() != "" {
			return result, auth.ErrNativeRegistrationPending
		}
		progress.Stage = "original-order admission"
		admission, e := auth.AdmitNativeRegistration(ctx, policy, input, page.Site.SiteID, page.IncomingUserID, page.IP, s.Store, s.Matching.IndexOf, func() (bool, error) { return s.Captcha.MatchRegistrationCaptcha(ctx, policy, public, session, input) })
		if e != nil {
			return result, e
		}
		if admission.Outcome != "" {
			result.View.Outcome = frontend.RegistrationOutcome(admission.Outcome)
			result.View.Message = nativeRegistrationOutcomeMessage(admission.Outcome)
			if admission.Outcome == "CLOSED" || admission.Outcome == "DENIED" {
				result.Status = http.StatusForbidden
				return result, nil
			}
		} else {
			if policy.Mode == 5 {
				if err := s.Store.CheckNativeRegistrationActivationCapabilities(ctx); err != nil {
					return result, err
				}
			}
			// Independent native submission nonce is spent before entering the
			// first write. A COMMIT-unknown or late failure cannot be replayed
			// with the same POST. Original CheckCode is still consumed only
			// after the complete original creation/invitation sequence.
			if !nativeRegistrationSessionDelete(session, nativeRegistrationCSRFKey(public)) {
				return result, auth.ErrNativeRegistrationPending
			}
			progress.CSRFConsumed = true
			progress.Stage = "selected native creation sequence"
			progress.Writes, e = s.Store.CreateNativeRegistration(ctx, nativeRegistrationWriteInput(page, policy, input), page.Site, policy.Mode == 5)
			if e != nil || !progress.Writes.Complete || !progress.Writes.UserCommitted || progress.Writes.UserID <= 0 {
				// Typed error retains the exact partial receipts for the caller;
				// returning an error cannot convert this into an editable form.
				if e != nil {
					return result, e
				}
				return result, auth.ErrNativeRegistrationPending
			}
			progress.Stage = "successful captcha and CSRF consumption"
			if e := s.Captcha.ConsumeRegistrationCaptcha(ctx, public, session); e != nil {
				return result, e
			}
			if policy.Mode != 5 {
				progress.Stage = "original native auto-login"
				cookie, redirect, e := s.registrationAutoLogin(ctx, r, page, session, input, progress.Writes.UserID, progress)
				if e != nil {
					return result, e
				}
				result.SetCookies = append(result.SetCookies, cookie)
				if redirect != "" {
					return frontend.RegistrationResult{Status: http.StatusFound, SetCookies: result.SetCookies, RedirectURL: redirect}, nil
				}
			}
			progress.Stage = "registration OK mail boundary"
			mail, e := nativeRegistrationMail(r, page, input, progress.Writes.UserID, policy.Mode == 5)
			if e != nil {
				return result, e
			}
			mailResult, e := s.Mailer.SendNativeRegistrationMail(ctx, mail)
			if e != nil {
				return result, e
			}
			message, e := nativeRegistrationMailMessage(mailResult)
			if e != nil {
				return result, e
			}
			result.View.Outcome, result.View.Message = frontend.RegistrationCreated, "\u6ce8\u518c\u6210\u529f"
			result.Status = http.StatusOK
			result.View.Receipt = &frontend.RegistrationReceipt{Username: input.Username.String(), UserID: strconv.FormatInt(progress.Writes.UserID, 10), Email: input.Email.String(), MailMessage: message, ActivationRequired: policy.Mode == 5}
			if policy.Mode != 5 {
				link := nativeRegistrationReturnLinks(public)[0]
				link.Key = "continue"
				link.URL = frontend.MyFilePath + "?" + url.Values{"siteid": {public.SiteID}, "classid": {public.ClassID}}.Encode()
				result.View.Receipt.Continue = &link
			}
			return result, nil
		}
	}
	if result.View.Outcome == frontend.RegistrationPending {
		result.View.Outcome, result.View.Message = frontend.RegistrationForm, ""
	}
	result.Status = http.StatusOK
	result.View.CustomLayout = page.CustomLayout
	captchaSource := ""
	if manual {
		neutral := nativeRegistrationWriteInput(page, policy, input)
		neutral.Username, neutral.Nickname, neutral.Password, neutral.Mobile, neutral.Email, neutral.Sex = "", "", "", "13", "", "0"
		if e := s.Store.CheckNativeRegistrationCapabilities(ctx, neutral, page.Site, policy.Mode == 5); e != nil {
			return result, e
		}
		if policy.Mode == 5 {
			if e := s.Store.CheckNativeRegistrationActivationCapabilities(ctx); e != nil {
				return result, e
			}
		}
		challenge, e := s.Captcha.IssueRegistrationCaptcha(ctx, policy, public, session)
		if e != nil {
			return result, e
		}
		captchaSource = challenge.Source
		if policy.ImageCaptcha {
			hint := map[int64]string{2: "\u56db\u4e2a\u6570\u76f8\u52a0", 3: "\u56db\u4e2a\u6570\u76f8\u51cf", 4: "\u56db\u4e2a\u6570\u76f8\u4e58"}[policy.CaptchaMode]
			if hint != "" {
				if result.View.Message != "" {
					result.View.Message += "\u3002"
				}
				result.View.Message += hint
			}
		}
		token, e := nativeRegistrationCSRF(session, public)
		if e != nil {
			return result, e
		}
		form := &frontend.RegistrationManualForm{ActionURL: frontend.RegistrationPath, Username: input.Username.String(), Nickname: input.Nickname.String(), Email: input.Email.String(), Sex: input.Sex.String(), InvitationCode: input.Invitation.String(), Referral: input.Referral.String(), InvitationRequired: policy.Mode == 4, CaptchaText: challenge.Text, CaptchaImage: challenge.Image, Agreement: frontend.BookListLink{Key: "agreement", Label: "\u9605\u8bfb\u5e76\u540c\u610f\u672c\u7ad9\u534f\u8bae", URL: frontend.RegistrationPath + "?" + url.Values{"siteid": {public.SiteID}, "classid": {public.ClassID}, "lice": {"view"}}.Encode()}}
		if policy.Mode == 5 {
			form.EmailHint = "\u9700\u8981\u767b\u5f55\u90ae\u7bb1\u6fc0\u6d3b\u8d26\u53f7"
		}
		agreementMode, e := legacy.NativeMemberRequestValue(values, "lice", page.Filter)
		if e != nil {
			return result, e
		}
		if agreementMode.String() == "view" {
			form.AgreementText = nativeRegistrationAgreementText()
		}
		if form.Sex != "0" && form.Sex != "1" {
			form.Sex = "0"
		}
		for _, field := range []frontend.NativeHiddenField{{Name: "action", Value: "goadd"}, {Name: "siteid", Value: public.SiteID}, {Name: "classid", Value: public.ClassID}, {Name: "sid", Value: ""}, {Name: "tomobile", Value: "13"}, {Name: "codechecks", Value: challenge.Source}, {Name: "csrf", Value: token}, {Name: "tj", Value: form.Referral}} {
			form.HiddenFields = append(form.HiddenFields, field)
		}
		result.View.Form = form
	}
	if policy.SMSOverride != "" || policy.Mode == 1 || policy.Mode == 3 {
		result.View.SMS, err = s.SMS.ReadNativeRegistrationSMS(ctx, policy, public, input.Referral, captchaSource)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

func nativePublicRegistrationRequest(r *http.Request) (legacy.RequestValues, error) {
	if len(r.URL.RawQuery) > maxLegacyFormSize {
		return legacy.RequestValues{}, auth.ErrNativeRegistrationPending
	}
	var body []byte
	if r.Method == http.MethodPost {
		kind, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || kind != "application/x-www-form-urlencoded" || parameters["charset"] != "" && !strings.EqualFold(parameters["charset"], "utf-8") {
			return legacy.RequestValues{}, auth.ErrNativeRegistrationPending
		}
		if r.Body != nil {
			body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
			if err != nil {
				return legacy.RequestValues{}, err
			}
		}
		if len(body) > maxLegacyFormSize {
			return legacy.RequestValues{}, auth.ErrNativeRegistrationPending
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return values, err
	}
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "sid": true, "ver": true, "cs": true, "lang": true, "myua": true, "width": true, "go": true, "lice": true, "tj": true, "_k": true, "_qr": true, "touserid": true, "checkcode": true, "tousername": true, "tonickname": true, "topassword": true, "tomobile": true, "tosex": true, "toemail": true, "codecheck": true, "codechecks": true, "regcode": true, "csrf": true, "g": true}
	seen := map[string]bool{}
	for _, scope := range []legacy.Values{values.Query, values.Form} {
		for _, p := range scope {
			name := strings.ToLower(p.Name.String())
			if p.Name == nil || !allowed[name] || seen[name] || len(p.Value) > 8192 {
				return values, auth.ErrNativeRegistrationPending
			}
			seen[name] = true
		}
	}
	return values, nil
}

func (s NativeRegistrationService) registrationSettings(p auth.NativeRegistrationPolicy) (auth.NativeRegistrationPolicy, error) {
	get := func(key string) (legacy.Text, error) { return s.Settings.GetAppString(legacy.TextFromString(key)) }
	for _, field := range []struct {
		key string
		dst *string
	}{{"KL_SMS_ALLREG", &p.SMSOverride}, {"KL_SMS_ALLREG_ID", &p.SMSOverrideID}} {
		value, err := get(field.key)
		if err != nil {
			return p, err
		}
		*field.dst = value.String()
	}
	image, err := get("KL_RegUser_CheckCode")
	if err != nil {
		return p, err
	}
	p.ImageCaptcha = image.String() == "1"
	repeated, err := get("KL_Check_Repeat_Nickname")
	if err != nil {
		return p, err
	}
	p.AllowRepeatedNickname = repeated.String() == "1"
	interval, err := get("KL_CheckIPTime")
	if err != nil {
		return p, err
	}
	p.IPInterval, err = legacy.ParseCLRInt64ZhCN(interval)
	if err != nil {
		return p, err
	}
	maximum, err := get("KL_RegUser_IP_MAX_NUM")
	if err != nil {
		return p, err
	}
	if maximum.String() == "" {
		maximum = legacy.TextFromString("0")
	}
	p.DailyIPMaximum, err = legacy.ParseCLRInt64ZhCN(maximum)
	if err != nil || p.DailyIPMaximum < math.MinInt32 || p.DailyIPMaximum > math.MaxInt32 {
		return p, errors.Join(auth.ErrNativeRegistrationPending, err)
	}
	return p, nil
}

func nativeRegistrationWriteInput(page NativeRegistrationPage, p auth.NativeRegistrationPolicy, in auth.NativeRegistrationInput) repository.RegistrationInput {
	money, referral := page.Site.MailServerPassWord, in.Referral.String()
	remark := nativeRegistrationArrayValue(page.Site.Version, 29)
	if remark == "" {
		remark = "\u8fd9\u5bb6\u4f19\u5f88\u61d2\uff0c\u4ec0\u4e48\u90fd\u6ca1\u7559\u4e0b\uff01"
	}
	return repository.RegistrationInput{SiteID: page.Site.SiteID, Username: in.Username.String(), Nickname: in.Nickname.String(), Password: in.Password.String(), Mobile: in.Mobile.String(), Sex: in.Sex.String(), Email: in.Email.String(), IP: page.IP, Remark: remark, InitialMoneyLiteral: &money, MaxPerPage: page.Site.MaxPerPageContent, ReferrerLiteral: &referral, InviteMode: p.Mode == 4, RegCode: in.Invitation.String()}
}

func nativeRegistrationReturnLinks(page frontend.PageContext) []frontend.BookListLink {
	return []frontend.BookListLink{{Key: "login", Label: "\u8fd4\u56de\u767b\u5f55", URL: frontend.LoginPath + "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}.Encode()}, {Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: frontend.HomepagePath + "?" + url.Values{"siteid": {page.SiteID}, "classid": {"0"}}.Encode()}}
}

func nativeRegistrationOutcomeMessage(outcome string) string {
	messages := map[string]string{"CLOSED": "\u672c\u7ad9\u5df2\u5173\u95ed\u624b\u52a8\u6ce8\u518c", "DENIED": "\u6b64IP\u5f53\u5929\u6ce8\u518c\u91cf\u5df2\u8d85\u8fc7\u8bbe\u7f6e\u503c", "WAITING": "\u8bf7\u7b49\u5f85\u6ce8\u518c\u95f4\u9694\u540e\u518d\u8bd5", "REGCODEERR": "\u9080\u8bf7\u7801\u65e0\u6548", "NULL": "\u5fc5\u586b\u9879\u4e0d\u80fd\u4e3a\u7a7a", "MAILERR": "\u90ae\u7bb1\u683c\u5f0f\u6709\u8bef", "CHECKERR": "\u6821\u9a8c\u7801\u9519\u8bef", "NOTENORNUM": "\u7528\u6237\u540d\u683c\u5f0f\u6709\u8bef", "MAXLEN": "\u7528\u6237\u540d\u957f\u5ea6\u4e0d\u8db3", "HASEXISTUSERNAME": "\u7528\u6237\u540d\u5df2\u5b58\u5728", "HASEXISTNICKNAME": "\u6635\u79f0\u5df2\u5b58\u5728", "HASEXISTEMAIL": "\u90ae\u7bb1\u5730\u5740\u5df2\u5b58\u5728"}
	return messages[outcome]
}

func nativeRegistrationAgreementText() []string {
	return []string{
		"\u6b22\u8fce\u60a8\u52a0\u5165\u672c\u7ad9\u70b9\u53c2\u52a0\u4ea4\u6d41\u548c\u8ba8\u8bba\uff0c\u4e3a\u7ef4\u62a4\u7f51\u4e0a\u516c\u5171\u79e9\u5e8f\u548c\u793e\u4f1a\u7a33\u5b9a\uff0c\u8bf7\u60a8\u81ea\u89c9\u9075\u5b88\u4ee5\u4e0b\u6761\u6b3e\uff1a",
		"\u4e00\u3001 \u4e0d\u5f97\u5229\u7528\u672c\u7ad9\u5371\u5bb3\u56fd\u5bb6\u5b89\u5168\u3001\u6cc4\u9732\u56fd\u5bb6\u79d8\u5bc6\uff0c\u4e0d\u5f97\u4fb5\u72af\u56fd\u5bb6\u793e\u4f1a\u96c6\u4f53\u7684\u548c\u516c\u6c11\u7684\u5408\u6cd5\u6743\u76ca\uff0c\u4e0d\u5f97\u5229\u7528\u672c\u7ad9\u5236\u4f5c\u3001\u590d\u5236\u548c\u4f20\u64ad\u975e\u6cd5\u4fe1\u606f\uff01",
		"\u4e8c\u3001\u4e92\u76f8\u5c0a\u91cd\uff0c\u5bf9\u81ea\u5df1\u7684\u8a00\u8bba\u548c\u884c\u4e3a\u8d1f\u8d23\u3002",
		"\u4e09\u3001\u60a8\u5fc5\u9700\u540c\u610f\u4e0d\u53d1\u8868\u5e26\u6709\u8fb1\u9a82,\u6deb\u79fd,\u7c97\u4fd7,\u8bfd\u8c24,\u5e26\u6709\u4ec7\u6068\u6027,\u6050\u5413\u7684,\u4e0d\u5065\u5eb7\u7684\u6216\u662f\u4efb\u4f55\u8fdd\u53cd\u6cd5\u5f8b\u7684\u5185\u5bb9\uff01",
	}
}

func nativeRegistrationCSRFKey(page frontend.PageContext) string {
	return "NativeRegistration:CSRF:" + page.SiteID + ":" + page.ClassID
}
func nativeRegistrationCSRF(session *ASPNETSession, page frontend.PageContext) (string, error) {
	key := nativeRegistrationCSRFKey(page)
	if token, ok := session.GetString(key); ok && token != "" {
		return token, nil
	}
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(data[:])
	if !session.SetString(key, token) {
		return "", auth.ErrNativeRegistrationPending
	}
	return token, nil
}
func nativeRegistrationCSRFValid(session *ASPNETSession, page frontend.PageContext, submitted string) bool {
	expected, ok := session.GetString(nativeRegistrationCSRFKey(page))
	return ok && expected != "" && subtle.ConstantTimeCompare([]byte(expected), []byte(submitted)) == 1
}
func nativeRegistrationSessionDelete(session *ASPNETSession, keys ...string) bool {
	if session == nil || session.store == nil {
		return false
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	if entry == nil || entry != session.entry || entry.values == nil {
		return false
	}
	for _, key := range keys {
		delete(entry.values, aspnetSessionASCIIKey(key))
	}
	return true
}
