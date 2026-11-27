package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// SOURCE_NOT_RUN: fixtures are display/service contracts, not real account QA.
func memberProfileTestContext() PageContext {
	return PageContext{SiteID: "1000", ClassID: "0", SID: "QA-HIDDEN-SID", SiteName: "QA native site", Lang: "2",
		Navigation: &NativeAccountNavigation{State: NativeAccountMember,
			LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000&sid=QA-HIDDEN-SID",
			LogoutURL: LogoutPath + "?siteid=1000&sid=QA-HIDDEN-SID", RegistrationPendingReason: "QA registration unavailable"}}
}

func memberProfileDetailsFixture() MemberProfileDetailsView {
	return MemberProfileDetailsView{PageContext: memberProfileTestContext(), Outcome: MemberProfileForm,
		Identity: &MemberProfileIdentity{UserID: "102", Username: "qa-member", Nickname: "QA nickname"},
		Form: &MemberProfileDetailsForm{ActionURL: MemberProfileDetailsPath,
			HiddenFields: []NativeHiddenField{{"siteid", "1000"}, {"classid", "0"}, {"sid", "QA-HIDDEN-SID"}, {"action", "gomod"}, {"csrf", "QA-HIDDEN-CSRF"}},
			Values: MemberProfileValues{Sex: "1", Age: "23", Height: "170", Weight: "60", Constellation: "QA zodiac", Hobbies: "a_b",
				MaritalStatus: "QA marital", Occupation: "QA job", City: "QA city", Mobile: "QA private mobile", QQ: "QA private QQ", Email: "qa@example.test", Remark: "QA signature"}},
		ReturnLinks: []BookListLink{{Key: "directory", Label: "QA back to settings", URL: MemberProfileDirectoryPath + "?siteid=1000"}}}
}

func memberProfileDirectoryFixture() MemberProfileDirectoryView {
	view := MemberProfileDirectoryView{PageContext: memberProfileTestContext(), Outcome: MemberProfileForm,
		OwnProfile:     BookListLink{Key: "own-profile", Label: "QA own profile", PendingReason: "QA real profile display service unavailable"},
		ReturnToMyFile: BookListLink{Key: "myfile", Label: "QA myfile", URL: MyFilePath + "?siteid=1000"},
		ReturnToHome:   BookListLink{Key: "home", Label: "QA home", URL: "/wapindex.html?siteid=1000"}}
	for _, key := range memberProfileItemOrder {
		link := BookListLink{Key: key, Label: "QA " + key, PendingReason: "QA real module unavailable"}
		if key == "details" {
			link.URL, link.PendingReason = MemberProfileDetailsPath+"?siteid=1000", ""
		}
		view.Items = append(view.Items, link)
	}
	return view
}

