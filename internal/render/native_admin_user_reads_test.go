package render

import (
	"maps"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"kelin-go/internal/repository"

	htmltoken "golang.org/x/net/html"
)

func nativeAdminUserReadTestNodes(t *testing.T, body, element string) []*htmltoken.Node {
	t.Helper()
	document, err := htmltoken.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var nodes []*htmltoken.Node
	var visit func(*htmltoken.Node)
	visit = func(node *htmltoken.Node) {
		if node.Type == htmltoken.ElementNode && (element == "" || node.Data == element) {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(document)
	return nodes
}

func nativeAdminUserReadTestAttr(node *htmltoken.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func nativeAdminUserReadTestRow() repository.AdminManagedUser {
	return repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{
		"userid": "72", "siteid": "7", "username": "&lt;raw&gt;", "nickname": "&lt;name&gt;", "sex": "1", "managerlvl": "02",
		"SessionTimeout": "4", "endTime": "2027-11-16 10:20:30", "LockUser": "1", "RMB": "3.1250", "money": "100",
		"myBankMoney": "9007199254740993", "expr": "4", "mobile": "&lt;phone&gt;", "LastLoginTime": "2026-11-16 10:20:30",
		"RegTime": "2020-02-29 13:14:15", "LoginTimes": "5",
	}}
}

func TestNativeAdminUserReadHasSingleNativeFormAndDisabledUnwiredOriginalControls(t *testing.T) {
	p := AdminUserManagePage{Token: "must-not-render-csrf-token", Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 1, Page: 1, PageSize: 15}
	body := NativeAdminUserRead(p)
	forms := nativeAdminUserReadTestNodes(t, body, "form")
	if len(forms) != 1 || nativeAdminUserReadTestAttr(forms[0], "id") != "form1" {
		t.Fatal("the original query, selection, toolbar and pager must share one form1")
	}
	for _, form := range forms {
		if nativeAdminUserReadTestAttr(form, "method") != "get" || nativeAdminUserReadTestAttr(form, "action") != "/admin/usermanage.html" {
			t.Fatal("query/pager escaped the native GET route")
		}
	}
	for _, node := range nativeAdminUserReadTestNodes(t, body, "") {
		for _, attr := range node.Attr {
			if strings.HasPrefix(strings.ToLower(attr.Key), "on") {
				t.Fatalf("event handler emitted: %s", attr.Key)
			}
		}
		if node.Data == "iframe" {
			t.Fatalf("unexpected executable element %s", node.Data)
		}
		if node.Data == "input" {
			name := nativeAdminUserReadTestAttr(node, "name")
			for _, forbidden := range []string{"__EVENTTARGET", "__EVENTARGUMENT"} {
				if name == forbidden {
					t.Fatalf("write/legacy state input %s", name)
				}
			}
			if name == "csrf" || name == "CommandType" || name == "hidHangBiaoShis" {
				var disabled bool
				for _, attr := range node.Attr {
					disabled = disabled || attr.Key == "disabled"
				}
				if !disabled || nativeAdminUserReadTestAttr(node, "value") != "" {
					t.Fatalf("unwired command state submitted by default GET: %s", name)
				}
			}
		}
	}
	for _, node := range nativeAdminUserReadTestNodes(t, body, "a") {
		u, err := url.Parse(nativeAdminUserReadTestAttr(node, "href"))
		if err != nil || u.Host != "" || u.Scheme != "" || u.Path != "/admin/usermanage.html" {
			t.Fatalf("unimplemented/non-native link %v", u)
		}
	}
	if strings.Contains(body, "待实现") || strings.Contains(body, "返回后台首页") || len(nativeAdminUserReadTestNodes(t, body, "script")) != 1 {
		t.Fatal("new placeholder prose/navigation or missing selection behavior")
	}
	for _, node := range nativeAdminUserReadTestNodes(t, body, "input") {
		if nativeAdminUserReadTestAttr(node, "type") == "button" && nativeAdminUserReadTestAttr(node, "aria-disabled") != "true" {
			t.Fatal("unwired original button was enabled")
		}
	}
	if strings.Contains(body, p.Token) || strings.Contains(body, `method="post"`) {
		t.Fatal("read renderer emitted token or POST")
	}
}

func TestNativeAdminUserReadLatestColumnsExactBankAndRegistrationTime(t *testing.T) {
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 16, Page: 2, PageSize: 15}
	body := NativeAdminUserRead(p)
	for _, want := range []string{"序号", "会员ID", "网站ID", "用户名", "管理权限", "访问级别", "状态", "RMB￥", "虚拟币", "银行存款", "经验", "手机", "登录时间", "在线(秒)",
		`<td>16</td>`, `<td>9007199254740993</td>`, `<td>3.13<br><br>`, `2026-11-16 10:20:30<br>-<br>2020-02-29 13:14:15`, `<td>4<br>2027-11-16 10:20:30`, "性别：<b>男</b>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing latest read-table detail %s", want)
		}
	}
	if len(nativeAdminUserReadTestNodes(t, body, "th")) != 15 {
		t.Fatal("latest read table columns were lost")
	}
	for _, raw := range []string{"-9007199254740993", "9223372036854775807"} {
		p.Users[0].Values["myBankMoney"] = raw
		if !strings.Contains(NativeAdminUserRead(p), `<td>`+raw+`</td>`) {
			t.Fatalf("bank amount changed precision: %s", raw)
		}
	}
}

