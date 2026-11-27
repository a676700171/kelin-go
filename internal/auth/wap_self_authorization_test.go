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

func selfWAPFixture(t *testing.T, version string, now time.Time) (*licensing.Authority, string, licensing.SelfClaims) {
	t.Helper()
	a, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	claims, code, err := a.Issue(licensing.IssueInput{Domain: "wap.site.test", SiteID: 1000, Version: version,
		Features: []string{"website"}, ExpiresAt: now.Add(time.Hour).Unix(), RequestID: strings.Repeat("a", 32)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Activate(code, "wap.site.test", 1000, now); err != nil {
		t.Fatal(err)
	}
	return a, code, claims
}

func TestWAPSelfAuthorizationRechecksActualHostSiteAndCurrentGrant(t *testing.T) {
	text := legacy.TextFromString
	now := time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai())
	for _, condition := range []string{"valid", "other-host", "other-site", "expired", "revoked", "deactivated"} {
		t.Run(condition, func(t *testing.T) {
			a, _, claims := selfWAPFixture(t, "3", now)
			deployment, err := ReadWAPSelfDeployment(a, "WAP.site.test:8080", now)
			if err != nil || !textEqual(deployment.version, "3") || !textEqual(deployment.siteID, "1000") {
				t.Fatal("signed deployment selection failed", err)
			}
			site := &bodyTestModel{Text: map[string]legacy.Text{"sitename": append(text("site"), 0xd800)}, Number: map[string]int64{}}
			root := NewWAPClassModel()
			root.Name = append(text("class"), 0xd800)
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000"), UserID: text("1001"), SID1: text("token")},
				Site: site, User: &struct{}{}, BLL: &struct{}{}, Class: root, SID: text("token-2"), SID2: text("-2"),
				WML: &WAPWMLContext{}, CSS: &WAPCSSBuffer{Text: text("css")}, Random: legacy.NewFrameworkRandom(123)}
			host, clock := "wap.site.test:8080", now
			want := error(nil)
			switch condition {
			case "other-host":
				host, want = "other.site.test:8080", licensing.ErrSelfBinding
			case "other-site":
				s.SiteID, want = text("2000"), licensing.ErrSelfBinding
			case "expired":
				clock, want = now.Add(time.Hour), licensing.ErrSelfExpired
			case "revoked":
				if err := a.Revoke(claims.ID, now); err != nil {
					t.Fatal(err)
				}
				want = licensing.ErrSelfRevoked
			case "deactivated":
				if err := a.Deactivate(); err != nil {
					t.Fatal(err)
				}
				want = licensing.ErrSelfUnknown
			}
			beforeSite, beforeClass := site.Text["sitename"], root.Name
			member, bll, wml, css, random, sid := s.User, s.BLL, s.WML, s.CSS, s.Random, s.SID
			events := []string{}
			steps := WAPSelfAuthorizationSteps{
				Request: func() (*WAPLoadInputRequest, error) {
					events = append(events, "request")
					return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
						events = append(events, "variables")
						return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
							if !textEqual(name, "HTTP_HOST") {
								t.Fatal("self authorization read an unrelated request field")
							}
							events = append(events, "host")
							return text(host), nil
						}}, nil
					}}, nil
				},
				Clock: func() (time.Time, error) { events = append(events, "clock"); return clock, nil },
				Model: defaultsModelSteps(),
			}
			if err := ApplyWAPSelfAuthorization(s, deployment, steps); err != nil {
				t.Fatal("invalid license introduced a new website lock", err)
			}
			if !reflect.DeepEqual(events, []string{"request", "variables", "host", "clock"}) || !errors.Is(s.SelfAuthorization.Reason, want) || s.SelfAuthorization.Active != (want == nil) || s.SelfAuthorization.Host != licensing.HostDomain(host) {
				t.Fatal("actual host/current grant was not rechecked", events, s.SelfAuthorization)
			}
			if s.User != member || s.BLL != bll || s.WML != wml || s.CSS != css || s.Random != random || !reflect.DeepEqual(s.SID, sid) || !textEqual(s.UserID, "1001") {
				t.Fatal("deployment licensing changed authentication or page object identity")
			}
			if want == nil {
				if !reflect.DeepEqual(root.Name, beforeClass) || !reflect.DeepEqual(site.Text["sitename"], beforeSite) || s.SelfAuthorization.Claims.ID != claims.ID {
					t.Fatal("valid grant changed titles or lost verified claims")
				}
			} else if !reflect.DeepEqual(root.Name, concatWAPGateText(text("未激活site.example.invalid"), beforeClass)) || !reflect.DeepEqual(site.Text["sitename"], concatWAPGateText(text("未激活site.example.invalid"), beforeSite)) || s.SelfAuthorization.Claims.ID != "" {
				t.Fatal("invalid self grant used vendor branding or exposed unverified claims")
			}
		})
	}
}

