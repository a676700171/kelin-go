package httpapp

import (
	"database/sql"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func nativeAdminForumRepliesDisplayFixture(global bool) NativeAdminForumRepliesPresentation {
	row := func(id, content string) repository.NativeAdminForumReplyRow {
		values := []string{id, "site<&", "431", "nick&amp;name", "56", "700", content, "2026-11-20 01:02:03", "0", "0", "1", "876", "0", "0"}
		var out repository.NativeAdminForumReplyRow
		for i, value := range values {
			out.Cells[i] = sql.NullString{String: value, Valid: true}
		}
		return out
	}
	controls := NativeAdminForumRepliesControls{Check: "1", DevID: "original site", ClassID: "56", BookID: "700", Keyword: "raw&amp;", OrderField: "id", OrderType: 1, Page: 2, PageSize: 25}
	filter := repository.NativeAdminForumRepliesFilter{Global: global, SiteID: 12, Keyword: "filtered", OrderField: "id", OrderType: 1, Page: 2, PageSize: 25}
	return NativeAdminForumRepliesPresentation{Global: global, SiteID: 12, ActorID: 34, Controls: controls,
		Page: repository.NativeAdminForumRepliesPage{Filter: filter, Total: 27, Page: 2, PageSize: 25, Pages: 2,
			Rows: []repository.NativeAdminForumReplyRow{row("902", "<b>literal&amp;$</b>"), row("901", "second")}},
		QueryToken: "query<&token", ReviewToken: "review<&token", LoadTime: "12.5", Message: "server<&message",
	}
}

func TestNativeAdminForumRepliesDisplayOriginalLayouts(t *testing.T) {
	for _, want := range []string{"#78ABDE", "#DDEEFF", "background: white"} {
		if !strings.Contains(nativeAdminForumRepliesDisplayCSS, want) {
			t.Fatalf("lost original DataGrid style %q", want)
		}
	}
	for _, global := range []bool{true, false} {
		input := nativeAdminForumRepliesDisplayFixture(global)
		view, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{})
		if err != nil {
			t.Fatal(err)
		}
		body, err := NewNativeAdminForumRepliesDisplayPresenter(NativeAdminForumRepliesDisplayRoutes{})(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"/NetCSS/style.css", "/NetImages/main_title_01.gif", "/NetImages/main_title_02.gif", "/NetImages/main_title_03.gif", "/NetImages/i08.gif", `id="Table1"`, `class="TABLE6"`, `id="tblManageRanks"`, `id="DataGrid1"`, `Go To Page: `, `id="tb_page"`, `id="tb_pagecount"`, `id="bt_go"`, view.Title} {
			if !strings.Contains(body, want) {
				t.Fatalf("global=%v missing %q", global, want)
			}
		}
		header := strings.Split(strings.Split(body, "<thead>")[1], "</thead>")[0]
		footer := strings.Split(strings.Split(body, "<tfoot>")[1], "</tfoot>")[0]
		if strings.Count(header, "<td ") != view.ColumnCount || strings.Count(footer, "<td>") != view.ColumnCount {
			t.Fatalf("global=%v wrong original columns", global)
		}
		toolbar := strings.Split(body[strings.Index(body, `<input id="Button`):], "</td></tr>")[0]
		ids := []string{"Button1", "Button2", "Button5", "Button4"}
		if global {
			ids = []string{"Button1", "Button3", "Button5", "Button2", "Button4"}
			if view.Action != NativeAdminGlobalForumRepliesPath || view.ContentWidth != 300 || view.NicknameWidth != 130 || view.KeywordWidth != 100 || !strings.Contains(body, `id="TextBox3"`) || strings.Contains(body, `data-pending="modify"`) {
				t.Fatal("wrong global shape")
			}
		} else if view.Action != NativeAdminScopedForumRepliesPath || view.ContentWidth != 250 || view.NicknameWidth != 100 || view.KeywordWidth != 191 || strings.Contains(body, `id="TextBox3"`) || !strings.Contains(body, `data-pending="modify"`) {
			t.Fatal("wrong scoped shape")
		}
		last := -1
		for _, id := range ids {
			index := strings.Index(toolbar, `id="`+id+`"`)
			if index <= last {
				t.Fatalf("global=%v toolbar order %s", global, id)
			}
			last = index
		}
	}
}

