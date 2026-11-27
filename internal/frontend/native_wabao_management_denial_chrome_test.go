package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func waBaoDenialChromeTestView() WaBaoManagementPasswordView {
	return WaBaoManagementPasswordView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "test-only", Lang: "0"},
		Page: WaBaoRebate, SourceVersion: "2", Prompt: WaBaoManagementRoleForbidden,
		DenialTitle: "actual show Tip", Denial: &HomepageContent{Template: `<b>actual denied</b><br/>`},
		DenialHomeURL: "/wapindex.html?siteid=1000", OriginalPromptConfirmed: true, TerminalConfirmed: true}
}

func waBaoDenialChromeBody(t *testing.T, page string) string {
	t.Helper()
	start := strings.Index(page, `<main id="main"`)
	end := strings.Index(page, `</main>`)
	if start < 0 || end < start {
		t.Fatal("terminal denial body missing")
	}
	return page[start : end+len(`</main>`)]
}

func TestWaBaoManagementDenialOriginalModernChromeAndLanguages(t *testing.T) {
	for _, c := range []struct{ lang, tips, back, home string }{
		{"0", "\u6e29\u99a8\u63d0\u793a\uff1a", "\u8fd4 \u56de", "\u8fd4\u56de\u9996\u9875"},
		{"1", "\u6e29\u99a8\u63d0\u793a\uff1a", "\u8fd4 \u56de", "\u8fd4\u56de\u9996\u9801"},
		{"2", "Tips:", "Go Back", "back Index"},
	} {
		v := waBaoDenialChromeTestView()
		v.Lang, v.DenialBackURL = c.lang, "/games/waBao/index.html?siteid=1000&classid=0"
		var out bytes.Buffer
		if err := RenderWaBaoManagementPassword(&out, v); err != nil {
			t.Fatal(err)
		}
		body, last := waBaoDenialChromeBody(t, out.String()), -1
		for _, marker := range []string{`class="subtitle">` + c.tips, `class="tip"><b>actual denied</b><br/>`,
			`class="btBox"><div class="bt1"><a href="/games/waBao/index.html?siteid=1000&amp;classid=0">` + c.back,
			`class="btBox"><div class="bt1"><a href="/wapindex.html?siteid=1000">` + c.home} {
			at := strings.Index(body, marker)
			if at <= last {
				t.Fatalf("original ShowTipInfo order or label differs: %s", marker)
			}
			last = at
		}
		if strings.Count(body, `class="btBox"`) != 2 || !strings.Contains(out.String(), `<title>actual show Tip - test-only</title>`) ||
			strings.Contains(body, "<form") || strings.Contains(body, "<input") || strings.Contains(body, "kl-native-card") ||
			strings.Contains(body, "kl-native-message") || strings.Contains(body, "ipline") || strings.Contains(body, ".aspx") ||
			strings.Contains(out.String(), `data-original-response-end="true"`) {
			t.Fatal("denial restored nonoriginal body or skipped default showDown")
		}
	}
}

func TestWaBaoManagementDenialMissingBackIsNotInvented(t *testing.T) {
	v := waBaoDenialChromeTestView()
	var out bytes.Buffer
	if err := RenderWaBaoManagementPassword(&out, v); err != nil {
		t.Fatal(err)
	}
	body := waBaoDenialChromeBody(t, out.String())
	if strings.Count(body, `class="btBox"`) != 1 || strings.Count(body, `<a `) != 1 ||
		strings.Contains(body, `rank_list`) || strings.Contains(body, `rank_list_back`) {
		t.Fatal("frontend fabricated an absent original Back link")
	}
}

