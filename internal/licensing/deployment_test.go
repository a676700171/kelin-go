package licensing

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSelfDeploymentSelectionRetainsSignedBinding(t *testing.T) {
	now := time.Unix(1793260800, 0)
	for _, version := range []string{"0", "1", "2", "3"} {
		t.Run(version, func(t *testing.T) {
			a := testAuthority(t)
			input := testIssue()
			input.Version, input.ExpiresAt = version, now.Add(time.Hour).Unix()
			claims, code, err := a.Issue(input, now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := a.ActiveDeployment("example.test", now); !errors.Is(err, ErrSelfUnknown) {
				t.Fatal("unactivated issuance selected a deployment", err)
			}
			if err := a.Activate(code, "example.test", 1000, now); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(a.path)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range []struct {
				host  string
				clock time.Time
				want  error
			}{{"EXAMPLE.test.", now, nil}, {"other.test", now, ErrSelfBinding},
				{"example.test", now.Add(-time.Second), ErrSelfExpired},
				{"example.test", now.Add(time.Hour - time.Second), nil},
				{"example.test", now.Add(time.Hour), ErrSelfExpired}} {
				got, err := a.ActiveDeployment(c.host, c.clock)
				if !errors.Is(err, c.want) || err == nil && (got.ID != claims.ID || got.SiteID != 1000 || got.Version != version) {
					t.Fatal("deployment binding/time changed", got, err)
				}
			}
			if _, err := a.Active("example.test", 2000, now); !errors.Is(err, ErrSelfBinding) {
				t.Fatal("deployment selection relaxed requested site authorization", err)
			}
			after, err := os.ReadFile(a.path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("deployment reads modified authority state", err)
			}
			if err := a.Revoke(claims.ID, now); err != nil {
				t.Fatal(err)
			}
			if _, err := a.ActiveDeployment("example.test", now); !errors.Is(err, ErrSelfRevoked) {
				t.Fatal("revoked grant selected a deployment", err)
			}
			if err := a.Deactivate(); err != nil {
				t.Fatal(err)
			}
			if _, err := a.ActiveDeployment("example.test", now); !errors.Is(err, ErrSelfUnknown) {
				t.Fatal("disabled deployment stayed valid", err)
			}
		})
	}
}

func TestSelfDeploymentRejectsTamperedActiveCode(t *testing.T) {
	a := testAuthority(t)
	now := time.Unix(1793260800, 0)
	_, code, err := a.Issue(testIssue(), now)
	if err != nil {
		t.Fatal(err)
	}
	a.state.ActiveCode = code[:len(code)-1] + "!"
	claims, err := a.ActiveDeployment("example.test", now)
	if !errors.Is(err, ErrSelfSignature) || claims.SiteID != 0 || claims.Version != "" {
		t.Fatal("tampered deployment produced usable claims", claims, err)
	}
}

func TestSelfHostDomainUsesOnlyHTTPHost(t *testing.T) {
	for _, c := range []struct{ host, want string }{
		{"EXAMPLE.test:8080", "EXAMPLE.test"}, {"example.test", "example.test"},
		{"[::1]:8080", "::1"}, {"[::1]", "::1"}, {"2001:db8::1", "2001:db8::1"},
		{"other.test:bad", "other.test"}, {"https://example.test/path", "https://example.test/path"},
	} {
		if got := HostDomain(c.host); got != c.want {
			t.Fatal("HTTP host parsing changed", c.host, got)
		}
	}
	if _, err := NormalizeDomain(HostDomain("https://example.test/path")); !errors.Is(err, ErrSelfInput) {
		t.Fatal("URL was accepted as a host")
	}
	if got := HostDomain("example.test:8080"); strings.Contains(got, ":") {
		t.Fatal("port retained")
	}
}
