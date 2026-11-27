package render

import (
	"database/sql"
	"errors"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/repository"
)

func nativeGlobalForumDisplayFixture() NativeAdminGlobalForumDisplay {
	var raw repository.NativeAdminGlobalForumRow
	raw.Cells[0] = sql.NullString{String: "569", Valid: true}
	return NativeAdminGlobalForumDisplay{
		SiteID: 1000, ActorID: 1000, QueryToken: "query-token", ReviewToken: "review-token",
		Page: repository.NativeAdminGlobalForumPage{
			Filter: repository.NativeAdminGlobalForumFilter{Page: 2, PageSize: 15, OrderField: "id", OrderType: 1},
			List: repository.AdminForumList{Total: 41, Page: 2, PageSize: 15, Pages: 3,
				Posts: []repository.AdminForumPost{{ID: 569, SiteID: 1002, ClassID: 926, Title: "title &amp; body", ClassName: "class", Check: 1, Replies: 9, Clicks: 14, Date: "2026/11/17 12:00:00"}},
			},
			Rows: []repository.NativeAdminGlobalForumRow{raw},
		},
	}
}

func nativeGlobalForumDisplayDOM(t *testing.T, input NativeAdminGlobalForumDisplay) *html.Node {
	t.Helper()
	body, err := NativeAdminGlobalForumDisplayPage(input)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func nativeGlobalForumDisplayAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func nativeGlobalForumDisplayFind(root *html.Node, tag, id string) []*html.Node {
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && (tag == "" || node.Data == tag) && (id == "" || nativeGlobalForumDisplayAttr(node, "id") == id) {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return nodes
}

func nativeGlobalForumDisplayNodeText(node *html.Node) string {
	var out strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			out.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return out.String()
}

func TestNativeAdminGlobalForumDisplayOriginalSingleForm(t *testing.T) {
	doc := nativeGlobalForumDisplayDOM(t, nativeGlobalForumDisplayFixture())
	forms := nativeGlobalForumDisplayFind(doc, "form", "")
	if len(forms) != 1 || nativeGlobalForumDisplayAttr(forms[0], "id") != "form1" || nativeGlobalForumDisplayAttr(forms[0], "method") != "post" || nativeGlobalForumDisplayAttr(forms[0], "action") != "/admin/forum.html" {
		t.Fatal("original single POST form not retained")
	}
	for _, id := range []string{"DropDownList1", "TextBox3", "TextBox1", "TextBox2", "bt_DoSearch", "Button1", "Button3", "Button5", "Button2", "Button4", "DataGrid1", "AspNetPager1", "tb_page", "tb_pagecount", "bt_go", "CommandType", "hidHangBiaoShis", "csrf"} {
		if len(nativeGlobalForumDisplayFind(forms[0], "", id)) != 1 {
			t.Fatalf("missing/duplicated original control %s", id)
		}
	}
	if len(nativeGlobalForumDisplayFind(doc, "", "Button6")) != 0 {
		t.Fatal("commented original edit button became an active control")
	}
}

func TestNativeAdminGlobalForumDisplayOriginalTenColumns(t *testing.T) {
	doc := nativeGlobalForumDisplayDOM(t, nativeGlobalForumDisplayFixture())
	grid := nativeGlobalForumDisplayFind(doc, "table", "DataGrid1")[0]
	head := nativeGlobalForumDisplayFind(grid, "thead", "")[0]
	cells := nativeGlobalForumDisplayFind(head, "td", "")
	if len(cells) != 10 {
		t.Fatalf("columns=%d", len(cells))
	}
	keys := []string{"", "sequence", "state", "site", "classid", "classname", "querytitle", "reply", "click", "date"}
	for i := 1; i < len(keys); i++ {
		if nativeGlobalForumDisplayNodeText(cells[i]) != nativeAdminForumReadLabel(keys[i]) {
			t.Fatalf("column %d changed", i)
		}
	}
	if len(nativeGlobalForumDisplayFind(cells[6], "a", "")) != 0 {
		t.Fatal("non-sortable original title was given a sorter")
	}
	row := nativeGlobalForumDisplayFind(nativeGlobalForumDisplayFind(grid, "tbody", "")[0], "tr", "")[0]
	rows := nativeGlobalForumDisplayFind(row, "td", "")
	if nativeGlobalForumDisplayNodeText(rows[1]) != "16" || nativeGlobalForumDisplayNodeText(rows[6]) != "title & body" || nativeGlobalForumDisplayNodeText(rows[7]) != "9" || nativeGlobalForumDisplayNodeText(rows[8]) != "14" {
		t.Fatal("row geometry/data/sequence not preserved")
	}
}

func TestNativeAdminGlobalForumDisplayUnselectedIsNotCurrentSite(t *testing.T) {
	doc := nativeGlobalForumDisplayDOM(t, nativeGlobalForumDisplayFixture())
	for _, id := range []string{"TextBox3", "TextBox1"} {
		input := nativeGlobalForumDisplayFind(doc, "input", id)[0]
		if nativeGlobalForumDisplayAttr(input, "value") != "" || nativeGlobalForumDisplayAttr(input, "aria-disabled") != "" {
			t.Fatalf("global unselected %s was replaced by a current-site scope", id)
		}
	}
	selectNode := nativeGlobalForumDisplayFind(doc, "select", "DropDownList1")[0]
	options := nativeGlobalForumDisplayFind(selectNode, "option", "")
	if len(options) != 3 {
		t.Fatal("extra WAP status selector options")
	}
	for i, value := range []string{"", "0", "1"} {
		if nativeGlobalForumDisplayAttr(options[i], "value") != value {
			t.Fatal("original WEB status changed")
		}
	}
}

func TestNativeAdminGlobalForumDisplayFilterAndDirectionURLs(t *testing.T) {
	input := nativeGlobalForumDisplayFixture()
	class, site, check := int64(-1), int64(0), int64(0)
	input.Page.Filter.ClassID, input.Page.Filter.SiteID, input.Page.Filter.Check = &class, &site, &check
	input.Page.Filter.Keyword = "x &\u4e2d+=%"
	input.Page.Filter.OrderField, input.Page.Filter.OrderType = "userid", 0
	view, err := nativeAdminGlobalForumDisplayViewOf(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{view.NextURL, view.PreviousURL, view.LastURL, view.FirstURL} {
		u, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if q.Get("classid") != "-1" || q.Get("tositeid") != "0" || q.Get("status") != "0" || q.Get("q") != input.Page.Filter.Keyword || q.Get("direction") != "0" || q.Get("sort") != "userid" {
			t.Fatalf("lost explicit original filter/direction: %s", target)
		}
	}
	for field, target := range view.SortURLs {
		u, _ := url.Parse(target)
		want := "0"
		if field == "userid" {
			want = "1"
		}
		if u.Query().Get("sort") != field || u.Query().Get("direction") != want || u.Query().Get("page") != "2" {
			t.Fatalf("sort reset original direction/current page: %s", target)
		}
	}
}

func TestNativeAdminGlobalForumDisplayHasNoHiddenSize100Cap(t *testing.T) {
	input := nativeGlobalForumDisplayFixture()
	input.Page.Filter.PageSize, input.Page.List.PageSize = 101, 101
	input.Page.List.Total, input.Page.List.Pages = 250, 3
	doc := nativeGlobalForumDisplayDOM(t, input)
	if nativeGlobalForumDisplayAttr(nativeGlobalForumDisplayFind(doc, "input", "tb_pagecount")[0], "value") != "101" {
		t.Fatal("native valid page size was rewritten")
	}
}

func TestNativeAdminGlobalForumDisplayTokenCapabilities(t *testing.T) {
	input := nativeGlobalForumDisplayFixture()
	input.ReviewToken = ""
	doc := nativeGlobalForumDisplayDOM(t, input)
	for _, id := range []string{"Button5", "Button2", "Button4", "Button3"} {
		button := nativeGlobalForumDisplayFind(doc, "input", id)[0]
		if nativeGlobalForumDisplayAttr(button, "aria-disabled") != "true" {
			t.Fatalf("missing true capability enabled %s", id)
		}
	}
	input.ReviewToken = "real-review"
	input.Extras.RepliesURL = "/admin/forum-replies.html"
	input.Extras.Delete = &NativeAdminGlobalForumDeleteDisplay{Action: "/admin/forum-delete.html", Token: "real-delete"}
	doc = nativeGlobalForumDisplayDOM(t, input)
	for _, id := range []string{"Button5", "Button2", "Button4", "Button3"} {
		if nativeGlobalForumDisplayAttr(nativeGlobalForumDisplayFind(doc, "input", id)[0], "aria-disabled") != "" {
			t.Fatalf("actual producer capability remained disabled %s", id)
		}
	}
	form := nativeGlobalForumDisplayFind(doc, "form", "form1")[0]
	if nativeGlobalForumDisplayAttr(form, "data-review-token") != "real-review" || nativeGlobalForumDisplayAttr(form, "data-delete-token") != "real-delete" || nativeGlobalForumDisplayAttr(nativeGlobalForumDisplayFind(doc, "input", "csrf")[0], "value") != "query-token" {
		t.Fatal("query/review/delete CSRF capabilities conflated")
	}
}

func TestNativeAdminGlobalForumDisplayExactQuickLinkScope(t *testing.T) {
	view, err := nativeAdminGlobalForumDisplayViewOf(nativeGlobalForumDisplayFixture())
	if err != nil {
		t.Fatal(err)
	}
	row := view.Rows[0]
	if row.SiteURL != "/admin/forum.html?tositeid=1002" || row.ClassURL != "/admin/forum.html?classid=926" || row.ViewURL != "" {
		t.Fatal("quick link inherited hidden site or a fake post-management URL")
	}
}

func TestNativeAdminGlobalForumDisplayEscapesUntrustedData(t *testing.T) {
	input := nativeGlobalForumDisplayFixture()
	input.Message = "<img src=x onerror=alert(1)>"
	input.Page.List.Posts[0].Title = "&lt;script&gt;alert(2)&lt;/script&gt;"
	input.Page.List.Posts[0].ClassName = "<iframe>"
	doc := nativeGlobalForumDisplayDOM(t, input)
	if len(nativeGlobalForumDisplayFind(doc, "iframe", "")) != 0 || len(nativeGlobalForumDisplayFind(doc, "script", "")) != 1 {
		t.Fatal("data became executable markup")
	}
	for _, img := range nativeGlobalForumDisplayFind(doc, "img", "") {
		if nativeGlobalForumDisplayAttr(img, "onerror") != "" {
			t.Fatal("message injected an image handler")
		}
	}
}

func TestNativeAdminGlobalForumDisplayRejectsInvalidProjection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*NativeAdminGlobalForumDisplay)
	}{
		{"missing-query-token", func(p *NativeAdminGlobalForumDisplay) { p.QueryToken = "" }},
		{"missing-raw31", func(p *NativeAdminGlobalForumDisplay) { p.Page.Rows = nil }},
		{"row-id-mismatch", func(p *NativeAdminGlobalForumDisplay) { p.Page.Rows[0].Cells[0].String = "570" }},
		{"bad-size", func(p *NativeAdminGlobalForumDisplay) { p.Page.List.PageSize = 0 }},
		{"bad-direction", func(p *NativeAdminGlobalForumDisplay) { p.Page.Filter.OrderType = 2 }},
		{"new-title-sort", func(p *NativeAdminGlobalForumDisplay) { p.Page.Filter.OrderField = "book_title" }},
		{"out-of-page", func(p *NativeAdminGlobalForumDisplay) { p.Page.List.Page = 4 }},
		{"invalid-utf8", func(p *NativeAdminGlobalForumDisplay) { p.Message = string([]byte{0xff}) }},
		{"zero-actor", func(p *NativeAdminGlobalForumDisplay) { p.ActorID = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := nativeGlobalForumDisplayFixture()
			tc.mutate(&input)
			body, err := NativeAdminGlobalForumDisplayPage(input)
			if body != "" || !errors.Is(err, ErrNativeAdminGlobalForumDisplay) {
				t.Fatal("invalid input became a ready page")
			}
		})
	}
}

