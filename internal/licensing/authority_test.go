package licensing

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testIssue() IssueInput {
	return IssueInput{Domain: "EXAMPLE.test.", SiteID: 1000, Version: "3", Features: []string{"admin_pc", "website", "WEBSITE"}, Note: "test", RequestID: strings.Repeat("a", 32)}
}

func testAuthority(t *testing.T) *Authority {
	t.Helper()
	a, err := OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSelfAuthorityLifecycleAndReceiver(t *testing.T) {
	a := testAuthority(t)
	now := time.Unix(1793260800, 0)
	input := testIssue()
	input.ExpiresAt = now.Add(time.Hour).Unix()
	claims, code, err := a.Issue(input, now)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Domain != "example.test" || len(claims.Features) != 2 || !claims.HasFeature("website") || claims.HasFeature("unknown") {
		t.Fatal("claims not normalized")
	}
	_, duplicate, err := a.Issue(input, now.Add(time.Minute))
	if err != nil || duplicate != code {
		t.Fatal("repeated form did not reuse saved issuance")
	}
	input.Note = "changed"
	if _, _, err := a.Issue(input, now); !errors.Is(err, ErrSelfReplay) {
		t.Fatal("modified form replay accepted")
	}
	for _, c := range []struct {
		domain string
		site   int64
		clock  time.Time
		want   error
	}{
		{"example.test", 1000, now, nil},
		{"EXAMPLE.test.", 1000, now, nil},
		{"other.test", 1000, now, ErrSelfBinding},
		{"example.test", 1, now, ErrSelfBinding},
		{"example.test", 1000, now.Add(-time.Second), ErrSelfExpired},
		{"example.test", 1000, now.Add(time.Hour - time.Second), nil},
		{"example.test", 1000, now.Add(time.Hour), ErrSelfExpired},
	} {
		if _, err := a.Check(code, c.domain, c.site, c.clock); !errors.Is(err, c.want) {
			t.Fatalf("check: %v, want %v", err, c.want)
		}
	}
	if err := a.Activate(code, "example.test", 1000, now); err != nil {
		t.Fatal(err)
	}
	keyID, public, canIssue := a.KeyInfo()
	if !canIssue {
		t.Fatal("issuer disabled")
	}
	restarted, err := OpenAuthority(a.path, public, true)
	if err != nil {
		t.Fatal(err)
	}
	newID, newPublic, _ := restarted.KeyInfo()
	if newID != keyID || newPublic != public {
		t.Fatal("restart replaced signing key")
	}
	if got, err := restarted.Active("example.test", 1000, now); err != nil || got.ID != claims.ID {
		t.Fatal("active code did not persist")
	}
	receiverPath := filepath.Join(t.TempDir(), "receiver.json")
	receiver, err := OpenAuthority(receiverPath, public, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := receiver.Issue(testIssue(), now); !errors.Is(err, ErrReadOnly) {
		t.Fatal("receiver can sign")
	}
	if err := receiver.Activate(code, "example.test", 1000, now); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(receiverPath)
	if err != nil || strings.Contains(string(saved), "private_seed") {
		t.Fatal("receiver stored issuer secret")
	}
	receiver, err = OpenAuthority(receiverPath, public, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := receiver.Active("example.test", 1000, now); err != nil {
		t.Fatal(err)
	}
	if err := restarted.Revoke(claims.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.Active("example.test", 1000, now); !errors.Is(err, ErrSelfRevoked) {
		t.Fatal("revoked active code stayed valid")
	}
	if err := restarted.Activate(code, "example.test", 1000, now); !errors.Is(err, ErrSelfRevoked) {
		t.Fatal("revoked code reactivated")
	}
	restarted, err = OpenAuthority(a.path, public, true)
	if err != nil {
		t.Fatal(err)
	}
	views, total := restarted.Records(now, 0, 30)
	if total != 1 || views[0].Status != "已撤销" {
		t.Fatal("revocation did not persist")
	}
	// Offline receivers cannot learn the issuer's later revocation.
	if _, err := receiver.Check(code, "example.test", 1000, now); err != nil {
		t.Fatal("offline revocation behavior misrepresented")
	}
	if err := receiver.Deactivate(); err != nil {
		t.Fatal(err)
	}
	if _, err := receiver.Active("example.test", 1000, now); !errors.Is(err, ErrSelfUnknown) {
		t.Fatal("deactivation failed")
	}
}

func TestSelfTamperingWrongTrustAndPermanent(t *testing.T) {
	a := testAuthority(t)
	now := time.Unix(1793260800, 0)
	_, code, err := a.Issue(testIssue(), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Check(code, "example.test", 1000, now.AddDate(30, 0, 0)); err != nil {
		t.Fatal("permanent code expired")
	}
	parts := strings.Split(strings.TrimPrefix(code, SelfPrefix), ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[0])
	modified := strings.Replace(string(payload), "example.test", "evil.test", 1)
	tampered := SelfPrefix + base64.RawURLEncoding.EncodeToString([]byte(modified)) + "." + parts[1]
	if _, err := a.Check(tampered, "evil.test", 1000, now); !errors.Is(err, ErrSelfSignature) {
		t.Fatal("tampered claims accepted")
	}
	other := testAuthority(t)
	_, wrongPublic, _ := other.KeyInfo()
	if _, err := OpenAuthority(a.path, wrongPublic, true); !errors.Is(err, ErrSelfSignature) {
		t.Fatal("wrong trust replaced issuer")
	}
	if _, err := other.Check(code, "example.test", 1000, now); !errors.Is(err, ErrSelfSignature) {
		t.Fatal("foreign issuer accepted")
	}
	if _, err := OpenAuthority(filepath.Join(t.TempDir(), "missing.json"), wrongPublic, true); err == nil {
		t.Fatal("missing private key replaced pinned trust")
	}
	legacyStore, _ := Open("", "")
	if err := legacyStore.Replace("example.test", code); !errors.Is(err, ErrInvalid) {
		t.Fatal("self code accepted as vendor license")
	}
}

func TestSelfInputAndWriteFailure(t *testing.T) {
	now := time.Unix(1793260800, 0)
	for _, modify := range []func(*IssueInput){
		func(i *IssueInput) { i.Version = "0|1" },
		func(i *IssueInput) { i.Domain = "https://example.test" },
		func(i *IssueInput) { i.Domain = "*.example.test" },
		func(i *IssueInput) { i.SiteID = 0 },
		func(i *IssueInput) { i.ExpiresAt = now.Unix() },
		func(i *IssueInput) { i.Features = []string{"<script>"} },
		func(i *IssueInput) { i.RequestID = "invalid" },
	} {
		input := testIssue()
		modify(&input)
		if _, err := normalizeIssue(input, now); !errors.Is(err, ErrSelfInput) {
			t.Fatal("invalid fields accepted")
		}
	}
	for _, domain := range []string{"localhost", "127.0.0.1", "::1", "测试.example"} {
		if _, err := NormalizeDomain(domain); err != nil {
			t.Fatal(domain, err)
		}
	}
	a := testAuthority(t)
	path := a.path
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a.path = filepath.Join(t.TempDir(), "missing", "self.json")
	if _, _, err := a.Issue(testIssue(), now); err == nil {
		t.Fatal("failed write returned success")
	}
	if _, total := a.Records(now, 0, 30); total != 0 {
		t.Fatal("failed write published record")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("failed write changed saved state")
	}
	a.path = path
	_, code, err := a.Issue(testIssue(), now)
	if err != nil {
		t.Fatal(err)
	}
	a.path = filepath.Join(t.TempDir(), "missing", "self.json")
	if err := a.Activate(code, "example.test", 1000, now); err == nil {
		t.Fatal("failed activation write accepted")
	}
	if _, err := a.Active("example.test", 1000, now); !errors.Is(err, ErrSelfUnknown) {
		t.Fatal("failed activation published state")
	}
	a.path = path
	a.state.Records[0].RequestID = "broken"
	data, _ := json.Marshal(a.state)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenAuthority(path, "", true); err == nil {
		t.Fatal("corrupt persistent record accepted")
	}
}
