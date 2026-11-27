package render

import (
	"strings"
	"testing"
)

func TestNativeAdminOriginalAccountBackdropOnlyChangesMainBackground(t *testing.T) {
	body := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{})
	rule := `.native-admin-login.native-admin-login-original main.login{background:transparent!important}`
	if strings.Count(body, rule) != 1 {
		t.Fatal("original admin account main lacks its exact scoped background override")
	}
	declarations := strings.Split(strings.TrimSuffix(strings.SplitN(rule, "{", 2)[1], "}"), ";")
	if len(declarations) != 1 || declarations[0] != "background:transparent!important" {
		t.Fatal("account override changed opacity, geometry, controls or compositing")
	}
	for _, fragment := range []string{
		`body.native-admin-login{background:url('/NetCSS/admin/images/admin-bg.jpg') no-repeat;background-size:100%;`,
		`.native-admin-login .top_div{background:url('/NetCSS/admin/images/kelink-cms.png') no-repeat center 0;width:100%;height:400px}`,
		`.native-admin-login .login{position:relative;background:rgba(255,255,255,.4);margin:-100px auto 30px;`,
		`max-width:calc(100% - 24px);min-height:300px`,
		`@media(max-width:424px)`,
	} {
		if !strings.Contains(body, fragment) {
			t.Fatal("background-only authorization changed original resource/layout evidence", fragment)
		}
	}
	if strings.Contains(body, "opacity:") || strings.Contains(body, "background-attachment:fixed") || strings.Contains(body, "background-size:cover") {
		t.Fatal("ancestor fading or guessed fixed/cover background was introduced")
	}
}

func TestNativeAdminOriginalAccountBackdropPreservesControlsAndPendingActions(t *testing.T) {
	body := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{})
	for _, fragment := range []string{
		`<form name="Login" id="Login" action="/admin/login.html" method="post" accept-charset="utf-8">`,
		`name="ActionStatus" value="login"`,
		`name="UserName" class="ipt" type="text"`,
		`name="Password" class="ipt" type="password"`,
		`name="CheckCode" class="ipt" type="text"`,
		`background:rgba(255,255,255,.5)`,
		`#Login .ipt{padding-left:35px!important}`,
		`height:32px!important`,
		`height:30px!important;line-height:22px!important`,
		`id="refresh-admin-captcha"`,
		`src="/admin/captcha.gif" width="70" height="20"`,
		`id="native-admin-login-display-script"`,
		`password.addEventListener("focus"`,
		`password.addEventListener("blur"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Fatal("transparent container altered independent native controls", fragment)
		}
	}
	if strings.Count(body, `disabled aria-disabled="true" data-pending="1"`) != 2 || strings.Contains(body, "data-register-url=") || strings.Contains(body, "data-recovery-url=") {
		t.Fatal("display-only backdrop fabricated a registered account capability")
	}
}
