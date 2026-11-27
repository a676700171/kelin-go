package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func adminEditorsAddFixture() AdminUserAddView {
	return AdminUserAddView{
		PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "fixture-site", Lang: "0"}, Outcome: AdminUserAddForm,
		Form: &AdminUserAddFormFields{SiteID: "1000", Username: "fixture-user", Nickname: "fixture-nick", Email: "fixture@example.invalid", Sex: "0", Challenge: "actual-challenge", CSRF: "test-csrf", CaptchaText: "4821"},
	}
}

func adminEditorsRenderedAdd(t *testing.T, view AdminUserAddView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderAdminUserAdd(&out, view); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestAdminUserEditorsAddOriginalFieldOrderAndTypes(t *testing.T) {
	out := adminEditorsRenderedAdd(t, adminEditorsAddFixture())
	last := -1
	for _, name := range []string{"tositeid", "tousername", "tonickname", "topassword", "toemail", "tosex", "codecheck", "codechecks", "tomobile"} {
		index := strings.Index(out, `name="`+name+`"`)
		if index <= last {
			t.Fatalf("field order lost at %s", name)
		}
		last = index
	}
	if adminEditorsAttr(adminEditorsControl(t, out, "topassword"), "type") != "text" {
		t.Fatal("admin password type replaced by public registration")
	}
	if adminEditorsAttr(adminEditorsControl(t, out, "codecheck"), "size") != "4" {
		t.Fatal("captcha width changed")
	}
	for _, forbidden := range []string{"kl-registration-agreement", "短信注册", "最新注册前8位", "name=\"sid\"", ".aspx", "<h2", "display:grid"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("non-original admin registration content %s", forbidden)
		}
	}
}

func TestAdminUserEditorsAddNativeFormBindingAndReferral(t *testing.T) {
	view := adminEditorsAddFixture()
	view.Form.Referral = "actual-referrer"
	out := adminEditorsRenderedAdd(t, view)
	for name, value := range map[string]string{"action": "goadd", "siteid": "1000", "classid": "0", "codechecks": "actual-challenge", "tomobile": "13", "csrf": "test-csrf", "g": "提 交 注 册"} {
		if adminEditorsAttr(adminEditorsControl(t, out, name), "value") != value {
			t.Fatalf("native binding changed: %s", name)
		}
	}
	if !strings.Contains(out, `action="/admin/add-user.html"`) || !strings.Contains(out, "推荐人:actual-referrer") {
		t.Fatal("native admin action/referral missing")
	}
}

func TestAdminUserEditorsAddTabsRequireRealCapability(t *testing.T) {
	view := adminEditorsAddFixture()
	out := adminEditorsRenderedAdd(t, view)
	if strings.Contains(out, "注册站长") {
		t.Fatal("owner registration capability guessed")
	}
	view.RegisterOwnerURL = "/admin/register-site.html?siteid=1000"
	out = adminEditorsRenderedAdd(t, view)
	if !strings.Contains(out, `href="/admin/register-site.html?siteid=1000"`) || !strings.Contains(out, `class="btSelect">注册普通会员`) {
		t.Fatal("original tabs not preserved")
	}
}

func TestAdminUserEditorsAddAllOriginalErrorBranches(t *testing.T) {
	cases := map[AdminUserAddOutcome]string{AdminUserAddWaiting: "请再过12秒后操作！", AdminUserAddRequired: "所有项不能为空！", AdminUserAddCaptchaError: "校验码错误！(如果一直这样请联系管理员启用文本数字)", AdminUserAddUsernameFormat: "用户名只能是英文或数字！", AdminUserAddUsernameLength: "用户名长度要大于5位！", AdminUserAddUsernameExists: "用户名已存在！", AdminUserAddNicknameExists: "昵称已存在！"}
	for outcome, message := range cases {
		t.Run(string(outcome), func(t *testing.T) {
			v := adminEditorsAddFixture()
			v.Outcome = outcome
			v.WaitingSeconds = "12"
			v.MinimumUsernameLength = "5"
			v.ErrorText = "actual-error"
			out := adminEditorsRenderedAdd(t, v)
			if !strings.Contains(out, message) || strings.Index(out, "actual-error") > strings.Index(out, message) {
				t.Fatal("original error order/message changed")
			}
			adminEditorsControl(t, out, "g")
		})
	}
}

