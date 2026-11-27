package frontend

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var memberProfileForcedFullWidthCSS = regexp.MustCompile(`(?i)(?:^|[;{}])\s*width\s*:\s*100%\s*(?:!important\s*)?(?:[;}]|$)`)

func TestMemberProfileOriginalDetailsStructureAndCurrentSexFirst(t *testing.T) {
	for _, sex := range []string{"0", "1", "2"} {
		view := memberProfileDetailsFixture()
		view.Form.Values.Sex = sex
		body := memberProfileRender(t, view)
		for _, removed := range []string{"kl-native-card", "<h1", "<dl", "kl-native-field", "<button"} {
			if strings.Contains(body, removed) {
				t.Fatalf("redesigned profile component remains: %s", removed)
			}
		}
		if !strings.Contains(body, `<div class="subtitle"`) || !strings.Contains(body, `<div class="btBox"><div class="bt1">`) ||
			!strings.Contains(body, `<input class="btn" type="submit" name="submit" value="`) {
			t.Fatal("original profile subtitle/return/submit structure missing")
		}
		var forms, identityInForm int
		var options []string
		memberProfileWalk(memberProfileDocument(t, body), func(n *html.Node) {
			if n.Type != html.ElementNode {
				return
			}
			if n.Data == "form" && memberProfileAttribute(n, "name") == "f" {
				forms++
				memberProfileWalk(n, func(child *html.Node) {
					if memberProfileAttribute(child, "data-member-profile-slot") == "identity" {
						identityInForm++
					}
				})
			}
			if n.Data == "option" && n.Parent != nil && memberProfileAttribute(n.Parent, "name") == "sex" {
				options = append(options, memberProfileAttribute(n, "value"))
			}
		})
		if forms != 1 || identityInForm != 1 || strings.Join(options, ",") != sex+",1,0" {
			t.Fatal("identity moved outside original single form or current sex first option changed", forms, identityInForm, options)
		}
	}
}

func TestMemberProfileOriginalFieldsRemainInlineAndOrdered(t *testing.T) {
	body := memberProfileRender(t, memberProfileDetailsFixture())
	previous := strings.Index(body, `data-member-profile-slot="identity"`)
	for _, name := range []string{"sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "qq", "email", "remark"} {
		index := strings.Index(body, `id="member-profile-`+name+`"`)
		if index <= previous {
			t.Fatal("original field order changed", name)
		}
		previous = index
	}
	css, err := memberProfileAssets.ReadFile("assets/member-profile.css")
	if err != nil || !strings.Contains(string(css), "height: 32px") {
		t.Fatal("compact controls missing", err)
	}
	for _, redesign := range []string{"display: grid", "grid-template-columns", "border-radius", "background:"} {
		if strings.Contains(string(css), redesign) {
			t.Fatal("profile CSS overrides original arrangement or skin", redesign)
		}
	}
	if memberProfileForcedFullWidthCSS.Match(css) {
		t.Fatal("profile CSS forces full-width fields instead of original inline controls")
	}
	for _, fixture := range []struct {
		name, css string
		forced    bool
	}{
		{"max width only", `.field { max-width: 100%; }`, false},
		{"inline and max width", `.field { display: inline; max-width: 100%; width: auto; }`, false},
		{"full width", `.field { width: 100%; }`, true},
		{"compact declaration", `.field{width:100%}`, true},
		{"full width important", `.field { WIDTH : 100% !important; max-width: 100%; }`, true},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			if got := memberProfileForcedFullWidthCSS.MatchString(fixture.css); got != fixture.forced {
				t.Fatal("CSS property match confused width with max-width", fixture.css, got)
			}
		})
	}
}

func TestMemberProfileOriginalDirectoryEightRowsUAAndReturns(t *testing.T) {
	view := memberProfileDirectoryFixture()
	view.DeviceDescription = &BookViewContent{HTML: `<b>QA actual device</b>`}
	var body bytes.Buffer
	if err := RenderMemberProfileDirectory(&body, view); err != nil {
		t.Fatal(err)
	}
	text := body.String()
	if strings.Contains(text, "kl-native-card") || strings.Contains(text, "<small>") ||
		!strings.Contains(text, `<div class="btBox"><div class="bt2">`) {
		t.Fatal("directory remains redesigned or missing original lower bar")
	}
	previous := -1
	for _, key := range memberProfileItemOrder {
		index := strings.Index(text, `data-member-profile-link="`+key+`"`)
		if index <= previous {
			t.Fatal("original eight module row order changed", key)
		}
		previous = index
	}
	deviceIndex := strings.Index(text, "QA actual device")
	profileIndex := strings.Index(text, `data-member-profile-link="own-profile"`)
	myfileIndex := strings.Index(text, `data-member-profile-link="myfile"`)
	homeIndex := strings.Index(text, `data-member-profile-link="home"`)
	if deviceIndex <= previous || profileIndex <= deviceIndex || myfileIndex <= profileIndex || homeIndex <= myfileIndex {
		t.Fatal("original UA/profile/up/home locations changed")
	}
	if view.Items[0].Label != "QA password" || view.ReturnToMyFile.Label != "QA myfile" {
		t.Fatal("renderer mutated supplied links")
	}
}

