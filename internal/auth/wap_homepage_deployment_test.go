package auth

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func deploymentInputFixture(t *testing.T) WAPLoadInputSteps {
	t.Helper()
	values, err := legacy.ParseRequestValues("siteid=9&classid=0&sid=-2-0-0-0-240", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return WAPLoadInputSteps{
		Source:  inputFixtureSource(values, legacy.InputFilter{}, legacy.TextFromString("wap.site.test"), nil),
		Prelude: SIDPrelude{Cache: &SIDCacheState{Enabled: legacy.TextFromString("0"), Interval: legacy.TextFromString("1")}},
		SID:     WAPSIDReadSteps{Session: inputFixtureSession(nil)},
		NewRandom: func() (WAPChromeRandom, error) {
			return chromeTestRandom(func(int, int) (int, error) { return 54321, nil }), nil
		},
	}
}

func TestWAPLazyDeploymentFailureRetainsCompletedInput(t *testing.T) {
	for _, condition := range []string{"resolver-error", "resolver-null", "valid-defaults"} {
		t.Run(condition, func(t *testing.T) {
			s := NewWAPHomepageState()
			s.BLL = &struct{}{}
			input := deploymentInputFixture(t)
			stop := errors.New("controlled reached failure")
			calls := 0
			var deployment *WAPSelfDeployment
			if condition == "valid-defaults" {
				now := time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai())
				authority, _, _ := selfWAPFixture(t, "3", now)
				var err error
				deployment, err = ReadWAPSelfDeployment(authority, "wap.site.test", now)
				if err != nil {
					t.Fatal(err)
				}
			}
			completion := WAPLoadCompletionSteps{ResolveDeployment: func() (*WAPSelfDeployment, error) {
				calls++
				if !textEqual(s.R, "54321") || !textEqual(s.SiteID, "9") || !textEqual(s.Ver, "2") || !textEqual(s.Width, "240") {
					t.Fatal("resolver ran before input/SID completed")
				}
				if condition == "resolver-error" {
					return nil, stop
				}
				return deployment, nil
			}}
			defaults := WAPLoadDefaultsSteps{LookupSite: func(any, legacy.Text) (any, error) {
				if condition != "valid-defaults" || !textEqual(s.SiteID, "1000") {
					t.Fatal("unverified or missing signed defaults reached site lookup")
				}
				return nil, stop
			}}
			err := LoadWAPInputBodyClassTail(s, input, defaults, WAPLoadBodySteps{}, WAPLoadClassSteps{}, completion)
			want := stop
			if condition == "resolver-null" {
				want = ErrWAPSelfAuthorizationPending
			}
			if !errors.Is(err, want) || calls != 1 || !textEqual(s.R, "54321") || !textEqual(s.Ver, "2") || !textEqual(s.Width, "240") {
				t.Fatalf("lazy resolution state/errors changed: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestWAPLazyDeploymentIsUnreachableBeforeInputFailures(t *testing.T) {
	for _, condition := range []string{"source", "prelude", "random", "sid"} {
		t.Run(condition, func(t *testing.T) {
			input := deploymentInputFixture(t)
			stop := errors.New("controlled early source failure")
			want := error(stop)
			switch condition {
			case "source":
				input.Source.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "prelude":
				input.Prelude = SIDPrelude{}
				want = ErrWAPLoadInputPending
			case "random":
				input.NewRandom = func() (WAPChromeRandom, error) { return nil, stop }
			case "sid":
				input.SID.Session = nil
				want = ErrWAPLoadInputPending
			}
			err := LoadWAPInputBodyClassTail(NewWAPHomepageState(), input, WAPLoadDefaultsSteps{}, WAPLoadBodySteps{}, WAPLoadClassSteps{}, WAPLoadCompletionSteps{ResolveDeployment: func() (*WAPSelfDeployment, error) { t.Fatal("early failure selected deployment"); return nil, nil }})
			if !errors.Is(err, want) {
				t.Fatal("early failure changed", condition, err)
			}
		})
	}
}

func TestWAPLazyDeploymentDoesNotSuppressBootstrapClose(t *testing.T) {
	text := legacy.TextFromString
	var events []string
	p := WAPHomepageSteps{
		Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { events = append(events, "tip"); return text("closed"), nil }},
		Body: WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) {
			return &WAPPageResponse{Set: func(WAPResponseProperty) error { events = append(events, "set"); return nil }, Write: func(legacy.Text) error { events = append(events, "write"); return nil }, End: func() error { events = append(events, "end"); return nil }}, nil
		}},
		Completion: WAPLoadCompletionSteps{ResolveDeployment: func() (*WAPSelfDeployment, error) { t.Fatal("close selected deployment"); return nil, nil }},
	}
	if err := p.Load(NewWAPHomepageState()); err != nil || !reflect.DeepEqual(events, []string{"tip", "set", "tip", "write", "end"}) {
		t.Fatalf("close order=%v err=%v", events, err)
	}
}

func TestWAPLazyDeploymentIsUnreachableBeforeBootstrapFailures(t *testing.T) {
	text := legacy.TextFromString
	for _, condition := range []string{"constructor", "host"} {
		t.Run(condition, func(t *testing.T) {
			stop := errors.New("controlled bootstrap host failure")
			want := error(stop)
			if condition == "constructor" {
				want = ErrWAPBootstrapPending
			}
			p := WAPHomepageSteps{
				Bootstrap: WAPBootstrapSteps{
					CloseTip: func() (legacy.Text, error) { return text(""), nil },
					Config:   func(string) (legacy.Text, error) { return text("owner"), nil },
					NewBLL: func(legacy.Text) (any, error) {
						if condition == "constructor" {
							return nil, wapBootstrapPending("controlled constructor")
						}
						return &struct{}{}, nil
					},
				},
				Input: WAPLoadInputSteps{Source: WAPLoadSourceSteps{Request: func() (*WAPLoadInputRequest, error) {
					return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
						return &WAPLoadInputVariables{Get: func(legacy.Text) (legacy.Text, error) { return nil, stop }}, nil
					}}, nil
				}}},
				Body:       WAPLoadBodySteps{Clock: func() (time.Time, error) { t.Fatal("bootstrap failure read business clock"); return time.Time{}, nil }},
				Completion: WAPLoadCompletionSteps{ResolveDeployment: func() (*WAPSelfDeployment, error) { t.Fatal("bootstrap failure selected deployment"); return nil, nil }},
			}
			if err := p.Load(NewWAPHomepageState()); !errors.Is(err, want) {
				t.Fatal("bootstrap failure changed", err)
			}
		})
	}
}

func TestWAPDirectDeploymentDoesNotInvokeResolver(t *testing.T) {
	testWAPIssuedSIDThroughHomepage(t, func(p WAPHomepageSteps) WAPHomepageSteps {
		p.Completion.ResolveDeployment = func() (*WAPSelfDeployment, error) { t.Fatal("direct deployment changed old path"); return nil, nil }
		return p
	})
}

func TestWAPLazyDeploymentKeepsMembershipPermissionsAndFinalAuthorization(t *testing.T) {
	testWAPIssuedSIDThroughHomepage(t, func(p WAPHomepageSteps) WAPHomepageSteps {
		deployment := p.Completion.Deployment
		p.Completion.Deployment = nil
		calls := 0
		p.Completion.ResolveDeployment = func() (*WAPSelfDeployment, error) {
			calls++
			if calls > 1 {
				t.Fatal("deployment selected twice")
			}
			return deployment, nil
		}
		return p
	})
}
