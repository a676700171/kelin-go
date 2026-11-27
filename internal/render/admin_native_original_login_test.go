package render

import (
	"strings"
	"testing"

	htmltoken "golang.org/x/net/html"
)

func TestNativeAdminOriginalLoginRestoresLatestArtworkAndControlPositions(t *testing.T) {
	body := NativeAdminLoginWithMessage("official.example", "")
	nativeAdminShellRequire(t, body, "站长登录 -后台管理", "立即登录", "注册站长", "忘记密码", "请输入管理员用户名", "请输入管理员密码", "请输入验证码", "width:400px", "rgba(255,255,255,.4)", "admin-bg.jpg", "kelink-cms.png", "username.png", "password.png", "passwords.png", "tou.png", "left_hand.png", "right_hand.png", "hand.png", `id="left_hand"`, `id="right_hand"`, `id="native-admin-login-display-script"`, nativeAdminCompactCSS)
	nativeAdminShellReject(t, body, "tableBorder", "<table", "<th", "返回总站首页", "技术支持", "official.example", "（待接线）", ".aspx", "gb2312", "jquery", "fetch(", "XMLHttpRequest", "localStorage", "document.cookie")
	forms, scripts, extraButtons := 0, 0, 0
	inputs := map[string]*htmltoken.Node{}
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		switch n.Data {
		case "form":
			forms++
			if nativeAdminShellTestAttr(n, "name") != "Login" || nativeAdminShellTestAttr(n, "id") != "Login" || nativeAdminShellTestAttr(n, "action") != "/admin/login.html" || nativeAdminShellTestAttr(n, "method") != "post" || nativeAdminShellTestAttr(n, "accept-charset") != "utf-8" {
				t.Fatal("original presentation changed the native authentication form")
			}
		case "input":
			name := nativeAdminShellTestAttr(n, "name")
			if name != "" {
				inputs[name] = n
			}
			if nativeAdminShellTestAttr(n, "type") == "button" {
				extraButtons++
				if nativeAdminShellTestAttr(n, "aria-disabled") != "true" || nativeAdminShellTestAttr(n, "data-pending") != "1" {
					t.Fatal("unregistered lower action was made active")
				}
			}
		case "script":
			scripts++
			if nativeAdminShellTestAttr(n, "src") != "" || nativeAdminShellTestAttr(n, "id") != "native-admin-login-display-script" {
				t.Fatal("login gained an external or unknown script")
			}
		case "img":
			if nativeAdminShellTestAttr(n, "id") == "admin-captcha" {
				if n.Parent == nil || n.Parent.Data != "button" || nativeAdminShellTestAttr(n.Parent, "id") != "refresh-admin-captcha" || nativeAdminShellTestAttr(n, "src") != "/admin/captcha.gif" {
					t.Fatal("captcha image refresh was moved away from its original image position")
				}
			}
		}
		for _, attr := range n.Attr {
			if strings.HasPrefix(attr.Key, "on") {
				t.Fatal("state became an inline executable attribute")
			}
		}
	})
	if forms != 1 || scripts != 1 || extraButtons != 2 || len(inputs) != 5 {
		t.Fatal("original controls or native form contract changed", forms, scripts, extraButtons, len(inputs))
	}
	for name, id := range map[string]string{"UserName": "admin-username", "Password": "admin-password", "CheckCode": "admin-checkcode"} {
		if inputs[name] == nil || nativeAdminShellTestAttr(inputs[name], "id") != id {
			t.Fatal("native login field lost", name)
		}
	}
	if nativeAdminShellTestAttr(inputs["ActionStatus"], "value") != "login" || nativeAdminShellTestAttr(inputs["ActionStatus"], "type") != "hidden" || nativeAdminShellTestAttr(inputs["Password"], "type") != "password" || nativeAdminShellTestAttr(inputs["bt"], "type") != "submit" {
		t.Fatal("presentation changed hidden action/password/submission semantics")
	}
	for _, fragment := range []string{`password.addEventListener("focus"`, `left.className="left_hand"`, `right.className="right_hand"`, `password.addEventListener("blur"`, `left.className="initial_left_hand"`, `right.className="initial_right_hand"`, `this.select()`, `"/admin/captcha.gif?r="+Date.now()`, "prefers-reduced-motion"} {
		nativeAdminShellRequire(t, body, fragment)
	}
}

func TestNativeAdminOriginalLoginEscapesErrorsAndRequiresNativeActionTargets(t *testing.T) {
	message := "Login error & retry\n" + `</p><script>alert(1)</script><form action="/old.aspx"><img src=x onerror=alert(1)>`
	body := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{Message: message, RegisterURL: "/webreg.html", RecoveryURL: "/admin/sendmail.html", AvailablePaths: []string{"/webreg.html", "/admin/sendmail.html"}})
	alert, forms, scripts := "", 0, 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if nativeAdminShellTestAttr(n, "id") == "native-admin-login-error" {
			alert = nativeAdminShellTestText(n)
		}
		if n.Data == "form" {
			forms++
		}
		if n.Data == "script" {
			scripts++
		}
	})
	if alert != message || forms != 1 || scripts != 1 {
		t.Fatal("error became trusted markup or was discarded", forms, scripts)
	}
	nativeAdminShellRequire(t, body, `data-register-url="/webreg.html"`, `data-recovery-url="/admin/sendmail.html"`, `window.open(this.getAttribute("data-recovery-url"),"getmail"`)
	nativeAdminShellReject(t, body, "<img src=x", `<form action="/old.aspx"`)
	for _, bad := range []string{"javascript:alert(1)", "https://outside.example/recover.html", "//outside.example/recover.html", "/webreg.aspx", "/admin/../recover.html", "/recover.html#fragment"} {
		unsafe := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{RegisterURL: bad, RecoveryURL: bad, AvailablePaths: []string{bad, "/webreg.html"}})
		nativeAdminShellReject(t, unsafe, "data-register-url=", "data-recovery-url=", "outside.example", ".aspx")
	}
	unregistered := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{RegisterURL: "/webreg.html", RecoveryURL: "/admin/sendmail.html"})
	nativeAdminShellReject(t, unregistered, "data-register-url=", "data-recovery-url=")
	hidden := NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{HideExtraActions: true})
	nativeAdminShellReject(t, hidden, `value="注册站长"`, `value="忘记密码"`, `id="native-admin-login-error"`)
}