func TestWaBaoManagementDenialCustomResponseEndAndActualTitle(t *testing.T) {
	v := waBaoDenialChromeTestView()
	v.DenialCustomLayout = &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`}
	before := v
	before.PageContext = ClonePageContext(v.PageContext)
	for i := 0; i < 2; i++ {
		var out bytes.Buffer
		if err := RenderWaBaoManagementPassword(&out, v); err != nil {
			t.Fatal(err)
		}
		body := waBaoDenialChromeBody(t, out.String())
		if !strings.Contains(out.String(), `<title>actual show Tip - test-only</title>`) ||
			!strings.Contains(out.String(), `data-original-response-end="true"></div>`) ||
			!strings.Contains(body, `class="subtitle"`) || !strings.Contains(body, `<b>actual denied</b><br/>`) ||
			!strings.Contains(body, `href="/wapindex.html?siteid=1000"`) || strings.Contains(body, "<form") {
			t.Fatal("custom ShowWEB_list lost complete view/title or restored skipped showDown")
		}
	}
	if !reflect.DeepEqual(v, before) {
		t.Fatal("denial renderer mutated backend-owned projection")
	}
}

func TestWaBaoManagementDenial403PreservesActualMemberHeaderAndSID(t *testing.T) {
	v := waBaoDenialChromeTestView()
	v.SID, v.ClassID = "test-only-member-sid", "7"
	v.Navigation = &NativeAccountNavigation{State: NativeAccountMember, LoginURL: "/waplogin.html?siteid=1000",
		MyFileURL: "/myfile.html?siteid=1000&sid=test-only-member-sid", LogoutURL: LogoutPath + "?siteid=1000&sid=test-only-member-sid",
		RegistrationPendingReason: "test-only pending route"}
	text := func(value string) *MyFileDisplayContent {
		return &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: value}}}
	}
	member := &NativeHeaderMemberPresentation{Nickname: text("actual member"), UI0: text("42"), UI2: text("actual label")}
	for _, key := range []string{"space", "posts", "weibo", "album", "mail"} {
		member.QuickLinks = append(member.QuickLinks, MyFileLink{Key: key, Label: key, PendingReason: "test-only pending route"})
	}
	v.Header = &NativeHeaderPresentation{LogoURL: "/Template/default/img/logo.png", LogoAlt: "test-only logo", Member: member}
	v.DenialBackURL = "/games/waBao/index.html?siteid=1000&classid=7"
	before := v
	before.PageContext = ClonePageContext(v.PageContext)
	if err := ValidateWaBaoManagementPasswordResult(WaBaoResult{Status: 403, PasswordChallenge: &v}, WaBaoRebate); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := RenderWaBaoManagementPassword(&out, v); err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`data-header-member`, `actual member`, `data-classid="7"`, `data-account-link="myfile"`,
		`data-account-link="logout"`, `sid=test-only-member-sid`, `<b>actual denied</b>`} {
		if !strings.Contains(out.String(), marker) {
			t.Fatalf("403 display erased actual identity/header: %s", marker)
		}
	}
	if strings.Contains(waBaoDenialChromeBody(t, out.String()), "<form") || strings.Contains(out.String(), `data-account-link="login"`) ||
		!reflect.DeepEqual(v, before) {
		t.Fatal("403 forced guest, restored management form, or mutated identity")
	}
}

func TestWaBaoManagementDenialRejectsMissingHomeCommandsAndMixedLayouts(t *testing.T) {
	for _, mutate := range []func(*WaBaoManagementPasswordView){
		func(v *WaBaoManagementPasswordView) { v.DenialHomeURL = "" },
		func(v *WaBaoManagementPasswordView) { v.DenialHomeURL += "&sid=not-original" },
		func(v *WaBaoManagementPasswordView) { v.DenialHomeURL += "#not-original" },
		func(v *WaBaoManagementPasswordView) { v.DenialHomeURL = "/wapindex.html?siteid=other" },
		func(v *WaBaoManagementPasswordView) {
			v.DenialBackURL = "/games/waBao/rank_list_back.html?siteid=1000&action=gomod"
		},
		func(v *WaBaoManagementPasswordView) { v.DenialBackURL = "/games/waBao/rank_list.html?siteid=other" },
		func(v *WaBaoManagementPasswordView) {
			v.DenialBackURL = "/games/waBao/index.html?siteid=1000&classid=other"
		},
		func(v *WaBaoManagementPasswordView) { v.DenialBackURL = "javascript:history.back()" },
		func(v *WaBaoManagementPasswordView) {
			v.CustomLayout = &NativePageLayout{Template: "not a denial layout"}
		},
		func(v *WaBaoManagementPasswordView) {
			v.DenialCustomLayout = &NativePageLayout{Template: "not a complete layout"}
		},
		func(v *WaBaoManagementPasswordView) {
			v.Navigation = &NativeAccountNavigation{State: NativeAccountMember}
		},
	} {
		v := waBaoDenialChromeTestView()
		mutate(&v)
		var out bytes.Buffer
		if err := RenderWaBaoManagementPassword(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("invalid denial emitted partial page or business continuation")
		}
	}
	v := waBaoPasswordTestView(WaBaoRebate)
	v.DenialCustomLayout = &NativePageLayout{Template: "mixed denial layout"}
	var out bytes.Buffer
	if err := RenderWaBaoManagementPassword(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("password challenge accepted denial-only layout")
	}
}
