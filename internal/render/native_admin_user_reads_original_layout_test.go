package render

import (
	"reflect"
	"strings"
	"testing"

	htmltoken "golang.org/x/net/html"
	"kelin-go/internal/repository"
)

func nativeAdminUserReadTestByID(t *testing.T, body, id string) *htmltoken.Node {
	t.Helper()
	for _, node := range nativeAdminUserReadTestNodes(t, body, "") {
		if nativeAdminUserReadTestAttr(node, "id") == id {
			return node
		}
	}
	t.Fatalf("missing original/native control %s", id)
	return nil
}

func nativeAdminUserReadTestHasAttr(node *htmltoken.Node, name string) bool {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return true
		}
	}
	return false
}

func nativeAdminUserReadTestText(node *htmltoken.Node) string {
	if node == nil {
		return ""
	}
	text := ""
	if node.Type == htmltoken.TextNode {
		text = node.Data
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		text += nativeAdminUserReadTestText(child)
	}
	return text
}

func TestNativeAdminUserReadOriginalTitleGroupingAndVerticalControlOrder(t *testing.T) {
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 31, Page: 2, PageSize: 15, Message: "actual server batch message"}
	body := NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{ActorRole: "00", SiteID: 7})
	for _, want := range []string{`<title>注册会员网站管理</title>`, `background="/NetImages/main_title_02.gif"`, `class="TABLE6"`, `id="tblManageRanks" class="tableBorder"`, `id="DataGrid1" class="tableBorder native-user-read-table"`, `#78ABDE`, `#DDEEFF`, `Go To Page: `, "提示：网站ID300以下为网站模板，请不要删除！", "【超级管理员区】-【配置网站】-【切换网站】", "页面执行时间："} {
		if !strings.Contains(body, want) {
			t.Fatal("original page grouping/text missing", want)
		}
	}
	images := nativeAdminUserReadTestNodes(t, body, "img")
	var paths []string
	for _, image := range images {
		paths = append(paths, nativeAdminUserReadTestAttr(image, "src"))
	}
	if !reflect.DeepEqual(paths, []string{"/NetImages/main_title_01.gif", "/NetImages/i08.gif", "/NetImages/main_title_03.gif"}) {
		t.Fatal("original title band asset order changed", paths)
	}
	last := -1
	for _, anchor := range []string{`class="native-user-read-title"`, `id="tblManageRanks"`, `class="fh native-user-read-toolbar"`, `id="DataGrid1"`, `id="native-user-pager"`, `id="native-user-page-index"`, `id="tb_page"`, `class="native-user-read-warning"`, `class="native-user-read-time"`} {
		index := strings.Index(body, anchor)
		if index <= last {
			t.Fatal("original query/toolbar/grid/pager/warning/footer order changed", anchor)
		}
		last = index
	}
	for _, forbidden := range []string{"old migration prose", "本页提供只读查询", "待实现", "返回后台首页", "查看锁定用户", "银行存款保持数据库原精确值", "grid-template", "max-width:1200px"} {
		if strings.Contains(body, forbidden) {
			t.Fatal("redesign or migration placeholder reappeared", forbidden)
		}
	}
	if strings.Count(body, p.Message) != 1 {
		t.Fatal("actual native batch message was discarded or duplicated")
	}
	for _, element := range []string{"h1", "fieldset", "details", "caption", "iframe"} {
		if len(nativeAdminUserReadTestNodes(t, body, element)) != 0 {
			t.Fatal("redesigned page element returned", element)
		}
	}
}

