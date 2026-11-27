package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func TestMemberSocialOriginalZeroPageOnlyForConfirmedEmptyList(t *testing.T) {
	for _, variant := range []string{"HTML", "TEXT"} {
		for _, null := range []bool{true, false} {
			view := memberSocialFixture(MemberSocialList)
			view.OriginalPage, view.Variant, view.RowsNull = "0", variant, null
			view.Rows = nil
			if !null {
				view.Rows = []MemberSocialRow{}
			}
			var out bytes.Buffer
			if err := RenderMemberSocial(&out, view); err != nil {
				t.Fatal("original zero-total CheckCurrpage result was rejected", variant, null, err)
			}
			if view.OriginalPage != "0" || view.RowsNull != null || strings.Contains(out.String(), `data-social-row=`) {
				t.Fatal("empty-list page was rewritten, collection state changed or rows manufactured")
			}
		}
	}
}

func TestMemberSocialOriginalZeroPageDoesNotRelaxOtherPagesOrIdentity(t *testing.T) {
	for _, kind := range []MemberSocialKind{MemberSocialList, MemberSocialRemark, MemberSocialDelete} {
		view := memberSocialFixture(kind)
		view.OriginalPage = "0"
		var out bytes.Buffer
		out.WriteString("unchanged")
		if RenderMemberSocial(&out, view) == nil || out.String() != "unchanged" {
			t.Fatal("nonempty LIST or another kind accepted original page zero", kind)
		}
	}
	for _, mutate := range []func(*MemberSocialView){
		func(v *MemberSocialView) { v.OriginalPage = "-1" },
		func(v *MemberSocialView) { v.OriginalPage = "+0" },
		func(v *MemberSocialView) { v.OriginalPage = "00" },
		func(v *MemberSocialView) { v.SiteID = "0" },
		func(v *MemberSocialView) { v.Admission.OwnerUserID = "0" },
		func(v *MemberSocialView) { v.Navigation.State = NativeAccountGuest },
		func(v *MemberSocialView) { v.Home.URL = "/wapindex.html?siteid=1001" },
		func(v *MemberSocialView) { v.SourceReturn.URL = "/myfile.html?siteid=1000&sid=foreign" },
	} {
		view := memberSocialFixture(MemberSocialList)
		view.OriginalPage, view.Rows, view.RowsNull = "0", nil, true
		mutate(&view)
		var out bytes.Buffer
		out.WriteString("unchanged")
		if RenderMemberSocial(&out, view) == nil || out.String() != "unchanged" {
			t.Fatal("empty-list exception relaxed canonical page, identity or navigation admission")
		}
	}
	for _, kind := range []MemberFavoriteKind{MemberFavoriteOverview, MemberFavoriteList, MemberFavoriteAdd, MemberFavoriteMove, MemberFavoriteDelete} {
		view := memberFavoriteFixture(kind)
		view.OriginalPage = "0"
		if ValidateMemberFavoriteView(view) == nil {
			t.Fatal("social LIST page-zero exception escaped into favorite pages", kind)
		}
	}
}

func TestMemberSocialProfilePendingIsExplicitAndKeepsOriginalNickname(t *testing.T) {
	view := memberSocialFixture(MemberSocialList)
	view.Rows[0].Profile.URL = ""
	view.Rows[0].Profile.PendingReason = "Actual native UserInfo route is not assembled"
	view.Rows[0].Nickname = "Actual <nickname>"
	var out bytes.Buffer
	if err := RenderMemberSocial(&out, view); err != nil {
		t.Fatal("actual unassembled profile route cannot display its explicit pending state", err)
	}
	body := out.String()
	if !strings.Contains(body, `<span class="member-social-pending" aria-disabled="true" title="Actual native UserInfo route is not assembled" data-link-key="profile">Actual &lt;nickname&gt;</span>`) || strings.Contains(body, `href=""`) {
		t.Fatal("pending profile fabricated a clickable route or lost original nickname/reason")
	}
	view.Rows[0].Profile.PendingReason = ""
	if ValidateMemberSocialView(view) == nil {
		t.Fatal("profile without actual URL or explicit pending reason was accepted")
	}
}

func TestMemberSocialProfilePendingDoesNotRelaxActiveTargetsOrOtherSlots(t *testing.T) {
	for _, mutate := range []func(*MemberSocialView){
		func(v *MemberSocialView) { v.Rows[0].Profile.URL = "/bbs/userinfo.html?siteid=1001&touserid=88" },
		func(v *MemberSocialView) { v.Rows[0].Profile.URL = "/bbs/userinfo.html?siteid=1000&touserid=99" },
		func(v *MemberSocialView) {
			v.Rows[0].Profile.URL = "/bbs/userinfo.html?siteid=1000&touserid=88&sid=foreign"
		},
		func(v *MemberSocialView) { v.Rows[0].Profile.PendingReason = "Cannot mix active and pending" },
		func(v *MemberSocialView) { v.Rows[0].TargetUserID = "0" },
		func(v *MemberSocialView) {
			v.SourceReturn.URL, v.SourceReturn.PendingReason = "", "Not a supported missing required return"
		},
	} {
		view := memberSocialFixture(MemberSocialList)
		mutate(&view)
		var out bytes.Buffer
		out.WriteString("unchanged")
		if RenderMemberSocial(&out, view) == nil || out.String() != "unchanged" {
			t.Fatal("profile pending changed active URL/target/SID or required other-slot guards")
		}
	}
	view := memberSocialFixture(MemberSocialList)
	var out bytes.Buffer
	if err := RenderMemberSocial(&out, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `data-link-key="profile">Actual friend</a>`) {
		t.Fatal("assembled profile no longer uses its original active nickname anchor")
	}
}
