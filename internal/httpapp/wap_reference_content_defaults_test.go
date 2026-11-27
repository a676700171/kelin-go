package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceContentBindingsAreLazyAndKeepOldSteps(t *testing.T) {
	user := auth.NewWAPUserModel()
	s := &auth.WAPLoadBodyState{User: user}
	calls := 0
	base := auth.WAPHomepageSteps{}
	base.Body.User.SetNumber = func(model any, name string, value int64) error {
		calls++
		if model != user || name != "MaxPerPage_Content" || value != 60001 {
			t.Fatal(model, name, value)
		}
		user.MaxPerPageContent = value
		return nil
	}
	f := LegacyFlow{}
	bound, _ := f.bindReferenceLayout(context.Background(), s, nil, base)
	if base.Body.GuestPresentation != nil || calls != 0 || user.MaxPerPageContent != 0 || bound.Body.GuestPresentation == nil {
		t.Fatal("binding mutated old account steps or initialized guest eagerly")
	}
	if err := bound.Body.GuestPresentation(s, bound.Body.User); err != nil || calls != 1 || user.MaxPerPageContent != 60001 {
		t.Fatal(err, calls, user.MaxPerPageContent)
	}
	page := auth.WAPBookViewPageSteps{}
	ref := f.bindReferenceBookNavigation(page)
	if page.Business.Charge.ReplyDeniedMessage != nil || ref.Business.Charge.ReplyDeniedMessage == nil {
		t.Fatal("reference denial hook leaked into old steps")
	}
	message, err := ref.Business.Charge.ReplyDeniedMessage()
	if err != nil || message.String() != "<span class=\"infoTip\">\u6b64\u5904\u5185\u5bb9\u88ab\u9690\u85cf\uff0c\u8bc4\u8bba\u540e\u624d\u80fd\u67e5\u770b\u3002</span>" {
		t.Fatal(message, err)
	}
}

func TestWAPReferenceContentBindingsPreserveExplicitCallbacks(t *testing.T) {
	stop := errors.New("custom display boundary")
	guestCalls, messageCalls := 0, 0
	base := auth.WAPHomepageSteps{}
	base.Body.GuestPresentation = func(*auth.WAPLoadBodyState, auth.WAPBodyUserSteps) error {
		guestCalls++
		return stop
	}
	page := auth.WAPBookViewPageSteps{}
	page.Business.Charge.ReplyDeniedMessage = func() (legacy.Text, error) {
		messageCalls++
		return nil, stop
	}
	f := LegacyFlow{}
	bound, _ := f.bindReferenceLayout(context.Background(), nil, nil, base)
	ref := f.bindReferenceBookNavigation(page)
	if guestCalls != 0 || messageCalls != 0 {
		t.Fatal("eager callback")
	}
	if err := bound.Body.GuestPresentation(nil, auth.WAPBodyUserSteps{}); err != stop || guestCalls != 1 {
		t.Fatal(err, guestCalls)
	}
	if value, err := ref.Business.Charge.ReplyDeniedMessage(); value != nil || err != stop || messageCalls != 1 {
		t.Fatal(value, err, messageCalls)
	}
}
