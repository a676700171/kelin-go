package httpapp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeRegistrationPages struct {
	Pages  NativeMemberPages
	Visits *NativeMemberVisitExecutor
}

func (s NativeRegistrationPages) PrepareNativeRegistrationPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (out NativeRegistrationPage, err error) {
	if r == nil || r.URL == nil || r.URL.Path != frontend.RegistrationPath || s.Visits == nil {
		return out, auth.ErrNativeRegistrationPending
	}
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return out, err
	}
	out = NativeRegistrationPage{Context: frontend.ClonePageContext(page.context), Site: page.envelope.Site, Filter: page.filter, Access: page.access, DenialMessage: page.message, IP: page.ip, Ver: page.display.Ver, CS: page.envelope.SIDFields.CS, Lang: page.display.Lang, MyUA: page.myUA, Width: page.display.Width, SetCookies: append([]string(nil), page.cookies...), CustomLayout: page.layout}
	if page.access != NativeMemberLoginAllowed {
		return out, nil
	}
	referral, err := legacy.NativeMemberRequestValue(values, "TJ", page.filter)
	if err != nil {
		return out, err
	}
	if len(referral) != 0 {
		if !session.SetText("KL_FROM_USERID", referral) {
			return out, auth.ErrNativeRegistrationPending
		}
		out.Referral = referral
	} else {
		out.Referral, _ = session.GetText("KL_FROM_USERID")
	}
	if page.user != nil {
		out.IncomingUserID = page.user.UserID
	}
	// The original base lifecycle completes before WapReg's derived event.
	// Reuse the one common source and one full Visit, never call Page_Load.
	frame, err := s.Pages.VisitFrame(ctx, r, values, session, page, legacy.TextFromString("\u8fdb\u5165\u7f51\u7ad9\u3002"), legacy.TextFromString(page.envelope.Site.SiteName))
	if err != nil {
		return out, err
	}
	visit, err := s.Visits.ExecuteVisit(ctx, frame)
	if err != nil {
		return out, err
	}
	if !nativeMemberVisitReturned(visit, frame.PageClose.String() != "1") {
		return out, ErrNativeMemberVisitUnconfirmed
	}
	return out, nil
}

type NativeRegistrationChallenge struct {
	Source, Text string
	Image        *frontend.BookViewImage
}

type NativeRegistrationCaptcha interface {
	RegistrationCaptchaReady(auth.NativeRegistrationPolicy) bool
	IssueRegistrationCaptcha(context.Context, auth.NativeRegistrationPolicy, frontend.PageContext, *ASPNETSession) (NativeRegistrationChallenge, error)
	MatchRegistrationCaptcha(context.Context, auth.NativeRegistrationPolicy, frontend.PageContext, *ASPNETSession, auth.NativeRegistrationInput) (bool, error)
	ConsumeRegistrationCaptcha(context.Context, frontend.PageContext, *ASPNETSession) error
}

type NativeRegistrationImageIssuer interface {
	RegistrationImageReady(int64) bool
	// Return a descriptor for the real native image GET, not a generated
	// answer or an eager Session mutation during registration GET. The image
	// handler opens this same Session cookie, owns its request lock, writes
	// CheckCode and only then produces the original 50x20 GIF. These remain
	// two requests, as in WapReg + CreatImage. No ASPX endpoint is admitted.
	NativeRegistrationImageURL(context.Context, string, int64) (frontend.BookViewImage, error)
}

type NativeRegistrationCaptchaProvider struct {
	Nonce  func() (int, error)
	Images NativeRegistrationImageIssuer
	// Bind the parent's separately pinned latest CheckCodeNum-equivalent Go
	// helper (first four UTF-16 units, left-associative +, - and *).
	Arithmetic func(legacy.Text, string) (int64, error)
}

