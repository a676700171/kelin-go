package httpapp

import (
	"context"
	"time"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativePasswordRecoverySMTPTransport interface {
	SendNativeRegistrationEmailWithAuthentication(context.Context, string, string, string, string, bool, legacy.NativeRegistrationSMTPAuthentication) (legacy.NativeRegistrationSMTPReceipt, error)
}

// Recovery and registration share the latest native transport, not the older
// fixed-port SendEmail string API. Recovery retains its own subject/body/HTML.
type NativePasswordRecoveryLatestSMTP struct {
	Transport      NativePasswordRecoverySMTPTransport
	Authentication legacy.NativeRegistrationSMTPAuthentication
}

var _ NativePasswordRecoveryMailer = NativePasswordRecoveryLatestSMTP{}
var _ NativePasswordRecoverySMTPTransport = legacy.SMTPMailer{}

func NewNativePasswordRecoveryLatestSMTP(settings *legacy.AppSettings, timeout time.Duration) (NativePasswordRecoveryLatestSMTP, error) {
	configured, err := NewNativeRegistrationSMTPMailer(settings, timeout)
	if err != nil {
		return NativePasswordRecoveryLatestSMTP{}, err
	}
	return NativePasswordRecoveryLatestSMTP{Transport: configured.Mailer, Authentication: configured.Authentication}, nil
}

func (s NativePasswordRecoveryLatestSMTP) SendNativePasswordRecoveryMail(ctx context.Context, mail NativePasswordRecoveryMail) (frontend.PasswordRecoveryMailState, error) {
	if ctx == nil || nativeMemberLoginMissing(s.Transport) {
		return frontend.PasswordRecoveryMailNotAttempted, ErrNativePasswordRecoveryDependencies
	}
	if err := ctx.Err(); err != nil {
		return frontend.PasswordRecoveryMailNotAttempted, err
	}
	receipt, err := s.Transport.SendNativeRegistrationEmailWithAuthentication(ctx, mail.Recipient, mail.SiteName, mail.Subject, mail.Body, mail.HTML, s.Authentication)
	switch receipt.State {
	case "ACCEPTED":
		return frontend.PasswordRecoveryMailSent, nil
	case "DISABLED", "FAILED":
		return frontend.PasswordRecoveryMailFailed, nil
	case "PARTIAL", "UNKNOWN":
		// The existing view has no partial-delivery state. Do not turn accepted
		// delivery to only some recipients into a promise of complete delivery.
		return frontend.PasswordRecoveryMailUnknown, nil
	default:
		return frontend.PasswordRecoveryMailUnknown, err
	}
}