func TestNativeAdminForumRepliesDisplayRawNullAndDOMOrder(t *testing.T) {
	input := nativeAdminForumRepliesDisplayFixture(true)
	before := repository.CloneNativeAdminForumRepliesPage(input.Page)
	for _, column := range []int{1, 3, 4, 5, 6, 7, 10} {
		input.Page.Rows[1].Cells[column] = sql.NullString{}
	}
	view, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{})
	if err != nil {
		t.Fatal(err)
	}
	if view.Rows[0].ID != "902" || view.Rows[1].ID != "901" || view.Rows[0].Sequence != "26" || view.Rows[1].Sequence != "27" {
		t.Fatal("rows reordered or ordinal changed")
	}
	for i, row := range view.Rows {
		if !reflect.DeepEqual(row.Raw, input.Page.Rows[i]) {
			t.Fatal("raw cells replaced")
		}
	}
	if string(view.Rows[0].Content) != "<b>literal&amp;$</b>" || string(view.Rows[0].Nickname) != "nick&amp;name" || string(view.Rows[0].Date) != "2026-11-20 01:02:03" {
		t.Fatal("raw DataBinder values transformed")
	}
	if view.Rows[1].Content != "" || view.Rows[1].Nickname != "" || view.Rows[1].Date != "" || view.Rows[1].BookID != "" || view.Rows[1].CheckImage != "/NetImages/.gif" {
		t.Fatal("NULL received a model default")
	}
	body, err := NewNativeAdminForumRepliesDisplayPresenter(NativeAdminForumRepliesDisplayRoutes{})(input)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "<b>literal&amp;$</b>") || !strings.Contains(body, "nick&amp;name") || strings.Index(body, `name="chkSelect" value="902"`) > strings.Index(body, `name="chkSelect" value="901"`) {
		t.Fatal("raw output or selected DOM order changed")
	}
	view.Rows[0].Raw.Cells[0].String = "changed"
	if !reflect.DeepEqual(input.Page.Rows[0], before.Rows[0]) {
		t.Fatal("presenter aliases raw rows")
	}
}

func TestNativeAdminForumRepliesDisplaySortAndPagerAreSeparate(t *testing.T) {
	for _, global := range []bool{true, false} {
		input := nativeAdminForumRepliesDisplayFixture(global)
		view, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{})
		if err != nil {
			t.Fatal(err)
		}
		for field, target := range view.SortURLs {
			u, err := url.Parse(target)
			if err != nil || u.Path != view.Action || len(u.Query()) != 1 || u.Query().Get("sort") != field {
				t.Fatal("sort must be one original event")
			}
		}
		if _, ok := view.SortURLs["devid"]; ok != global {
			t.Fatal("website sort exposed in wrong page")
		}
		for _, choice := range view.Choices {
			u, err := url.Parse(choice.URL)
			if err != nil || u.Path != view.Action || len(u.Query()) != 1 || u.Query().Get("page") != choice.Label || u.Query().Has("sort") {
				t.Fatal("pager would toggle sort or overwrite session filters")
			}
		}
		if view.PreviousURL != view.Action+"?page=1" || view.NextURL != "" {
			t.Fatal("pager boundaries changed")
		}
	}
}

