package httpapp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativePasswordRecoveryMail struct {
	Recipient, RecipientName, SiteName string
	Subject, Body                      string `json:"-"`
	HTML                               bool
}

type NativePasswordRecoveryMailer interface {
	SendNativePasswordRecoveryMail(context.Context, NativePasswordRecoveryMail) (frontend.PasswordRecoveryMailState, error)
}

// Reuse the existing real Go SMTP implementation; no renderer sends mail.
type NativePasswordRecoverySMTP struct{ Mailer legacy.SMTPMailer }

var _ NativePasswordRecoveryMailer = NativePasswordRecoverySMTP{}

func (s NativePasswordRecoverySMTP) SendNativePasswordRecoveryMail(ctx context.Context, mail NativePasswordRecoveryMail) (frontend.PasswordRecoveryMailState, error) {
	if ctx == nil {
		return frontend.PasswordRecoveryMailNotAttempted, ErrNativePasswordRecoveryDependencies
	}
	if err := ctx.Err(); err != nil {
		return frontend.PasswordRecoveryMailNotAttempted, err
	}
	result := s.Mailer.SendEmail(mail.Recipient, mail.RecipientName, mail.SiteName, mail.Subject, mail.Body, mail.HTML)
	if result == "Success" {
		return frontend.PasswordRecoveryMailSent, nil
	}
	if result == legacy.EmailClosed || strings.HasPrefix(result, "System.ArgumentException:") || strings.HasPrefix(result, "System.FormatException:") {
		return frontend.PasswordRecoveryMailFailed, nil
	}
	// The old string API does not distinguish failure before DATA from loss of
	// its final acknowledgement. Do not falsely report safe retry or rollback.
	return frontend.PasswordRecoveryMailUnknown, nil
}

func nativeRecoveryMail(r *http.Request, page NativePasswordRecoveryPage, email, name, token, password string) (NativePasswordRecoveryMail, error) {
	if r == nil || r.URL == nil || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return NativePasswordRecoveryMail{}, ErrNativePasswordRecoveryDependencies
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	root := scheme + "://" + r.Host + "/"
	u, err := url.Parse(root)
	if err != nil || u.Host != r.Host || u.User != nil || u.Hostname() == "" {
		return NativePasswordRecoveryMail{}, ErrNativePasswordRecoveryDependencies
	}
	mail := NativePasswordRecoveryMail{Recipient: email, RecipientName: name, SiteName: page.Context.SiteName}
	if password != "" {
		mail.Subject = "\u60a8\u7684\u5bc6\u7801\u5df2\u91cd\u7f6e\u4e3a\uff1a" + password
		mail.Body = "\u7f51\u7ad9\uff1a" + page.Context.SiteName + "\n\u7f51\u5740:" + root + "\n\u8bf7\u59a5\u5584\u4fdd\u7ba1\u597d\u60a8\u7684\u5e10\u53f7\uff01"
		return mail, nil
	}
	if len(legacy.TextFromString(token)) != 16 {
		return NativePasswordRecoveryMail{}, errors.New("native recovery mail token length invalid")
	}
	link := scheme + "://" + r.Host + frontend.PasswordRecoveryPath + "?" + url.Values{
		"action": {"show"}, "siteid": {strconv.FormatInt(page.SiteID, 10)}, "sid": {"-0-0-0-0-0"}, "toemail": {email}, "rank": {token},
	}.Encode()
	mail.HTML = true
	mail.Subject = "\u53d6\u56de\u5bc6\u7801\u64cd\u4f5c\uff01(" + r.Host + ")"
	mail.Body = "\u70b9\u51fb\u4ee5\u4e0b\u94fe\u63a5\u5730\u5740\u5b8c\u6210\u64cd\u4f5c\uff0c\u5982\u679c\u65e0\u6cd5\u70b9\u51fb\uff0c\u8bf7\u590d\u5236\u5230\u6d4f\u89c8\u5668\u5730\u5740\u680f\u8bbf\u95ee\uff01\n\n<a href=\"" + html.EscapeString(link) + "\">" + html.EscapeString(link) + "</a>\n"
	return mail, nil
}