func memberProfileRender(t *testing.T, view MemberProfileDetailsView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderMemberProfileDetails(&body, view); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func memberProfileAtomicFailure(t *testing.T, view MemberProfileDetailsView) {
	t.Helper()
	var body bytes.Buffer
	if err := RenderMemberProfileDetails(&body, view); err == nil || body.Len() != 0 {
		t.Fatal("invalid profile emitted an apparently complete or partial page")
	}
}

func memberProfileDocument(t *testing.T, body string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func memberProfileWalk(node *html.Node, visit func(*html.Node)) {
	visit(node)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		memberProfileWalk(child, visit)
	}
}

func memberProfileAttribute(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func TestMemberProfileAllOriginalFieldsAndContextAreExact(t *testing.T) {
	view := memberProfileDetailsFixture()
	body := memberProfileRender(t, view)
	seen := map[string]int{}
	memberProfileWalk(memberProfileDocument(t, body), func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "input" || n.Data == "select" {
			name := memberProfileAttribute(n, "name")
			if name != "" {
				seen[name]++
			}
		}
		if n.Data == "a" && memberProfileAttribute(n, "data-member-profile-link") != "" {
			u, _ := url.Parse(memberProfileAttribute(n, "href"))
			if u != nil && strings.Contains(u.RawQuery, "QA-HIDDEN") {
				t.Fatal("SID/CSRF leaked into public navigation")
			}
		}
	})
	for _, name := range []string{"sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "qq", "email", "remark", "siteid", "classid", "sid", "action", "csrf", "submit"} {
		if seen[name] != 1 {
			t.Fatalf("field %s was omitted/duplicated", name)
		}
	}
	if len(seen) != 19 {
		t.Fatal("new input intents or invented profile fields were introduced")
	}
	if !strings.Contains(body, `name="mobile" value="QA private mobile"`) || !strings.Contains(body, `name="qq" value="QA private QQ"`) || !strings.Contains(body, `name="email" value="qa@example.test"`) {
		t.Fatal("authorized contacts no longer preserve original edit values")
	}
	if !strings.Contains(body, `name="aihao" value="a_b"`) {
		t.Fatal("frontend changed underscore storage input")
	}
	if strings.Contains(body, "update_mobile") || strings.Contains(body, "update_qq") || strings.Contains(body, "update_email") {
		t.Fatal("frontend changed contact-update semantics")
	}
	if !strings.Contains(body, `name="sid" value="QA-HIDDEN-SID"`) || !strings.Contains(body, `name="csrf" value="QA-HIDDEN-CSRF"`) {
		t.Fatal("frontend stripped real protected-form binding")
	}
	if !strings.Contains(body, "kl-native-search") {
		t.Fatal("shared visible search control is missing")
	}
}

func TestMemberProfileRendererNeverTruncatesOrRevalidatesBusinessInputs(t *testing.T) {
	view := memberProfileDetailsFixture()
	view.Form.Values.Remark = strings.Repeat("x", 260) + "\U0001F642"
	view.Form.Values.Age, view.Form.Values.Sex = "9223372036854775808", "2"
	view.Outcome, view.FieldErrors = MemberProfileInvalid, []MemberProfileFieldError{{"age", "integer"}}
	body := memberProfileRender(t, view)
	if !strings.Contains(body, view.Form.Values.Remark) || !strings.Contains(body, view.Form.Values.Age) {
		t.Fatal("frontend changed values that must be validated/truncated by real service")
	}
	if !strings.Contains(body, `<option value="2" selected>2</option>`) {
		t.Fatal("persisted nonstandard sex option was silently deleted")
	}
}

func TestMemberProfileOrdinaryValuesAreEscapedWithoutBusinessMutation(t *testing.T) {
	view := memberProfileDetailsFixture()
	view.Identity.Nickname = `<img src=x onerror="alert(1)">`
	view.Form.Values.Email = `"><script>alert(1)</script>`
	view.Form.Values.Remark = "  QA retained spaces  "
	body := memberProfileRender(t, view)
	if strings.Contains(body, view.Identity.Nickname) || strings.Contains(body, view.Form.Values.Email) || strings.Contains(body, "<script>") {
		t.Fatal("profile ordinary fields were not HTML escaped")
	}
	if !strings.Contains(body, `name="remark" value="  QA retained spaces  "`) {
		t.Fatal("renderer trimmed original input value")
	}
}

func TestMemberProfileSensitiveOutcomesStripAllPrivateData(t *testing.T) {
	for _, outcome := range []MemberProfileOutcome{MemberProfileDenied, MemberProfilePending, MemberProfilePasswordRequired, MemberProfilePasswordRejected} {
		view := memberProfileDetailsFixture()
		view.Outcome = outcome
		view.Receipt = &MemberProfileUpdateReceipt{UserID: "PRIVATE-RECEIPT"}
		view.CustomLayout = &NativePageLayout{Template: "PRIVATE INVALID CUSTOM TEMPLATE"}
		view.FieldErrors = []MemberProfileFieldError{{"PRIVATE-ERROR", "PRIVATE-CODE"}}
		if outcome == MemberProfilePasswordRequired || outcome == MemberProfilePasswordRejected {
			view.PasswordPrompt = &MemberPasswordPrompt{FormActionURL: MemberProfileDetailsPath, ClientIP: "127.0.0.1",
				HiddenFields: []NativeHiddenField{{"siteid", "1000"}, {"classid", "0"}, {"sid", "QA-HIDDEN-SID"}, {"csrf", "QA-GATE-CSRF"}}}
		}
		body := memberProfileRender(t, view)
		for _, private := range []string{"qa-member", "QA nickname", "QA private mobile", "QA private QQ", "qa@example.test", "QA signature", "PRIVATE-RECEIPT", "PRIVATE-ERROR", "PRIVATE INVALID"} {
			if strings.Contains(body, private) {
				t.Fatal("non-admitted profile branch leaked private values")
			}
		}
		if strings.Contains(body, `data-member-profile-slot="form"`) || strings.Contains(body, `data-member-profile-slot="identity"`) {
			t.Fatal("safe/password branch has private form or identity")
		}
		memberProfileWalk(memberProfileDocument(t, body), func(n *html.Node) {
			if n.Type == html.ElementNode && n.Data == "input" && memberProfileAttribute(n, "type") == "password" && memberProfileAttribute(n, "value") != "" {
				t.Fatal("password was reflected")
			}
			if n.Type == html.TextNode && strings.Contains(n.Data, "QA-HIDDEN") {
				t.Fatal("authentication binding leaked to visible text")
			}
		})
	}
}

func TestMemberProfileSuccessRequiresRealOwnerCommitAndReadBack(t *testing.T) {
	view := memberProfileDetailsFixture()
	view.Outcome = MemberProfileUpdated
	memberProfileAtomicFailure(t, view)
	view.Receipt = &MemberProfileUpdateReceipt{UserID: "102", Committed: true, ReadBackVerified: true}
	memberProfileRender(t, view)
	for _, mutate := range []func(*MemberProfileDetailsView){
		func(v *MemberProfileDetailsView) { v.Receipt.UserID = "103" },
		func(v *MemberProfileDetailsView) { v.Receipt.Committed = false },
		func(v *MemberProfileDetailsView) { v.Receipt.ReadBackVerified = false },
		func(v *MemberProfileDetailsView) { v.Outcome = MemberProfileForm },
	} {
		test := memberProfileDetailsFixture()
		test.Outcome = MemberProfileUpdated
		test.Receipt = &MemberProfileUpdateReceipt{UserID: "102", Committed: true, ReadBackVerified: true}
		mutate(&test)
		memberProfileAtomicFailure(t, test)
	}
}

func TestMemberProfileInvalidViewsFailAtomically(t *testing.T) {
	for name, mutate := range map[string]func(*MemberProfileDetailsView){
		"no identity":        func(v *MemberProfileDetailsView) { v.Identity = nil },
		"no navigation":      func(v *MemberProfileDetailsView) { v.Navigation = nil },
		"no form":            func(v *MemberProfileDetailsView) { v.Form = nil },
		"old form target":    func(v *MemberProfileDetailsView) { v.Form.ActionURL = "/bbs/ModifyInfo.aspx" },
		"changed site":       func(v *MemberProfileDetailsView) { v.Form.HiddenFields[0].Value = "2000" },
		"changed class":      func(v *MemberProfileDetailsView) { v.Form.HiddenFields[1].Value = "3" },
		"invented empty SID": func(v *MemberProfileDetailsView) { v.Form.HiddenFields[2].Value = "" },
		"wrong action":       func(v *MemberProfileDetailsView) { v.Form.HiddenFields[3].Value = "delete" },
		"missing CSRF":       func(v *MemberProfileDetailsView) { v.Form.HiddenFields = v.Form.HiddenFields[:4] },
		"empty CSRF":         func(v *MemberProfileDetailsView) { v.Form.HiddenFields[4].Value = " " },
		"password hidden": func(v *MemberProfileDetailsView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, NativeHiddenField{"password", "PRIVATE"})
		},
		"duplicate SID": func(v *MemberProfileDetailsView) {
			v.Form.HiddenFields = append(v.Form.HiddenFields, v.Form.HiddenFields[2])
		},
		"private return":    func(v *MemberProfileDetailsView) { v.ReturnLinks[0].URL += "&sid=PRIVATE" },
		"wrong site return": func(v *MemberProfileDetailsView) { v.ReturnLinks[0].URL = MemberProfileDirectoryPath + "?siteid=2000" },
		"unknown outcome":   func(v *MemberProfileDetailsView) { v.Outcome = "GUESS" },
		"raw error code": func(v *MemberProfileDetailsView) {
			v.Outcome = MemberProfileInvalid
			v.FieldErrors = []MemberProfileFieldError{{"age", "RAW PRIVATE SQL ERROR"}}
		},
		"invalid UTF8": func(v *MemberProfileDetailsView) { v.Form.Values.Email = "bad\xffvalue" },
	} {
		t.Run(name, func(t *testing.T) {
			view := memberProfileDetailsFixture()
			mutate(&view)
			memberProfileAtomicFailure(t, view)
		})
	}
}

