package render

import (
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func TestAdminUserManagementRenderWorkingSearchPagingAndApprovalControls(t *testing.T) {
	u := repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{"userid": "72", "siteid": "7", "username": "<script>", "LockUser": "1", "managerlvl": "02"}}
	body := AdminUserManage(AdminUserManagePage{Users: []repository.AdminManagedUser{u}, Fields: map[string]string{"DropDownList1": "1", "TextBox3": "a&b"}, Total: 31, Page: 2, PageSize: 15})
	for _, want := range []string{`name="TextBox3" value="a&amp;b"`, `name="hidHangBiaoShis" value="72"`, `value="Lock"`, `value="UnLock"`, `解锁所选用户`, `UserModify.html?UserID=72`, `tb_page=1`, `tb_page=3`, `共 31 条，第 2 / 3 页`, `&lt;script&gt;`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(body, `<script>`) {
		t.Fatal("stored username became executable")
	}
}

func TestAdminUserManagementNativeHTMLNavigation(t *testing.T) {
	u := repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{}}
	pages := map[string]string{
		"manage":    AdminUserManage(AdminUserManagePage{Users: []repository.AdminManagedUser{u}, Total: 31, Page: 2, PageSize: 15}),
		"modify":    AdminUserModify(AdminUserModifyPage{User: u}),
		"add":       AdminUserAdd(AdminUserAddPage{SourceSiteID: 7, TargetSiteID: 7, Super: true}),
		"created":   AdminUserAdd(AdminUserAddPage{Created: &u}),
		"uncertain": AdminUserAdd(AdminUserAddPage{WriteAttempted: true, Fields: map[string]string{"tousername": "owned"}}),
		"entry":     AdminUserAddSiteEntry(7, "owned"),
	}
	for name, body := range pages {
		for _, path := range []string{"UserManage.aspx", "UserModify.aspx", "admin_wapreg.aspx", "admin_wapregsite.aspx"} {
			if strings.Contains(body, path) {
				t.Fatalf("%s still emits retired route %s", name, path)
			}
		}
		if !strings.Contains(body, ".html") {
			t.Fatalf("%s missing native HTML navigation", name)
		}
	}
}

func TestAdminUserManagementNativeHTMLDoesNotRewriteStoredText(t *testing.T) {
	stored := "saved /Admin/UserModify.aspx?UserID=72"
	u := repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{"nickname": stored}}
	body := AdminUserModify(AdminUserModifyPage{User: u})
	if !strings.Contains(body, `name="tb_nickname" value="`+stored+`"`) || !strings.Contains(body, `action="/Admin/UserModify.html?UserID=72"`) {
		t.Fatal("native route migration changed stored text or kept the retired form route")
	}
}

func TestAdminUserManagementProfileReadOnlyIdentityAndEmptyPassword(t *testing.T) {
	u := repository.AdminManagedUser{UserID: 72, Values: map[string]string{"username": "kept", "nickname": "n", "managerlvl": "02", "aihao": "music_123", "LockUser": "0"}}
	body := AdminUserModify(AdminUserModifyPage{User: u, Fields: map[string]string{"tb_username": "tampered", "tb_password": "should-not-render"}, Card: map[string]string{"realname": "<name>"}})
	for _, want := range []string{`UserID=72`, `留空保持原密码`, `name="bt_ok"`, `name="tb_aihao" value="music"`, `name="tb_qq" value="123"`, `value="&lt;name&gt;"`, `kept`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(body, "tampered") || strings.Contains(body, "should-not-render") || strings.Contains(body, `name="tb_username"`) {
		t.Fatal("read-only identity or password was reflected")
	}
}

func TestAdminUserManagementExpiryInputOnlyForNonOwner(t *testing.T) {
	p := AdminUserModifyPage{User: repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{}}}
	if body := AdminUserModify(p); !strings.Contains(body, `type="date" name="tb_changDate"`) {
		t.Fatal("date edit action missing")
	}
	p.User.UserID = 7
	if body := AdminUserModify(p); strings.Contains(body, `name="tb_changDate"`) || !strings.Contains(body, "站长本人有效期不能在此修改") {
		t.Fatal("site owner date editable")
	}
}