func TestNativeAdminUserReadAllFiltersAndGETSortPagingPreserveRawValues(t *testing.T) {
	fields := map[string]string{"DropDownList1": "1", "DropDownList2": "classadmin", "DropDownList3": "4", "TextBox1": "72", "TextBox2": "&lt;search&gt;", "TextBox3": "a&amp;b", "TextBox4": "-1", "TextBox5": "x&amp;y@mail", "TextBox6": "2", "TextBox7": "13800138000", "TextBox8": "12%_3", "sort": "mybankmoney", "direction": "desc", "siteid": "foreign", "Super": "true", "csrf": "secret", "__EVENTTARGET": "DataGrid1"}
	before := maps.Clone(fields)
	p := AdminUserManagePage{Fields: fields, Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 31, Page: 2, PageSize: 15}
	body := NativeAdminUserRead(p)
	inputs := map[string]string{}
	for _, node := range nativeAdminUserReadTestNodes(t, body, "input") {
		inputs[nativeAdminUserReadTestAttr(node, "name")] = nativeAdminUserReadTestAttr(node, "value")
	}
	for _, name := range []string{"TextBox1", "TextBox2", "TextBox3", "TextBox4", "TextBox5", "TextBox6", "TextBox7", "TextBox8", "tb_page", "tb_pagecount", "sort", "direction"} {
		if _, present := inputs[name]; !present {
			t.Fatalf("missing filter/pager input %s", name)
		}
	}
	if inputs["TextBox2"] != "<search>" || inputs["TextBox3"] != "a&b" || inputs["TextBox5"] != "x&y@mail" {
		t.Fatalf("search display decoded zero/two times: %v", inputs)
	}
	var bankSort, previous, next bool
	for _, node := range nativeAdminUserReadTestNodes(t, body, "a") {
		u, _ := url.Parse(nativeAdminUserReadTestAttr(node, "href"))
		if u.Path != "/admin/usermanage.html" {
			continue
		}
		q := u.Query()
		if q.Get("TextBox2") != "<search>" || q.Get("TextBox3") != "a&b" || q.Get("TextBox5") != "x&y@mail" || q.Get("TextBox8") != "12%_3" || q.Get("tb_pagecount") != "15" {
			t.Fatalf("GET link lost/refiltered query: %v", q)
		}
		for _, key := range []string{"siteid", "Super", "csrf", "__EVENTTARGET", "__EVENTARGUMENT"} {
			if q.Has(key) {
				t.Fatalf("unexpected field propagated into native query: %s", key)
			}
		}
		bankSort = bankSort || q.Get("sort") == "myBankMoney" && q.Get("direction") == "asc" && q.Get("tb_page") == "2"
		previous = previous || q.Get("sort") == "myBankMoney" && q.Get("direction") == "desc" && q.Get("tb_page") == "1"
		next = next || q.Get("sort") == "myBankMoney" && q.Get("direction") == "desc" && q.Get("tb_page") == "3"
	}
	if !bankSort || !previous || !next || !maps.Equal(fields, before) {
		t.Fatal("sort toggle/paging was missing or DTO fields mutated")
	}
}

