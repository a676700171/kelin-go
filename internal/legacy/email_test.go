package legacy

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

type emailOracleCase struct {
	Name, Address, UID, From, To, Result string
	Transcript, Data                     string
}

func TestSendEmailAgainstOriginalOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_send_email.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []emailOracleCase `json:"cases"`
	}
	if err = json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 7 {
		t.Fatalf("oracle cases=%d", len(oracle.Cases))
	}
	for _, c := range oracle.Cases {
		if c.Name == "success-local" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			got := (SMTPMailer{Address: c.Address, UID: c.UID, From: c.From}).SendEmail(
				c.To, "测试昵称", "测试站", "恭喜您注册会员成功！", "测试内容\n", false)
			if got != c.Result {
				t.Fatalf("got=%q want=%q", got, c.Result)
			}
		})
	}
}

func TestSendEmailSuccessWireAgainstOriginalOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_send_email.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []emailOracleCase `json:"cases"`
	}
	if err = json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	var want emailOracleCase
	for _, c := range oracle.Cases {
		if c.Name == "success-local" {
			want = c
		}
	}
	if want.Name == "" {
		t.Fatal("success-local oracle missing")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	transcript, message, serverErr := serveSMTPOnce(listener)
	mailer := SMTPMailer{Address: want.Address, UID: want.UID, Password: "smtp-pass", From: want.From,
		now: func() time.Time { return time.Date(2026, 10, 29, 13, 38, 2, 0, time.FixedZone("CST", 8*60*60)) },
		dial: func(_, _ string, timeout time.Duration) (net.Conn, error) {
			return net.DialTimeout("tcp", listener.Addr().String(), timeout)
		}}
	if got := mailer.SendEmail(want.To, "测试昵称", "测试站", "恭喜您注册会员成功！", "测试内容\n", false); got != want.Result {
		t.Fatalf("result=%q want=%q", got, want.Result)
	}
	if err = <-serverErr; err != nil {
		t.Fatal(err)
	}
	gotTranscript := regexp.MustCompile(`^EHLO [^\r\n]+`).ReplaceAllString((<-transcript), "EHLO <host>")
	gotMessage := regexp.MustCompile(`(?m)^Date: [^\r\n]+`).ReplaceAllString((<-message), "Date: <dynamic>")
	if gotTranscript != want.Transcript {
		t.Fatalf("transcript=%q want=%q", gotTranscript, want.Transcript)
	}
	if gotMessage != want.Data {
		t.Fatalf("message=%q want=%q", gotMessage, want.Data)
	}
}

func serveSMTPOnce(listener net.Listener) (<-chan string, <-chan string, <-chan error) {
	transcript := make(chan string, 1)
	message := make(chan string, 1)
	errs := make(chan error, 1)
	go func() {
		var commands, data strings.Builder
		conn, err := listener.Accept()
		if err != nil {
			errs <- err
			return
		}
		defer conn.Close()
		reader, writer := bufio.NewReader(conn), bufio.NewWriter(conn)
		write := func(line string) error {
			if _, err := writer.WriteString(line + "\r\n"); err != nil {
				return err
			}
			return writer.Flush()
		}
		read := func() (string, error) {
			line, err := reader.ReadString('\n')
			if err != nil {
				return "", err
			}
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			commands.WriteString(line + "\r\n")
			return line, nil
		}
		if err = write("220 localhost ready"); err == nil {
			_, err = read()
		}
		if err == nil {
			err = write("250-localhost")
		}
		if err == nil {
			err = write("250-AUTH LOGIN PLAIN")
		}
		if err == nil {
			err = write("250 OK")
		}
		if err == nil {
			_, err = read()
		}
		if err == nil {
			err = write("334 UGFzc3dvcmQ6")
		}
		if err == nil {
			_, err = read()
		}
		if err == nil {
			err = write("235 authenticated")
		}
		for i := 0; err == nil && i < 2; i++ {
			_, err = read()
			if err == nil {
				err = write("250 OK")
			}
		}
		if err == nil {
			_, err = read()
		}
		if err == nil {
			err = write("354 end with dot")
		}
		for err == nil {
			line, readErr := reader.ReadString('\n')
			if readErr != nil {
				err = readErr
				break
			}
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			if line == "." {
				break
			}
			data.WriteString(line + "\r\n")
		}
		if err == nil {
			err = write("250 queued")
		}
		if err != nil {
			errs <- fmt.Errorf("SMTP capture: %w", err)
			return
		}
		transcript <- commands.String()
		message <- data.String()
		errs <- nil
	}()
	return transcript, message, errs
}
