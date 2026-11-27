package render

import (
	"maps"
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func nativeAdminUserOriginalDisabled(body, id string) (bool, bool) {
	// This helper intentionally inspects only the input start tag, never script
	// text containing the same control ID or a disabled-selector string.
	needle := `id="` + id + `"`
	start := strings.Index(body, needle)
	if start < 0 {
		return false, false
	}
	end := strings.IndexByte(body[start:], '>')
	if end < 0 {
		return false, false
	}
	return true, strings.Contains(body[start:start+end], " disabled")
}

func TestNativeAdminUserOriginalSingleFormUniqueControlsAndRowOrder(t *testing.T) {
	first, second := nativeAdminUserReadTestRow(), nativeAdminUserReadTestRow()
	second.UserID = 31
	second.Values = maps.Clone(first.Values)
	second.Values["userid"] = "31"
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{first, second}, Total: 2, Page: 1, PageSize: 15,
		Token: "bulk-token", Fields: map[string]string{"TextBox8": "QQ&amp;raw"}}
	body := NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{ActorRole: "00", SiteID: 7})
	forms := nativeAdminUserReadTestNodes(t, body, "form")
	if len(forms) != 1 || nativeAdminUserReadTestAttr(forms[0], "id") != "form1" || nativeAdminUserReadTestAttr(forms[0], "action") != nativeAdminUserReadPath || nativeAdminUserReadTestAttr(forms[0], "method") != "get" {
		t.Fatal("original single form and safe default native GET were not retained")
	}
	names := map[string]int{}
	var selected []string
	for _, node := range nativeAdminUserReadTestNodes(t, body, "input") {
		name := nativeAdminUserReadTestAttr(node, "name")
		if name != "" {
			names[name]++
		}
		if name == "chkSelect" {
			selected = append(selected, nativeAdminUserReadTestAttr(node, "value"))
		}
		if name == "TextBox8" && nativeAdminUserReadTestAttr(node, "value") != "QQ&raw" {
			t.Fatal("QQ filter was removed or encoded twice")
		}
	}
	for _, name := range []string{"csrf", "CommandType", "hidHangBiaoShis", "sort", "direction", "tb_page", "tb_pagecount", "TextBox1", "TextBox2", "TextBox3", "TextBox4", "TextBox5", "TextBox6", "TextBox7", "TextBox8"} {
		if names[name] != 1 {
			t.Fatalf("control %s count %d; duplicate query/pager/command fields can reject a real bulk form", name, names[name])
		}
	}
	if strings.Join(selected, ",") != "72,31" || len(nativeAdminUserReadTestNodes(t, body, "th")) != 15 {
		t.Fatal("DOM selection order or original 15 columns changed")
	}
	for _, id := range []string{"Button3", "Button13"} {
		if found, disabled := nativeAdminUserOriginalDisabled(body, id); !found || disabled {
			t.Fatalf("real installed bulk capability %s was not attached to its original button", id)
		}
	}
	for _, id := range []string{"CommandType", "hidHangBiaoShis", "native-user-csrf"} {
		if found, disabled := nativeAdminUserOriginalDisabled(body, id); !found || !disabled {
			t.Fatalf("write control %s escaped safe GET defaults", id)
		}
	}
}

func TestNativeAdminUserOriginalBulkRequiresRealTokenAndValidRead(t *testing.T) {
	row := nativeAdminUserReadTestRow()
	for _, tc := range []struct {
		name string
		p    AdminUserManagePage
		s    NativeAdminUserReadScope
	}{
		{"no-writer", AdminUserManagePage{Users: []repository.AdminManagedUser{row}, Total: 1, Page: 1, PageSize: 15}, NativeAdminUserReadScope{ActorRole: "00"}},
		{"no-actor", AdminUserManagePage{Token: "private-token", Users: []repository.AdminManagedUser{row}, Total: 1, Page: 1, PageSize: 15}, NativeAdminUserReadScope{}},
		{"ordinary-role", AdminUserManagePage{Token: "private-token", Users: []repository.AdminManagedUser{row}, Total: 1, Page: 1, PageSize: 15}, NativeAdminUserReadScope{ActorRole: "02"}},
		{"failed-read", AdminUserManagePage{Token: "private-token", ReadFailed: true, Users: []repository.AdminManagedUser{row}, Total: 1, Page: 1, PageSize: 15}, NativeAdminUserReadScope{ActorRole: "00"}},
		{"invalid-statistics", AdminUserManagePage{Token: "private-token", Users: []repository.AdminManagedUser{row}, Total: -1, Page: 1, PageSize: 15}, NativeAdminUserReadScope{ActorRole: "01"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := NativeAdminUserReadWithScope(tc.p, tc.s)
			for _, id := range []string{"Button3", "Button13"} {
				if found, disabled := nativeAdminUserOriginalDisabled(body, id); !found || !disabled {
					t.Fatalf("%s enabled from role/HTTP/list alone", id)
				}
			}
			if strings.Contains(body, "private-token") {
				t.Fatal("unavailable writer/read token leaked into the page")
			}
		})
	}
}

