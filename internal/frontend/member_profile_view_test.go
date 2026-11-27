package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func profileViewFixture() MemberProfileView {
	return MemberProfileView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "QA-VIEW-SID", SiteName: "QA native site", Lang: "0",
			Navigation: &NativeAccountNavigation{State: NativeAccountMember,
				LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000&sid=QA-VIEW-SID",
				LogoutURL: LogoutPath + "?siteid=1000&sid=QA-VIEW-SID", RegistrationPendingReason: "QA module pending"}},
		Outcome: MemberProfileViewReady, Variant: MemberProfileViewHTML, TargetUserID: "102",
		Home: BookListLink{Key: "home", Label: "QA home", URL: "/wapindex.html?siteid=1000"},
		Data: &MemberProfileViewData{UserID: "102", MoneyName: "QA coins", Money: "12.50", Experience: "321", Permissions: "QA public permission label",
			Signature:        MemberProfileViewValue{Content: &BookViewContent{HTML: `<b>QA signature</b>`}},
			Avatar:           MemberProfileViewValue{Content: &BookViewContent{HTML: `<img src="/images/avatar.gif" alt="QA avatar">`}},
			UserIDDecoration: MemberProfileViewValue{Content: &BookViewContent{HTML: `<img src="/images/time.gif" alt="QA time badge">`}},
			Nickname:         MemberProfileViewValue{Text: "QA nickname"}, Level: MemberProfileViewValue{Text: "QA level"},
			Title: MemberProfileViewValue{Content: &BookViewContent{HTML: `<b>QA title</b>`}}, Identity: MemberProfileViewValue{Text: "QA identity"},
			Medals: MemberProfileViewValue{Content: &BookViewContent{HTML: `<img src="/images/medal.gif" alt="QA medal">`}},
			Online: MemberProfileViewValue{Content: &BookViewContent{HTML: `<img src="/images/online.gif" alt="QA online">`}},
			Sex:    "QA selected sex", Age: "23", Region: "QA region", LoginDuration: "QA exact duration", RegisteredAt: "QA actual RegTime", LastActivityAt: "QA actual LastLoginTime",
			Height: "170", Weight: "60", Constellation: "QA zodiac", Hobbies: "QA actual hobbies", MaritalStatus: "QA marital", Occupation: "QA occupation",
			City: "QA city", Device: "QA actual device", AccountStatus: "QA account state",
			Contacts: &MemberProfileViewContactProjection{Visible: &MemberProfileViewVisibleContacts{QQ: "QA private QQ", Mobile: "QA private mobile", Email: "qa@example.test"}},
		},
	}
}

