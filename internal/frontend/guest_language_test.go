package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

func guestLanguageFixture(version string) GuestLanguageView {
	view := GuestLanguageView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "-" + version + "-29-1-804-360", SiteName: "site", Lang: "0"},
		Outcome: GuestLanguageReady, Version: version, Title: "多国语言", Prompt: "请选择"}
	for _, option := range []struct{ code, label string }{{"0", "中文简体"}, {"1", "中文繁体"}, {"2", "English"}} {
		values := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}, "sid": {guestLanguageSelectedSID(view.SID, option.code)}}
		view.Choices = append(view.Choices, GuestLanguageChoice{Code: option.code, Label: option.label, URL: "/wapindex.html?" + values.Encode()})
	}
	return view
}

func TestRenderGuestLanguageOriginalMarkupBranches(t *testing.T) {
	for _, tc := range []struct {
		version string
		markers []string
		absent  string
	}{{"1", []string{"<p><b>请选择:</b><br/>", "中文简体", "中文繁体", "English"}, "btBox"},
		{"2", []string{`<div class="subtitle"><b>请选择:</b></div>`, `class="btBox"><div class="bt3"`, "中文简体", "中文繁体", "English"}, "<p><b>"}} {
		var rendered bytes.Buffer
		if err := RenderGuestLanguage(&rendered, guestLanguageFixture(tc.version)); err != nil {
			t.Fatalf("version %s: %v", tc.version, err)
		}
		output := rendered.String()
		last := -1
		for _, marker := range tc.markers {
			at := strings.Index(output, marker)
			if at < 0 || at < last {
				t.Fatalf("version %s missing or reordered marker %q", tc.version, marker)
			}
			last = at
		}
		if strings.Contains(output, tc.absent) {
			t.Fatalf("version %s rendered wrong branch marker %q", tc.version, tc.absent)
		}
	}
}

func TestValidateGuestLanguageChoicesRetainAllSIDSegments(t *testing.T) {
	view := guestLanguageFixture("3")
	view.Choices[1].URL = strings.Replace(view.Choices[1].URL, "-3-29-1-804-360", "-3-29-1-999-360", 1)
	if err := ValidateGuestLanguageView(view); err == nil {
		t.Fatal("language link changed the selected UA segment")
	}
	view = guestLanguageFixture("3")
	view.Choices[1].URL += "&SITEID=other"
	if err := ValidateGuestLanguageView(view); err == nil {
		t.Fatal("language link accepted a case-variant conflicting site")
	}
}

func TestRenderGuestLanguageSiteRootChoicesWithoutSiteQuery(t *testing.T) {
	for _, prefix := range []string{"", "verifiedMember"} {
		view := guestLanguageFixture("3")
		view.SID = prefix + view.SID
		for i := range view.Choices {
			view.Choices[i].URL = "/?sid=" + url.QueryEscape(guestLanguageSelectedSID(view.SID, view.Choices[i].Code))
		}
		var rendered bytes.Buffer
		if err := RenderGuestLanguage(&rendered, view); err != nil {
			t.Fatalf("root choices with member prefix %q: %v", prefix, err)
		}
		for _, choice := range view.Choices {
			if !strings.Contains(rendered.String(), choice.URL) {
				t.Fatalf("root choice missing from rendered page: %q", choice.URL)
			}
		}
		valid := view.Choices[0].URL
		for _, invalid := range []string{
			strings.Replace(valid, "/?", "/wapindex.html?", 1),
			valid + "&siteid=other",
			valid + "&siteid=1000&SITEID=1000",
			valid + "&SID=wrong",
		} {
			view.Choices[0].URL = invalid
			if err := ValidateGuestLanguageView(view); err == nil {
				t.Fatalf("ambiguous or non-root missing-site choice accepted: %q", invalid)
			}
		}
	}
}