func TestNativeAdminUserOriginalMessagePreservesPartialFailureAndEscapes(t *testing.T) {
	message := `已确认第1项；第2项写入结果未确认，不要重试。<script>fake-success</script>`
	body := NativeAdminUserReadWithScope(AdminUserManagePage{Message: message, Total: 0}, NativeAdminUserReadScope{Feedback: message})
	if strings.Count(body, "已确认第1项") != 1 || !strings.Contains(body, "第2项写入结果未确认，不要重试。&lt;script&gt;fake-success&lt;/script&gt;") || len(nativeAdminUserReadTestNodes(t, body, "script")) != 1 {
		t.Fatal("actual partial/unconfirmed flash was duplicated, rewritten or executed")
	}
}

func TestNativeAdminUserOriginalNavigationNeedsNativeProducerAndSingleTarget(t *testing.T) {
	scope := NativeAdminUserReadScope{ActorRole: "00", Navigation: map[string]NativeAdminUserReadNavigation{
		"Button9":  {URL: "/admin/add-user.html"},
		"Button6":  {URL: "/admin/reset-user-id.html"},
		"Button11": {URL: "/admin/reset-vip.html"},
		"Button1":  {URL: "/admin/user-modify.html", SelectionParameter: "userid", SingleSelection: true},
		"Button5":  {URL: "/admin/role-to-user.html", SelectionParameter: "userid", SingleSelection: true},
		"Button7":  {URL: "/admin/export.html?kind=username"},
		"Button2":  {URL: "/admin/delete-user.html"},
	}}
	body := NativeAdminUserReadWithScope(AdminUserManagePage{Total: 0}, scope)
	for _, id := range []string{"Button9", "Button6", "Button11", "Button1", "Button5", "Button7"} {
		if found, disabled := nativeAdminUserOriginalDisabled(body, id); !found || disabled {
			t.Fatalf("actual native navigation %s was not wired", id)
		}
	}
	if found, disabled := nativeAdminUserOriginalDisabled(body, "Button2"); !found || !disabled {
		t.Fatal("a guessed navigation URL enabled an unwired delete command")
	}
	for _, want := range []string{`data-user-selection="userid" data-user-single="1"`, `data-user-window="newwindow"`, `data-user-window="vipwindow"`, `height=300,width=350`, `height=350,width=450`} {
		if !strings.Contains(body, want) {
			t.Fatalf("original selection/popup behavior missing: %s", want)
		}
	}
	scope.Navigation["Button1"] = NativeAdminUserReadNavigation{URL: "/admin/user-modify.html", SelectionParameter: "userid", SingleSelection: false}
	body = NativeAdminUserReadWithScope(AdminUserManagePage{Total: 0}, scope)
	if _, disabled := nativeAdminUserOriginalDisabled(body, "Button1"); !disabled {
		t.Fatal("edit acquired an invented multiselect behavior")
	}
}

func TestNativeAdminUserOriginalNativeURLsRejectLegacyCredentialsAndExternalTargets(t *testing.T) {
	for _, raw := range []string{"", "javascript:alert(1)", "//foreign/admin.html", "https://foreign/admin.html", "/admin/user.aspx", "/admin/user.html?sid=x", "/admin/user.html?%73id=x", "/admin/user.html?csrf=x", "/admin/user.html?password=x", "/admin/user.html?userid=1&userid=2", "/admin/user.html#x", "/admin/user.html?x=%zz", "/admin\\user.html"} {
		if nativeAdminUserReadNativeURL(raw) {
			t.Fatalf("unsafe/legacy target admitted: %q", raw)
		}
	}
	for _, raw := range []string{"sid", "csrf", "Password", "needpassword", "token", "__EVENTTARGET", "user&id", "user.id", "用户名"} {
		if nativeAdminUserReadSelectionParameter(raw) {
			t.Fatalf("identity/invalid selection parameter admitted: %q", raw)
		}
	}
	if !nativeAdminUserReadNativeURL("/admin/user.html?userid=72&kind=money") || !nativeAdminUserReadSelectionParameter("userid") {
		t.Fatal("real native target/query parameter rejected")
	}
}

