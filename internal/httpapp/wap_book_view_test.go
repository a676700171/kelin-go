package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

func TestBookViewBindingIsLazyAndRetainsBaseCharge(t *testing.T) {
	text := legacy.TextFromString
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	stop := errors.New("Response.End")
	calls := 0
	base := auth.WAPHomepageSteps{
		Body: auth.WAPLoadBodySteps{ShowTip: func(message, back legacy.Text) error {
			calls++
			return stop
		}},
		Page: auth.WAPLiveIndexSteps{Charge: func(key, back, pre legacy.Text) error {
			calls++
			if key.String() != "BBS101" || back.String() != "actual-url" || pre.String() != "original-list" {
				t.Fatal("charge arguments were changed")
			}
			return stop
		}},
	}
	p := (LegacyFlow{}).bindBookViewPage(context.Background(), s, nil, base, auth.WAPBookViewPageSteps{})
	if calls != 0 || p.Body != nil {
		t.Fatal("binder ran preparation or supplied a fake business body")
	}
	if err := p.CheckViewSubMoney(text("BBS101"), text("actual-url"), text("original-list")); err != stop || calls != 1 {
		t.Fatal("base charge/terminal response replaced", err, calls)
	}
	if _, err := p.RequestValue(text("id")); err == nil {
		t.Fatal("missing Request adapter returned a successful default")
	}
	if _, err := p.Query(); err == nil {
		t.Fatal("missing PageURL Request adapter returned a successful default")
	}
}

func TestBookViewBindingUsesLiveSelfAuthorityAndSignedTrial(t *testing.T) {
	f := runtimeWAPRender(t)
	f.OfficialDomain = "self.example.test"
	text := legacy.TextFromString
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.SiteID, s.Lang, s.Class.ParentID = text("1000"), text("0"), 42
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{Active: true, Claims: licensing.SelfClaims{Features: []string{"bbs", "trial"}}}
	stop := errors.New("Response.End")
	tips := 0
	p := f.bindBookViewPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewPageSteps{
		ShowTip: func(message, back legacy.Text) error { tips++; return stop },
	})
	if err := p.CheckFunction(text("bbs"), 2); err != nil || tips != 0 {
		t.Fatal("trial changed original page-two permission", err, tips)
	}
	if err := p.CheckFunction(text("bbs"), 3); err != stop || tips != 1 {
		t.Fatal("trial bypassed original page>2 limit", err, tips)
	}
	s.SelfAuthorization.Claims.Features = []string{"bbs"}
	if err := p.CheckFunction(text("bbs"), 3); err != nil || tips != 1 {
		t.Fatal("formal authority retained trial limit", err, tips)
	}
	s.WAPLoadBodyState = auth.NewWAPHomepageState()
	s.SiteID, s.Lang = text("2000"), text("0")
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{Active: true, Claims: licensing.SelfClaims{Features: []string{"website"}}}
	if err := p.CheckFunction(text("bbs"), 1); err != stop || tips != 2 {
		t.Fatal("replaced live frame retained old bbs grant or website granted bbs", err, tips)
	}
}