func TestWAPSelfAuthorizationPendingAndPartialSetterState(t *testing.T) {
	text := legacy.TextFromString
	now := time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai())
	a, _, _ := selfWAPFixture(t, "3", now)
	if err := a.Deactivate(); err != nil {
		t.Fatal(err)
	}
	deployment, err := ReadWAPSelfDeployment(a, "wap.site.test", now)
	if err != nil || !textEqual(deployment.version, "0") || !textEqual(deployment.siteID, "0") {
		t.Fatal("invalid deployment retained signed defaults", err)
	}
	site, other := &bodyTestModel{Text: map[string]legacy.Text{"sitename": text("first")}}, &bodyTestModel{Text: map[string]legacy.Text{"sitename": text("other")}}
	root, replacement := NewWAPClassModel(), NewWAPClassModel()
	root.Name, replacement.Name = text("root"), text("replacement")
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000")}, Site: site, Class: root}
	steps := WAPSelfAuthorizationSteps{Request: inputFixtureSource(legacy.RequestValues{}, legacy.InputFilter{}, text("wap.site.test"), nil).Request,
		Clock: func() (time.Time, error) { return now, nil }, Model: defaultsModelSteps()}
	if err := ApplyWAPSelfAuthorization(s, deployment, WAPSelfAuthorizationSteps{}); !errors.Is(err, ErrWAPSelfAuthorizationPending) || !textEqual(root.Name, "root") {
		t.Fatal("missing request was accepted as unlicensed success", err)
	}
	read := steps.Model.UserText
	steps.Model.UserText = func(model any, name string) (legacy.Text, error) {
		s.Site = other
		return read(model, name)
	}
	steps.ObserveClass = func(model *WAPClassModel, name string, value any) error {
		if model != root {
			t.Fatal("class setter did not retain its receiver")
		}
		s.Class = replacement
		return nil
	}
	if err := ApplyWAPSelfAuthorization(s, deployment, steps); err != nil || !reflect.DeepEqual(site.Text["sitename"], text("未激活wapq.cnfirst")) || !textEqual(other.Text["sitename"], "other") || !reflect.DeepEqual(root.Name, text("未激活wapq.cnroot")) || !textEqual(replacement.Name, "replacement") || s.Site != other || s.Class != replacement {
		t.Fatal("self title setters used replaced receivers", err)
	}
	s.Site, s.Class = site, root
	steps.Model = defaultsModelSteps()
	stop := errors.New("setter failed")
	steps.ObserveClass = func(*WAPClassModel, string, any) error { return stop }
	before := root.Name
	if err := ApplyWAPSelfAuthorization(s, deployment, steps); !errors.Is(err, stop) || !reflect.DeepEqual(site.Text["sitename"], text("未激活site.example.invalid未激活wapq.cnfirst")) || !reflect.DeepEqual(root.Name, before) {
		t.Fatal("failed class setter lost earlier site mutation", err)
	}
	if _, err := ReadWAPSelfDeployment(nil, "wap.site.test", now); !errors.Is(err, ErrWAPSelfAuthorizationPending) {
		t.Fatal("missing issuer configuration was disguised as inactive", err)
	}
	called := false
	err = LoadWAPInputBodyClassTail(s, WAPLoadInputSteps{Source: WAPLoadSourceSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { called = true; return nil, nil }}}, WAPLoadDefaultsSteps{}, WAPLoadBodySteps{}, WAPLoadClassSteps{}, WAPLoadCompletionSteps{})
	if !errors.Is(err, ErrWAPSelfAuthorizationPending) || called {
		t.Fatal("missing self selection continued the combined lifecycle", err)
	}
}
