package httpapp

import (
	"context"
	"errors"
	"net/smtp"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeRecoveryLatestSMTPFixture struct {
	state string
	err   error
	calls int
	mail  NativePasswordRecoveryMail
	auth  legacy.NativeRegistrationSMTPAuthentication
}

func (f *nativeRecoveryLatestSMTPFixture) SendNativeRegistrationEmailWithAuthentication(_ context.Context, to, site, subject, body string, html bool, authentication legacy.NativeRegistrationSMTPAuthentication) (legacy.NativeRegistrationSMTPReceipt, error) {
	f.calls++
	f.mail = NativePasswordRecoveryMail{Recipient: to, SiteName: site, Subject: subject, Body: body, HTML: html}
	f.auth = authentication
	return legacy.NativeRegistrationSMTPReceipt{State: f.state}, f.err
}

func TestNativePasswordRecoveryLatestSMTPPreservesOriginalMailPayload(t *testing.T) {
	for _, html := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain-reset", true: "html-continuation"}[html], func(t *testing.T) {
			transport := &nativeRecoveryLatestSMTPFixture{state: "ACCEPTED"}
			authCalls := 0
			auth := func(context.Context, *smtp.Client, string, string, string, string) error { authCalls++; return nil }
			adapter := NativePasswordRecoveryLatestSMTP{Transport: transport, Authentication: auth}
			mail := NativePasswordRecoveryMail{Recipient: "one@example.test;two@example.test", SiteName: "Selected site", Subject: "original private subject", Body: "original private body", HTML: html}
			state, err := adapter.SendNativePasswordRecoveryMail(context.Background(), mail)
			if err != nil || state != frontend.PasswordRecoveryMailSent || transport.calls != 1 || transport.mail != mail || transport.auth == nil {
				t.Fatal("recovery payload/HTML/authentication or receipt changed")
			}
			if err := transport.auth(context.Background(), nil, "", "", "", ""); err != nil || authCalls != 1 {
				t.Fatal("configured authentication not forwarded")
			}
		})
	}
}

func TestNativePasswordRecoveryLatestSMTPMapsActualReceiptWithoutRetry(t *testing.T) {
	for _, tc := range []struct {
		state string
		want  frontend.PasswordRecoveryMailState
	}{
		{"ACCEPTED", frontend.PasswordRecoveryMailSent}, {"DISABLED", frontend.PasswordRecoveryMailFailed},
		{"FAILED", frontend.PasswordRecoveryMailFailed}, {"PARTIAL", frontend.PasswordRecoveryMailUnknown},
		{"UNKNOWN", frontend.PasswordRecoveryMailUnknown}, {"", frontend.PasswordRecoveryMailUnknown},
	} {
		t.Run(tc.state, func(t *testing.T) {
			transport := &nativeRecoveryLatestSMTPFixture{state: tc.state, err: errors.New("private SMTP diagnostic")}
			state, err := (NativePasswordRecoveryLatestSMTP{Transport: transport}).SendNativePasswordRecoveryMail(context.Background(), NativePasswordRecoveryMail{})
			if state != tc.want || transport.calls != 1 || tc.state != "" && err != nil {
				t.Fatal("actual receipt confused with failure/retry")
			}
		})
	}
}

func TestNativePasswordRecoveryLatestSMTPRejectsBeforeTransport(t *testing.T) {
	transport := &nativeRecoveryLatestSMTPFixture{state: "ACCEPTED"}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, ctx := range []context.Context{nil, canceled} {
		state, err := (NativePasswordRecoveryLatestSMTP{Transport: transport}).SendNativePasswordRecoveryMail(ctx, NativePasswordRecoveryMail{})
		if err == nil || state != frontend.PasswordRecoveryMailNotAttempted || transport.calls != 0 {
			t.Fatal("invalid context reached transport")
		}
	}
	for _, mail := range []NativePasswordRecoveryLatestSMTP{{}, {Transport: (*nativeRecoveryLatestSMTPFixture)(nil)}} {
		state, err := mail.SendNativePasswordRecoveryMail(context.Background(), NativePasswordRecoveryMail{})
		if err == nil || state != frontend.PasswordRecoveryMailNotAttempted {
			t.Fatal("missing transport accepted")
		}
	}
}
