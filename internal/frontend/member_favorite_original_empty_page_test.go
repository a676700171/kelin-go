package frontend

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func memberFavoriteOriginalEmptyFixture(variant string, rowsNull bool) MemberFavoriteView {
	view := memberFavoriteFixture(MemberFavoriteList)
	view.OriginalPage, view.Variant, view.RowsNull = "0", variant, rowsNull
	view.Items = nil
	if !rowsNull {
		view.Items = []MemberFavoriteItem{}
	}
	view.ListForm.Key = "actual search with no matching rows"
	return view
}

func TestMemberFavoriteOriginalZeroPageOnlyForConfirmedNullOrEmptyList(t *testing.T) {
	for _, variant := range []string{"HTML", "TEXT"} {
		for _, rowsNull := range []bool{true, false} {
			view := memberFavoriteOriginalEmptyFixture(variant, rowsNull)
			before, _ := json.Marshal(view)
			var out bytes.Buffer
			if err := RenderMemberFavorite(&out, view); err != nil {
				t.Fatal("real Count0/CheckCurrpage/List empty result rejected", variant, rowsNull, err)
			}
			if strings.Contains(out.String(), "data-favorite-row=") || view.OriginalPage != "0" || view.RowsNull != rowsNull || len(view.Items) != 0 {
				t.Fatal("empty result clamped, null state changed or row manufactured")
			}
			nullText := strings.Contains(out.String(), "\u6ca1\u6709\u8bb0\u5f55")
			if nullText != rowsNull {
				t.Fatal("original null-vs-nonnull-empty display branch changed", variant, rowsNull)
			}
			after, _ := json.Marshal(view)
			if !bytes.Equal(before, after) {
				t.Fatal("empty-list admission mutated producer DTO")
			}
		}
	}
}

func TestMemberFavoriteOriginalEmptyZeroRetainsSearchCategoryPageSIDAndNativeLinks(t *testing.T) {
	for _, rowsNull := range []bool{true, false} {
		view := memberFavoriteOriginalEmptyFixture("HTML", rowsNull)
		query := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}, "favtypeid": {view.FavTypeID}, "page": {"0"}, "sid": {view.SID}}
		view.Add.URL = "/bbs/favlist_add.html?" + query.Encode()
		query.Set("action", "delall")
		view.Clear.URL = "/bbs/favlist_del.html?" + query.Encode()
		before, _ := json.Marshal(view)
		var out bytes.Buffer
		if err := RenderMemberFavorite(&out, view); err != nil {
			t.Fatal(err)
		}
		for _, link := range []string{view.Add.URL, view.Clear.URL} {
			if !strings.Contains(out.String(), strings.ReplaceAll(link, "&", "&amp;")) {
				t.Fatal("actual original zero-page/native context link rewritten", link)
			}
		}
		if !strings.Contains(out.String(), view.ListForm.Key) || !strings.Contains(out.String(), "name=\"favtypeid\" value=\"3\"") {
			t.Fatal("actual empty search/category transport lost")
		}
		after, _ := json.Marshal(view)
		if !bytes.Equal(before, after) {
			t.Fatal("null flag/page/search/SID/category/native context changed")
		}
	}
}

func TestMemberFavoriteOriginalZeroCannotEscapeIntoOtherKindsOrNonemptyList(t *testing.T) {
	for _, kind := range []MemberFavoriteKind{MemberFavoriteOverview, MemberFavoriteList, MemberFavoriteAdd, MemberFavoriteMove, MemberFavoriteDelete} {
		view := memberFavoriteFixture(kind)
		view.OriginalPage = "0"
		for _, rowsNull := range []bool{false, true} {
			view.RowsNull = rowsNull
			var out bytes.Buffer
			out.WriteString("unchanged")
			if err := RenderMemberFavorite(&out, view); err == nil || out.String() != "unchanged" {
				t.Fatal("zero page escaped empty LIST-only scope", kind, rowsNull)
			}
		}
	}
	for _, page := range []string{"-1", "-0", "00", "+0", " 0", "0 ", "", "9223372036854775808"} {
		view := memberFavoriteOriginalEmptyFixture("HTML", true)
		view.OriginalPage = page
		var out bytes.Buffer
		out.WriteString("unchanged")
		if err := RenderMemberFavorite(&out, view); err == nil || out.String() != "unchanged" {
			t.Fatal("noncanonical/negative/out-of-range empty page accepted", page)
		}
	}
}