func profileViewAttribute(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func profileViewWalk(n *html.Node, visit func(*html.Node)) {
	visit(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		profileViewWalk(child, visit)
	}
}

func profileViewRender(t *testing.T, view MemberProfileView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderMemberProfileView(&body, view); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func TestMemberProfileViewOriginalHTMLAll28FieldsAndOperations(t *testing.T) {
	body := profileViewRender(t, profileViewFixture())
	for _, removed := range []string{"kl-native-card", "<h1", "<dl", "<form", "<table"} {
		if strings.Contains(body, removed) {
			t.Fatal("profile was redesigned instead of preserving original lines", removed)
		}
	}
	if !strings.Contains(body, `<div class="subtitle">`) || !strings.Contains(body, `<div class="content">`) ||
		!strings.Contains(body, `<div class="btBox"><div class="bt2">`) ||
		!strings.Contains(body, `href="javascript:window.history.back();"`) {
		t.Fatal("original subtitle/content/history-return/bottom bar missing")
	}
	keys := []string{"user-id", "nickname", "money", "experience", "level", "title", "identity", "permissions", "medals", "sex", "age", "region", "online", "duration", "registered", "last-activity", "qq", "height", "weight", "constellation", "hobbies", "marital", "occupation", "city", "mobile", "device", "email", "account-status"}
	previous := strings.Index(body, `data-member-profile-view-slot="avatar"`)
	if strings.Index(body, `data-member-profile-view-slot="signature"`) >= previous {
		t.Fatal("original signature/portrait order changed")
	}
	for _, key := range keys {
		marker := `data-member-profile-view-field="` + key + `"`
		index := strings.Index(body, marker)
		if index <= previous || strings.Count(body, marker) != 1 {
			t.Fatal("original field omitted, duplicated or reordered", key)
		}
		previous = index
	}
	if strings.Count(body, `data-member-profile-view-field="`) != 28 ||
		strings.Index(body, `alt="QA time badge"`) >= strings.Index(body, `data-member-profile-view-field="nickname"`) {
		t.Fatal("28 original rows or user-ID duration decoration position changed")
	}
	for _, value := range []string{"QA private QQ", "QA private mobile", "qa@example.test", "QA actual device", "QA actual RegTime", "QA actual LastLoginTime", "12.50"} {
		if !strings.Contains(body, value) {
			t.Fatal("actual projected value lost or reformatted", value)
		}
	}
}

func TestMemberProfileViewContactsAreProducerProjectionNotRoleInference(t *testing.T) {
	view := profileViewFixture()
	view.Data.Permissions = "00 owner manager VIP"
	view.Data.Contacts = &MemberProfileViewContactProjection{Upgrade: &BookListLink{Key: "upgrade", Label: "QA upgrade", URL: "/bbs/togroupinfo.html?siteid=1000&sid=QA-VIEW-SID"}}
	body := profileViewRender(t, view)
	if strings.Count(body, `data-member-profile-view-link="upgrade"`) != 3 ||
		strings.Count(body, `href="/bbs/togroupinfo.html?siteid=1000&amp;sid=QA-VIEW-SID"`) != 3 {
		t.Fatal("three original contact upgrade operations missing or changed")
	}
	for _, secret := range []string{"QA private QQ", "QA private mobile", "qa@example.test"} {
		if strings.Contains(body, secret) {
			t.Fatal("display permission label accidentally granted contacts", secret)
		}
	}
	view.Data.Contacts.Upgrade.URL, view.Data.Contacts.Upgrade.PendingReason = "", "QA real upgrade capability unavailable"
	body = profileViewRender(t, view)
	if strings.Count(body, `data-member-profile-view-link="upgrade" aria-disabled="true"`) != 3 || strings.Contains(body, `href="/bbs/togroupinfo.html`) {
		t.Fatal("missing actual upgrade capability became a fake href")
	}
	view.Data.Permissions = "ordinary"
	view.Data.Contacts = &MemberProfileViewContactProjection{Visible: &MemberProfileViewVisibleContacts{}}
	body = profileViewRender(t, view)
	if strings.Contains(body, `data-member-profile-view-link="upgrade"`) {
		t.Fatal("renderer overruled the real contact projection for an ordinary viewer")
	}
}

func TestMemberProfileViewOriginalTextReturnsAndSIDAreExact(t *testing.T) {
	view := profileViewFixture()
	view.Variant = MemberProfileViewText
	view.UserInfoReturn = &BookListLink{Key: "userinfo", Label: "QA return", URL: "/bbs/userinfo.html?siteid=1000&touserid=102&backurl=%2Fbbs%2Fmodifyuserinfo.html%3Fsiteid%3D1000&sid=QA-VIEW-SID"}
	view.TextTail = &MemberProfileViewTextTail{}
	view.Home.URL += "&sid=QA-VIEW-SID"
	body := profileViewRender(t, view)
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	links := map[string]string{}
	profileViewWalk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			if key := profileViewAttribute(n, "data-member-profile-view-link"); key != "" {
				links[key] = profileViewAttribute(n, "href")
			}
		}
	})
	if strings.Contains(links["userinfo-top"], "sid=") || !strings.Contains(links["userinfo"], "sid=QA-VIEW-SID") ||
		links["home"] != view.Home.URL || strings.Count(body, `data-member-profile-view-field="`) != 28 {
		t.Fatal("original text top/bottom/home SID distinction or rows changed", links)
	}
	if strings.Contains(body, `data-member-profile-view-action="history-back"`) || strings.Contains(body, "<anchor>") || strings.Contains(body, "<wml") {
		t.Fatal("text variant became the HTML history operation or legacy WML")
	}
}