func TestNativeAdminGlobalForumDisplayRejectsForeignAndLegacyURLShapes(t *testing.T) {
	for _, target := range []string{"https://other.test/admin/forum.html", "//other.test/admin/forum.html", "/admin/forum.aspx", "/admin/forum.html#x", "/admin/\\forum.html", "/admin/../forum.html", "javascript:alert(1)"} {
		t.Run(target, func(t *testing.T) {
			input := nativeGlobalForumDisplayFixture()
			input.Extras.RepliesURL = target
			if body, err := NativeAdminGlobalForumDisplayPage(input); body != "" || err == nil {
				t.Fatal("invalid capability URL accepted")
			}
		})
	}
}

func TestNativeAdminGlobalForumDisplayPostURLProducerErrors(t *testing.T) {
	input := nativeGlobalForumDisplayFixture()
	before := repository.CloneNativeAdminGlobalForumPage(input.Page)
	input.Extras.PostURL = func(row repository.NativeAdminGlobalForumRow) (string, error) {
		row.Cells[0].String = "modified"
		return "", errors.New("route unavailable")
	}
	if body, err := NativeAdminGlobalForumDisplayPage(input); body != "" || err == nil {
		t.Fatal("error callback produced a page")
	}
	if !reflect.DeepEqual(before, input.Page) {
		t.Fatal("presenter changed authoritative page")
	}
	input.Extras.PostURL = func(row repository.NativeAdminGlobalForumRow) (string, error) {
		return "/admin/forum-view.html?id=" + row.Cells[0].String, nil
	}
	view, err := nativeAdminGlobalForumDisplayViewOf(input)
	if err != nil || view.Rows[0].ViewURL != "/admin/forum-view.html?id=569" {
		t.Fatal("actual per-row URL not consumed")
	}
}

