package legacy

import (
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"
)

const EmailClosed = "邮件发送功能已关闭！(Mail function has been closed)"

type SMTPMailer struct {
	Address, UID, Password, From string
	Timeout                      time.Duration
	dial                         func(string, string, time.Duration) (net.Conn, error)
	now                          func() time.Time
}

func (m SMTPMailer) SendEmail(toEmail, toEmailName, siteName, title, content string, isHTML bool) string {
	if m.Address == "" {
		return EmailClosed
	}
	from, result := legacyMailAddress(m.From, siteName)
	if result != "" {
		return result
	}
	to, result := legacyMailAddress(toEmail, toEmailName)
	if result != "" {
		return result
	}
	if err := m.send(from, to, strings.TrimSpace(title), strings.TrimSpace(content), isHTML); err != nil {
		return legacySMTPError(err)
	}
	return "Success"
}

func legacyMailAddress(address, name string) (*mail.Address, string) {
	if address == "" {
		return nil, "System.ArgumentException: 参数“address”不能是空字符串。\r"
	}
	parsed, err := mail.ParseAddress(address)
	if err != nil || parsed.Address != address || !strings.Contains(parsed.Address, "@") {
		return nil, "System.FormatException: 指定字符串与电子邮件地址所要求的形式不符。\r"
	}
	return &mail.Address{Name: name, Address: address}, ""
}

func (m SMTPMailer) send(from, to *mail.Address, subject, body string, isHTML bool) error {
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = 100 * time.Second
	}
	dial := m.dial
	if dial == nil {
		dial = net.DialTimeout
	}
	conn, err := dial("tcp", net.JoinHostPort(m.Address, "25"), timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	client, err := smtp.NewClient(conn, m.Address)
	if err != nil {
		return err
	}
	defer client.Close()
	localName, err := os.Hostname()
	if err != nil {
		return err
	}
	if err = client.Hello(localName); err != nil {
		return err
	}
	if strings.Contains(strings.ToLower(m.Address), "gmail") {
		if err = client.StartTLS(&tls.Config{ServerName: m.Address, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if ok, _ := client.Extension("AUTH"); ok {
		if err = client.Auth(loginAuth{username: strings.TrimSpace(m.UID), password: strings.TrimSpace(m.Password)}); err != nil {
			return err
		}
	}
	if err = client.Mail(from.Address); err != nil {
		return err
	}
	if err = client.Rcpt(to.Address); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	now := time.Now
	if m.now != nil {
		now = m.now
	}
	message := legacyMailMessage(from, to, subject, body, isHTML, now())
	if _, err = io.WriteString(w, message); err != nil {
		_ = w.Close()
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return nil
}

type loginAuth struct{ username, password string }

func (a loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "login", []byte(a.username), nil
}

func (a loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return []byte(a.password), nil
	}
	return nil, nil
}

func legacyMailMessage(from, to *mail.Address, subject, body string, isHTML bool, now time.Time) string {
	mediaType := "text/plain"
	if isHTML {
		mediaType = "text/html"
	}
	encodedBody := wrapBase64(base64.StdEncoding.EncodeToString([]byte(body)), 76)
	return "MIME-Version: 1.0\r\nFrom: " + legacyAddressHeader(from) + "\r\nTo: " + legacyAddressHeader(to) +
		"\r\nDate: " + now.Format("02 Jan 2006 15:04:05 -0700") + "\r\nSubject: " + legacySubject(subject) +
		"\r\nContent-Type: " + mediaType + "; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" + encodedBody + "\r\n\r\n"
}

func legacyAddressHeader(address *mail.Address) string {
	if address.Name == "" {
		return address.Address
	}
	return "=?utf-8?Q?" + qEncode([]byte(address.Name)) + "?= <" + address.Address + ">"
}

func legacySubject(subject string) string {
	for _, r := range subject {
		if r > 127 {
			return "=?utf-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="
		}
	}
	return subject
}

func qEncode(value []byte) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range value {
		if c == ' ' {
			b.WriteByte('_')
		} else if c >= 33 && c <= 126 && c != '=' && c != '?' && c != '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('=')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

func wrapBase64(value string, width int) string {
	if width <= 0 || len(value) <= width {
		return value
	}
	var b strings.Builder
	for len(value) > width {
		b.WriteString(value[:width])
		b.WriteString("\r\n")
		value = value[width:]
	}
	b.WriteString(value)
	return b.String()
}

func legacySMTPError(err error) string {
	line := strings.Split(err.Error(), "\n")[0]
	line = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(line)
	return fmt.Sprintf("System.Net.Mail.SmtpException: %s\r", line)
}