func TestNativeAdminForumRepliesDisplayTokensAndUnwiredDelete(t *testing.T) {
	input := nativeAdminForumRepliesDisplayFixture(false)
	body, err := NewNativeAdminForumRepliesDisplayPresenter(NativeAdminForumRepliesDisplayRoutes{})(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`method="post" action="/bbs/guestlist.html"`, `enctype="application/x-www-form-urlencoded"`, `accept-charset="utf-8"`, `data-query-token="query&lt;&amp;token"`, `data-review-token="review&lt;&amp;token"`, `data-delete-token=""`, `id="CommandType" name="CommandType" value="" disabled="disabled"`, `id="hidHangBiaoShis" name="hidHangBiaoShis" value="" disabled="disabled"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing token isolation %q", want)
		}
	}
	deleteControl := strings.Split(strings.Split(body, `<input id="Button4"`)[1], " />")[0]
	if !strings.Contains(deleteControl, `disabled="disabled"`) || !strings.Contains(deleteControl, `data-pending="delete"`) || strings.Contains(deleteControl, "data-review-command") {
		t.Fatal("unqualified deletion was wired")
	}
	for _, forbidden := range []string{"data-delete-action", `name="DeleteCSRF"`, `data-review-command="Del"`, "/bbs/BookView.html", "CanReview"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("invented capability %q", forbidden)
		}
	}
	input.ReviewToken = input.QueryToken
	if _, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{}); !errors.Is(err, ErrNativeAdminForumRepliesDisplay) {
		t.Fatal("query token reused for review")
	}
	input.ReviewToken = ""
	body, err = NewNativeAdminForumRepliesDisplayPresenter(NativeAdminForumRepliesDisplayRoutes{})(input)
	if err != nil || strings.Count(body, `data-pending="review"`) != 2 {
		t.Fatal("missing review token should not block reads or imply authority")
	}
}

func TestNativeAdminForumRepliesDisplayOriginalNativeRouteSeams(t *testing.T) {
	routes := NativeAdminForumRepliesDisplayRoutes{GlobalContent: "/bbs/admin_userlist.html", ScopedContent: "/bbs/userlist.html", Preview: "/bbs/viewUser.html", Modify: "/bbs/admin_modifyUser.html"}
	for _, global := range []bool{true, false} {
		input := nativeAdminForumRepliesDisplayFixture(global)
		view, err := nativeAdminForumRepliesDisplayViewOf(input, routes)
		if err != nil {
			t.Fatal(err)
		}
		if view.Rows[0].PreviewURL != "/bbs/viewUser.html?bookid=700" {
			t.Fatal("preview must use original parent book ID")
		}
		body, err := NewNativeAdminForumRepliesDisplayPresenter(routes)(input)
		if err != nil {
			t.Fatal(err)
		}
		if global {
			if view.ModifyURL != "" || view.RepliesInput != "" || strings.Contains(body, "data-modify=") {
				t.Fatal("global gained a Modify button")
			}
		} else if view.ModifyURL != routes.Modify || view.ContentInput != "TextBox1" || view.RepliesInput != "TextBox4" || !strings.Contains(body, `data-navigation="/bbs/guestlist.html" data-navigation-input="TextBox4"`) {
			t.Fatal("scoped case-sensitive original navigation anomaly repaired")
		}
	}
	for _, bad := range []NativeAdminForumRepliesDisplayRoutes{{Preview: "/bbs/BookView.html"}, {Modify: "/bbs/reply_edit.html"}, {GlobalContent: "/admin/forum.html"}, {ScopedContent: "https://fixture/userlist.html"}, {Preview: "/bbs/viewUser.html?bookid=1"}} {
		if _, err := nativeAdminForumRepliesDisplayViewOf(nativeAdminForumRepliesDisplayFixture(false), bad); !errors.Is(err, ErrNativeAdminForumRepliesDisplay) {
			t.Fatalf("accepted substituted route %+v", bad)
		}
	}
}

func TestNativeAdminForumRepliesDisplaySelectionScriptContract(t *testing.T) {
	for _, want := range []string{`input[name="chkSelect"]`, ".map(function (box) { return box.value; })", "ids.join(',')", "action !== 'Check' && action !== 'UnCheck'", "ids.length > 1", "encodeURIComponent(ids[0])", "reviewing && !deleting && !submitter && !querySubmit", "command.disabled = selection.disabled = true", "csrf.value = form.getAttribute('data-query-token')", "enter.name = 'bt_DoSearch'", "try { form.requestSubmit(); } finally { reviewing = false; }"} {
		if !strings.Contains(nativeAdminForumRepliesDisplayJS, want) {
			t.Fatalf("lost submit/selection contract %q", want)
		}
	}
	for _, forbidden := range []string{"data-review-command=\"Del\"", "form.submit(", "ids.sort", ".reverse(", "bookid=' + encodeURIComponent(document.getElementById('TextBox4')"} {
		if strings.Contains(nativeAdminForumRepliesDisplayJS, forbidden) {
			t.Fatalf("invented or reordered behavior %q", forbidden)
		}
	}
}

func TestNativeAdminForumRepliesDisplayRejectsIncoherentPage(t *testing.T) {
	mutations := []func(*NativeAdminForumRepliesPresentation){
		func(p *NativeAdminForumRepliesPresentation) { p.Controls.Page++ },
		func(p *NativeAdminForumRepliesPresentation) { p.Controls.PageSize++ },
		func(p *NativeAdminForumRepliesPresentation) {
			p.Controls.OrderField = "devid"
			p.Page.Filter.OrderField = "devid"
		},
		func(p *NativeAdminForumRepliesPresentation) { p.Page.Pages++ },
		func(p *NativeAdminForumRepliesPresentation) { p.Page.Total = 0 },
		func(p *NativeAdminForumRepliesPresentation) { p.QueryToken = "" },
		func(p *NativeAdminForumRepliesPresentation) { p.Page.Filter.Global = true },
		func(p *NativeAdminForumRepliesPresentation) {
			p.Page.Rows[0].Cells[6] = sql.NullString{String: "unexpected", Valid: false}
		},
		func(p *NativeAdminForumRepliesPresentation) { p.Page.Rows[0].Cells[0] = sql.NullString{} },
		func(p *NativeAdminForumRepliesPresentation) { p.Page.Rows[0].Cells[6].String = "\xff" },
	}
	for i, mutate := range mutations {
		input := nativeAdminForumRepliesDisplayFixture(false)
		mutate(&input)
		if _, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{}); !errors.Is(err, ErrNativeAdminForumRepliesDisplay) {
			t.Fatalf("accepted incoherent case %d", i)
		}
	}
}

func TestNativeAdminForumRepliesDisplayEmptyPageAndControlStrings(t *testing.T) {
	input := nativeAdminForumRepliesDisplayFixture(false)
	input.Page.Total, input.Page.Page, input.Page.Pages, input.Page.Filter.Page, input.Controls.Page = 0, 1, 1, 1, 1
	input.Page.Rows = nil
	view, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{})
	if err != nil || len(view.Rows) != 0 || len(view.Choices) != 1 || view.Choices[0].Label != "1" {
		t.Fatal("empty list invented rows or page zero")
	}
	body, err := NewNativeAdminForumRepliesDisplayPresenter(NativeAdminForumRepliesDisplayRoutes{})(input)
	if err != nil || !strings.Contains(body, `value="raw&amp;amp;"`) || strings.Contains(body, `name="chkSelect" value=`) {
		t.Fatal("original textbox strings replaced with normalized SQL filters")
	}
}

func TestNativeAdminForumRepliesDisplayPairwiseTokens(t *testing.T) {
	mutations := []struct {
		name   string
		change func(*NativeAdminForumRepliesPresentation)
	}{
		{"query-review", func(p *NativeAdminForumRepliesPresentation) { p.ReviewToken = p.QueryToken }},
		{"query-delete", func(p *NativeAdminForumRepliesPresentation) { p.DeleteToken = p.QueryToken }},
		{"review-delete", func(p *NativeAdminForumRepliesPresentation) { p.DeleteToken = p.ReviewToken }},
		{"delete-utf8", func(p *NativeAdminForumRepliesPresentation) { p.DeleteToken = "\xff" }},
		{"delete-nul", func(p *NativeAdminForumRepliesPresentation) { p.DeleteToken = "delete\x00token" }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			input := nativeAdminForumRepliesDisplayFixture(false)
			input.DeleteToken = "delete<&token"
			if _, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{}); err != nil {
				t.Fatal("distinct-token baseline rejected", err)
			}
			tc.change(&input)
			if _, err := nativeAdminForumRepliesDisplayViewOf(input, NativeAdminForumRepliesDisplayRoutes{}); !errors.Is(err, ErrNativeAdminForumRepliesDisplay) {
				t.Fatal("accepted invalid token relationship")
			}
		})
	}
	for _, review := range []string{"", "review<&token"} {
		for _, deletion := range []string{"", "delete<&token"} {
			input := nativeAdminForumRepliesDisplayFixture(false)
			input.ReviewToken, input.DeleteToken = review, deletion
			body, err := NewNativeAdminForumRepliesDisplayPresenter(NativeAdminForumRepliesDisplayRoutes{})(input)
			if err != nil {
				t.Fatal("independent optional tokens rejected", err)
			}
			if (strings.Count(body, `data-pending="review"`) == 2) != (review == "") ||
				strings.Contains(body, `data-pending="delete"`) != (deletion == "") ||
				strings.Count(body, `name="csrf"`) != 1 || !strings.Contains(body, `id="csrf" name="csrf" value="query&lt;&amp;token"`) {
				t.Fatal("optional token gating or unique query csrf changed")
			}
		}
	}
}

func TestNativeAdminForumRepliesDisplayDeleteTokensAndOriginalToolbar(t *testing.T) {
	for _, global := range []bool{true, false} {
		for _, deletion := range []string{"", "delete<&token"} {
			input := nativeAdminForumRepliesDisplayFixture(global)
			input.DeleteToken = deletion
			body, err := NewNativeAdminForumRepliesDisplayPresenter(NativeAdminForumRepliesDisplayRoutes{})(input)
			if err != nil {
				t.Fatal(err)
			}
			control := strings.Split(strings.Split(body, `<input id="Button4"`)[1], " />")[0]
			for _, want := range []string{`data-delete-command="Del"`, "data-empty-message=\"" + nativeAdminForumRepliesDisplayLabel("deleteempty") + "\"", "data-confirm-message=\"" + nativeAdminForumRepliesDisplayLabel("deleteconfirm") + "\""} {
				if !strings.Contains(control, want) {
					t.Fatalf("global=%v missing original delete contract %q", global, want)
				}
			}
			for _, attribute := range []string{`disabled="disabled"`, `aria-disabled="true"`, `data-pending="delete"`, "title="} {
				if strings.Contains(control, attribute) != (deletion == "") {
					t.Fatalf("global=%v incorrect token gating %q", global, attribute)
				}
			}
			if strings.Contains(control, "data-review-command") || strings.Contains(control, "name=") ||
				strings.Contains(body, `name="DeleteCSRF"`) || strings.Contains(body, "data-delete-action") {
				t.Fatal("delete introduced a new post field, action or review transport")
			}
			toolbar := strings.Split(body[strings.Index(body, `<input id="Button`):], "</td></tr>")[0]
			ids, columns := []string{"Button1", "Button2", "Button5", "Button4"}, 8
			if global {
				ids, columns = []string{"Button1", "Button3", "Button5", "Button2", "Button4"}, 9
			}
			last := -1
			for _, id := range ids {
				index := strings.Index(toolbar, `id="`+id+`"`)
				if index <= last {
					t.Fatalf("global=%v changed toolbar order %s", global, id)
				}
				last = index
			}
			header := strings.Split(strings.Split(body, "<thead>")[1], "</thead>")[0]
			footer := strings.Split(strings.Split(body, "<tfoot>")[1], "</tfoot>")[0]
			if strings.Count(header, "<td ") != columns || strings.Count(footer, "<td>") != columns ||
				!strings.Contains(body, `<option value="0"`) || !strings.Contains(body, `<option value="1" selected="selected"`) {
				t.Fatal("delete changed original columns or checked mapping")
			}
			if deletion != "" && !strings.Contains(body, `data-delete-token="delete&lt;&amp;token"`) {
				t.Fatal("delete token escaped incorrectly")
			}
		}
	}
	if nativeAdminForumRepliesDisplayLabel("deleteempty") != "\u8bf7\u9009\u62e9\u5220\u9664\u9879\uff01" ||
		nativeAdminForumRepliesDisplayLabel("deleteconfirm") != "\u8bf7\u786e\u8ba4\u5220\u9664\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?" {
		t.Fatal("original DoDel messages changed")
	}
}