func TestNativeAdminGlobalForumDisplayOriginalWidthsAndRuntime(t *testing.T) {
	for _, token := range []string{"width:64px!important", "width:100px!important", "width:30px!important", "height:32px!important", "input[type=\"checkbox\"]", "#DDEEFF", "#78ABDE"} {
		if !strings.Contains(nativeAdminGlobalForumDisplayCSS, token) {
			t.Fatalf("missing original/authorized compact geometry %s", token)
		}
	}
	if strings.Contains(nativeAdminGlobalForumDisplayCSS, "min-width:900px") || strings.Contains(nativeAdminGlobalForumDisplayCSS, "display:grid") || strings.Contains(nativeAdminGlobalForumDisplayCSS, "border-radius") {
		t.Fatal("redesigned original table")
	}
	input := nativeGlobalForumDisplayFixture()
	input.Extras.LoadTime = "12.345"
	doc := nativeGlobalForumDisplayDOM(t, input)
	if !strings.Contains(nativeGlobalForumDisplayNodeText(doc), nativeAdminGlobalForumDisplayLabel("runtime")+"12.345") {
		t.Fatal("actual duration not consumed")
	}
}

func TestNativeAdminGlobalForumDisplayExactSelectionAndEventScript(t *testing.T) {
	for _, token := range []string{"input[name=\"chkSelect\"]", "ids.join(',')", "command.value = action", "data-review-token", "data-query-token", "data-delete-token", "submitter.id === 'bt_go'", "submitter.id === 'bt_DoSearch'", "enter.name = 'bt_DoSearch'", "form.requestSubmit()"} {
		if !strings.Contains(nativeAdminGlobalForumDisplayJS, token) {
			t.Fatalf("missing original native event protocol %s", token)
		}
	}
	if strings.Contains(nativeAdminGlobalForumDisplayJS, ".sort(") || strings.Contains(nativeAdminGlobalForumDisplayJS, "parseInt(box.value") || strings.Contains(nativeAdminGlobalForumDisplayJS, ".aspx") {
		t.Fatal("selection order changed or ASPX reintroduced")
	}
}