func TestMemberFavoriteOriginalEmptyZeroRetainsAdmissionContextAndReceiptGuards(t *testing.T) {
	for _, mutate := range []func(*MemberFavoriteView){
		func(v *MemberFavoriteView) { v.Admission = nil },
		func(v *MemberFavoriteView) { v.Admission.Granted = false },
		func(v *MemberFavoriteView) { v.Admission.OwnerUserID = "0" },
		func(v *MemberFavoriteView) { v.Navigation = nil },
		func(v *MemberFavoriteView) { v.Navigation.State = NativeAccountGuest },
		func(v *MemberFavoriteView) { v.SiteID = "0" },
		func(v *MemberFavoriteView) { v.ClassID = "-1" },
		func(v *MemberFavoriteView) { v.FavTypeID = "-1" },
		func(v *MemberFavoriteView) { v.Variant = "UNKNOWN" },
		func(v *MemberFavoriteView) { v.Home.URL = "/wapindex.html?siteid=1001" },
		func(v *MemberFavoriteView) { v.SourceReturn.URL = MyFilePath + "?siteid=1000&sid=foreign" },
		func(v *MemberFavoriteView) { v.Add.URL = "/bbs/favlist_add.html?siteid=1001&favtypeid=3" },
		func(v *MemberFavoriteView) {
			v.Clear.URL = "/bbs/favlist_del.html?siteid=1000&favtypeid=4&action=delall"
		},
		func(v *MemberFavoriteView) { v.Overview.URL = "/bbs/myfav.html?siteid=1001" },
		func(v *MemberFavoriteView) {
			v.Receipt = &MemberSocialReceipt{OwnerUserID: "42", Operation: "addfriend", Committed: true, ReadBackVerified: true}
		},
		func(v *MemberFavoriteView) { v.Feedback = MemberSocialFeedback{Info: "OK", Text: "forged success"} },
		func(v *MemberFavoriteView) { v.Outcome = MemberSocialSucceeded },
		func(v *MemberFavoriteView) {
			v.Outcome = MemberSocialDenied
			v.Admission = nil
			v.Feedback.Text = "actual denied"
		},
		func(v *MemberFavoriteView) {
			v.Outcome = MemberSocialPending
			v.Admission = nil
			v.Feedback.Text = "actual pending"
		},
	} {
		view := memberFavoriteOriginalEmptyFixture("HTML", true)
		mutate(&view)
		var out bytes.Buffer
		out.WriteString("unchanged")
		if err := RenderMemberFavorite(&out, view); err == nil || out.String() != "unchanged" {
			t.Fatal("empty zero widened actual owner/navigation/category/status/receipt guards")
		}
	}
}

func TestMemberFavoriteOriginalEmptyZeroCannotMixOverviewWriteOrInvalidPager(t *testing.T) {
	for _, mutate := range []func(*MemberFavoriteView){
		func(v *MemberFavoriteView) { v.AddForm = memberFavoriteFixture(MemberFavoriteAdd).AddForm },
		func(v *MemberFavoriteView) { v.MoveForm = memberFavoriteFixture(MemberFavoriteMove).MoveForm },
		func(v *MemberFavoriteView) { v.Confirmation = memberFavoriteFixture(MemberFavoriteDelete).Confirmation },
		func(v *MemberFavoriteView) { v.RecentItems = memberFavoriteFixture(MemberFavoriteOverview).RecentItems },
		func(v *MemberFavoriteView) { v.Categories = memberFavoriteFixture(MemberFavoriteOverview).Categories },
		func(v *MemberFavoriteView) { v.ListForm = nil },
		func(v *MemberFavoriteView) { v.Clear = nil },
		func(v *MemberFavoriteView) {
			v.TopPager = &MemberSocialPager{Summary: "actual zero", Links: []BookListLink{memberSocialFixtureLink("zero", "/bbs/favlist.html", map[string]string{"favtypeid": "3", "page": "0"})}}
		},
		func(v *MemberFavoriteView) {
			v.BottomPager = &MemberSocialPager{Summary: "actual zero", Links: []BookListLink{memberSocialFixtureLink("foreign", "/bbs/favlist.html", map[string]string{"favtypeid": "4", "page": "1"})}}
		},
	} {
		view := memberFavoriteOriginalEmptyFixture("HTML", false)
		mutate(&view)
		var out bytes.Buffer
		out.WriteString("unchanged")
		if err := RenderMemberFavorite(&out, view); err == nil || out.String() != "unchanged" {
			t.Fatal("LIST-only zero exception admitted mixed body or changed existing pager guard")
		}
	}
}

