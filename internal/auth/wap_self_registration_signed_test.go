package auth

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

type signedWAPRegistrationFixture struct {
	authority  *licensing.Authority
	deployment *WAPSelfDeployment
	state      *WAPLoadBodyState
	steps      WAPSelfAuthorizationSteps
	claims     licensing.SelfClaims
	host       string
	clock      time.Time
}

func newSignedWAPRegistrationFixture(t *testing.T, features []string) *signedWAPRegistrationFixture {
	t.Helper()
	text := legacy.TextFromString
	f := &signedWAPRegistrationFixture{
		host:  "signed.site.test:8080",
		clock: time.Date(2026, 11, 1, 10, 0, 0, 0, legacy.Shanghai()),
	}
	var err error
	f.authority, err = licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	var code string
	f.claims, code, err = f.authority.Issue(licensing.IssueInput{
		Domain: "signed.site.test", SiteID: 1000, Version: "3", Features: features,
		ExpiresAt: f.clock.Add(time.Hour).Unix(), RequestID: strings.Repeat("b", 32),
	}, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.authority.Activate(code, "signed.site.test", 1000, f.clock); err != nil {
		t.Fatal(err)
	}
	f.deployment, err = ReadWAPSelfDeployment(f.authority, f.host, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	site := NewWAPUserModel()
	site.SiteName = text("site")
	column := NewWAPClassModel()
	column.Name, column.ParentID = text("column"), 19
	f.state = &WAPLoadBodyState{
		SIDReadState: &SIDReadState{SiteID: text("1000"), Lang: text("0")},
		Site:         site, Class: column,
	}
	f.steps = WAPSelfAuthorizationSteps{
		Request: func() (*WAPLoadInputRequest, error) {
			return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
				return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
					if name.String() != "HTTP_HOST" {
						t.Fatal("authorization read an unrelated request field", name)
					}
					return text(f.host), nil
				}}, nil
			}}, nil
		},
		Clock:          func() (time.Time, error) { return f.clock, nil },
		Model:          WAPUserModelAccessors(),
		OfficialDomain: "self.example.test",
	}
	if err := ApplyWAPSelfAuthorization(f.state, f.deployment, f.steps); err != nil || !f.state.SelfAuthorization.Active || !reflect.DeepEqual(f.state.SelfAuthorization.Claims, f.claims) {
		t.Fatal("signed authority did not reach verified base claims", err, f.state.SelfAuthorization)
	}
	return f
}

type signedWAPRegistrationTips struct {
	registrations int
	messages      []legacy.Text
	backs         []legacy.Text
	stop          error
}

func signedWAPRegistrationGate(t *testing.T, s *WAPLoadBodyState) (WAPCheckFunctionSteps, *signedWAPRegistrationTips) {
	t.Helper()
	observed := &signedWAPRegistrationTips{stop: errors.New("Response.End")}
	return WAPCheckFunctionSteps{
		Function: func() (legacy.Text, error) { t.Fatal("retired vendor function reader was called"); return nil, nil },
		// These ASCII-only tests isolate IndexOf; original CLR culture has its
		// own frozen vectors, rather than a claimed ordinal culture fallback.
		IndexOf: func(source, value legacy.Text) (int, error) {
			return strings.Index(source.String(), value.String()), nil
		},
		Registration: func() (legacy.Text, error) {
			observed.registrations++
			return ReadWAPSelfRegistration(s)
		},
		GetLang: func(message legacy.Text) (legacy.Text, error) { return GetWAPLang(message, s.Lang) },
		ShowTip: func(message, back legacy.Text) error {
			observed.messages = append(observed.messages, message)
			observed.backs = append(observed.backs, back)
			return observed.stop
		},
		TrialMessage: legacy.TextFromString("self-trial-tip"),
	}, observed
}

