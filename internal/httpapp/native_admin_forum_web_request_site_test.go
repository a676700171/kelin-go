package httpapp

import (
	"encoding/json"
	"errors"
	"net/url"
	"testing"
)

func TestNativeAdminForumWebRequestSiteLeadingZeroAndWhitespaceEcho(t *testing.T) {
	for _, raw := range []string{"0007", " 0007 ", "\t0007\t"} {
		query := url.Values{"tositeid": {raw}}.Encode()
		f, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, query, nil), NativeAdminForumWebContentControls{}, true, 12, "")
		if err != nil || c.RequestSiteID != raw || c.SiteID != raw || f.SiteID == nil || *f.SiteID != 7 || f.ScopeSiteID != 12 {
			t.Fatal(raw, f, c, err)
		}
	}
}

func TestNativeAdminForumWebRequestSiteSearchTextboxRemainsIndependent(t *testing.T) {
	form := url.Values{"bt_DoSearch": {"search"}, "TextBox3": {"9"}}
	f, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "tositeid=0007&classid=0010", form), NativeAdminForumWebContentControls{}, true, 12, "")
	if err != nil || !f.SearchEvent || c.RequestSiteID != "0007" || c.SiteID != "9" || c.RequestClassID != "0010" || f.SiteID == nil || *f.SiteID != 9 || f.ClassID != nil {
		t.Fatal(f, c, err)
	}
}

func TestNativeAdminForumWebRequestSiteFormPrecedenceEmptyFallbackAndWhitespace(t *testing.T) {
	for _, test := range []struct{ form, want string }{
		{"0008", "0008"},
		{"", "0007"},
		{" ", " "},
	} {
		form := url.Values{"tositeid": {test.form}, "TextBox3": {"9"}, "bt_DoSearch": {"search"}}
		f, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "tositeid=0007", form), NativeAdminForumWebContentControls{}, true, 12, "")
		if err != nil || c.RequestSiteID != test.want || c.SiteID != "9" || f.SiteID == nil || *f.SiteID != 9 {
			t.Fatal(test, f, c, err)
		}
	}
}

func TestNativeAdminForumWebRequestSiteMissingRequestClearsPersistedEcho(t *testing.T) {
	state := NativeAdminForumWebContentControls{RequestSiteID: "old-site", SiteID: "9", RequestClassID: "old-class"}
	f, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "", nil), state, true, 12, "")
	if err != nil || c.RequestSiteID != "" || c.RequestClassID != "" || c.SiteID != "9" || f.SiteID == nil || *f.SiteID != 9 {
		t.Fatal(f, c, err)
	}
}

func TestNativeAdminForumWebRequestSiteScopedNeverUsesGlobalEcho(t *testing.T) {
	state := NativeAdminForumWebContentControls{RequestSiteID: "old-site"}
	f, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "", nil), state, false, 12, "")
	if err != nil || c.RequestSiteID != "" || f.SiteID != nil || f.ScopeSiteID != 12 {
		t.Fatal(f, c, err)
	}
	_, _, err = nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "tositeid=0007", nil), state, false, 12, "")
	if !errors.Is(err, ErrNativeAdminForumWebContentInput) {
		t.Fatal("scoped route admitted global request alias", err)
	}
}

func TestNativeAdminForumWebRequestSiteUsesExistingToHtmKLInWithoutTextboxReplacement(t *testing.T) {
	form := url.Values{"bt_DoSearch": {"search"}, "TextBox3": {"9"}}
	f, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "tositeid=0007", form), NativeAdminForumWebContentControls{}, true, 12, "00")
	if err != nil || c.RequestSiteID != "*07" || c.SiteID != "9" || f.SiteID == nil || *f.SiteID != 9 {
		t.Fatal(f, c, err)
	}
}

func TestNativeAdminForumWebRequestSiteBindUsesSameOnePassEchoAsBefore(t *testing.T) {
	_, c, err := nativeAdminForumWebContentInputs(nativeAdminForumWebContentTestValues(t, "tositeid=0007", nil), NativeAdminForumWebContentControls{}, true, 12, "00")
	// Existing bind numeric parsing rejects the filtered value; the echo is not
	// integerized or re-filtered merely to make this branch pass.
	if !errors.Is(err, ErrNativeAdminForumWebContentInput) || c.RequestSiteID != "*07" || c.SiteID != "*07" {
		t.Fatal(c, err)
	}
}

func TestNativeAdminForumWebRequestSiteSessionJSONAndPresentationCopy(t *testing.T) {
	state := NativeAdminForumWebContentControls{RequestSiteID: " 0007 ", SiteID: "9"}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var restored NativeAdminForumWebContentControls
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	p := NativeAdminForumWebContentPresentation{Controls: restored}
	p.Controls.RequestSiteID = "changed"
	if restored.RequestSiteID != state.RequestSiteID || restored.SiteID != "9" {
		t.Fatal("request echo did not persist by value", state, restored)
	}
}