func TestMemberFavoriteOriginalPositivePagesAndExistingSocialEmptyPolicyStayUnchanged(t *testing.T) {
	for _, kind := range []MemberFavoriteKind{MemberFavoriteOverview, MemberFavoriteList, MemberFavoriteAdd, MemberFavoriteMove, MemberFavoriteDelete} {
		view := memberFavoriteFixture(kind)
		before, _ := json.Marshal(view)
		var out bytes.Buffer
		if err := RenderMemberFavorite(&out, view); err != nil {
			t.Fatal("original positive favorite path was changed", kind, err)
		}
		after, _ := json.Marshal(view)
		if view.OriginalPage != "2" || !bytes.Equal(before, after) {
			t.Fatal("original positive favorite DTO/page changed", kind)
		}
	}
	for _, variant := range []string{"HTML", "TEXT"} {
		view := memberSocialFixture(MemberSocialList)
		view.OriginalPage, view.Variant, view.RowsNull, view.Rows = "0", variant, true, nil
		var out bytes.Buffer
		if err := RenderMemberSocial(&out, view); err != nil || view.OriginalPage != "0" || !view.RowsNull {
			t.Fatal("existing sealed addfriend empty-page policy changed", variant, err)
		}
	}
}

func TestMemberFavoriteOriginalOptionalEmptyBoolDoesNotInventMutationOrClamp(t *testing.T) {
	base := memberSocialFixtureBase()
	base.OriginalPage = "0"
	if memberSocialBaseValidate(base, nil) == nil || memberSocialBaseValidate(base, nil, false) == nil || memberSocialBaseValidate(base, nil, true, true) == nil {
		t.Fatal("zero allowed without one explicit confirmed-empty context")
	}
	if err := memberSocialBaseValidate(base, nil, true); err != nil || base.OriginalPage != "0" {
		t.Fatal("explicit empty read-only READY policy failed or clamped", err)
	}
	for _, ops := range [][]string{{"goadd"}, {"gomod"}, {"godel"}, {"godelall"}, {"addfriend", "gomod"}} {
		if memberSocialBaseValidate(base, ops, true) == nil {
			t.Fatal("empty-read bool admitted a favorite mutation or mixed operation", ops)
		}
	}
	if err := memberSocialBaseValidate(base, []string{"addfriend"}, true); err != nil {
		t.Fatal("original social addfriend zero policy changed", err)
	}
	for _, outcome := range []MemberSocialOutcome{MemberSocialConfirm, MemberSocialInvalid, MemberSocialSucceeded, MemberSocialAdded, MemberSocialDenied, MemberSocialPending} {
		base.Outcome = outcome
		if memberSocialBaseValidate(base, nil, true) == nil {
			t.Fatal("empty read-only policy widened another outcome", outcome)
		}
	}
}

func TestMemberFavoriteOriginalEmptyZeroNeverFabricatesTotalRowsOrRowControls(t *testing.T) {
	view := memberFavoriteOriginalEmptyFixture("HTML", true)
	view.TopPager = &MemberSocialPager{Summary: "Actual Count0 original page0"}
	view.BottomPager = &MemberSocialPager{Summary: "Actual Count0 original page0"}
	var out bytes.Buffer
	if err := RenderMemberFavorite(&out, view); err != nil {
		t.Fatal(err)
	}
	if len(view.Items) != 0 || view.OriginalPage != "0" || !view.RowsNull || view.TopPager.Summary != "Actual Count0 original page0" || strings.Contains(out.String(), "data-favorite-row=") {
		t.Fatal("empty Count/List facts were replaced")
	}
	if strings.Count(out.String(), "Actual Count0 original page0") != 2 {
		t.Fatal("actual original empty pager summary lost")
	}
}