func TestNativeAdminUserReadStoredBoundariesEscapeOnceWithoutHTMLExecution(t *testing.T) {
	user := nativeAdminUserReadTestRow()
	user.Values["nickname"] = `&amp;lt;svg onload=alert(1)&amp;gt;`
	user.Values["mobile"] = `&lt;img src=x onerror=alert(1)&gt;`
	user.Values["username"] = `&lt;raw&gt;`
	user.Values["myBankMoney"] = `<script>alert(1)</script>`
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{user}, Total: 1, Page: 1, PageSize: 15,
		Message: `</p><script>alert(1)</script>`, Fields: map[string]string{"TextBox1": `" autofocus onfocus="alert(1)`, "tb_page": `" onfocus="alert(2)`}}
	body := NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{Feedback: p.Message})
	for _, want := range []string{`昵 称:<b>&amp;lt;svg onload=alert(1)&amp;gt;`, `&lt;img src=x onerror=alert(1)&gt;`, `用户名:&amp;lt;raw&amp;gt;`, `&lt;script&gt;alert(1)&lt;/script&gt;`} {
		if !strings.Contains(body, want) {
			t.Fatalf("incorrect stored/raw boundary %s", want)
		}
	}
	for _, element := range []string{"svg"} {
		if len(nativeAdminUserReadTestNodes(t, body, element)) != 0 {
			t.Fatalf("stored/raw text became %s", element)
		}
	}
	if len(nativeAdminUserReadTestNodes(t, body, "script")) != 1 || len(nativeAdminUserReadTestNodes(t, body, "img")) != 3 {
		t.Fatal("untrusted data created script/image elements beside the original owned assets")
	}
	for _, node := range nativeAdminUserReadTestNodes(t, body, "input") {
		for _, attr := range node.Attr {
			if strings.HasPrefix(attr.Key, "on") || attr.Key == "autofocus" {
				t.Fatal("raw validation input escaped its value attribute")
			}
		}
	}
	user.Values["nickname"] = "saved /Admin/UserModify.aspx?UserID=72"
	p.Users = []repository.AdminManagedUser{user}
	if !strings.Contains(NativeAdminUserRead(p), "saved /Admin/UserModify.aspx?UserID=72") {
		t.Fatal("renderer rewrote stored text as if it were navigation")
	}
}

func TestNativeAdminUserReadLatestIdentitySuffixAndOrdinaryOptionArePlain(t *testing.T) {
	p := AdminUserManagePage{Identities: []repository.AdminUserIdentity{{ID: 4, Name: "prefix0123456789"}, {ID: 5, Name: "<tag>"}}, Fields: map[string]string{"DropDownList3": "4"}, Total: 0}
	body := NativeAdminUserRead(p)
	for _, want := range []string{`<option value="4" selected>4_23456789</option>`, `<option value="5">5_&lt;tag&gt;</option>`, `<option value="0">0_普通会员</option>`} {
		if !strings.Contains(body, want) {
			t.Fatalf("latest plain identity option missing: %s", want)
		}
	}
	if len(nativeAdminUserReadTestNodes(t, body, "tag")) != 0 || strings.Contains(body, "prefix0123456789") {
		t.Fatal("identity label became markup or lost RIGHT(name,8) rule")
	}
}

func TestNativeAdminUserReadEmptyAndFailedReadsRemainIndependent(t *testing.T) {
	p := AdminUserManagePage{Total: 0}
	empty := NativeAdminUserRead(p)
	if !strings.Contains(empty, "没有符合条件的用户") || !strings.Contains(empty, `data-total="0" data-page="1"`) || strings.Contains(empty, `role="alert"`) {
		t.Fatal("confirmed empty read was presented as a failure")
	}
	p.ReadFailed = true
	p.Users = []repository.AdminManagedUser{nativeAdminUserReadTestRow()}
	p.Total = 1
	failed := NativeAdminUserRead(p)
	if !strings.Contains(failed, `role="alert"`) || strings.Contains(failed, "没有符合条件的用户") || strings.Contains(failed, "9007199254740993") || strings.Contains(failed, `id="DataGrid1"`) || strings.Contains(failed, `id="native-user-pager"`) {
		t.Fatal("failed read leaked a partial list or invented successful statistics")
	}
	if len(nativeAdminUserReadTestNodes(t, failed, "form")) != 1 {
		t.Fatal("failed read removed the safe GET query form")
	}
}

