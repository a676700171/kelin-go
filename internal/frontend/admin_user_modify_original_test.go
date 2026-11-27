package frontend

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func adminEditorsModifyFixture() AdminUserModifyView {
	return AdminUserModifyView{
		SiteID: "1000", ClassID: "0", CSRF: "test-csrf", ExecutionMilliseconds: "1.25",
		RenameURL:             "/admin/modify-username.html?siteid=1000",
		IdentityManagementURL: "/bbs/smalltypelist.html?siteid=1000&systype=card",
		Identities:            []AdminUserEditorOption{{"8", "8_VIP会员完整名称"}, {"0", "0_普通会员"}},
		Fields:                AdminUserModifyFields{UserID: "9007199254740993", Username: "fixture-user", Nickname: "fixture-nick", Role: "02", Identity: "8", AccessExpiry: "实际有效期", RMB: "1.00", Money: "2", Experience: "3", BankMoney: "4", Sex: "1", Age: "20", Height: "180", Weight: "120", MaritalStatus: " ", LockState: "0", RegisteredAt: "2026/11/1", LastLoginAt: "2026/11/17", LoginSeconds: "5"},
	}
}

func adminEditorsRenderedModify(t *testing.T, view AdminUserModifyView) string {
	t.Helper()
	var out bytes.Buffer
	if err := RenderAdminUserModify(&out, view); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func adminEditorsTokens(t *testing.T, document string) []html.Token {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(document))
	var tokens []html.Token
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				t.Fatal(z.Err())
			}
			return tokens
		}
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			tokens = append(tokens, z.Token())
		}
	}
}

func adminEditorsAttr(token html.Token, key string) string {
	for _, attr := range token.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func adminEditorsControl(t *testing.T, document, name string) html.Token {
	t.Helper()
	var found []html.Token
	for _, token := range adminEditorsTokens(t, document) {
		if adminEditorsAttr(token, "name") == name {
			found = append(found, token)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s controls=%d", name, len(found))
	}
	return found[0]
}

func TestAdminUserEditorsModifyOriginalGroupsAndOrder(t *testing.T) {
	out := adminEditorsRenderedModify(t, adminEditorsModifyFixture())
	if strings.Count(out, `class="tableBorder"`) != 3 || strings.Count(out, `<form `) != 1 {
		t.Fatal("original three tables and one form lost")
	}
	last := -1
	for _, text := range []string{"基本信息", "tb_userid", "tb_username", "tb_nickname", "tb_password", "tb_repw", "ddl_right", "ddl_subtype", "tb_rmb", "tb_money", "tb_expr", "tb_mybankmoney", "tb_moneyname", "ddl_sex", "tb_age", "tb_shenggao", "tb_tizhong", "tb_xingzuo", "tb_aihao", "ddl_fenfuo", "tb_city", "tb_qq", "tb_remark", "tb_MailServerUserName", "移动名片", "tb_ltd", "tb_realname", "tb_zhiye", "tb_tel", "tb_mobile", "tb_email", "tb_website", "tb_address", "tb_postcode", "tb_sale", "tb_id", "tb_bank", "tb_account", "其他信息", "lb_regtime", "lb_lastlogintime", "lb_loginIP", "tb_logintimes", "ddl_LockUser", "bt_ok", "bt_return"} {
		index := strings.Index(out, text)
		if index <= last {
			t.Fatalf("original order lost at %s", text)
		}
		last = index
	}
	for _, forbidden := range []string{"<h2", "display:grid", "legacy", ".aspx", "runat=", "CheckSave("} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("unexpected redesign/legacy marker %s", forbidden)
		}
	}
}

func TestAdminUserEditorsModifyWidthsReadonlyAndPasswords(t *testing.T) {
	out := adminEditorsRenderedModify(t, adminEditorsModifyFixture())
	for name, width := range map[string]string{"tb_userid": "145", "tb_username": "145", "tb_nickname": "145", "tb_rmb": "70", "tb_money": "70", "tb_remark": "364", "tb_sale": "500", "tb_postcode": "73", "tb_account": "191", "tb_logintimes": "83"} {
		token := adminEditorsControl(t, out, name)
		if !strings.Contains(adminEditorsAttr(token, "style"), "width:"+width+"px") {
			t.Fatalf("%s width changed", name)
		}
	}
	for _, name := range []string{"tb_userid", "tb_username", "tb_rmb", "tb_money", "tb_showIDEndTime"} {
		token := adminEditorsControl(t, out, name)
		found := false
		for _, a := range token.Attr {
			found = found || a.Key == "readonly"
		}
		if !found {
			t.Fatalf("%s no longer readonly", name)
		}
	}
	for _, name := range []string{"tb_password", "tb_repw"} {
		token := adminEditorsControl(t, out, name)
		if adminEditorsAttr(token, "type") != "password" || adminEditorsAttr(token, "value") != "" {
			t.Fatal("password reset leaked a stored credential")
		}
	}
	token := adminEditorsControl(t, out, "tb_sale")
	if token.Data != "textarea" || !strings.Contains(adminEditorsAttr(token, "style"), "height:83px") {
		t.Fatal("business scope textarea changed")
	}
}