func TestNativeAdminUserReadOriginalInlineFiltersWidthsAndMaxLengths(t *testing.T) {
	body := NativeAdminUserRead(AdminUserManagePage{Total: 0})
	query := nativeAdminUserReadTestByID(t, body, "native-user-query")
	var order []string
	var visit func(*htmltoken.Node)
	visit = func(node *htmltoken.Node) {
		if node.Type == htmltoken.ElementNode && (node.Data == "input" || node.Data == "select") {
			name := nativeAdminUserReadTestAttr(node, "name")
			if strings.HasPrefix(name, "DropDownList") || strings.HasPrefix(name, "TextBox") {
				order = append(order, name)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(query)
	want := []string{"DropDownList2", "DropDownList1", "DropDownList3", "TextBox1", "TextBox2", "TextBox3", "TextBox8", "TextBox5", "TextBox7", "TextBox4", "TextBox6"}
	if !reflect.DeepEqual(order, want) {
		t.Fatal("original inline/two-row query field order changed", order)
	}
	for name, width := range map[string]string{"TextBox1": "50", "TextBox2": "50", "TextBox3": "50", "TextBox8": "80", "TextBox5": "80", "TextBox7": "80", "TextBox4": "40", "TextBox6": "40"} {
		input := nativeAdminUserReadTestByID(t, body, name)
		if nativeAdminUserReadTestAttr(input, "maxlength") != "20" || nativeAdminUserReadTestAttr(input, "style") != "width:"+width+"px" {
			t.Fatal("original compact input constraint lost", name)
		}
	}
	var queryRows int
	for _, node := range nativeAdminUserReadTestNodes(t, body, "div") {
		if nativeAdminUserReadTestAttr(node, "class") == "native-user-read-query-row" {
			queryRows++
		}
	}
	if queryRows != 2 {
		t.Fatal("query no longer has original two logical rows", queryRows)
	}
	for _, input := range nativeAdminUserReadTestNodes(t, body, "input") {
		if nativeAdminUserReadTestAttr(input, "name") == "bt_DoSearch" && (nativeAdminUserReadTestAttr(input, "value") != "查 询" || nativeAdminUserReadTestAttr(input, "style") != "width:60px") {
			t.Fatal("original query button text/width changed")
		}
	}
	for _, name := range []string{"tb_page", "tb_pagecount"} {
		input := nativeAdminUserReadTestByID(t, body, name)
		if nativeAdminUserReadTestAttr(input, "style") != "width:30px" || nativeAdminUserReadTestHasAttr(input, "maxlength") {
			t.Fatal("original numeric jump control was reinterpreted", name)
		}
	}
}

func TestNativeAdminUserReadOriginalToolbarConditionsAndNoUnregisteredDestinations(t *testing.T) {
	all := []string{"Button9", "Button6", "Button11", "Button1", "Button3", "Button13", "Button5", "Button2", "Button4", "Button12", "Button7", "Button8", "Button10"}
	for _, tc := range []struct {
		role, filter      string
		reset, deleteSite bool
	}{{"00", "00_01", true, true}, {"00", "02", true, false}, {"01", "00_01", false, false}, {"", "00_01", false, false}} {
		p := AdminUserManagePage{Fields: map[string]string{"DropDownList2": tc.filter, "ManagerLvl": "00"}, Total: 0}
		body := NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{ActorRole: tc.role, SiteID: 7})
		var actual, want []string
		for _, id := range all {
			if id == "Button6" && !tc.reset || id == "Button4" && !tc.deleteSite {
				continue
			}
			want = append(want, id)
		}
		for _, node := range nativeAdminUserReadTestNodes(t, body, "input") {
			if nativeAdminUserReadTestAttr(node, "type") != "button" {
				continue
			}
			actual = append(actual, nativeAdminUserReadTestAttr(node, "id"))
			if !nativeAdminUserReadTestHasAttr(node, "disabled") || nativeAdminUserReadTestAttr(node, "aria-disabled") != "true" || nativeAdminUserReadTestHasAttr(node, "onclick") || nativeAdminUserReadTestHasAttr(node, "formaction") {
				t.Fatal("unwired original control could dispatch an action", node)
			}
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatal("original toolbar order or trusted role/filter condition changed", tc, actual, want)
		}
		for _, node := range nativeAdminUserReadTestNodes(t, body, "a") {
			if !strings.HasPrefix(nativeAdminUserReadTestAttr(node, "href"), "/admin/usermanage.html?") {
				t.Fatal("renderer invented an unregistered edit/detail/money/role target")
			}
		}
	}
}

func TestNativeAdminUserReadOriginalCheckboxesAndRowTextWithoutBusinessDispatch(t *testing.T) {
	body := NativeAdminUserRead(AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 1, Page: 1, PageSize: 15})
	var checkboxes []*htmltoken.Node
	for _, node := range nativeAdminUserReadTestNodes(t, body, "input") {
		if nativeAdminUserReadTestAttr(node, "type") == "checkbox" {
			checkboxes = append(checkboxes, node)
		}
	}
	if len(checkboxes) != 2 || nativeAdminUserReadTestAttr(checkboxes[0], "id") != "chkAll" || nativeAdminUserReadTestAttr(checkboxes[1], "name") != "chkSelect" || nativeAdminUserReadTestAttr(checkboxes[1], "value") != "72" {
		t.Fatal("original all/row selection was lost")
	}
	for _, node := range checkboxes {
		var owner *htmltoken.Node
		for parent := node.Parent; parent != nil; parent = parent.Parent {
			if parent.Data == "form" {
				if owner != nil || nativeAdminUserReadTestAttr(parent, "id") != "form1" {
					t.Fatal("original selection must belong to one form1, not a row-level or nested form")
				}
				owner = parent
			}
		}
		if owner == nil {
			t.Fatal("original selection was detached from its single query/command/pager form")
		}
	}
	for _, want := range []string{`用户名:&amp;lt;raw&amp;gt;<br>昵 称:<b>&lt;name&gt;</b><br>性别：<b>男</b>[`, `>详细</span>]`, `>增减</span>｜`, `>日志</span>`, `2026-11-16 10:20:30<br>-<br>2020-02-29 13:14:15`} {
		if !strings.Contains(body, want) {
			t.Fatal("original row wording/bold/link position changed", want)
		}
	}
	for _, forbidden := range []string{"有效期：", "最近：", "注册：", "详细：待实现", "增减 / 日志", "fetch(", `data-user-command="`, `data-user-navigation="`} {
		if strings.Contains(body, forbidden) {
			t.Fatal("invented wording or business dispatch present", forbidden)
		}
	}
	for _, name := range []string{"CommandType", "hidHangBiaoShis", "native-user-csrf"} {
		input := nativeAdminUserReadTestByID(t, body, name)
		if !nativeAdminUserReadTestHasAttr(input, "disabled") || nativeAdminUserReadTestAttr(input, "value") != "" {
			t.Fatal("an unwired command state could submit on default GET")
		}
	}
	scripts := nativeAdminUserReadTestNodes(t, body, "script")
	if len(scripts) != 1 || !strings.Contains(nativeAdminUserReadTestText(scripts[0]), "row.checked=all.checked") || !strings.Contains(nativeAdminUserReadTestText(scripts[0]), "rows.every") {
		t.Fatal("header/row selection synchronization is absent")
	}
}

func TestNativeAdminUserReadOriginalPagerActualScopeFeedbackAndElapsedValue(t *testing.T) {
	ms := int64(8)
	p := AdminUserManagePage{Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()}, Total: 31, Page: 2, PageSize: 15}
	body := NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{Feedback: `actual <feedback>`, ElapsedMilliseconds: &ms})
	index := nativeAdminUserReadTestByID(t, body, "native-user-page-index")
	if nativeAdminUserReadTestHasAttr(index, "name") {
		t.Fatal("page index would duplicate the canonical tb_page query field")
	}
	var options []string
	for option := index.FirstChild; option != nil; option = option.NextSibling {
		if option.Data != "option" {
			continue
		}
		options = append(options, nativeAdminUserReadTestAttr(option, "value"))
		if nativeAdminUserReadTestAttr(option, "value") == "2" && !nativeAdminUserReadTestHasAttr(option, "selected") {
			t.Fatal("original page index not selected at actual page")
		}
	}
	if !reflect.DeepEqual(options, []string{"1", "2", "3"}) || !strings.Contains(body, "actual &lt;feedback&gt;") || !strings.Contains(body, "页面执行时间：8&nbsp;&nbsp;毫秒！") {
		t.Fatal("explicit original pager/feedback/timing boundary changed")
	}
	unknown := NativeAdminUserRead(p)
	if !strings.Contains(unknown, "页面执行时间：—") || strings.Contains(unknown, "页面执行时间：0") {
		t.Fatal("missing elapsed evidence was synthesized as a measured zero")
	}
	pages := nativeAdminUserReadPageIndexes(5000, 1000000000)
	if len(pages) > 13 || pages[0] != 1 || pages[len(pages)-1] != 1000000000 {
		t.Fatal("large valid count allocated an unbounded dropdown or lost end pages", pages)
	}
}
