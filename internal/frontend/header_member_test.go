package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func fixtureNativeHeaderMember() *NativeHeaderMemberPresentation {
	text := func(value string) *MyFileDisplayContent {
		return &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: value}}}
	}
	return &NativeHeaderMemberPresentation{
		Avatar: &MyFileDisplayImage{URL: "/UploadFiles/1000/member.png", Alt: "Member avatar"},
		Nickname: &MyFileDisplayContent{Parts: []MyFileDisplayPart{
			{Text: "Private <nickname> "},
			{Image: &MyFileDisplayImage{URL: "/Template/default/vip/vip4.gif", Alt: "Supplied VIP"}},
		}},
		UI0: text("42"), UI2: text("Supplied sex"),
		QuickLinks: []MyFileLink{
			{Key: "space", Label: "Space", URL: "/bbs/userinfo.html?siteid=1000&touserid=42&sid=test-only"},
			{Key: "posts", Label: "Posts", URL: "/bbs/book_list.html?siteid=1000&classid=0&action=search&type=pub&key=42"},
			{Key: "weibo", Label: "Weibo", PendingReason: "Original module not migrated"},
			{Key: "album", Label: "Album", PendingReason: "Original module not migrated"},
			{Key: "mail", Label: "Mail", PendingReason: "Original module not migrated"},
		},
	}
}

func fixtureNativeHeaderMemberPage() PageContext {
	page := homepageTestView().PageContext
	page.SID, page.Navigation, page.Header = "test-only", accountNavigationFixture(NativeAccountMember), fixtureNativeHeader()
	page.Header.Member = fixtureNativeHeaderMember()
	return page
}

func TestNativeHeaderMemberPreservesOriginalOrderAndDefaultCustomSlot(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := homepageTestView()
		view.PageContext = fixtureNativeHeaderMemberPage()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err != nil {
			t.Fatal(err)
		}
		header := accountHeader(t, body.String())
		last := -1
		for _, marker := range []string{`data-header-member`, `class="xk_user"`, `class="tx"`, `data-header-member-display="nickname"`,
			`Private &lt;nickname&gt;`, `vip4.gif`, `data-header-member-display="ui0"`, `data-header-member-display="ui2"`,
			`class="kl-native-header__member-exit"`, `/Template/default/img/userzx.png`, `class="xk_usercd"`,
			`data-header-member-link="space"`, `data-header-member-link="posts"`, `data-header-member-link="weibo"`,
			`data-header-member-link="album"`, `data-header-member-link="mail"`} {
			at := strings.Index(header, marker)
			if at <= last {
				t.Fatalf("original member sidebar missing/reordered %s", marker)
			}
			last = at
		}
		if strings.Count(header, `data-header-member-link=`) != 5 || strings.Count(header, `data-native-slot="header"`) != 1 ||
			strings.Count(header, `data-account-link="logout"`) != 1 || !strings.Contains(header, `aria-disabled="true"`) ||
			strings.Contains(header, "<p1>") || strings.Contains(header, "<y>") || strings.Contains(header, ".aspx") {
			t.Fatal("member sidebar omitted pending functionality or added legacy/protected slots")
		}
	}
}

func TestNativeHeaderMemberDeepCloneOwnsNestedDisplays(t *testing.T) {
	page := fixtureNativeHeaderMemberPage()
	before := CloneNativeHeaderMemberPresentation(page.Header.Member)
	cloned := ClonePageContext(page)
	layout, err := newPageLayout(page, "Title")
	if err != nil {
		t.Fatal(err)
	}
	page.Header.Member.Avatar.URL = "/changed.png"
	page.Header.Member.Nickname.Parts[0].Text = "changed"
	page.Header.Member.Nickname.Parts[1].Image.Alt = "changed"
	page.Header.Member.UI0.Parts[0].Text = "changed"
	page.Header.Member.UI2.Parts[0].Text = "changed"
	page.Header.Member.QuickLinks[0].Label = "changed"
	for _, member := range []*NativeHeaderMemberPresentation{cloned.Header.Member, layout.Header.Member} {
		if !reflect.DeepEqual(member, before) {
			t.Fatal("member sidebar retained producer slices/image pointers")
		}
	}
	if CloneNativeHeaderMemberPresentation(nil) != nil || ValidateNativeHeaderMemberPresentation(nil) != nil {
		t.Fatal("nil sidebar fallback changed")
	}
}