func (p NativeRegistrationCaptchaProvider) RegistrationCaptchaReady(policy auth.NativeRegistrationPolicy) bool {
	if p.Nonce == nil {
		return false
	}
	if !policy.ImageCaptcha {
		return true
	}
	if nativeMemberLoginMissing(p.Images) || !p.Images.RegistrationImageReady(policy.CaptchaMode) {
		return false
	}
	return policy.CaptchaMode != 2 && policy.CaptchaMode != 3 && policy.CaptchaMode != 4 || p.Arithmetic != nil
}
func nativeRegistrationChallengeKey(page frontend.PageContext) string {
	return "NativeRegistration:Challenge:" + page.SiteID + ":" + page.ClassID
}
func (p NativeRegistrationCaptchaProvider) IssueRegistrationCaptcha(ctx context.Context, policy auth.NativeRegistrationPolicy, page frontend.PageContext, session *ASPNETSession) (out NativeRegistrationChallenge, err error) {
	if !p.RegistrationCaptchaReady(policy) {
		return out, auth.ErrNativeRegistrationPending
	}
	nonce, err := p.Nonce()
	if err != nil {
		return out, err
	}
	if nonce < 5000 || nonce >= 99999 {
		return out, auth.ErrNativeRegistrationPending
	}
	out.Source = strconv.Itoa(nonce)
	if policy.ImageCaptcha {
		image, err := p.Images.NativeRegistrationImageURL(ctx, out.Source, policy.CaptchaMode)
		if err != nil {
			return out, err
		}
		if image.URL != "/admin/public-captcha.gif?"+(url.Values{"r": {out.Source}}).Encode() {
			return out, auth.ErrNativeRegistrationPending
		}
		parsed, err := url.Parse(image.URL)
		if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") || strings.Contains(strings.ToLower(parsed.Path), ".aspx") {
			return out, auth.ErrNativeRegistrationPending
		}
		out.Image = &image
	} else {
		out.Text = out.Source[:4]
	}
	if !session.SetString(nativeRegistrationChallengeKey(page), out.Source) {
		return out, auth.ErrNativeRegistrationPending
	}
	return out, nil
}
func (p NativeRegistrationCaptchaProvider) MatchRegistrationCaptcha(ctx context.Context, policy auth.NativeRegistrationPolicy, page frontend.PageContext, session *ASPNETSession, in auth.NativeRegistrationInput) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	expected, present := session.GetString(nativeRegistrationChallengeKey(page))
	if !present || expected == "" || expected != in.CodeSource.String() {
		return false, nil
	}
	code, exists := session.GetText("CheckCode")
	return auth.NativeRegistrationCaptchaMatches(policy, in, code, exists, p.Arithmetic)
}
func (p NativeRegistrationCaptchaProvider) ConsumeRegistrationCaptcha(ctx context.Context, page frontend.PageContext, session *ASPNETSession) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !nativeRegistrationSessionDelete(session, "CheckCode", nativeRegistrationChallengeKey(page)) {
		return auth.ErrNativeRegistrationPending
	}
	return nil
}

type NativeRegistrationMail struct{ Email, Nickname, SiteName, Title, HTML string }
type NativeRegistrationMailReceipt struct{ State string }
type NativeRegistrationMailer interface {
	RegistrationMailReady() bool
	SendNativeRegistrationMail(context.Context, NativeRegistrationMail) (NativeRegistrationMailReceipt, error)
}

type NativeRegistrationSMTPMailer struct {
	Mailer         legacy.SMTPMailer
	Authentication legacy.NativeRegistrationSMTPAuthentication
}