func TestMemberProfileOriginalDirectoryUnsafeUAAndMissingHomeFailAtomically(t *testing.T) {
	for _, mutate := range []func(*MemberProfileDirectoryView){
		func(v *MemberProfileDirectoryView) {
			v.DeviceDescription = &BookViewContent{HTML: `<img src="x" onerror="alert(1)">`}
		},
		func(v *MemberProfileDirectoryView) { v.ReturnToHome = BookListLink{} },
		func(v *MemberProfileDirectoryView) { v.ReturnToHome.URL = "/wapindex.html?siteid=2000" },
		func(v *MemberProfileDirectoryView) { v.ReturnToHome.URL += "&sid=private" },
	} {
		view := memberProfileDirectoryFixture()
		mutate(&view)
		var body bytes.Buffer
		if err := RenderMemberProfileDirectory(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("invalid UA/navigation emitted a partial directory")
		}
	}
}

func TestMemberProfileOriginalSuccessAndErrorTipLocations(t *testing.T) {
	view := memberProfileDetailsFixture()
	view.Outcome = MemberProfileUpdated
	view.Receipt = &MemberProfileUpdateReceipt{UserID: "102", Committed: true, ReadBackVerified: true}
	body := memberProfileRender(t, view)
	if !strings.Contains(body, `<div class="tip" role="status"><b>`) ||
		strings.Index(body, `role="status"`) >= strings.Index(body, `data-member-profile-slot="form"`) {
		t.Fatal("original success tip missing or misplaced")
	}
	view = memberProfileDetailsFixture()
	view.Outcome, view.FieldErrors = MemberProfileInvalid, []MemberProfileFieldError{{Field: "age", Code: "integer"}}
	body = memberProfileRender(t, view)
	if !strings.Contains(body, `<div class="tip" role="alert">`) ||
		strings.Index(body, `role="alert"`) >= strings.Index(body, `data-member-profile-slot="form"`) {
		t.Fatal("original error tip missing or misplaced")
	}
}

func TestMemberProfileOriginalMemberLinksKeepConfirmedSIDAndDeviceBackURL(t *testing.T) {
	view := memberProfileDirectoryFixture()
	view.Items[1].URL, view.Items[1].PendingReason = "/bbs/modifynick.html?siteid=1000&sid=QA-HIDDEN-SID", ""
	view.Items[7].URL, view.Items[7].PendingReason = "/wapstyle/mobileua.html?siteid=1000&backurl=%2Fbbs%2Fmodifyuserinfo.html%3Fsiteid%3D1000", ""
	var body bytes.Buffer
	if err := RenderMemberProfileDirectory(&body, view); err != nil {
		t.Fatal("original confirmed member/device navigation rejected", err)
	}
	if !strings.Contains(body.String(), `href="/bbs/modifynick.html?siteid=1000&amp;sid=QA-HIDDEN-SID"`) ||
		!strings.Contains(body.String(), `backurl=%2Fbbs%2Fmodifyuserinfo.html%3Fsiteid%3D1000`) {
		t.Fatal("renderer stripped original required navigation fields")
	}
	for _, mutate := range []func(*MemberProfileDirectoryView){
		func(v *MemberProfileDirectoryView) { v.Items[1].URL = "/bbs/modifynick.html?siteid=1000&sid=WRONG" },
		func(v *MemberProfileDirectoryView) { v.Items[1].URL += "&sid=QA-HIDDEN-SID" },
		func(v *MemberProfileDirectoryView) {
			v.Items[1].URL = "/bbs/modifynick.html?siteid=1000&SID=QA-HIDDEN-SID"
		},
		func(v *MemberProfileDirectoryView) {
			v.Items[7].URL = "/wapstyle/mobileua.html?siteid=1000&backurl=%2Fbbs%2Fmodifyuserinfo.html%3Fsiteid%3D2000"
		},
		func(v *MemberProfileDirectoryView) {
			v.Stylesheets = []string{"/Template/default/default.css?sid=PRIVATE"}
		},
	} {
		candidate := view
		candidate.Items = append([]BookListLink(nil), view.Items...)
		mutate(&candidate)
		body.Reset()
		if err := RenderMemberProfileDirectory(&body, candidate); err == nil || body.Len() != 0 {
			t.Fatal("wrong/duplicate member SID or unsafe public context emitted a page")
		}
	}
}