func TestNativeAdminUserReadCompactControlsAndTableOwnOverflow(t *testing.T) {
	body := NativeAdminUserRead(AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 1, Page: 1, PageSize: 15})
	for _, want := range []string{`name="viewport" content="width=device-width,initial-scale=1"`, `.native-user-read-table-wrap{display:block;width:100%;max-width:100%;min-width:0;overflow-x:auto`, `.native-user-read-table{width:100%;font-size:9pt}`, `height:32px`, `background-image:url(/netimages/tab.gif)`, `tabindex="0" role="region" aria-label="用户查询结果，可横向滚动"`, `class="TABLE6"`, `id="tblManageRanks" class="tableBorder"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing compact/owned-overflow contract %s", want)
		}
	}
	if strings.Contains(body, "grid-template") || strings.Contains(body, "max-width:1200px") || strings.Contains(body, "min-width:1150px") || strings.Contains(body, "overflow-x:hidden") {
		t.Fatal("redesigned grid or page-wide overflow suppression returned")
	}
}

func TestNativeAdminUserReadRMBFormattingAndNULLNeverInventBalances(t *testing.T) {
	for raw, want := range map[string]string{"3.1250": "3.13", "-3.1250": "-3.13", "-0.0040": "0.00", "999999999999999.9999": "1000000000000000.00"} {
		user := repository.AdminManagedUser{Values: map[string]string{"RMB": raw}}
		if actual := nativeAdminUserReadRMB(user); actual != want {
			t.Fatalf("RMB %s = %s, want %s", raw, actual, want)
		}
	}
	user := repository.AdminManagedUser{Values: map[string]string{"nickname": "", "RMB": "<invalid>"}}
	if nativeAdminUserReadStored(user, "nickname") != "" || !strings.Contains(nativeAdminUserReadStored(user, "mobile"), `aria-label="空值"`) || nativeAdminUserReadRMB(user) != "&lt;invalid&gt;" {
		t.Fatal("NULL/empty/malformed numeric data was converted into a false value")
	}
	delete(user.Values, "RMB")
	if !strings.Contains(nativeAdminUserReadRMB(user), `aria-label="空值"`) || strings.Contains(nativeAdminUserReadStored(user, "myBankMoney"), "0.00") {
		t.Fatal("missing RMB/bank was synthesized as zero")
	}
}

func TestNativeAdminUserReadCanonicalPagerAfterClampAndOriginalReturnRelation(t *testing.T) {
	fields := map[string]string{"tb_page": "999", "tb_pagecount": "9999", "TextBox3": "a&amp;b"}
	before := maps.Clone(fields)
	body := NativeAdminUserRead(AdminUserManagePage{Fields: fields, Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 30, Page: 2, PageSize: 15})
	inputs := map[string]string{}
	for _, node := range nativeAdminUserReadTestNodes(t, body, "input") {
		inputs[nativeAdminUserReadTestAttr(node, "name")] = nativeAdminUserReadTestAttr(node, "value")
	}
	if inputs["tb_page"] != "2" || inputs["tb_pagecount"] != "15" || inputs["TextBox3"] != "a&b" || !maps.Equal(fields, before) {
		t.Fatalf("clamped page/size or search fields changed: %v", inputs)
	}
	for _, node := range nativeAdminUserReadTestNodes(t, body, "a") {
		if nativeAdminUserReadTestAttr(node, "href") == "/admin/index.html" {
			t.Fatal("renderer added a return relation absent from original UserManage")
		}
	}
	if !strings.Contains(body, `data-total="30" data-page="2" data-page-size="15"`) || !strings.Contains(body, `<option value="2" selected>2</option>`) || strings.Contains(body, `value="999"`) || strings.Contains(body, `value="9999"`) {
		t.Fatal("canonical page/size disagree with the actual read result")
	}
}

func TestNativeAdminUserReadMySQLIdentitySuffixPreservesSupplementaryCharacters(t *testing.T) {
	emoji := "\U0001f600"
	for _, tc := range []struct{ name, suffix string }{
		{"a" + strings.Repeat(emoji, 4) + "x", "a" + strings.Repeat(emoji, 4) + "x"},
		{"ab" + strings.Repeat(emoji, 7) + "x", strings.Repeat(emoji, 7) + "x"},
		{strings.Repeat(emoji, 10), strings.Repeat(emoji, 8)},
	} {
		label := nativeAdminUserReadIdentityLabel(repository.AdminUserIdentity{ID: 5, Name: tc.name})
		if label != "5_"+tc.suffix || strings.ContainsRune(label, '\ufffd') || utf8.RuneCountInString(strings.TrimPrefix(label, "5_")) > 8 {
			t.Fatalf("identity Unicode boundary changed: %q", label)
		}
		body := NativeAdminUserRead(AdminUserManagePage{Identities: []repository.AdminUserIdentity{{ID: 5, Name: tc.name}}, Total: 0})
		var found bool
		for _, node := range nativeAdminUserReadTestNodes(t, body, "option") {
			if nativeAdminUserReadTestAttr(node, "value") == "5" {
				found = true
				if node.FirstChild == nil || node.FirstChild.Data != label {
					t.Fatal("plain Unicode option label or numeric identity changed")
				}
			}
		}
		if !found {
			t.Fatal("numeric identity option disappeared")
		}
	}
}