func NewNativeRegistrationSMTPMailer(settings *legacy.AppSettings, timeout time.Duration) (NativeRegistrationSMTPMailer, error) {
	if settings == nil || timeout <= 0 {
		return NativeRegistrationSMTPMailer{}, auth.ErrNativeRegistrationPending
	}
	mailer := legacy.SMTPMailer{Timeout: timeout}
	for _, field := range []struct {
		key string
		dst *string
	}{{"KL_SMTP_ADRRESS", &mailer.Address}, {"KL_SMTP_UID", &mailer.UID}, {"KL_SMTP_PW", &mailer.Password}, {"KL_SMTP_EMAIL", &mailer.From}} {
		value, err := settings.GetAppString(legacy.TextFromString(field.key))
		if err != nil {
			return NativeRegistrationSMTPMailer{}, err
		}
		*field.dst = value.String()
	}
	return NativeRegistrationSMTPMailer{Mailer: mailer}, nil
}
func (m NativeRegistrationSMTPMailer) RegistrationMailReady() bool {
	return m.Mailer.Address == "" || m.Mailer.Timeout > 0
}
func (m NativeRegistrationSMTPMailer) SendNativeRegistrationMail(ctx context.Context, mail NativeRegistrationMail) (NativeRegistrationMailReceipt, error) {
	if !m.RegistrationMailReady() {
		return NativeRegistrationMailReceipt{}, auth.ErrNativeRegistrationPending
	}
	if err := ctx.Err(); err != nil {
		return NativeRegistrationMailReceipt{}, err
	}
	value, err := m.Mailer.SendNativeRegistrationEmailWithAuthentication(ctx, mail.Email, mail.SiteName, mail.Title, mail.HTML, true, m.Authentication)
	if value.State != "" {
		return NativeRegistrationMailReceipt{State: value.State}, nil
	}
	return NativeRegistrationMailReceipt{}, err
}
func nativeRegistrationMailMessage(receipt NativeRegistrationMailReceipt) (string, error) {
	switch receipt.State {
	case "ACCEPTED":
		return "\u6ce8\u518c\u90ae\u4ef6\u5df2\u7531\u90ae\u4ef6\u670d\u52a1\u5668\u63a5\u6536", nil
	case "DISABLED":
		return "\u90ae\u4ef6\u53d1\u9001\u529f\u80fd\u5df2\u5173\u95ed", nil
	case "FAILED":
		return "\u6ce8\u518c\u90ae\u4ef6\u53d1\u9001\u5931\u8d25", nil
	case "PARTIAL":
		return "\u6ce8\u518c\u90ae\u4ef6\u5df2\u88ab\u670d\u52a1\u5668\u90e8\u5206\u63a5\u6536\uff0c\u90e8\u5206\u6536\u4ef6\u4eba\u5931\u8d25", nil
	case "UNKNOWN":
		return "\u6ce8\u518c\u90ae\u4ef6\u53d1\u9001\u7ed3\u679c\u65e0\u6cd5\u786e\u8ba4", nil
	}
	return "", auth.ErrNativeRegistrationPending
}
func nativeRegistrationMail(r *http.Request, page NativeRegistrationPage, in auth.NativeRegistrationInput, userID int64, locked bool) (NativeRegistrationMail, error) {
	if userID <= 0 || r.Host == "" {
		return NativeRegistrationMail{}, auth.ErrNativeRegistrationPending
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	origin := &url.URL{Scheme: scheme, Host: r.Host, Path: "/"}
	if err := nativeMemberLoginValidateHost(origin, r.Host); err != nil {
		return NativeRegistrationMail{}, err
	}
	escape := html.EscapeString
	body := "\u6211\u7684\u7528\u6237\u540d\uff1a" + escape(in.Username.String()) + "<br/>\u6211\u7684\u4f1a\u5458ID\uff1a" + strconv.FormatInt(userID, 10) + "<br/>\u6211\u7684\u5bc6\u7801\uff1a" + escape(in.Password.String()) + "<br/>\u8bf7\u4fdd\u5bc6\u597d\u60a8\u7684\u8d26\u53f7\u4fe1\u606f\uff01<br/>" + escape(page.Site.SiteName) + " " + escape(origin.String()) + " \u6b22\u8fce\u60a8\uff01<br/>"
	if locked {
		hash, err := legacy.MD5Text(in.Password)
		if err != nil {
			return NativeRegistrationMail{}, err
		}
		link := *origin
		link.Path = frontend.RegistrationPath
		link.RawQuery = url.Values{"action": {"checkuser"}, "siteid": {page.Context.SiteID}, "touserid": {strconv.FormatInt(userID, 10)}, "checkcode": {legacy.EncodeKLText(hash).String()}}.Encode()
		body += "<br/>\u8bf7\u70b9\u51fb\u4e0b\u9762\u5730\u5740\u6fc0\u6d3b\u8d26\u53f7\uff1a<a href=\"" + escape(link.String()) + "\">" + escape(link.String()) + "</a>"
	}
	return NativeRegistrationMail{Email: in.Email.String(), Nickname: in.Nickname.String(), SiteName: page.Site.SiteName, Title: "\u606d\u559c\u60a8\u6ce8\u518c\u4f1a\u5458\u6210\u529f\uff01", HTML: body}, nil
}

func nativeRegistrationAutoTarget(page NativeRegistrationPage) (string, error) {
	value := legacy.TextFromString(nativeRegistrationArrayValue(page.Site.Version, 56))
	numeric, err := legacy.CLRIsNumericZhCN(value)
	if err != nil {
		return "", err
	}
	if !numeric {
		value = legacy.TextFromString("1")
	}
	switch value.String() {
	case "1":
		return frontend.MyFilePath + "?" + url.Values{"siteid": {page.Context.SiteID}}.Encode(), nil
	case "2":
		return frontend.HomepagePath + "?" + url.Values{"siteid": {page.Context.SiteID}}.Encode(), nil
	}
	return "", nil
}
func nativeRegistrationArrayValue(value string, index int) string {
	parts := strings.Split(value, "|")
	if index < 0 || index >= len(parts) {
		return ""
	}
	return parts[index]
}
func (s NativeRegistrationService) registrationAutoLogin(ctx context.Context, r *http.Request, page NativeRegistrationPage, session *ASPNETSession, in auth.NativeRegistrationInput, userID int64, progress *NativeRegistrationError) (cookie, redirect string, err error) {
	if userID <= 0 || s.Nonce == nil || s.Now == nil || nativeMemberLoginMissing(s.SIDStore) {
		return "", "", auth.ErrNativeRegistrationPending
	}
	redirect, err = nativeRegistrationAutoTarget(page)
	if err != nil {
		return "", "", err
	}
	if redirect != "" {
		if _, err := frontend.NativePageURL(redirect); err != nil {
			return "", "", err
		}
	}
	name, err := nativeMemberSIDCookieName(r.Host)
	if err != nil {
		return "", "", err
	}
	nonce, err := s.Nonce()
	if err != nil || nonce < 5000 || nonce >= 99999 {
		return "", "", errors.Join(auth.ErrNativeRegistrationPending, err)
	}
	password, err := legacy.MD5Text(in.Password)
	if err != nil {
		return "", "", err
	}
	digest, err := legacy.MD5Text(append(legacy.TextFromString(strconv.FormatInt(userID, 10)), password[:6]...))
	if err != nil {
		return "", "", err
	}
	token, err := legacy.EncodeSIDPayload(page.Context.SiteID + "_" + strconv.Itoa(nonce) + "_" + strconv.FormatInt(userID, 10) + "_0_" + digest.String())
	if err != nil {
		return "", "", err
	}
	sid := token + "-" + page.Ver.String() + "-" + page.CS.String() + "-" + page.Lang.String() + "-" + page.MyUA.String() + "-" + page.Width.String()
	expires, err := legacy.AddLegacyYear(s.Now())
	if err != nil {
		return "", "", err
	}
	header := legacy.SIDCookie{Name: name, Value: sid, Expires: &expires}.Header()
	if err := nativeMemberLoginCookies([]string{header}); err != nil {
		return "", "", err
	}
	confirmed, err := s.SIDStore.StoreMemberLoginSID(ctx, page.Site.SiteID, userID, digest)
	if err != nil {
		return "", "", err
	}
	if !confirmed {
		return "", "", ErrNativeMemberLoginUnconfirmed
	}
	progress.SIDConfirmed = true
	if !session.SetString("check_userid", strconv.FormatInt(userID, 10)) {
		return "", "", auth.ErrNativeRegistrationPending
	}
	progress.SessionChanged = true
	return header, redirect, nil
}

var _ NativeRegistrationPageSource = NativeRegistrationPages{}
var _ NativeRegistrationCaptcha = NativeRegistrationCaptchaProvider{}
var _ NativeRegistrationMailer = NativeRegistrationSMTPMailer{}