func TestMemberProfileViewRichAndOrdinaryValuesAreSafeAndUnchanged(t *testing.T) {
	view := profileViewFixture()
	view.Data.Nickname = MemberProfileViewValue{Text: `<img src=x onerror="alert(1)">`}
	view.Data.Contacts.Visible.Email = `"><script>alert(1)</script>`
	view.Data.Hobbies = "  QA_a_b  "
	body := profileViewRender(t, view)
	if strings.Contains(body, view.Data.Nickname.Text) || strings.Contains(body, view.Data.Contacts.Visible.Email) || strings.Contains(body, "<script>") ||
		!strings.Contains(body, `<b>QA signature</b>`) || !strings.Contains(body, "  QA_a_b  ") {
		t.Fatal("ordinary data was unsafe/mutated or valid rich content removed")
	}
}

func TestMemberProfileViewInvalidReadyDataFailsAtomically(t *testing.T) {
	for name, mutate := range map[string]func(*MemberProfileView){
		"missing data":        func(v *MemberProfileView) { v.Data = nil },
		"wrong target":        func(v *MemberProfileView) { v.TargetUserID = "103" },
		"noncanonical target": func(v *MemberProfileView) { v.TargetUserID = "0102" },
		"unknown variant":     func(v *MemberProfileView) { v.Variant = "CARD" },
		"no navigation":       func(v *MemberProfileView) { v.Navigation = nil },
		"no money name":       func(v *MemberProfileView) { v.Data.MoneyName = "" },
		"unresolved contacts": func(v *MemberProfileView) { v.Data.Contacts = nil },
		"ambiguous contacts": func(v *MemberProfileView) {
			v.Data.Contacts.Upgrade = &BookListLink{Key: "upgrade", Label: "QA", URL: "/bbs/togroupinfo.html?siteid=1000"}
		},
		"unsafe avatar":           func(v *MemberProfileView) { v.Data.Avatar.Content.HTML = `<img src="x" onerror="alert(1)">` },
		"ambiguous rich value":    func(v *MemberProfileView) { v.Data.Signature.Text = "QA duplicate" },
		"invalid text":            func(v *MemberProfileView) { v.Data.City = "bad\xff" },
		"missing home capability": func(v *MemberProfileView) { v.Home.URL = "" },
		"cross site home":         func(v *MemberProfileView) { v.Home.URL = "/wapindex.html?siteid=2000" },
		"private HTML home":       func(v *MemberProfileView) { v.Home.URL += "&sid=QA-VIEW-SID" },
		"private stylesheet":      func(v *MemberProfileView) { v.Stylesheets = []string{"/Template/default/default.css?sid=PRIVATE"} },
		"text missing return":     func(v *MemberProfileView) { v.Variant = MemberProfileViewText },
		"cross site upgrade": func(v *MemberProfileView) {
			v.Data.Contacts = &MemberProfileViewContactProjection{Upgrade: &BookListLink{Key: "upgrade", Label: "QA", URL: "/bbs/togroupinfo.html?siteid=2000"}}
		},
		"wrong SID upgrade": func(v *MemberProfileView) {
			v.Data.Contacts = &MemberProfileViewContactProjection{Upgrade: &BookListLink{Key: "upgrade", Label: "QA", URL: "/bbs/togroupinfo.html?siteid=1000&sid=WRONG"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			view := profileViewFixture()
			mutate(&view)
			var body bytes.Buffer
			if err := RenderMemberProfileView(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("invalid ready data emitted private or partial markup")
			}
		})
	}
}

func TestMemberProfileViewSafeOutcomesIgnoreStalePrivateProjection(t *testing.T) {
	for _, outcome := range []MemberProfileViewOutcome{MemberProfileViewDenied, MemberProfileViewNotFound, MemberProfileViewInvalid, MemberProfileViewLocked, MemberProfileViewPending} {
		view := profileViewFixture()
		view.Outcome = outcome
		view.Data.Contacts.Upgrade = &BookListLink{Key: "PRIVATE", URL: "unsafe"}
		view.Data.Avatar.Content.HTML = `<script>PRIVATE AVATAR</script>`
		view.CustomLayout = &NativePageLayout{Template: "PRIVATE INVALID CUSTOM"}
		view.UserInfoReturn = &BookListLink{Label: "PRIVATE RETURN", URL: "unsafe"}
		body := profileViewRender(t, view)
		for _, private := range []string{"QA private", "qa@example.test", "QA signature", "QA nickname", "QA actual", "PRIVATE", `data-member-profile-view-field="`, `data-member-profile-view-slot="avatar"`} {
			if strings.Contains(body, private) {
				t.Fatal("safe outcome leaked stale target data", outcome, private)
			}
		}
	}
}

func TestMemberProfileViewRendererDoesNotMutateProjection(t *testing.T) {
	view := profileViewFixture()
	before := profileViewFixture()
	profileViewRender(t, view)
	if !reflect.DeepEqual(view, before) {
		t.Fatal("renderer mutated original page/contact/rich-data projection")
	}
	view.Data.Contacts = &MemberProfileViewContactProjection{Upgrade: &BookListLink{Key: "upgrade", Label: "QA original label", PendingReason: "QA unavailable"}}
	profileViewRender(t, view)
	if view.Data.Contacts.Upgrade.Label != "QA original label" {
		t.Fatal("renderer mutated actual capability label")
	}
}

func TestMemberProfileViewTextTailPreservesActualVersionLanguageAdminProjection(t *testing.T) {
	view := profileViewFixture()
	view.Variant = MemberProfileViewText
	view.UserInfoReturn = &BookListLink{Key: "userinfo", Label: "QA return", URL: "/bbs/userinfo.html?siteid=1000&touserid=102"}
	view.TextTail = &MemberProfileViewTextTail{Parts: []MemberProfileViewTailPart{
		{Break: true}, {Text: "QA selected mode-"},
		{Link: &BookListLink{Key: "mode-2", Label: "QA alternate mode", URL: MemberProfileViewPath + "?siteid=1000&touserid=102&ver=2"}},
		{Text: "-"}, {Link: &BookListLink{Key: "choose-language", Label: "QA select language", PendingReason: "QA language capability unavailable"}},
		{Break: true}, {Link: &BookListLink{Key: "admin", Label: "QA admitted admin", URL: "/admin/login.html?siteid=1000&sid=QA-VIEW-SID"}},
	}}
	view.Data.Permissions = "ordinary public label"
	body := profileViewRender(t, view)
	if strings.Index(body, "QA selected mode-") <= strings.Index(body, `data-member-profile-view-link="home"`) ||
		!strings.Contains(body, `data-member-profile-view-link="admin"`) || !strings.Contains(body, `data-member-profile-view-link="choose-language" aria-disabled="true"`) {
		t.Fatal("original GetVS tail position/capabilities changed or visible role label overruled real producer")
	}
	if view.TextTail.Parts[2].Link.Label != "QA alternate mode" {
		t.Fatal("renderer mutated producer tail")
	}
	for _, mutate := range []func(*MemberProfileView){
		func(v *MemberProfileView) { v.TextTail = nil },
		func(v *MemberProfileView) {
			v.TextTail = &MemberProfileViewTextTail{Parts: []MemberProfileViewTailPart{{Text: "mixed", Break: true}}}
		},
		func(v *MemberProfileView) {
			v.TextTail = &MemberProfileViewTextTail{Parts: []MemberProfileViewTailPart{{Link: &BookListLink{Key: "admin", Label: "QA", URL: "/admin/login.html?siteid=2000"}}}}
		},
		func(v *MemberProfileView) {
			v.TextTail = &MemberProfileViewTextTail{Parts: []MemberProfileViewTailPart{{Link: &BookListLink{Key: "mode-2", Label: "QA", URL: MemberProfileViewPath + "?siteid=1000&touserid=103"}}}}
		},
	} {
		candidate := view
		mutate(&candidate)
		var output bytes.Buffer
		if err := RenderMemberProfileView(&output, candidate); err == nil || output.Len() != 0 {
			t.Fatal("unresolved/unsafe tail produced a partial ready page")
		}
	}
}