// This is an authored static source contract, not JavaScript or browser execution.
func TestNativeAdminForumRepliesDisplayDeleteScriptContract(t *testing.T) {
	script := nativeAdminForumRepliesDisplayJS
	start := strings.Index(script, "form.querySelectorAll('[data-delete-command]')")
	end := strings.Index(script, "form.addEventListener('submit'")
	if start < 0 || end <= start {
		t.Fatal("missing independent delete handler")
	}
	handler := script[start:end]
	for _, want := range []string{"if (button.disabled) return", "action !== 'Del'", "var ids = selected()", "ids.length === 0", "data-empty-message", "data-delete-token", "data-query-token", "data-review-token", "if (!window.confirm(button.getAttribute('data-confirm-message'))) return", "command.value = 'Del'", "selection.value = ids.join(',')", "csrf.value = token", "form.action = queryAction", "try { form.requestSubmit(); } finally { deleting = false; }"} {
		if !strings.Contains(handler, want) {
			t.Fatalf("missing delete source contract %q", want)
		}
	}
	confirm := strings.Index(handler, "if (!window.confirm")
	for _, mutation := range []string{"command.disabled =", "command.value =", "selection.value =", "csrf.value =", "form.action =", "deleting = true", "form.requestSubmit("} {
		if strings.Index(handler, mutation) <= confirm {
			t.Fatalf("cancel could mutate transport before confirm: %s", mutation)
		}
	}
	for _, forbidden := range []string{"data-review-command", "data-review-token');\n      command", "bt_go", "bt_DoSearch", "form.submit(", "requestSubmit(button)", "ids.sort", ".reverse("} {
		if strings.Contains(handler, forbidden) {
			t.Fatalf("delete gained query submitter or review transport: %s", forbidden)
		}
	}
	submit := script[end:]
	for _, want := range []string{"deleting && !reviewing && !submitter && !querySubmit", "command.value !== 'Del'", "!selection.value || !csrf.value", "csrf.value !== form.getAttribute('data-delete-token')", "csrf.value === form.getAttribute('data-review-token')", "input[data-enter-submit]", "command.value = selection.value = ''", "command.disabled = selection.disabled = true", "csrf.value = form.getAttribute('data-query-token')", "enter.name = 'bt_DoSearch'", "form.action = queryAction"} {
		if !strings.Contains(submit, want) {
			t.Fatalf("lost delete submit isolation/query reset: %s", want)
		}
	}
}