func TestNativeHeaderMemberRejectsIncompleteOrUnsafeLateValuesAtomically(t *testing.T) {
	for _, mutate := range []func(*NativeHeaderMemberPresentation){
		func(m *NativeHeaderMemberPresentation) { m.UI0 = nil },
		func(m *NativeHeaderMemberPresentation) { m.Nickname.Parts[1].Text = "ambiguous image" },
		func(m *NativeHeaderMemberPresentation) { m.Avatar.URL = "javascript:alert(1)" },
		func(m *NativeHeaderMemberPresentation) { m.Avatar.URL += "?%73id=private" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks = m.QuickLinks[:4] },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[4].Key = "space" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[4].PendingReason = "" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[0].URL = "/bbs/userinfo.aspx?siteid=1000" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[0].URL = "/bbs/userinfo.html?siteid=2000" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[0].URL += "&SITEID=2000" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[0].URL += "&SID=other" },
		func(m *NativeHeaderMemberPresentation) {
			m.QuickLinks[0].URL = "/bbs/userinfo.html?siteid=1000&sid=other"
		},
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[0].URL += "&%63SRFToken=private" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[0].URL += "&PassWD=private" },
		func(m *NativeHeaderMemberPresentation) { m.QuickLinks[0].URL += "&SessionID=private" },
		func(m *NativeHeaderMemberPresentation) {
			m.QuickLinks[0].URL += "&backurl=%2Fmyfile.html%3Fsid%3Dprivate"
		},
	} {
		view := homepageTestView()
		view.PageContext = fixtureNativeHeaderMemberPage()
		mutate(view.Header.Member)
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("invalid member sidebar emitted a partial document")
		}
	}
}

func TestNativeHeaderMemberCannotAuthenticateGuestOrUnconfirmedSID(t *testing.T) {
	for _, withGuest := range []bool{false, true} {
		view := homepageTestView()
		view.PageContext = fixtureNativeHeaderMemberPage()
		view.Navigation = nil
		if withGuest {
			view.Navigation = accountNavigationFixture(NativeAccountGuest)
		}
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("member display/SID was treated as identity confirmation")
		}
	}
}

func TestNativeHeaderMemberDeniedAndPasswordCustomReadsCannotLeak(t *testing.T) {
	for _, outcome := range []MyFileOutcome{MyFileDenied, MyFilePasswordRequired, MyFilePasswordRejected} {
		view := fixtureMyFileView()
		if myFilePasswordOutcome(outcome) {
			view = fixtureMyFilePasswordView()
		}
		view.PageContext, view.Outcome, view.Message = fixtureNativeHeaderMemberPage(), outcome, "Denied"
		before := ClonePageContext(view.PageContext)
		for _, custom := range []bool{false, true} {
			view.CustomLayout = nil
			if custom {
				view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), "</body>",
					`{{if .Layout.Header.Member}}PRIVATE LAYOUT MEMBER{{end}}{{if .Page.Header.Member}}PRIVATE PAGE MEMBER{{end}}</body>`, 1)}
			}
			var body bytes.Buffer
			if err := RenderMyFile(&body, view); err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{"Private &lt;nickname&gt;", "Supplied sex", "vip4.gif", "member.png", "PRIVATE LAYOUT MEMBER", "PRIVATE PAGE MEMBER", "data-header-member-link"} {
				if strings.Contains(body.String(), private) {
					t.Fatalf("denial/password shell leaked %s", private)
				}
			}
			if !reflect.DeepEqual(view.PageContext, before) {
				t.Fatal("privacy cleanup mutated producer context")
			}
			if myFilePasswordOutcome(outcome) && !strings.Contains(body.String(), `name="sid" value="test-only"`) {
				t.Fatal("sidebar cleanup broke the existing password form navigation contract")
			}
		}
	}
}

