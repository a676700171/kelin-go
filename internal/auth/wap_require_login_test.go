package auth

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPRequireLoginExactGuestAndReachedDependencies(t *testing.T) {
	for _, value := range []legacy.Text{nil, {}, legacy.TextFromString("00"), legacy.TextFromString(" 0"), legacy.TextFromString("7")} {
		if err := RequireWAPLogin(nil, value, nil, WAPRequireLoginSteps{}); err != nil {
			t.Fatal("non-exact guest value reached page or back URL", value, err)
		}
	}
	text := legacy.TextFromString
	if err := RequireWAPLogin(nil, text("0"), nil, WAPRequireLoginSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("guest null back URL changed original Replace failure", err)
	}
	if err := RequireWAPLogin(nil, text("0"), text("back"), WAPRequireLoginSteps{}); !errors.Is(err, ErrWAPRequireLoginPending) {
		t.Fatal("missing reached Response was hidden", err)
	}
}

func TestWAPRequireLoginLiveFieldsAndResponseArgumentOrder(t *testing.T) {
	text := legacy.TextFromString
	s := NewWAPHomepageState()
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = text("http://old/"), text("7"), text("8"), text("old")
	var events []string
	stop := errors.New("controlled Redirect termination")
	p := WAPRequireLoginSteps{
		Response: func() (*WAPPageResponse, error) {
			events = append(events, "response")
			s.HTTPStart, s.SiteID, s.ClassID = text("http://live/"), text("11"), text("12")
			return &WAPPageResponse{Redirect: func(target legacy.Text) error {
				events = append(events, "redirect")
				if target.String() != "http://live/waplogin.aspx?siteid=11&classid=12&backurl=return.aspx%3fx%3d1%26y%3d2&sid=late" {
					t.Fatal("login redirect normalized URL or captured stale fields", target)
				}
				return stop
			}}, nil
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			events = append(events, "encode")
			if value.String() != "return.aspx?x=1&y=2" {
				t.Fatal("HTML ampersand replacement order changed", value)
			}
			s.HTTPStart, s.SiteID, s.ClassID, s.SID = text("wrong/"), text("99"), text("98"), text("late")
			return text(legacy.URLEncode(value)), nil
		},
	}
	if err := RequireWAPLogin(s, text("0"), text("return.aspx?x=1&amp;y=2"), p); err != stop || !slices.Equal(events, []string{"response", "encode", "redirect"}) {
		t.Fatal("guest redirect boundary/argument order changed", err, events)
	}
	p.Response = func() (*WAPPageResponse, error) { return nil, nil }
	p.URLEncode = func(legacy.Text) (legacy.Text, error) { return nil, stop }
	if err := RequireWAPLogin(s, text("0"), text("back"), p); err != stop {
		t.Fatal("null response checked before redirect arguments", err)
	}
}