func TestAdminUserManagementDecodeOnlyStoredFilteredColumns(t *testing.T) {
	u := repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{
		"nickname": "&lt;n&gt;", "moneyname": "&lt;raw medal&gt;", "mobile": "&lt;fallback&gt;",
		"aihao": "&lt;music&gt;_&lt;123&gt;_discard", "zhiye": "&lt;fallback job&gt;",
	}}
	body := AdminUserModify(AdminUserModifyPage{User: u, Card: map[string]string{"mobile": "&lt;raw phone&gt;", "sale": "&lt;raw sale&gt;"}})
	for _, want := range []string{
		`name="tb_nickname" value="&lt;n&gt;"`, `name="tb_moneyname" value="&amp;lt;raw medal&amp;gt;"`,
		`name="tb_aihao" value="&lt;music&gt;"`, `name="tb_qq" value="&lt;123&gt;"`,
		`name="tb_mobile" value="&amp;lt;raw phone&amp;gt;"`, `name="tb_zhiye" value="&lt;fallback job&gt;"`,
		`cols="60">&amp;lt;raw sale&amp;gt;</textarea>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(body, "discard") || strings.Contains(body, `<n>`) {
		t.Fatal("QQ split or HTML boundary changed")
	}
	body = AdminUserModify(AdminUserModifyPage{User: u, Fields: map[string]string{"tb_nickname": "&lt;posted&gt;"}})
	if !strings.Contains(body, `name="tb_nickname" value="&amp;lt;posted&amp;gt;"`) {
		t.Fatal("raw validation input was decoded as stored data")
	}
}

func TestAdminUserManagementListAndSearchDecodeWithoutRawHTML(t *testing.T) {
	u := repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{"nickname": "&lt;script&gt;", "mobile": "&lt;phone&gt;", "username": "&lt;raw&gt;"}}
	body := AdminUserManage(AdminUserManagePage{Users: []repository.AdminManagedUser{u}, Fields: map[string]string{"TextBox2": "&lt;search&gt;", "TextBox3": "a&amp;b"}})
	for _, want := range []string{`<td>&lt;script&gt;</td>`, `<td>&lt;phone&gt;</td>`, `<td>&amp;lt;raw&amp;gt;</td>`, `name="TextBox2" value="&lt;search&gt;"`, `name="TextBox3" value="a&amp;b"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(body, `<script>`) || strings.Contains(body, `<phone>`) {
		t.Fatal("stored text became raw HTML")
	}
	if !strings.Contains(body, "TextBox2=%3Csearch%3E") || !strings.Contains(body, "TextBox3=a%26b") || strings.Contains(body, "TextBox3=a%26amp%3Bb") {
		t.Fatal("paging and sort URLs refiltered stored search entities")
	}
}

func TestAdminUserManagementNewContactSearchAndBatchSelectionRender(t *testing.T) {
	p := AdminUserManagePage{Token: "test-csrf", Users: []repository.AdminManagedUser{{UserID: 72}, {UserID: 73}}, Fields: map[string]string{"TextBox5": "x&amp;y@mail", "TextBox7": "13800138000", "TextBox8": "&lt;123&gt;"}}
	body := AdminUserManage(p)
	for _, want := range []string{`name="TextBox5" value="x&amp;y@mail"`, `name="TextBox7" value="13800138000"`, `name="TextBox8" value="&lt;123&gt;"`, `type="checkbox" name="hidHangBiaoShis" value="72"`, `type="checkbox" name="hidHangBiaoShis" value="73"`, `value="UnLock"`, `name="csrf" value="test-csrf"`, "TextBox5=x%26y%40mail", "TextBox8=%3C123%3E", "此前已写入的变更不回滚"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(body, "<123>") || strings.Count(body, `<form `) != 2 || strings.Count(body, `</form>`) != 2 {
		t.Fatal("contact text became HTML or batch form is nested")
	}
	p.ReadFailed = true
	body = AdminUserManage(p)
	if !strings.Contains(body, "刷新用户列表失败") || strings.Contains(body, `name="hidHangBiaoShis"`) || strings.Contains(body, "共 0 条") {
		t.Fatal("failed read produced a fictitious selectable empty list")
	}
}

func TestAdminUserManagementReadOnlyMoneyNeverUsesValidationInput(t *testing.T) {
	p := AdminUserModifyPage{User: repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{"money": "1234"}}, Fields: map[string]string{"tb_money": "999999", "money": "999999"}}
	body := AdminUserModify(p)
	if !strings.Contains(body, "虚拟币（只读）") || !strings.Contains(body, "1234") || strings.Contains(body, "999999") || strings.Contains(body, `name="tb_money"`) {
		t.Fatal("read-only balance trusted injected validation fields")
	}
}
