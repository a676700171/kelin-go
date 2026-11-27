package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

func TestWAPSelfFunctionUsesVerifiedClaimsAndOriginalTrialBranches(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000")}, Class: &WAPClassModel{ParentID: 19}}
	stop := errors.New("original tip terminates")
	tips, registrations := 0, 0
	registration := text("1")
	p := WAPCheckFunctionSteps{
		Function: func() (legacy.Text, error) { t.Fatal("retired vendor source was read"); return nil, nil },
		IndexOf: func(source, value legacy.Text) (int, error) {
			return strings.Index(source.String(), value.String()), nil
		},
		Registration: func() (legacy.Text, error) { registrations++; return registration, nil },
		GetLang:      func(message legacy.Text) (legacy.Text, error) { return message, nil },
		ShowTip: func(message, back legacy.Text) error {
			tips++
			if message.String() == "self-trial-tip" {
				if back.String() != "" {
					t.Fatal("trial tip back URL changed", back)
				}
			} else if back.String() != "wapindex.aspx?siteid=1000&amp;classid=19" {
				t.Fatal("missing-feature back URL changed", back)
			}
			return stop
		},
		TrialMessage: text("self-trial-tip"),
	}
	s.SelfAuthorization = WAPSelfAuthorizationState{Active: true, Claims: licensing.SelfClaims{Features: []string{"bbs"}}}
	for _, page := range []int64{-1, 1, 2} {
		if err := CheckWAPSelfFunction(s, text("bbs"), page, p); err != nil {
			t.Fatal(page, err)
		}
	}
	if registrations != 0 || tips != 0 {
		t.Fatal("trial registration checked before original page>2 boundary")
	}
	if err := CheckWAPSelfFunction(s, text("bbs"), 3, p); err != nil || registrations != 1 {
		t.Fatal("formal self license blocked", err, registrations)
	}
	registration = text("0")
	if err := CheckWAPSelfFunction(s, text("bbs"), 3, p); err != stop || registrations != 2 || tips != 1 {
		t.Fatal("trial page three not stopped", err, registrations, tips)
	}
	s.SelfAuthorization.Active = false
	if err := CheckWAPSelfFunction(s, text("bbs"), 1, p); err != stop || registrations != 2 || tips != 2 {
		t.Fatal("inactive/unverified claims granted a function", err, registrations, tips)
	}
	s.SelfAuthorization.Active = true
	s.SelfAuthorization.Claims.Features = []string{"website"}
	if err := CheckWAPSelfFunction(s, text("bbs"), 1, p); err != stop || tips != 3 {
		t.Fatal("website silently granted bbs", err, tips)
	}
	s.SelfAuthorization.Claims.Features = []string{"XBBsY"}
	if err := CheckWAPSelfFunction(s, text("bbs"), 2, p); err != nil {
		t.Fatal("original lower/substring function rule changed", err)
	}
}