func TestNativeAdminGlobalForumDisplayCompletePageSelector(t *testing.T) {
	input := nativeGlobalForumDisplayFixture()
	input.Page.List.Total, input.Page.List.Pages = 15100, 1007
	view, err := nativeAdminGlobalForumDisplayViewOf(input)
	if err != nil || len(view.Choices) != 1007 {
		t.Fatal("original page dropdown silently clipped at old1000cap")
	}
	for i, choice := range view.Choices {
		if choice.Label != strconv.Itoa(i+1) || choice.Selected != (i == 1) {
			t.Fatal("page choices changed order/selection")
		}
	}
}

func TestNativeAdminGlobalForumDisplayOriginalRawControlSlots(t *testing.T) {
	input := nativeGlobalForumDisplayFixture()
	class, site := int64(926), int64(1002)
	input.Page.Filter.ClassID, input.Page.Filter.SiteID = &class, &site
	input.Query = &NativeAdminGlobalForumQueryDisplay{ClassID: " 000926 ", SiteID: "00001002", Keyword: " <entered> "}
	doc := nativeGlobalForumDisplayDOM(t, input)
	for id, value := range map[string]string{"TextBox1": " 000926 ", "TextBox3": "00001002", "TextBox2": " <entered> "} {
		if nativeGlobalForumDisplayAttr(nativeGlobalForumDisplayFind(doc, "input", id)[0], "value") != value {
			t.Fatalf("raw selected control %s replaced by canonical SQL value", id)
		}
	}
	if len(nativeGlobalForumDisplayFind(doc, "entered", "")) != 0 {
		t.Fatal("raw control value became markup")
	}
}
