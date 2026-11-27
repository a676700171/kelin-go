package legacy

import (
	"context"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestNativeRegistrationSMTPUsesLatestExplicitPortAndTLSSelection(t *testing.T) {
	for _, item := range []struct {
		raw, port string
		tls       bool
	}{{"smtp.test", "25", false}, {"smtp.test:465", "465", true}, {"smtp.test:587", "587", true}, {"smtp.test:994", "994", true}, {"smtp.test:454", "454", true}, {"smtp.test:993", "993", true}, {"smtp.test:995", "995", true}, {"smtp.test:2525", "2525", false}, {"smtp.test: 587 ", "587", false}} {
		host, port, tls, err := nativeRegistrationSMTPAddress(item.raw)
		if err != nil || host != "smtp.test" || port != item.port || tls != item.tls {
			t.Fatal(item, host, port, tls, err)
		}
	}
}
func TestNativeRegistrationSMTPRecipientsFollowSemicolonAndCommaCollection(t *testing.T) {
	to, err := nativeRegistrationSMTPRecipients("a@b; ; c@d, e@f;")
	if err != nil || len(to) != 3 || to[0].Address != "a@b" || to[2].Address != "e@f" {
		t.Fatal(to, err)
	}
}
func TestNativeRegistrationSMTPMIMEReusesExistingUTF8BodyWithAllRecipients(t *testing.T) {
	to, err := nativeRegistrationSMTPRecipients("a@b;c@d")
	if err != nil {
		t.Fatal(err)
	}
	message := nativeRegistrationSMTPMessage(&mail.Address{Address: "from@test", Name: "fixture"}, to, "subject", "private body", true, time.Unix(0, 0))
	if !strings.Contains(message, "\r\nTo: a@b, c@d\r\n") || !strings.Contains(message, "charset=utf-8") || strings.Contains(message, "private body") {
		t.Fatal(message)
	}
}
func TestNativeRegistrationSMTPDisabledDoesNotDial(t *testing.T) {
	mailer := SMTPMailer{dial: func(string, string, time.Duration) (net.Conn, error) {
		t.Fatal("disabled SMTP dialed")
		return nil, nil
	}}
	out, err := mailer.SendNativeRegistrationEmail(context.Background(), "a@b", "fixture", "subject", "body", true)
	if err != nil || out.State != "DISABLED" {
		t.Fatal(out, err)
	}
}
func TestNativeRegistrationSMTPInvalidAddressOrSubjectFailsBeforeDial(t *testing.T) {
	for _, item := range []struct{ from, to, subject string }{{"invalid", "a@b", "subject"}, {"from@test", "invalid", "subject"}, {"from@test", "a@b", "subject\r\ninjected"}} {
		mailer := SMTPMailer{Address: "smtp.test:587", From: item.from, Timeout: time.Second, dial: func(string, string, time.Duration) (net.Conn, error) {
			t.Fatal("invalid SMTP input dialed")
			return nil, nil
		}}
		out, err := mailer.SendNativeRegistrationEmail(context.Background(), item.to, "fixture", item.subject, "body", true)
		if err == nil || out.State != "FAILED" {
			t.Fatal(item, out, err)
		}
	}
}