func TestAdminUserEditorsModifyNativeContextAndButtons(t *testing.T) {
	view := adminEditorsModifyFixture()
	view.UpdateMode = "myinfo"
	out := adminEditorsRenderedModify(t, view)
	for name, value := range map[string]string{"siteid": "1000", "classid": "0", "userid": "9007199254740993", "csrf": "test-csrf", "update": "myinfo", "bt_ok": "  保  存  ", "bt_return": "  返  回  "} {
		if adminEditorsAttr(adminEditorsControl(t, out, name), "value") != value {
			t.Fatalf("%s context changed", name)
		}
	}
	if !strings.Contains(out, `action="/admin/user-modify.html"`) || strings.Contains(out, `name="sid"`) {
		t.Fatal("form does not use native session-bound route")
	}
}

func TestAdminUserEditorsModifyOwnerDateStillVisible(t *testing.T) {
	view := adminEditorsModifyFixture()
	view.Fields.UserID = view.SiteID
	view.Fields.Role = "01"
	out := adminEditorsRenderedModify(t, view)
	adminEditorsControl(t, out, "tb_changDate")
	if !strings.Contains(out, "正站长永久无期限") || !strings.Contains(out, "选择日期") {
		t.Fatal("owner expiry row was incorrectly hidden")
	}
}

func TestAdminUserEditorsModifyFullIdentityAndRoleOptions(t *testing.T) {
	out := adminEditorsRenderedModify(t, adminEditorsModifyFixture())
	last := -1
	for _, label := range []string{"00_超级管理员", "01_站长", "03_总编辑", "04_总版主", "02_普通"} {
		n := strings.Index(out, label)
		if n <= last {
			t.Fatal("role order changed")
		}
		last = n
	}
	if !strings.Contains(out, "8_VIP会员完整名称") || !strings.Contains(out, `value="8" selected`) || !strings.Contains(out, "0_普通会员") {
		t.Fatal("identity was truncated or guessed")
	}
}

func TestAdminUserEditorsModifyEscapesValuesAndMessages(t *testing.T) {
	view := adminEditorsModifyFixture()
	view.Fields.Nickname = `<img src=x onerror=alert(1)>`
	view.Message = `<script>alert(1)</script>`
	out := adminEditorsRenderedModify(t, view)
	if strings.Contains(out, view.Fields.Nickname) || strings.Contains(out, view.Message) || !strings.Contains(out, "&lt;script&gt;") {
		t.Fatal("display text executed as markup")
	}
	view.ShowAlert = true
	out = adminEditorsRenderedModify(t, view)
	if !strings.Contains(out, `data-editor-alert="&lt;script&gt;`) || strings.Contains(out, `<script>alert(1)</script>`) {
		t.Fatal("original alert contains executable message")
	}
}

func TestAdminUserEditorsModifyInvalidBindingWritesNothing(t *testing.T) {
	cases := map[string]func(*AdminUserModifyView){
		"csrf": func(v *AdminUserModifyView) { v.CSRF = "" }, "target": func(v *AdminUserModifyView) { v.Fields.UserID = "01" }, "role": func(v *AdminUserModifyView) { v.Fields.Role = "99" }, "identity": func(v *AdminUserModifyView) { v.Fields.Identity = "9" }, "nan": func(v *AdminUserModifyView) { v.ExecutionMilliseconds = "NaN" }, "inf": func(v *AdminUserModifyView) { v.ExecutionMilliseconds = "+Inf" }, "legacy": func(v *AdminUserModifyView) { v.RenameURL = "/admin/rename.aspx?siteid=1000" }, "sid": func(v *AdminUserModifyView) { v.IdentityManagementURL += "&sid=x" }, "duplicate": func(v *AdminUserModifyView) {
			v.Identities = append(v.Identities, AdminUserEditorOption{"8", "8_duplicate"})
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			view := adminEditorsModifyFixture()
			change(&view)
			var out bytes.Buffer
			if RenderAdminUserModify(&out, view) == nil || out.Len() != 0 {
				t.Fatal("invalid binding rendered partial editor")
			}
		})
	}
}

func TestAdminUserEditorsModifyOriginalAssetsAndCompactOnly(t *testing.T) {
	out := adminEditorsRenderedModify(t, adminEditorsModifyFixture())
	for _, path := range []string{"/netcss/style.css", "/netcss/My97DatePicker/WdatePicker.js", "/netimages/main_title_01.gif", "/netimages/main_title_02.gif", "/netimages/main_title_03.gif", "/netimages/i08.gif", "/netimages/choose.gif"} {
		if !strings.Contains(out, path) {
			t.Fatalf("original asset missing: %s", path)
		}
	}
	css, err := adminUserEditorFiles.ReadFile("assets/admin_user_editors.css")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(css, []byte("height:32px")) || bytes.Contains(css, []byte("grid")) || bytes.Contains(css, []byte("min-width:1150")) {
		t.Fatal("compact CSS redesigns original tables")
	}
}
