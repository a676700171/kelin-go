package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

func TestBookListSelfFunctionBindingReadsLiveVerifiedBaseState(t *testing.T) {
	f := runtimeWAPRender(t)
	f.OfficialDomain = "self.example.test"
	f.WAPCache = &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) {
		t.Fatal("self function gate consulted retired vendor/cache configuration")
		return nil, nil
	}}
	text := legacy.TextFromString
	s := &auth.WAPBookListState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.SiteID, s.Lang, s.Class.ParentID = text("1000"), text("0"), 19
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{
		Active: true,
		Claims: licensing.SelfClaims{Features: []string{"bbs"}},
	}
	stop := errors.New("Response.End")
	tips := 0
	var message, back legacy.Text
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{ShowTip: func(m, b legacy.Text) error {
		tips++
		message, back = m, b
		return stop
	}}}
	p := f.bindBookListClass(context.Background(), s, nil, base, auth.WAPBookListClassSteps{})
	if err := p.CheckFunction(text("bbs"), 2); err != nil || tips != 0 {
		t.Fatal("verified bbs did not pass page two", err, tips)
	}

	s.SelfAuthorization.Active = false
	if err := p.CheckFunction(text("bbs"), 2); err != stop || tips != 1 {
		t.Fatal("inactive claims retained feature access", err, tips)
	}
	if message.String() != "\u4f60\u65e0\u8d2d\u4e70\u6b64\u529f\u80fd\uff01" || back.String() != "wapindex.aspx?siteid=1000&amp;classid=19" {
		t.Fatal("original missing-function tip/back changed", message, back)
	}
	if strings.Contains(message.String(), "kelink.com") {
		t.Fatal("retired vendor branding leaked into self gate")
	}

	s.SelfAuthorization.Active = true
	s.SelfAuthorization.Claims.Features = []string{"website"}
	if err := p.CheckFunction(text("bbs"), 2); err != stop || tips != 2 {
		t.Fatal("website silently mapped to bbs", err, tips)
	}

	// A replacement base frame must supersede the frame present at binding.
	s.WAPLoadBodyState = auth.NewWAPHomepageState()
	s.SiteID, s.Lang, s.Class.ParentID = text("2000"), text("2"), 37
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{
		Active: true,
		Claims: licensing.SelfClaims{Features: []string{"website"}},
	}
	if err := p.CheckFunction(text("bbs"), 1); err != stop || tips != 3 || message.String() != "No such function" || back.String() != "wapindex.aspx?siteid=2000&amp;classid=37" {
		t.Fatal("bound gate retained stale base state or language", err, tips, message, back)
	}
	s.SelfAuthorization.Claims.Features = []string{"XBBsY"}
	if err := p.CheckFunction(text("bbs"), 2); err != nil || tips != 3 {
		t.Fatal("self gate replaced original lowercase/culture substring rule", err, tips)
	}
}

func TestBookListSelfFunctionBindingRetainsOriginalSignedTrialBoundary(t *testing.T) {
	f := runtimeWAPRender(t)
	f.OfficialDomain = "self.example.test"
	text := legacy.TextFromString
	s := &auth.WAPBookListState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.Lang = text("0")
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{
		Active: true,
		Claims: licensing.SelfClaims{Features: []string{"bbs", "trial"}},
	}
	stop := errors.New("Response.End")
	tips := 0
	p := f.bindBookListClass(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookListClassSteps{
		ShowTip: func(message, back legacy.Text) error {
			tips++
			if message.String() != "\u8bf7\u767b\u5f55\u5b98\u65b9\u7f51\u7ad9\u83b7\u53d6\u6b63\u5f0f\u6388\u6743:<a href=\"https://self.example.test\">self.example.test</a>" || back == nil || len(back) != 0 {
				t.Fatal("trial tip changed or retained vendor branding", message, back)
			}
			return stop
		},
	})
	for _, page := range []int64{-1, 0, 1, 2} {
		if err := p.CheckFunction(text("bbs"), page); err != nil {
			t.Fatal("trial denied an original early page", page, err)
		}
	}
	if err := p.CheckFunction(text("bbs"), 3); err != stop || tips != 1 {
		t.Fatal("signed trial bypassed the original page>2 limit", err, tips)
	}
	for _, features := range [][]string{{"bbs"}, {"bbs", "trial_extra"}, {"bbs", "pretrial"}} {
		s.SelfAuthorization.Claims.Features = features
		if err := p.CheckFunction(text("bbs"), 3); err != nil || tips != 1 {
			t.Fatal("formal grant or non-trial feature acquired a trial limit", features, err, tips)
		}
	}
	// The reached registration callback must use a replacement live base frame.
	s.WAPLoadBodyState = auth.NewWAPHomepageState()
	s.Lang = text("0")
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{Active: true, Claims: licensing.SelfClaims{Features: []string{"bbs", "trial"}}}
	if err := p.CheckFunction(text("bbs"), 3); err != stop || tips != 2 {
		t.Fatal("registration retained the earlier formal base frame", err, tips)
	}
}

func TestBookListSelfFunctionBindingPreservesExplicitGateAndTip(t *testing.T) {
	text := legacy.TextFromString
	stop := errors.New("explicit self gate")
	gateCalls, tipCalls := 0, 0
	p := (LegacyFlow{}).bindBookListClass(context.Background(), nil, nil, auth.WAPHomepageSteps{
		Body: auth.WAPLoadBodySteps{ShowTip: func(legacy.Text, legacy.Text) error {
			t.Fatal("explicit tip override was replaced by base tip")
			return nil
		}},
	}, auth.WAPBookListClassSteps{
		CheckFunction: func(fun legacy.Text, page int64) error {
			gateCalls++
			if fun.String() != "explicit" || page != 3 {
				t.Fatal("explicit gate input changed", fun, page)
			}
			return stop
		},
		ShowTip: func(message, back legacy.Text) error {
			tipCalls++
			if message.String() != "explicit tip" || back.String() != "explicit back" {
				t.Fatal("explicit tip input changed", message, back)
			}
			return stop
		},
	})
	if err := p.CheckFunction(text("explicit"), 3); err != stop || gateCalls != 1 {
		t.Fatal("explicit function gate was replaced", err, gateCalls)
	}
	if err := p.ShowTip(text("explicit tip"), text("explicit back")); err != stop || tipCalls != 1 {
		t.Fatal("explicit ShowTip was replaced", err, tipCalls)
	}
}