func TestMemberProfileDirectoryRetainsAllEightModulesWithoutInventingCapabilities(t *testing.T) {
	view := memberProfileDirectoryFixture()
	var body bytes.Buffer
	if err := RenderMemberProfileDirectory(&body, view); err != nil {
		t.Fatal(err)
	}
	for _, key := range memberProfileItemOrder {
		if strings.Count(body.String(), `data-member-profile-link="`+key+`"`) != 1 {
			t.Fatal("directory dropped or duplicated original module")
		}
	}
	pending := 0
	memberProfileWalk(memberProfileDocument(t, body.String()), func(n *html.Node) {
		if n.Type == html.ElementNode && memberProfileAttribute(n, "data-member-profile-link") != "" && memberProfileAttribute(n, "aria-disabled") == "true" {
			pending++
		}
	})
	if pending != 8 {
		t.Fatal("pending editor/profile was turned into active navigation")
	}
	view.OwnProfile.URL, view.OwnProfile.PendingReason = "/bbs/userinfomore.html?siteid=1000&touserid=102", ""
	body.Reset()
	if err := RenderMemberProfileDirectory(&body, view); err != nil || !strings.Contains(body.String(), `href="/bbs/userinfomore.html?siteid=1000&amp;touserid=102"`) {
		t.Fatal("real own-profile navigation was not preserved", err)
	}
	for _, mutate := range []func(*MemberProfileDirectoryView){
		func(v *MemberProfileDirectoryView) { v.Items = v.Items[:7] },
		func(v *MemberProfileDirectoryView) { v.Items[0], v.Items[1] = v.Items[1], v.Items[0] },
		func(v *MemberProfileDirectoryView) { v.Items[4].URL = "/wapreg.html?siteid=1000" },
		func(v *MemberProfileDirectoryView) { v.OwnProfile.URL += "&sid=PRIVATE" },
	} {
		test := memberProfileDirectoryFixture()
		mutate(&test)
		body.Reset()
		if err := RenderMemberProfileDirectory(&body, test); err == nil || body.Len() != 0 {
			t.Fatal("invalid directory emitted a page")
		}
	}
	for _, outcome := range []MemberProfileOutcome{MemberProfileDenied, MemberProfilePending} {
		view := memberProfileDirectoryFixture()
		view.Outcome = outcome
		view.CustomLayout = &NativePageLayout{Template: "PRIVATE INVALID"}
		body.Reset()
		if err := RenderMemberProfileDirectory(&body, view); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.String(), "QA details") || strings.Contains(body.String(), "QA own profile") {
			t.Fatal("safe directory leaked account modules")
		}
	}
}