func TestAdminUserEditorsAddSuccessContainsOnlyRealReceipt(t *testing.T) {
	view := adminEditorsAddFixture()
	view.Outcome = AdminUserAddCreated
	view.Form = nil
	view.Receipt = &AdminUserAddReceipt{Username: "new-fixture", UserID: "9007199254740993", CreatedPassword: "current-submission-only", Email: "fixture@example.invalid", MailResult: "实际发送结果", SiteName: "fixture-site", SiteURL: "http://127.0.0.1:8080/"}
	out := adminEditorsRenderedAdd(t, view)
	for _, text := range []string{"恭喜您注册会员成功！", "我的用户名：new-fixture", "我的会员ID：9007199254740993", "我的密码：current-submission-only", "请保管好以上帐号信息！", "实际发送结果"} {
		if !strings.Contains(out, text) {
			t.Fatalf("receipt field lost: %s", text)
		}
	}
	if strings.Contains(out, `<form name="f"`) || strings.Contains(out, "马上登录") {
		t.Fatal("admin receipt mixes retry/public login flow")
	}
}

func TestAdminUserEditorsAddEscapesOriginalTextAndDoesNotMutate(t *testing.T) {
	v := adminEditorsAddFixture()
	v.Form.Nickname = `<script>alert(1)</script>`
	v.Form.Password = `"<img src=x>`
	v.ErrorText = `<b>real error</b>`
	v.Stylesheets = []string{"/Template/default/default.css"}
	out := adminEditorsRenderedAdd(t, v)
	if strings.Contains(out, v.Form.Nickname) || strings.Contains(out, v.ErrorText) || !strings.Contains(out, "&lt;script&gt;") {
		t.Fatal("raw admin text executed")
	}
	if len(v.Stylesheets) != 1 || v.Form.Password != `"<img src=x>` {
		t.Fatal("renderer mutated provider input")
	}
}

func TestAdminUserEditorsAddRejectsIncompleteOrLegacyBinding(t *testing.T) {
	cases := map[string]func(*AdminUserAddView){"csrf": func(v *AdminUserAddView) { v.Form.CSRF = "" }, "challenge": func(v *AdminUserAddView) { v.Form.Challenge = "" }, "captcha": func(v *AdminUserAddView) { v.Form.CaptchaText = "" }, "sid": func(v *AdminUserAddView) { v.SID = "raw" }, "legacy-tab": func(v *AdminUserAddView) { v.RegisterOwnerURL = "/admin/register.aspx?siteid=1000" }, "wrong-site": func(v *AdminUserAddView) { v.RegisterOwnerURL = "/admin/register.html?siteid=1" }, "success-no-receipt": func(v *AdminUserAddView) { v.Outcome = AdminUserAddCreated; v.Form = nil }, "unknown-outcome": func(v *AdminUserAddView) { v.Outcome = "UNKNOWN" }, "invalid-custom": func(v *AdminUserAddView) { v.CustomLayout = &NativePageLayout{Template: "<html>static</html>"} }}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := adminEditorsAddFixture()
			change(&v)
			var out bytes.Buffer
			if RenderAdminUserAdd(&out, v) == nil || out.Len() != 0 {
				t.Fatal("invalid admin form rendered partial document")
			}
		})
	}
}

func TestAdminUserEditorsAddOriginalLanguageBranches(t *testing.T) {
	v := adminEditorsAddFixture()
	v.Lang = "2"
	v.Outcome = AdminUserAddUsernameLength
	v.MinimumUsernameLength = "5"
	out := adminEditorsRenderedAdd(t, v)
	for _, text := range []string{"<title>Reg", "siteID*:", "username or mobile*:", "username to more than 5 words!", "reg submit"} {
		if !strings.Contains(out, text) {
			t.Fatalf("original English branch lost: %s", text)
		}
	}
	v.Lang = "1"
	v.Outcome = AdminUserAddNicknameExists
	out = adminEditorsRenderedAdd(t, v)
	if !strings.Contains(out, "昵称已存在2字！") {
		t.Fatal("original second-language branch rewritten")
	}
}
