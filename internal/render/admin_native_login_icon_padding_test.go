package render

import (
	"os"
	"regexp"
	"strings"
	"testing"

	htmltoken "golang.org/x/net/html"
)

func TestNativeAdminOriginalLoginIconInsetOverridesActualCompactPadding(t *testing.T) {
	body := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{})
	const rule = `html[data-kelin-unified="1"] .native-admin-login #Login .ipt{padding-left:35px!important}`
	if strings.Count(body, rule) != 1 {
		t.Fatal("original admin icon inset must have one form-scoped important declaration")
	}
	compact, err := os.ReadFile("../staticassets/files/Template/unified/kelin-compat.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(compact)
	start := strings.Index(css, `html[data-kelin-unified="1"] input:not([type="hidden"])`)
	if start < 0 {
		t.Fatal("actual compact text-input selector is missing")
	}
	open := strings.Index(css[start:], "{")
	close := strings.Index(css[start:], "}")
	if open < 0 || close <= open || strings.Contains(css[start:start+open], "#") ||
		!strings.Contains(css[start+open:start+close], "padding: 4px 8px !important;") ||
		!strings.Contains(css[start+open:start+close], "height: 32px !important;") {
		t.Fatal("form ID important inset must beat the actual compact shorthand while retaining 32px controls")
	}
	matched := map[string]int{}
	icons := 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(node *htmltoken.Node) {
		if node.Type != htmltoken.ElementNode {
			return
		}
		if node.Data == "input" && nativeAdminShellTestAttr(node, "class") == "ipt" {
			matched[nativeAdminShellTestAttr(node, "id")]++
		}
		if node.Data == "span" && regexp.MustCompile(`^[upy]_logo$`).MatchString(nativeAdminShellTestAttr(node, "class")) {
			icons++
		}
	})
	if len(matched) != 3 || matched["admin-username"] != 1 || matched["admin-password"] != 1 || matched["admin-checkcode"] != 1 || icons != 3 {
		t.Fatal("icon inset moved beyond the original three login inputs/icons")
	}
}

func TestNativeAdminOriginalLoginIconInsetKeepsCaptchaArtworkAndNativeForm(t *testing.T) {
	body := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{})
	nativeAdminShellRequire(t, body,
		`padding:4px 10px 4px 35px!important;width:calc(100% - 60px)!important;max-width:337px!important;`,
		`.native-admin-login #admin-checkcode{padding-right:100px!important}`,
		`#refresh-admin-captcha{border:0;background:transparent;width:70px!important;height:20px!important;padding:0!important;`,
		`.native-admin-login .captcha{display:block;width:70px;height:20px}`,
		`id="admin-captcha" src="/admin/captcha.gif" width="70" height="20"`,
		`.native-admin-login .u_logo{background:url('/NetCSS/admin/images/username.png') no-repeat;background-size:20px;top:37px;left:30px}`,
		`.native-admin-login .p_logo{background:url('/NetCSS/admin/images/password.png') no-repeat;background-size:20px;top:7px;left:30px}`,
		`.native-admin-login .y_logo{background:url('/NetCSS/admin/images/passwords.png') no-repeat;top:8px;left:32px}`,
		`form name="Login" id="Login" action="/admin/login.html" method="post"`,
		`name="ActionStatus" value="login"`, `name="UserName"`, `name="Password"`, `name="CheckCode"`)
	nativeAdminShellReject(t, body, `.native-admin-login #Login .btn{padding-left:`, `.aspx`, `href="#"`)
}
