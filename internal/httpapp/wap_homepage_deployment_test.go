package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

func homepageDeploymentAuthority(t *testing.T, now time.Time) *licensing.Authority {
	t.Helper()
	a, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	_, code, err := a.Issue(licensing.IssueInput{Domain: "wap.site.test", SiteID: 1000, Version: "3", Features: []string{"website"}, ExpiresAt: now.Add(time.Hour).Unix(), RequestID: strings.Repeat("a", 32)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Activate(code, "wap.site.test", 1000, now); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestWAPHomepageDeploymentBindingUsesLiveRequestAndBodyClock(t *testing.T) {
	now := time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai())
	authority := homepageDeploymentAuthority(t, now)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test:8080/wapindex.aspx", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	live, err := h.Request()
	if err != nil {
		t.Fatal(err)
	}
	requests, clocks := 0, 0
	flow := LegacyFlow{SelfLicenses: authority, OfficialDomain: "owner.test", Now: func() time.Time { t.Fatal("deployment used separate flow clock"); return time.Time{} }}
	p := flow.bindHomepageDeployment(auth.WAPHomepageSteps{
		Input: auth.WAPLoadInputSteps{Source: auth.WAPLoadSourceSteps{Request: func() (*auth.WAPLoadInputRequest, error) {
			requests++
			got, err := h.Request()
			if got != live {
				t.Fatal("Request reference replaced")
			}
			return got, err
		}}},
		Body: auth.WAPLoadBodySteps{Clock: func() (time.Time, error) { clocks++; return now, nil }},
	})
	if requests != 0 || clocks != 0 || p.Completion.Deployment != nil || p.Completion.ResolveDeployment == nil || p.Completion.OfficialDomain != "owner.test" {
		t.Fatal("assembly executed deployment or lost configuration")
	}
	deployment, err := p.Completion.ResolveDeployment()
	if err != nil || deployment == nil || requests != 1 || clocks != 1 {
		t.Fatalf("lazy select: %v request=%d clock=%d", err, requests, clocks)
	}
	s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString("1000")}, Site: auth.NewWAPUserModel(), Class: auth.NewWAPClassModel()}
	steps := auth.WAPSelfAuthorizationSteps{Request: p.Input.Source.Request, Clock: p.Body.Clock, Model: auth.WAPUserModelAccessors(), OfficialDomain: p.Completion.OfficialDomain}
	if err := auth.ApplyWAPSelfAuthorization(s, deployment, steps); err != nil || !s.SelfAuthorization.Active || requests != 2 || clocks != 2 {
		t.Fatal("final authorization omitted live host/clock recheck", err, s.SelfAuthorization)
	}
	// Deployment selection is not permission to a different final page SiteID.
	s.SiteID = legacy.TextFromString("2000")
	if err := auth.ApplyWAPSelfAuthorization(s, deployment, steps); err != nil || s.SelfAuthorization.Active || !errors.Is(s.SelfAuthorization.Reason, licensing.ErrSelfBinding) {
		t.Fatal("signed deployment bypassed final-site binding", err, s.SelfAuthorization)
	}
	s.SiteID = legacy.TextFromString("1000")
	if err := authority.Deactivate(); err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWAPSelfAuthorization(s, deployment, steps); err != nil || s.SelfAuthorization.Active || !errors.Is(s.SelfAuthorization.Reason, licensing.ErrSelfUnknown) {
		t.Fatal("snapshot bypassed current grant revocation/deactivation", err, s.SelfAuthorization)
	}
}

func TestWAPHomepageDeploymentReachedFailureOrder(t *testing.T) {
	for _, failure := range []string{"request", "variables", "host", "clock", "authority"} {
		t.Run(failure, func(t *testing.T) {
			var events []string
			stop := errors.New("controlled deployment boundary failure")
			request := &auth.WAPLoadInputRequest{ServerVariables: func() (*auth.WAPLoadInputVariables, error) {
				events = append(events, "variables")
				if failure == "variables" {
					return nil, stop
				}
				return &auth.WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, "host")
					if name.String() != "HTTP_HOST" {
						t.Fatal("deployment read unrelated variable")
					}
					if failure == "host" {
						return nil, stop
					}
					return legacy.TextFromString("wap.site.test"), nil
				}}, nil
			}}
			selectDeployment := (LegacyFlow{}).homepageDeployment(func() (*auth.WAPLoadInputRequest, error) {
				events = append(events, "request")
				if failure == "request" {
					return nil, stop
				}
				return request, nil
			}, func() (time.Time, error) {
				events = append(events, "clock")
				if failure == "clock" {
					return time.Time{}, stop
				}
				return time.Unix(1700000000, 0), nil
			})
			_, err := selectDeployment()
			want := stop
			if failure == "authority" {
				want = auth.ErrWAPSelfAuthorizationPending
			}
			count := map[string]int{"request": 1, "variables": 2, "host": 3, "clock": 4, "authority": 4}[failure]
			if !errors.Is(err, want) || !reflect.DeepEqual(events, []string{"request", "variables", "host", "clock"}[:count]) {
				t.Fatalf("events=%v err=%v", events, err)
			}
		})
	}
}

func TestWAPHomepageDeploymentBoundedMissingDependencies(t *testing.T) {
	clock := func() (time.Time, error) { t.Fatal("missing request/host reached Clock"); return time.Time{}, nil }
	for _, request := range []func() (*auth.WAPLoadInputRequest, error){
		nil,
		func() (*auth.WAPLoadInputRequest, error) { return nil, nil },
		func() (*auth.WAPLoadInputRequest, error) { return &auth.WAPLoadInputRequest{}, nil },
		func() (*auth.WAPLoadInputRequest, error) {
			return &auth.WAPLoadInputRequest{ServerVariables: func() (*auth.WAPLoadInputVariables, error) { return nil, nil }}, nil
		},
		func() (*auth.WAPLoadInputRequest, error) {
			return &auth.WAPLoadInputRequest{ServerVariables: func() (*auth.WAPLoadInputVariables, error) { return &auth.WAPLoadInputVariables{}, nil }}, nil
		},
		func() (*auth.WAPLoadInputRequest, error) {
			return &auth.WAPLoadInputRequest{ServerVariables: func() (*auth.WAPLoadInputVariables, error) {
				return &auth.WAPLoadInputVariables{Get: func(legacy.Text) (legacy.Text, error) { return nil, nil }}, nil
			}}, nil
		},
	} {
		if deployment, err := (LegacyFlow{}).homepageDeployment(request, clock)(); err == nil || deployment != nil {
			t.Fatal("missing live boundary manufactured deployment")
		}
	}
}
