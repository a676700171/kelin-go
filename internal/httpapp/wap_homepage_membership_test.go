package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPHomepageMembershipLanguageReadsLiveState(t *testing.T) {
	text := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	s.Lang = text("0")
	p := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPBodyUserSteps{
		GetLang: func(legacy.Text) (legacy.Text, error) {
			t.Fatal("stale language delegate survived original page-method binding")
			return nil, nil
		},
	}}}
	p = (LegacyFlow{}).bindHomepageMembership(p, s)
	for _, tc := range []struct{ title, lang, want legacy.Text }{
		{text("a|b|c"), text("0"), text("a")},
		{text("a|b|c"), text("1"), text("b")},
		{text("a|b|c"), text("2"), text("c")},
		{text("a|b|c"), nil, text("c")},
		{text("a|b|c"), text(""), text("c")},
		{text("a|b|c"), text("3"), text("c")},
		{text("a|b"), text("2"), text("a")},
		{text("a||"), nil, text("")},
		{text("a|b|c|d"), text("2147483648"), text("c")},
		{text("a|b|c|d"), text(" +2\x00"), text("c")},
		{legacy.Text{0xd800, '|', 0xdc00, '|', 0}, text("1"), legacy.Text{0xdc00}},
	} {
		s.Lang = tc.lang
		got, err := p.Body.User.GetLang(tc.title)
		if err != nil || !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(s.Lang, tc.lang) {
			t.Fatalf("live GetLang(%#v,%#v)=%#v,%v want %#v", tc.title, tc.lang, got, err, tc.want)
		}
	}
	if _, err := p.Body.User.GetLang(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null title must retain the original failure", err)
	}
}

func TestWAPHomepageMembershipLanguageNullReceiverIsLazy(t *testing.T) {
	for _, s := range []*auth.WAPLoadBodyState{nil, {}} {
		p := (LegacyFlow{}).bindHomepageMembership(auth.WAPHomepageSteps{}, s)
		if p.Body.User.GetLang == nil {
			t.Fatal("assembly omitted page language method")
		}
		if _, err := p.Body.User.GetLang(legacy.TextFromString("a|b|c")); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null page/frame became a fabricated language value", err)
		}
	}
}

func TestWAPHomepageMembershipPreservesDALModelsAndCulturePending(t *testing.T) {
	text := legacy.TextFromString
	runtime := repository.NewWAPBLLRuntime(repository.Users{}, nil)
	p := runtime.BindHomepage(context.Background(), auth.WAPHomepageSteps{}).WithUserModelAccessors()
	s := auth.NewWAPHomepageState()
	s.Lang, s.Ver, s.OpenRedirect = nil, text("3"), text("1")
	s.VersionValues = make([]legacy.Text, 22)
	s.VersionValues[20] = text("http://site.test/")
	before := p.Body.User
	p = (LegacyFlow{}).bindHomepageMembership(p, s)
	for _, pair := range [][2]any{
		{before.LookupUser, p.Body.User.LookupUser}, {before.UserText, p.Body.User.UserText},
		{before.UserNumber, p.Body.User.UserNumber}, {before.SetText, p.Body.User.SetText},
		{before.SetNumber, p.Body.User.SetNumber},
	} {
		if reflect.ValueOf(pair[0]).Pointer() != reflect.ValueOf(pair[1]).Pointer() {
			t.Fatal("language assembly replaced an existing DAL/model edge")
		}
	}
	bll, err := p.Bootstrap.NewBLL(text("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	if model, err := p.Body.User.LookupUser(bll, text("1001"), text("1000")); model != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("missing real database became a successful member lookup", err)
	}
	user := s.User.(*auth.WAPUserModel)
	if err := p.Body.User.SetText(user, "nickname", text("shared&name")); err != nil {
		t.Fatal(err)
	}
	got, err := p.Body.User.UserText(user, "nickname")
	if err != nil || got.String() != "shared\uff06name" || &got[0] != &user.Nickname[0] || s.User != user {
		t.Fatal("existing nickname getter lost full-model identity/mutation", err)
	}
	if p.Body.StartsWith != nil || p.Input.Source.IndexOf != nil {
		t.Fatal("language assembly invented a missing CLR culture profile")
	}
	err = auth.ApplyWAPSiteGate(s, text(""), auth.WAPSiteGateSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text("o"), nil },
		StartsWith:   p.Body.StartsWith,
	})
	if !errors.Is(err, auth.ErrWAPSiteGatePending) {
		t.Fatal("missing NLS must still stop at the reached original culture boundary", err)
	}
}