func TestWAPSelfRegistrationSignedClaimsPreserveOriginalPageBranches(t *testing.T) {
	for _, test := range []struct {
		name         string
		features     []string
		registration string
	}{
		{"formal", []string{"bbs"}, "1"},
		{"trial", []string{"bbs", "trial"}, "0"},
		{"trial-extra-is-formal", []string{"bbs", "trial_extra"}, "1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newSignedWAPRegistrationFixture(t, test.features)
			marker, err := ReadWAPSelfRegistration(f.state)
			if err != nil || marker.String() != test.registration {
				t.Fatal("exact signed trial marker changed", marker, err)
			}
			gate, observed := signedWAPRegistrationGate(t, f.state)
			for _, page := range []int64{-1, 0, 1, 2} {
				if err := CheckWAPSelfFunction(f.state, legacy.TextFromString("bbs"), page, gate); err != nil {
					t.Fatal("verified early page blocked", page, err)
				}
			}
			if observed.registrations != 0 || len(observed.messages) != 0 {
				t.Fatal("Registration was read before original page>2 edge")
			}
			for _, page := range []int64{3, 4} {
				err := CheckWAPSelfFunction(f.state, legacy.TextFromString("bbs"), page, gate)
				if test.registration == "1" {
					if err != nil || len(observed.messages) != 0 {
						t.Fatal("formal signed grant blocked", page, err)
					}
				} else if err != observed.stop || len(observed.messages) != int(page-2) || observed.messages[len(observed.messages)-1].String() != "self-trial-tip" || len(observed.backs[len(observed.backs)-1]) != 0 {
					t.Fatal("signed trial did not terminate at original trial tip", page, err, observed.messages, observed.backs)
				}
			}
			if observed.registrations != 2 {
				t.Fatal("Registration read count changed", observed.registrations)
			}
		})
	}
}

func TestWAPSelfRegistrationSignedTrialWithoutBBSChecksFunctionFirst(t *testing.T) {
	f := newSignedWAPRegistrationFixture(t, []string{"website", "trial"})
	gate, observed := signedWAPRegistrationGate(t, f.state)
	for _, page := range []int64{1, 3} {
		if err := CheckWAPSelfFunction(f.state, legacy.TextFromString("bbs"), page, gate); err != observed.stop {
			t.Fatal("missing signed bbs feature was granted", page, err)
		}
	}
	if observed.registrations != 0 || len(observed.messages) != 2 {
		t.Fatal("trial marker was read before missing feature branch", observed.registrations, observed.messages)
	}
	for i, message := range observed.messages {
		if message.String() != "\u4f60\u65e0\u8d2d\u4e70\u6b64\u529f\u80fd\uff01" || observed.backs[i].String() != "wapindex.aspx?siteid=1000&amp;classid=19" {
			t.Fatal("missing feature tip was replaced by trial tip", message, observed.backs[i])
		}
	}
}

func TestWAPSelfRegistrationSignedInvalidationClearsPriorClaims(t *testing.T) {
	for _, condition := range []string{"host", "site", "expired", "revoked", "deactivated"} {
		t.Run(condition, func(t *testing.T) {
			f := newSignedWAPRegistrationFixture(t, []string{"bbs", "trial_extra"})
			var want error
			switch condition {
			case "host":
				f.host, want = "other.site.test:8080", licensing.ErrSelfBinding
			case "site":
				f.state.SiteID, want = legacy.TextFromString("2000"), licensing.ErrSelfBinding
			case "expired":
				f.clock, want = f.clock.Add(time.Hour), licensing.ErrSelfExpired
			case "revoked":
				if err := f.authority.Revoke(f.claims.ID, f.clock); err != nil {
					t.Fatal(err)
				}
				want = licensing.ErrSelfRevoked
			case "deactivated":
				if err := f.authority.Deactivate(); err != nil {
					t.Fatal(err)
				}
				want = licensing.ErrSelfUnknown
			}
			if err := ApplyWAPSelfAuthorization(f.state, f.deployment, f.steps); err != nil || f.state.SelfAuthorization.Active || !errors.Is(f.state.SelfAuthorization.Reason, want) || !reflect.DeepEqual(f.state.SelfAuthorization.Claims, licensing.SelfClaims{}) {
				t.Fatal("invalidation retained previously verified feature claims", err, f.state.SelfAuthorization)
			}
			if marker, err := ReadWAPSelfRegistration(f.state); err != nil || marker.String() != "0" {
				t.Fatal("inactive authorization became formal", marker, err)
			}
			gate, observed := signedWAPRegistrationGate(t, f.state)
			for _, page := range []int64{1, 3} {
				if err := CheckWAPSelfFunction(f.state, legacy.TextFromString("bbs"), page, gate); err != observed.stop {
					t.Fatal("invalidated signed grant retained bbs access", page, err)
				}
			}
			if observed.registrations != 0 || len(observed.messages) != 2 {
				t.Fatal("invalid claims reached Registration instead of missing feature tip", observed.registrations, observed.messages)
			}
			for _, message := range observed.messages {
				if message.String() == "self-trial-tip" {
					t.Fatal("inactive claims were treated as an active bbs trial")
				}
			}
		})
	}
}
