package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceClassSiteTestSteps() WAPReferenceClassSiteSteps {
	return WAPReferenceClassSiteSteps{Lower: legacy.CLRLowerZhCN, IsNumeric: legacy.CLRIsNumericZhCN,
		IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
}

func TestReferenceClassToSiteLiteralHostAndPortOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		host, want   string
		lower, query int
	}{
		{"LOCALHOST", "1000", 1, 0}, {"127.0.0.1", "1000", 2, 0}, {"127.0.0.1:8080", "42", 2, 1}, {"localhost:8080", "42", 2, 1}, {"example.invalid", "42", 2, 1},
	} {
		p := referenceClassSiteTestSteps()
		lower, query := 0, 0
		p.Lower = func(v legacy.Text) (legacy.Text, error) { lower++; return legacy.CLRLowerZhCN(v) }
		p.ClassSite = func(id int64) (legacy.Text, error) {
			query++
			if id != -875 {
				t.Fatal(id)
			}
			return x("42"), nil
		}
		got, err := GetWAPReferenceClassToSiteID(-875, x(tc.host), p)
		if err != nil || got.String() != tc.want || lower != tc.lower || query != tc.query {
			t.Fatal(tc, got, err, lower, query)
		}
	}
}

func TestReferenceClassToSiteDomainAndUsernameBranches(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		path, user, want string
		fallback         bool
	}{
		{"/x?siteid=1000", "9", "1000", false},
		{"/x?siteid=1000&other=1", "9", "0", false},
		{"/x?other=7&siteid=1000", "9", "0", false},
		{"siteid=1000", "9", "9", true},
		{"", "001000", "001000", true},
		{"/x", "invalid", "0", true},
	} {
		p := referenceClassSiteTestSteps()
		queries := []string{}
		p.DomainPath = func(v legacy.Text) (legacy.Text, error) {
			queries = append(queries, "domain")
			if v.String() != "Owner.test:8080" {
				t.Fatal(v)
			}
			return x(tc.path), nil
		}
		p.UsernameSite = func(v legacy.Text) (legacy.Text, error) {
			queries = append(queries, "user")
			if v.String() != "Owner" {
				t.Fatal("host was normalized", v)
			}
			return x(tc.user), nil
		}
		got, err := GetWAPReferenceClassToSiteID(0, x("Owner.test:8080"), p)
		want := 1
		if tc.fallback {
			want = 2
		}
		if err != nil || got.String() != tc.want || len(queries) != want || queries[0] != "domain" {
			t.Fatal(tc, got, err, queries)
		}
	}
}

func TestReferenceClassToSiteErrorsNeverBecomeSiteZero(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("source dependency failed")
	for _, branch := range []string{"lower", "class", "domain", "index", "username", "numeric"} {
		p := referenceClassSiteTestSteps()
		p.DomainPath = func(legacy.Text) (legacy.Text, error) { return x("/x?siteid=1000"), nil }
		p.UsernameSite = func(legacy.Text) (legacy.Text, error) { return x("1000"), nil }
		class := int64(0)
		switch branch {
		case "lower":
			p.Lower = func(legacy.Text) (legacy.Text, error) { return nil, stop }
		case "class":
			class = 875
			p.ClassSite = func(int64) (legacy.Text, error) { return nil, stop }
		case "domain":
			p.DomainPath = func(legacy.Text) (legacy.Text, error) { return nil, stop }
		case "index":
			p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, stop }
		case "username":
			p.DomainPath = func(legacy.Text) (legacy.Text, error) { return x(""), nil }
			p.UsernameSite = func(legacy.Text) (legacy.Text, error) { return nil, stop }
		case "numeric":
			p.IsNumeric = func(legacy.Text) (bool, error) { return false, stop }
		}
		if got, err := GetWAPReferenceClassToSiteID(class, x("host.test"), p); err != stop || got != nil {
			t.Fatal(branch, got, err)
		}
	}
	if _, err := GetWAPReferenceClassToSiteID(0, nil, WAPReferenceClassSiteSteps{}); err != legacy.ErrCLRNullString {
		t.Fatal(err)
	}
	if _, err := GetWAPReferenceClassToSiteID(875, x("host.test"), referenceClassSiteTestSteps()); !errors.Is(err, ErrWAPReferenceClassSitePending) {
		t.Fatal(err)
	}
}
