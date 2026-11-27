package legacy

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"
)

var ErrNativeRegistrationSMTP = errors.New("native registration SMTP dependency unavailable")

type NativeRegistrationSMTPReceipt struct {
	State                              string
	EnvelopeAccepted, EnvelopeRejected int
}
type NativeRegistrationSMTPAuthentication func(context.Context, *smtp.Client, string, string, string, string) error

func nativeRegistrationSMTPAddress(raw string) (host, port string, useTLS bool, err error) {
	host, port = raw, "25"
	if strings.IndexByte(raw, ':') > 0 {
		parts := strings.Split(raw, ":")
		host, port = parts[0], parts[1]
	}
	// Latest EnableSsl is selected from the original port string BEFORE its
	// integer assignment, not inferred from a brand or implicit-TLS convention.
	switch port {
	case "465", "587", "994", "454", "993", "995":
		useTLS = true
	}
	value, e := ParseCLRInt64ZhCN(TextFromString(port))
	if e != nil || value <= 0 || value > 65535 || host == "" {
		return "", "", false, ErrNativeRegistrationSMTP
	}
	return host, strconv.FormatInt(value, 10), useTLS, nil
}

func nativeRegistrationSMTPRecipients(value string) ([]*mail.Address, error) {
	var recipients []*mail.Address
	for _, part := range strings.Split(value, ";") {
		if len(TextFromString(part).Trim()) == 0 {
			continue
		}
		addresses, err := mail.ParseAddressList(part)
		if err != nil {
			return nil, err
		}
		recipients = append(recipients, addresses...)
	}
	if len(recipients) == 0 {
		return nil, ErrNativeRegistrationSMTP
	}
	return recipients, nil
}

func nativeRegistrationSMTPMessage(from *mail.Address, to []*mail.Address, title, content string, isHTML bool, now time.Time) string {
	message := legacyMailMessage(from, to[0], title, content, isHTML, now)
	var headers []string
	for _, recipient := range to {
		headers = append(headers, legacyAddressHeader(recipient))
	}
	return strings.Replace(message, "\r\nTo: "+legacyAddressHeader(to[0])+"\r\n", "\r\nTo: "+strings.Join(headers, ", ")+"\r\n", 1)
}

type nativeRegistrationPlainAuth struct{ username, password string }

func (a nativeRegistrationPlainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}
func (a nativeRegistrationPlainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, ErrNativeRegistrationSMTP
	}
	return nil, nil
}

// Latest SendEmail: explicit host:port, selected STARTTLS ports, semicolon
// recipients and raw NetworkCredential values. Reuse the existing Go MIME and
// LOGIN primitives, not the older fixed-25/gmail/single-recipient send method.
func (m SMTPMailer) SendNativeRegistrationEmail(ctx context.Context, toEmail, siteName, title, content string, isHTML bool) (out NativeRegistrationSMTPReceipt, err error) {
	return m.SendNativeRegistrationEmailWithAuthentication(ctx, toEmail, siteName, title, content, isHTML, nil)
}
func (m SMTPMailer) SendNativeRegistrationEmailWithAuthentication(ctx context.Context, toEmail, siteName, title, content string, isHTML bool, authentication NativeRegistrationSMTPAuthentication) (out NativeRegistrationSMTPReceipt, err error) {
	if m.Address == "" {
		return NativeRegistrationSMTPReceipt{State: "DISABLED"}, nil
	}
	if ctx == nil || m.Timeout <= 0 {
		return out, ErrNativeRegistrationSMTP
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out.State = "FAILED"
	host, port, useTLS, err := nativeRegistrationSMTPAddress(m.Address)
	if err != nil {
		return out, err
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return out, err
	}
	from.Name = siteName
	to, err := nativeRegistrationSMTPRecipients(toEmail)
	if err != nil {
		return out, err
	}
	title = TextFromString(title).Trim().String()
	content = TextFromString(content).Trim().String()
	if strings.ContainsAny(title, "\r\n") {
		return out, ErrNativeRegistrationSMTP
	}
	var conn net.Conn
	if m.dial != nil {
		conn, err = m.dial("tcp", net.JoinHostPort(host, port), m.Timeout)
	} else {
		dialer := net.Dialer{Timeout: m.Timeout}
		conn, err = dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	}
	if err != nil {
		return out, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline := time.Now().Add(m.Timeout)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return out, err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return out, err
	}
	defer client.Close()
	local, err := os.Hostname()
	if err != nil {
		return out, err
	}
	if err := client.Hello(local); err != nil {
		return out, err
	}
	if useTLS {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return out, err
		}
	}
	if supported, mechanisms := client.Extension("AUTH"); supported {
		if authentication != nil {
			if err := authentication(ctx, client, host, mechanisms, m.UID, m.Password); err != nil {
				return out, err
			}
		} else {
			advertised := map[string]bool{}
			for _, mechanism := range strings.Fields(mechanisms) {
				advertised[strings.ToUpper(mechanism)] = true
			}
			var authentication smtp.Auth
			switch {
			case advertised["LOGIN"]:
				authentication = loginAuth{username: m.UID, password: m.Password}
			case advertised["PLAIN"]:
				authentication = nativeRegistrationPlainAuth{username: m.UID, password: m.Password}
			default:
				return out, ErrNativeRegistrationSMTP
			}
			if err := client.Auth(authentication); err != nil {
				return out, err
			}
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return out, err
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient.Address); err != nil {
			var rejection *textproto.Error
			if errors.As(err, &rejection) && rejection.Code >= 400 && rejection.Code <= 599 {
				out.EnvelopeRejected++
				continue
			}
			return out, err
		}
		out.EnvelopeAccepted++
	}
	if out.EnvelopeAccepted == 0 {
		return out, ErrNativeRegistrationSMTP
	}
	w, err := client.Data()
	if err != nil {
		return out, err
	}
	out.State = "UNKNOWN"
	now := time.Now
	if m.now != nil {
		now = m.now
	}
	message := nativeRegistrationSMTPMessage(from, to, title, content, isHTML, now())
	if _, err := io.WriteString(w, message); err != nil {
		return out, err
	}
	if err := w.Close(); err != nil {
		var rejection *textproto.Error
		if errors.As(err, &rejection) && rejection.Code >= 400 && rejection.Code <= 599 {
			out.State = "FAILED"
		}
		return out, err
	}
	out.State = "ACCEPTED"
	if out.EnvelopeRejected != 0 {
		out.State = "PARTIAL"
	}
	return out, nil
}
