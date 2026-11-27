package httpapp

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeMemberUserInfoRemainingPresenterMapsRichAndPendingOnce(t *testing.T) {
	presenter, input := nativeUserInfoPresentationFixture(t)
	input.Target.IDName = "/images/vip.png#red_options"
	input.Site.LvlNumer = "0_[img]/images/rank.gif[/img]_[img]/images/level.gif[/img]"
	data, pending, err := (NativeMemberUserInfoRemainingPresenter{presenter}).PresentNativeMemberUserInfo(context.Background(), input)
	if err != nil || pending || data == nil {
		t.Fatalf("completed projection not mapped: %v", err)
	}
	if data.Profile.LevelContent == nil || !strings.Contains(data.Profile.LevelContent.HTML, "/images/level.gif") ||
		data.Profile.RankContent == nil || !strings.Contains(data.Profile.RankContent.HTML, "/images/rank.gif") ||
		data.Profile.IdentityContent == nil || !strings.Contains(data.Profile.IdentityContent.HTML, "/images/vip.png") {
		t.Fatal("approved rich projections were flattened")
	}
	if data.GuestbookForm != nil || data.GuestbookFormPendingReason == "" || !data.SuppressNilGuestbookPlaceholder || data.Guestbook != nil {
		t.Fatal("missing real form/nil source list was fabricated")
	}
	if len(data.PendingSlots) == 0 || data.Pronoun != "\u4ed6" {
		t.Fatal("source pending slots or literal non-self were dropped")
	}
}

type nativeRemainingGuestbookForm struct{ calls int }

func (p *nativeRemainingGuestbookForm) NativeMemberUserInfoGuestbookForm(_ context.Context, input NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoGuestbookForm, error) {
	p.calls++
	return &frontend.MemberUserInfoGuestbookForm{ActionURL: NativeMemberGuestbookPath, HiddenFields: []frontend.NativeHiddenField{
		{Name: "action", Value: "add"}, {Name: "touserid", Value: input.TargetText.String()},
		{Name: "siteid", Value: input.Page.SiteID}, {Name: "classid", Value: input.Page.ClassID}, {Name: "sid", Value: input.Page.SID},
	}}, nil
}

func TestNativeMemberUserInfoRemainingPresenterKeepsActualTokenlessForm(t *testing.T) {
	presenter, input := nativeUserInfoPresentationFixture(t)
	form := &nativeRemainingGuestbookForm{}
	presenter.Guestbook, presenter.Routes[NativeMemberGuestbookPath] = form, true
	data, pending, err := (NativeMemberUserInfoRemainingPresenter{presenter}).PresentNativeMemberUserInfo(context.Background(), input)
	if err != nil || pending || data == nil || data.GuestbookForm == nil || form.calls != 1 || data.GuestbookFormPendingReason != "" {
		t.Fatalf("real form not consumed exactly once: %v, calls=%d", err, form.calls)
	}
	if len(data.GuestbookForm.HiddenFields) != 5 || data.GuestbookForm.HiddenFields[1].Value != "1001" {
		t.Fatal("form context changed")
	}
	for _, field := range data.GuestbookForm.HiddenFields {
		if field.Name == "csrf" || field.Name == "token" {
			t.Fatal("invented token inserted")
		}
	}
}

func TestNativeMemberUserInfoRemainingAdmissionRetainsLiteralSelf(t *testing.T) {
	for _, test := range []struct {
		viewer, target string
		self           bool
	}{{"01001", "1001", false}, {"01001", "01001", true}} {
		admission := nativeMemberUserInfoAdmission(1001, 1001, legacy.TextFromString(test.viewer), legacy.TextFromString(test.target))
		if admission.ViewerUserID != "1001" || admission.TargetUserID != "1001" || admission.ViewerUserIDText != test.viewer || admission.TargetUserIDText != test.target ||
			admission.SourceSelf == nil || *admission.SourceSelf != test.self || !admission.PageFlowCompleted {
			t.Fatalf("literal identity witness changed: %+v", admission)
		}
	}
}

func TestNativeMemberUserInfoRemainingPresenterDoesNotSuppressSourceFailure(t *testing.T) {
	presenter, input := nativeUserInfoPresentationFixture(t)
	input.Target.LatestProfileFieldsRead = false
	data, pending, err := (NativeMemberUserInfoRemainingPresenter{presenter}).PresentNativeMemberUserInfo(context.Background(), input)
	if err == nil || pending || data != nil {
		t.Fatal("incomplete source was converted to successful display")
	}
}