func TestNativeAdminUserOriginalRowCapabilitiesStayInExactOriginalCells(t *testing.T) {
	scope := NativeAdminUserReadScope{RowLinks: map[int64]NativeAdminUserReadRowLinks{72: {
		UserURL: "/admin/user.html?userid=72", SiteURL: "/wapindex.html?siteid=7", DetailsURL: "/admin/details.html?userid=72",
		RMBAdjustURL: "/admin/rmb-add.html?userid=72", RMBLogURL: "/admin/rmb-log.html?userid=72",
		MoneyAdjustURL: "/admin/money-add.html?userid=72", MoneyLogURL: "/admin/money-log.html?userid=72",
	}}}
	row := nativeAdminUserReadTestRow()
	body := NativeAdminUserReadWithScope(AdminUserManagePage{Users: []repository.AdminManagedUser{row}, Total: 1, Page: 1, PageSize: 15}, scope)
	for _, want := range []string{`href="/admin/user.html?userid=72"`, `href="/wapindex.html?siteid=7"`, `href="/admin/details.html?userid=72"`, `href="/admin/rmb-add.html?userid=72"`, `href="/admin/rmb-log.html?userid=72"`, `href="/admin/money-add.html?userid=72"`, `href="/admin/money-log.html?userid=72"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("producer-supplied original cell action missing: %s", want)
		}
	}
	if len(nativeAdminUserReadTestNodes(t, body, "th")) != 15 || strings.Contains(body, "操作</th>") {
		t.Fatal("original cell actions replaced by a new operation column")
	}
	scope.RowLinks[72] = NativeAdminUserReadRowLinks{DetailsURL: "/admin/details.aspx?userid=72"}
	body = NativeAdminUserReadWithScope(AdminUserManagePage{Users: []repository.AdminManagedUser{row}, Total: 1, Page: 1, PageSize: 15}, scope)
	if strings.Contains(body, `href="/admin/details.aspx`) {
		t.Fatal("unmigrated row route emitted a legacy alias")
	}
}

func TestNativeAdminUserOriginalInteractionScriptKeepsReadWriteBoundaries(t *testing.T) {
	for _, want := range []string{`form.method='get'`, `command.disabled=true;selection.disabled=true;csrf.disabled=true`, `if(submitter===search&&page)page.value=form.getAttribute('data-user-page')`, `event.target.name==='tb_page'||event.target.name==='tb_pagecount'?go:search`, `window.confirm`, `chosen.map(function(row){return row.value;}).join(',')`, `form.method='post';form.action='/admin/usermanage.html'`, `window.addEventListener('pageshow'`} {
		if !strings.Contains(nativeAdminUserReadSelectionScript, want) {
			t.Fatalf("critical original/native read-write boundary missing: %s", want)
		}
	}
	for _, forbidden := range []string{"fetch(", "XMLHttpRequest", "setInterval", ".sort(", "new Set(", "parseInt(", "__EVENTTARGET", ".aspx", "document.cookie", "page.value='1'"} {
		if strings.Contains(nativeAdminUserReadSelectionScript, forbidden) {
			t.Fatalf("invented retry/normalization/legacy/auth behavior: %s", forbidden)
		}
	}
}

func TestNativeAdminUserOriginalSortPreservesPageAndNewFieldDirection(t *testing.T) {
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 31, Page: 2, PageSize: 15,
		Fields: map[string]string{"sort": "userid", "direction": "asc"}}
	body := NativeAdminUserRead(p)
	var same, changed bool
	for _, node := range nativeAdminUserReadTestNodes(t, body, "a") {
		href := nativeAdminUserReadTestAttr(node, "href")
		if strings.Contains(href, "sort=userid") && strings.Contains(href, "direction=desc") && strings.Contains(href, "tb_page=2") {
			same = true
		}
		if strings.Contains(href, "sort=myBankMoney") && strings.Contains(href, "direction=asc") && strings.Contains(href, "tb_page=2") {
			changed = true
		}
	}
	if !same || !changed {
		t.Fatal("original same-column direction toggle/new-column preservation/current page were replaced with reset defaults")
	}
}

func TestNativeAdminUserOriginalExpiryComesFromRealDisplayProducer(t *testing.T) {
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 1, Page: 1, PageSize: 15}
	s := NativeAdminUserReadScope{AccessExpiry: map[int64]string{72: "原到期显示<marker>"}}
	body := NativeAdminUserReadWithScope(p, s)
	if !strings.Contains(body, `<td>4<br>原到期显示&lt;marker&gt;</td>`) || strings.Contains(body, "2027-11-16 10:20:30") {
		t.Fatal("actual showIDEndTime display was ignored or treated as trusted HTML")
	}
	s.AccessExpiry[72] = ""
	if !strings.Contains(NativeAdminUserReadWithScope(p, s), `<td>4<br></td>`) {
		t.Fatal("intentional empty expiry was replaced with a guessed date")
	}
}