func TestNativeHeaderMemberCustomCannotTamperProtectedIdentity(t *testing.T) {
	view := homepageTestView()
	view.PageContext = fixtureNativeHeaderMemberPage()
	var baseline bytes.Buffer
	if err := RenderHomepage(&baseline, view); err != nil {
		t.Fatal(err)
	}
	layout, err := newPageLayout(view.PageContext, "Title")
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(baseline.String(), "Private &lt;nickname&gt;", "altered identity", 1)
	if err := validateLayoutDocument([]byte(changed), baseline.Bytes(), nativeLayoutData{Layout: layout}); err == nil {
		t.Fatal("custom shell altered private presentation inside the protected header")
	}
}

func TestNativeHeaderMemberPreservesEmptyOriginalAvatarAndNilFallback(t *testing.T) {
	view := homepageTestView()
	view.PageContext = fixtureNativeHeaderMemberPage()
	view.Header.Member.Avatar = nil
	var body bytes.Buffer
	if err := RenderHomepage(&body, view); err != nil || strings.Contains(accountHeader(t, body.String()), "64.gif") {
		t.Fatal("empty original UI18 invented a default avatar or failed")
	}
	view.Header.Member = nil
	body.Reset()
	if err := RenderHomepage(&body, view); err != nil || strings.Contains(body.String(), "data-header-member") ||
		!strings.Contains(body.String(), `data-account-link="logout"`) {
		t.Fatal("nil member producer broke the existing confirmed navigation fallback")
	}
}

func TestNativeHeaderMemberNicknameColorIsTypedTextOnly(t *testing.T) {
	for _, color := range []string{"", "f00", "12AbEF"} {
		for _, custom := range []bool{false, true} {
			view := homepageTestView()
			view.PageContext = fixtureNativeHeaderMemberPage()
			view.Header.Member.NicknameColor = color
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			cloned := ClonePageContext(view.PageContext)
			view.Header.Member.NicknameColor = "000"
			view.PageContext = cloned
			var body bytes.Buffer
			if err := RenderHomepage(&body, view); err != nil {
				t.Fatal(err)
			}
			header := accountHeader(t, body.String())
			if strings.Contains(header, "ZgotmplZ") || strings.Contains(header, "<font") ||
				strings.Contains(header, `data-header-member-part="image" style=`) {
				t.Fatal("nickname color escaped unsafely or changed VIP images")
			}
			if color == "" {
				if strings.Contains(header, `style="color:`) {
					t.Fatal("missing source color was invented")
				}
			} else if strings.Count(header, `style="color: #`+color+`"`) != 1 {
				t.Fatal("original nickname text color was lost or applied to ID/sex")
			}
		}
	}
}

func TestNativeHeaderMemberNicknameRejectsArbitraryCSSAtomically(t *testing.T) {
	for _, color := range []string{"red", "#f00", "ff", "12345", "12345678", "ff0000;", "url(x)", "abc\n", "ab\x00", "GGG"} {
		view := homepageTestView()
		view.PageContext = fixtureNativeHeaderMemberPage()
		view.Header.Member.NicknameColor = color
		var body bytes.Buffer
		if err := RenderHomepage(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("invalid nickname color emitted a partial document")
		}
	}
}

func TestNativeHeaderMemberKeepsOriginalEmptyHeadDirectoryURL(t *testing.T) {
	view := homepageTestView()
	view.PageContext = fixtureNativeHeaderMemberPage()
	view.Header.Member.Avatar.URL = "/bbs/head/"
	var body bytes.Buffer
	if err := RenderHomepage(&body, view); err != nil ||
		!strings.Contains(accountHeader(t, body.String()), `src="/bbs/head/"`) || strings.Contains(body.String(), "64.gif") {
		t.Fatal("original empty headimg URL was dropped or replaced with a default")
	}
}
