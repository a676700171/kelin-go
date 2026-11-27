package render

import (
	"strings"
	"testing"

	htmltoken "golang.org/x/net/html"
)

// DOM/CSS regressions do not replace desktop/mobile original-page comparison.
func nativeAdminVisualStyle(t *testing.T, body, id string) string {
	t.Helper()
	var result string
	count := 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type == htmltoken.ElementNode && n.Data == "style" && nativeAdminShellTestAttr(n, "id") == id {
			count++
			if n.Parent == nil || n.Parent.Data != "head" {
				t.Fatal("page style was not in head", id)
			}
			result = nativeAdminShellTestText(n)
		}
	})
	if count != 1 {
		t.Fatal("expected one page-owned style", id, count)
	}
	return result
}

func nativeAdminVisualClass(n *htmltoken.Node, name string) bool {
	for _, value := range strings.Fields(nativeAdminShellTestAttr(n, "class")) {
		if value == name {
			return true
		}
	}
	return false
}

func TestNativeAdminAvailableLoginFixedColumnsAndCompactOverride(t *testing.T) {
	body := NativeAdminLoginWithMessage("official.example", "validation message")
	css := nativeAdminVisualStyle(t, body, "native-admin-original-login-style")
	for _, wanted := range []string{"width:400px", "max-width:calc(100% - 24px)", "background:rgba(255,255,255,.4)", "height:32px!important", "/NetCSS/admin/images/admin-bg.jpg", "/NetCSS/admin/images/kelink-cms.png"} {
		if !strings.Contains(css, wanted) {
			t.Fatal("original illustrated login or compact size missing", wanted)
		}
	}
	panels, tables, errors := 0, 0, 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "main" && nativeAdminVisualClass(n, "login") {
			panels++
		}
		if n.Data == "table" || n.Data == "colgroup" || n.Data == "h1" || n.Data == "h2" {
			tables++
		}
		if nativeAdminShellTestAttr(n, "id") == "native-admin-login-error" {
			errors++
			if nativeAdminShellTestText(n) != "validation message" || nativeAdminShellTestAttr(n, "role") != "alert" {
				t.Fatal("controller error lost or changed")
			}
		}
	})
	if panels != 1 || tables != 0 || errors != 1 {
		t.Fatal("original login redesigned or error lost", panels, tables, errors)
	}
}

func TestNativeAdminAvailableLoginCaptchaStaysInSameCellAndKeepsFields(t *testing.T) {
	body := NativeAdminLoginWithMessage("official.example", "")
	forms := 0
	fields := map[string]string{}
	ids := map[string]*htmltoken.Node{}
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "form" {
			forms++
			if nativeAdminShellTestAttr(n, "name") != "Login" || nativeAdminShellTestAttr(n, "id") != "Login" || nativeAdminShellTestAttr(n, "action") != "/admin/login.html" || nativeAdminShellTestAttr(n, "method") != "post" || nativeAdminShellTestAttr(n, "accept-charset") != "utf-8" {
				t.Fatal("display repair changed the native login POST contract")
			}
		}
		if n.Data == "input" {
			if name := nativeAdminShellTestAttr(n, "name"); name != "" {
				if _, duplicate := fields[name]; duplicate {
					t.Fatal("duplicate login field", name)
				}
				fields[name] = nativeAdminShellTestAttr(n, "value")
			}
		}
		if id := nativeAdminShellTestAttr(n, "id"); id != "" {
			ids[id] = n
		}
	})
	if forms != 1 || len(fields) != 5 || fields["ActionStatus"] != "login" || fields["bt"] != "立即登录" {
		t.Fatal("login fields or original submit changed", forms, fields)
	}
	for _, name := range []string{"UserName", "Password", "CheckCode"} {
		if _, exists := fields[name]; !exists {
			t.Fatal("native auth field missing", name)
		}
	}
	code, refresh, picture := ids["admin-checkcode"], ids["refresh-admin-captcha"], ids["admin-captcha"]
	if code == nil || refresh == nil || picture == nil || code.Data != "input" || refresh.Data != "button" || picture.Data != "img" || picture.Parent != refresh || refresh.Parent == nil || refresh.Parent.Parent != code.Parent || code.Parent.Data != "p" {
		t.Fatal("captcha left original illustrated input row")
	}
	if nativeAdminShellTestAttr(refresh, "type") != "button" || nativeAdminShellTestAttr(picture, "src") != "/admin/captcha.gif" || !strings.Contains(body, `document.getElementById("refresh-admin-captcha").addEventListener("click"`) || !strings.Contains(body, `"/admin/captcha.gif?r="+Date.now()`) {
		t.Fatal("captcha refresh became a submit or lost its endpoint")
	}
}

func TestNativeAdminAvailableTopReservesLogoutWithin70px(t *testing.T) {
	p := AdminTopPage{OfficialDomain: "official.example", LoginUserName: strings.Repeat("long-user-", 20), LoginUserID: "1000", IDName: "administrator", IsCheck: "license status", SiteVIP: "present", MessageTitle: "notice"}
	body := NativeAdminTopAvailable(p)
	css := nativeAdminVisualStyle(t, body, "native-admin-original-top-style")
	if !strings.Contains(css, "overflow-x:auto") || !strings.Contains(css, "min-width:840px") || strings.Contains(css, "@media") {
		t.Fatal("original top was replaced by mobile hiding rather than scroll compatibility")
	}
	identities, logouts, disabled := 0, 0, 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if nativeAdminVisualClass(n, "identity") {
			identities++
			for _, wanted := range []string{p.LoginUserName, p.LoginUserID, p.IDName, p.IsCheck} {
				if !strings.Contains(nativeAdminShellTestText(n), wanted) {
					t.Fatal("identity text removed", wanted)
				}
			}
		}
		if nativeAdminShellTestAttr(n, "href") == "/admin/logout.html" {
			logouts++
			if n.Data != "a" || nativeAdminShellTestAttr(n, "target") != "_top" || n.Parent == nil || !nativeAdminVisualClass(n.Parent, "identity") {
				t.Fatal("logout left original cell or changed target")
			}
		}
		if n.Data == "span" && nativeAdminShellTestAttr(n, "aria-disabled") == "true" {
			disabled++
			if nativeAdminShellTestAttr(n, "href") != "" {
				t.Fatal("unavailable original command became navigation")
			}
		}
	})
	if identities != 1 || logouts != 1 || disabled < 3 || strings.Contains(body, "native-admin-top-available") {
		t.Fatal("original top structure missing", identities, logouts, disabled)
	}
}

func TestNativeAdminVisualRepairDoesNotChangeHistoricalModesOrIndex(t *testing.T) {
	for _, body := range []string{NativeAdminLogin("official.example"), NativeAdminLoginWithMessage("official.example", "")} {
		if !strings.Contains(body, `class="login"`) || !strings.Contains(body, "native-admin-login-original") || strings.Contains(body, "login-label-column") || strings.Contains(body, "form{width:220px") {
			t.Fatal("wrapper revived obsolete redesigned login")
		}
	}
	for _, body := range []string{NativeAdminIndex("title", "00"), NativeAdminIndexForDefaults("title", "00")} {
		for _, wanted := range []string{`rows="70,*"`, `cols="145,10,*"`, `id="top"`, `id="main"`} {
			if !strings.Contains(body, wanted) {
				t.Fatal("original frame identity or size changed", wanted)
			}
		}
	}
}
