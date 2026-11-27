package httpapp

import (
	"database/sql"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/repository"
)

// Synthetic request-local display data is not a real login, SQL or command receipt.
func webContentDisplayFixture(global bool) NativeAdminForumWebContentPresentation {
	c := NativeAdminForumWebContentControls{Check: "0", SiteID: "", ClassID: "42", TopicID: "9", Keyword: " raw keyword ", RequestClassID: "42", TransferClassID: "3", TransferTopicID: "0", OrderField: "book_re", OrderType: 1, Page: 2, PageSize: 15}
	f := repository.NativeAdminForumWebContentFilter{Global: global, ScopeSiteID: 1000, OrderField: c.OrderField, OrderType: c.OrderType, Page: c.Page, PageSize: c.PageSize}
	p := NativeAdminForumWebContentPresentation{Global: global, SiteID: 1000, ActorID: 9, Controls: c, QueryToken: "fixture-query-only", Message: "fixture-pending-result", LoadTime: "12.00001",
		Page:    repository.NativeAdminForumWebContentPage{Filter: f, List: repository.AdminForumList{Total: 31, Page: 2, PageSize: 15, Pages: 3}},
		Choices: repository.NativeAdminForumWebContentChoices{Classes: []repository.NativeAdminForumWebContentOption{{Value: "24", Text: "24_actual-class"}, {Value: "3", Text: "3_selected-class"}}, Topics: []repository.NativeAdminForumWebContentOption{{Value: "0", Text: "0_actual-cancel-topic"}, {Value: "9", Text: "9_actual-topic"}}}}
	columns := repository.NativeAdminGlobalForumColumns()
	for _, id := range []int64{903, 21} {
		raw := repository.NativeAdminGlobalForumRow{}
		for i, name := range columns {
			raw.Cells[i] = sql.NullString{Valid: true, String: "raw-" + name}
		}
		set := func(name, value string) {
			for i, col := range columns {
				if col == name {
					raw.Cells[i] = sql.NullString{Valid: true, String: value}
				}
			}
		}
		set("id", strconv.FormatInt(id, 10))
		set("userid", "1000")
		set("book_classid", "42")
		set("ischeck", "0")
		set("book_good", "1")
		set("book_top", "0")
		set("islock", "1")
		set("book_title", "<b>original &amp; stored title</b>")
		set("book_author", "<i>original-author</i>")
		set("classname", "<em>original-class</em>")
		set("book_re", "007")
		set("book_click", "09")
		set("topic", "9")
		set("book_img", "/fixture/original-thumb.jpg")
		raw.Cells[30] = sql.NullString{}
		p.Page.Rows = append(p.Page.Rows, raw)
		p.Page.List.Posts = append(p.Page.List.Posts, repository.AdminForumPost{ID: id})
	}
	commands := []string{"Check", "UnCheck", "Del"}
	if !global {
		commands = append(commands, "Top", "CancelTop", "Good", "CancelGood", "myitem", "mytopic")
	}
	for _, name := range commands {
		p.Commands = append(p.Commands, NativeAdminForumWebContentCommandState{Command: name, Token: "fixture-real-shared-command-csrf", PendingReason: "EXPLICIT_PENDING_" + name})
	}
	p.Commands[0].Implemented = true
	p.Commands[0].PendingReason = ""
	if !global {
		p.Cache = NativeAdminForumWebContentCache{Qualified: true, Raw: "1", Enabled: true}
	}
	return p
}
func webContentDisplayRoutes() NativeAdminForumWebContentDisplayRoutes {
	return NativeAdminForumWebContentDisplayRoutes{GlobalReplies: "/bbs/admin_guestlist.html", ScopedReplies: "/bbs/guestlist.html", Preview: "/bbs/viewUser.html", WAP: "/bbs/view.html"}
}
func webContentDisplayClone(p NativeAdminForumWebContentPresentation) NativeAdminForumWebContentPresentation {
	p.Page = repository.CloneNativeAdminForumWebContentPage(p.Page)
	p.Choices = repository.CloneNativeAdminForumWebContentChoices(p.Choices)
	p.Commands = append([]NativeAdminForumWebContentCommandState(nil), p.Commands...)
	return p
}
func webContentDisplayRender(t *testing.T, p NativeAdminForumWebContentPresentation) string {
	t.Helper()
	out, err := NewNativeAdminForumWebContentDisplayPresenter(webContentDisplayRoutes())(p)
	if err != nil || out == "" {
		t.Fatal("legal original display baseline failed", err)
	}
	return out
}
func webContentDisplayNodes(t *testing.T, s string, predicate func(*html.Node) bool) []*html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if predicate(n) {
			out = append(out, n)
		}
		for x := n.FirstChild; x != nil; x = x.NextSibling {
			walk(x)
		}
	}
	walk(doc)
	return out
}
func webContentDisplayAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func webContentDisplayByID(t *testing.T, s, id string) *html.Node {
	t.Helper()
	nodes := webContentDisplayNodes(t, s, func(n *html.Node) bool { return n.Type == html.ElementNode && webContentDisplayAttr(n, "id") == id })
	if len(nodes) != 1 {
		t.Fatalf("original id %s has %d nodes", id, len(nodes))
	}
	return nodes[0]
}

func TestNativeAdminForumWebContentDisplayTwoOriginalColumnOrders(t *testing.T) {
	for _, global := range []bool{true, false} {
		p := webContentDisplayFixture(global)
		v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"selection", "sequence", "ischeck", "userid", "book_classid", "classname", "book_title", "book_re", "book_click", "book_date"}
		if !global {
			want = []string{"selection", "sequence", "ischeck", "book_classid", "wap", "book_img", "book_title", "book_author", "book_re", "book_click", "book_good", "book_top", "topic", "islock", "book_date"}
		}
		var actual []string
		for _, c := range v.Columns {
			actual = append(actual, c.Key)
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatal("global/scoped columns merged", actual)
		}
		for _, r := range v.Rows {
			if len(r.Cells) != len(want) {
				t.Fatal("row width changed")
			}
		}
		body := webContentDisplayRender(t, p)
		grid := webContentDisplayByID(t, body, "DataGrid1")
		if webContentDisplayAttr(grid, "data-original-column-count") != strconv.Itoa(len(want)) {
			t.Fatal("column ledger changed")
		}
		for n := grid.FirstChild; n != nil; n = n.NextSibling {
			if n.Data == "thead" || n.Data == "tfoot" {
				var count int
				var walk func(*html.Node)
				walk = func(x *html.Node) {
					if x.Data == "td" {
						count++
					}
					for y := x.FirstChild; y != nil; y = y.NextSibling {
						walk(y)
					}
				}
				walk(n)
				if count != len(want) {
					t.Fatal("header/footer column count drift")
				}
			}
		}
		for _, td := range webContentDisplayNodes(t, body, func(n *html.Node) bool {
			return n.Data == "td" && n.Parent != nil && webContentDisplayAttr(n.Parent, "data-post-id") != ""
		}) {
			key := webContentDisplayAttr(td, "data-column")
			center := key == "ischeck" || key == "book_good" || key == "book_top" || key == "islock"
			if (webContentDisplayAttr(td, "align") == "center") != center {
				t.Fatal("original row status/icon alignment changed", key)
			}
		}
		if v.Rows[0].Sequence != "16" || v.Rows[1].Sequence != "17" || v.Rows[0].ID != "903" || v.Rows[1].ID != "21" {
			t.Fatal("record id replaced original sequence")
		}
	}
}
func TestNativeAdminForumWebContentDisplayOriginalFieldsAllVisibleControls(t *testing.T) {
	for _, global := range []bool{true, false} {
		p := webContentDisplayFixture(global)
		body := webContentDisplayRender(t, p)
		fields := []string{"DropDownList1", "bt_DoSearch", "tb_page", "tb_pagecount", "bt_go", "CommandType", "hidHangBiaoShis", "csrf"}
		if global {
			fields = append(fields, "TextBox3", "TextBox1", "TextBox2")
		} else {
			fields = append(fields, "TextBox4", "totopic", "TextBox5", "DropDownList2", "DropDownList3")
		}
		for _, id := range fields {
			n := webContentDisplayByID(t, body, id)
			if webContentDisplayAttr(n, "name") != id {
				t.Fatal("original field name lost", id)
			}
		}
		limit := 5
		if !global {
			limit = 18
		}
		for i := 1; i <= limit; i++ {
			n := webContentDisplayByID(t, body, "Button"+strconv.Itoa(i))
			for _, a := range n.Attr {
				if a.Key == "disabled" || a.Key == "hidden" {
					t.Fatal("unimplemented visible toolbar concealed", i)
				}
			}
		}
		if global && strings.Contains(body, "id=\"Button6\"") {
			t.Fatal("commented global edit became live")
		}
		if webContentDisplayAttr(webContentDisplayByID(t, body, "bt_DoSearch"), "type") != "submit" || webContentDisplayAttr(webContentDisplayByID(t, body, "bt_go"), "type") != "submit" {
			t.Fatal("query/go submitter contract lost")
		}
		if strings.Contains(body, "/admin/forum.html") || strings.Contains(body, ".aspx") || strings.Contains(body, "__VIEWSTATE") || strings.Contains(body, "__EVENTTARGET") {
			t.Fatal("original producer proxied/compatibility protocol leaked")
		}
	}
}
func TestNativeAdminForumWebContentDisplayScopedThumbnailChoicesAndRaw31(t *testing.T) {
	p := webContentDisplayFixture(false)
	before := webContentDisplayClone(p)
	v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, before) || !reflect.DeepEqual(v.Rows[0].Raw, p.Page.Rows[0]) {
		t.Fatal("full nullable raw31 mutated/projected away")
	}
	if v.Rows[0].Raw.Cells[30].Valid || v.Rows[0].Raw.Cells[30].String != "" {
		t.Fatal("NULL became an empty/zero valid cell")
	}
	v.Rows[0].Raw.Cells[30] = sql.NullString{Valid: true, String: "changed"}
	v.Choices.Classes[0].Text = "changed"
	v.Commands[0].Token = "changed"
	if !reflect.DeepEqual(p, before) {
		t.Fatal("request-local clone aliases inputs")
	}
	body := webContentDisplayRender(t, p)
	if !strings.Contains(body, "src=\"/fixture/original-thumb.jpg\" width=\"100\" height=\"50\"") || !strings.Contains(body, "<b>original &amp; stored title</b>") {
		t.Fatal("raw original thumbnail/content replaced by modern/card/encoded values")
	}
	for _, id := range []string{"DropDownList2", "DropDownList3"} {
		node := webContentDisplayByID(t, body, id)
		var values []string
		for x := node.FirstChild; x != nil; x = x.NextSibling {
			if x.Data == "option" {
				values = append(values, webContentDisplayAttr(x, "value"))
			}
		}
		want := []string{"24", "3"}
		if id == "DropDownList3" {
			want = []string{"0", "9"}
		}
		if !reflect.DeepEqual(values, want) {
			t.Fatal("actual dropdown values/order guessed", values)
		}
	}
}
func TestNativeAdminForumWebContentDisplayIndependentCommandTokensAndPending(t *testing.T) {
	p := webContentDisplayFixture(false)
	body := webContentDisplayRender(t, p)
	seenCommands := map[string]bool{}
	nodes := webContentDisplayNodes(t, body, func(n *html.Node) bool { return n.Data == "input" && webContentDisplayAttr(n, "data-command") != "" })
	if len(nodes) != 9 {
		t.Fatal("original scoped command controls lost")
	}
	for _, n := range nodes {
		token := webContentDisplayAttr(n, "data-command-token")
		name := strings.ToLower(webContentDisplayAttr(n, "data-command"))
		if token == "" || token == p.QueryToken || seenCommands[name] {
			t.Fatal("command token reused query or command identity duplicated")
		}
		seenCommands[name] = true
		if strings.EqualFold(webContentDisplayAttr(n, "data-command"), "Check") {
			if webContentDisplayAttr(n, "data-command-implemented") != "true" {
				t.Fatal("real state lost")
			}
		} else {
			if webContentDisplayAttr(n, "data-command-implemented") != "false" || webContentDisplayAttr(n, "data-pending-reason") == "" {
				t.Fatal("pending command fake completed/hidden")
			}
		}
	}
	if !strings.Contains(body, p.Message) || webContentDisplayAttr(webContentDisplayByID(t, body, "CommandType"), "value") != "" || webContentDisplayAttr(webContentDisplayByID(t, body, "hidHangBiaoShis"), "value") != "" {
		t.Fatal("message/read sentinels forged")
	}
}
func TestNativeAdminForumWebContentDisplaySortAndPagerExplicitDirections(t *testing.T) {
	for _, global := range []bool{true, false} {
		p := webContentDisplayFixture(global)
		v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range v.Columns {
			if c.Key == "book_title" && c.SortURL != "" {
				t.Fatal("title acquired sorter")
			}
			if c.SortURL == "" {
				continue
			}
			u, _ := url.Parse(c.SortURL)
			q := u.Query()
			direction := "1"
			if c.Key == "book_re" {
				direction = "0"
			}
			if q.Get("sort") != c.Key || q.Get("direction") != direction || q.Get("page") != "2" || q.Get("classid") != "42" {
				t.Fatal("same/new field direction or current page changed", c.SortURL)
			}
		}
		for _, target := range []string{v.FirstURL, v.PreviousURL, v.NextURL, v.LastURL} {
			u, _ := url.Parse(target)
			if u.Query().Get("direction") != "1" || u.Query().Get("sort") != "book_re" || u.Query().Get("classid") != "42" {
				t.Fatal("pager toggles sorting or loses request class")
			}
		}
		body := webContentDisplayRender(t, p)
		pager := webContentDisplayByID(t, body, "AspNetPager1")
		want := "select"
		if !global {
			want = "input"
		}
		if pager.Data != want {
			t.Fatal("original global dropdown/scoped textbox merged")
		}
	}
}
func TestNativeAdminForumWebContentDisplayDistinctNativeReplyPreviewWAPLinks(t *testing.T) {
	for _, global := range []bool{true, false} {
		p := webContentDisplayFixture(global)
		v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
		if err != nil {
			t.Fatal(err)
		}
		want := "/bbs/guestlist.html"
		if global {
			want = "/bbs/admin_guestlist.html"
		}
		if v.ReplyURL != want {
			t.Fatal("global/scoped replies mixed")
		}
		for _, cell := range v.Rows[0].Cells {
			if cell.Key == "book_title" && cell.URL != "/bbs/viewUser.html?bookid=903" {
				t.Fatal("admin preview replaced by public view")
			}
			if cell.Key == "wap" {
				u, _ := url.Parse(cell.URL)
				if u.Path != "/bbs/view.html" || u.Query().Get("id") != "903" || u.Query().Get("sid") != "-2-0-0-0-400" {
					t.Fatal("original WAP visitor link changed")
				}
			}
		}
		empty, err := NewNativeAdminForumWebContentDisplayPresenter(NativeAdminForumWebContentDisplayRoutes{})(p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(empty, "data-pending=\"reply-management\"") || !strings.Contains(empty, "data-pending=\"original-row-destination\"") {
			t.Fatal("uninstalled routes hidden/pretend active")
		}
	}
}
func TestNativeAdminForumWebContentDisplayInvalidFramesFailWithoutPartialHTML(t *testing.T) {
	mutations := []func(*NativeAdminForumWebContentPresentation){
		func(p *NativeAdminForumWebContentPresentation) { p.SiteID = 0 }, func(p *NativeAdminForumWebContentPresentation) { p.QueryToken = "" },
		func(p *NativeAdminForumWebContentPresentation) { p.Cache.Qualified = false },
		func(p *NativeAdminForumWebContentPresentation) { p.Cache.Raw = "01" },
		func(p *NativeAdminForumWebContentPresentation) { p.Controls.Check = "0 " },
		func(p *NativeAdminForumWebContentPresentation) { p.Page.Filter.Global = true }, func(p *NativeAdminForumWebContentPresentation) { p.Page.Filter.ScopeSiteID = 2000 },
		func(p *NativeAdminForumWebContentPresentation) { p.Page.List.Pages = 2 }, func(p *NativeAdminForumWebContentPresentation) { p.Page.Rows = nil },
		func(p *NativeAdminForumWebContentPresentation) { p.Page.List.Posts[0].ID = 9 }, func(p *NativeAdminForumWebContentPresentation) { p.Page.Rows[0].Cells[1].String = "2000" },
		func(p *NativeAdminForumWebContentPresentation) {
			p.Page.Rows[0].Cells[30] = sql.NullString{String: "false-null", Valid: false}
		},
		func(p *NativeAdminForumWebContentPresentation) { p.Commands[0].Token = p.QueryToken }, func(p *NativeAdminForumWebContentPresentation) { p.Commands[1].Command = p.Commands[0].Command },
		func(p *NativeAdminForumWebContentPresentation) { p.Commands[0].Command = "unexpected" }, func(p *NativeAdminForumWebContentPresentation) { p.Commands[0].Token = "" },
		func(p *NativeAdminForumWebContentPresentation) { p.Commands[1].PendingReason = "" }, func(p *NativeAdminForumWebContentPresentation) { p.Choices.Classes = nil },
		func(p *NativeAdminForumWebContentPresentation) { p.Choices.Topics[1].Value = p.Choices.Topics[0].Value },
		func(p *NativeAdminForumWebContentPresentation) {
			p.Controls.OrderField = "book_title"
			p.Page.Filter.OrderField = "book_title"
		},
	}
	for _, edit := range mutations {
		p := webContentDisplayFixture(false)
		webContentDisplayRender(t, p)
		edit(&p)
		out, err := NewNativeAdminForumWebContentDisplayPresenter(webContentDisplayRoutes())(p)
		if err == nil || out != "" {
			t.Fatal("invalid source frame wrote fallback/partial HTML")
		}
	}
}
func TestNativeAdminForumWebContentDisplayMissingCommandCapabilityStillVisible(t *testing.T) {
	p := webContentDisplayFixture(false)
	webContentDisplayRender(t, p)
	p.Commands = nil
	body := webContentDisplayRender(t, p)
	for _, id := range []string{"Button16", "Button17", "Button4", "Button2", "Button1", "Button3", "Button10", "Button9", "Button15"} {
		n := webContentDisplayByID(t, body, id)
		if webContentDisplayAttr(n, "data-command-token") != "" || webContentDisplayAttr(n, "data-pending-reason") != "BACKEND_COMMAND_UNAVAILABLE" {
			t.Fatal("missing capability manufactured token or success")
		}
		for _, a := range n.Attr {
			if a.Key == "disabled" || a.Key == "hidden" {
				t.Fatal("missing write capability erased original control")
			}
		}
	}
}
func TestNativeAdminForumWebContentDisplayRejectsAliasDestination(t *testing.T) {
	p := webContentDisplayFixture(true)
	webContentDisplayRender(t, p)
	for _, routes := range []NativeAdminForumWebContentDisplayRoutes{{Preview: "/bbs/book_view.html"}, {GlobalReplies: "/bbs/guestlist.html"}, {ScopedReplies: "/admin/forum.html"}, {WAP: "/bbs/book_view.aspx"}, {Preview: "https://fixture.invalid/bbs/viewUser.html"}} {
		out, err := NewNativeAdminForumWebContentDisplayPresenter(routes)(p)
		if err == nil || out != "" {
			t.Fatal("unproved/legacy/alias destination emitted")
		}
	}
}
func TestNativeAdminForumWebContentDisplayScriptSubmissionContractIsExplicit(t *testing.T) {
	for _, want := range []string{"sort.name = 'sort'", "if (pendingSort && !submitter)"} {
		if !strings.Contains(nativeAdminForumWebContentDisplayJS, want) {
			t.Fatal("sort POST lost original controls/query token/no submitter", want)
		}
	}
	for _, want := range []string{"ids.join(',')", "selection.value !== selected().join(',')", "csrf.value !== pendingButton.getAttribute('data-command-token')", "csrf.value === form.getAttribute('data-query-token')", "submitter.id === 'bt_DoSearch' || submitter.id === 'bt_go'", "enter.name = 'bt_DoSearch'", "finally { pendingButton = null; resetQuery(); }", "target.searchParams.set('page', pager.value)"} {
		if !strings.Contains(nativeAdminForumWebContentDisplayJS, want) {
			t.Fatal("explicit original request contract lost", want)
		}
	}
	for _, forbidden := range []string{".sort(", "new Set(", "fetch(", ".disabled =", ".submit()", "/admin/forum.html", ".aspx"} {
		if strings.Contains(nativeAdminForumWebContentDisplayJS, forbidden) {
			t.Fatal("selection order, visibility or native submission boundary changed", forbidden)
		}
	}
}

func TestNativeAdminForumWebContentDisplayCacheExactOriginalRawDecision(t *testing.T) {
	for _, raw := range []string{"1", "01", " 1", "", "0", "other"} {
		p := webContentDisplayFixture(false)
		p.Cache = NativeAdminForumWebContentCache{Qualified: true, Raw: raw, Enabled: raw == "1"}
		body := webContentDisplayRender(t, p)
		want := nativeAdminForumWebContentDisplayLabel("cacheclosed")
		if raw == "1" {
			want = nativeAdminForumWebContentDisplayLabel("cacheopen")
		}
		if !strings.Contains(body, want) || !strings.Contains(body, "data-pending=\"cache-update\"") {
			t.Fatal("actual raw cache decision/update pending was guessed")
		}
		p.Cache.Enabled = !p.Cache.Enabled
		out, err := NewNativeAdminForumWebContentDisplayPresenter(webContentDisplayRoutes())(p)
		if err == nil || out != "" {
			t.Fatal("incoherent raw/cache decision emitted")
		}
	}
	p := webContentDisplayFixture(true)
	webContentDisplayRender(t, p)
	p.Cache = NativeAdminForumWebContentCache{Qualified: true, Raw: "", Enabled: false}
	if out, err := NewNativeAdminForumWebContentDisplayPresenter(webContentDisplayRoutes())(p); err == nil || out != "" {
		t.Fatal("global page acquired a nonexistent cache state")
	}
}

func TestNativeAdminForumWebContentDisplayPinnedCandidateNumericPagerBlocks(t *testing.T) {
	for _, tc := range []struct {
		page, pages, count int
		labels             []string
	}{
		{6, 13, 5, []string{"<font face=\"webdings\">9</font>", "<font face=\"webdings\">3</font>", "...", "6", "7", "8", "9", "10", "...", "<font face=\"webdings\">4</font>", "<font face=\"webdings\">:</font>"}},
		{11, 22, 10, []string{"<font face=\"webdings\">9</font>", "<font face=\"webdings\">3</font>", "...", "11", "12", "13", "14", "15", "16", "17", "18", "19", "20", "...", "<font face=\"webdings\">4</font>", "<font face=\"webdings\">:</font>"}},
	} {
		items := nativeAdminForumWebContentDisplayPagerOf(tc.page, tc.pages, tc.count, func(p int) string { return "?page=" + strconv.Itoa(p) })
		var labels []string
		selected := 0
		for _, item := range items {
			labels = append(labels, string(item.Label))
			if item.Selected {
				selected++
				if string(item.Label) != strconv.Itoa(tc.page) {
					t.Fatal("current page moved")
				}
			}
		}
		if !reflect.DeepEqual(labels, tc.labels) || selected != 1 {
			t.Fatal("pinned block algorithm replaced by centered/all-pages guess", labels)
		}
		if items[2].URL != "?page="+strconv.Itoa(tc.page-1) || items[len(items)-3].URL != "?page="+strconv.Itoa(tc.page+tc.count) {
			t.Fatal("ellipsis did not target previous block end/next block start")
		}
		if string(items[2].After) != "&nbsp;" || items[len(items)-3].After != "" || string(items[len(items)-2].Before) != "&nbsp;&nbsp;" {
			t.Fatal("pinned candidate spacing changed")
		}
	}
	body := webContentDisplayRender(t, webContentDisplayFixture(false))
	if !strings.Contains(body, "PAGER_COMPONENT_RUNTIME_BINDING_UNVERIFIED") || !strings.Contains(body, nativeAdminForumWebContentDisplayLabel("pagerpending")) {
		t.Fatal("source deduction misrepresented as original runtime widget parity")
	}
}

func TestNativeAdminForumWebContentDisplayCandidateEmptyAndSinglePagePager(t *testing.T) {
	for _, global := range []bool{true, false} {
		p := webContentDisplayFixture(global)
		webContentDisplayRender(t, p)
		p.Page.List.Total, p.Page.List.Page, p.Page.List.Pages = 0, 1, 1
		p.Page.Filter.Page, p.Controls.Page = 1, 1
		p.Page.List.Posts, p.Page.Rows = nil, nil
		v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
		if err != nil || len(v.NumericPager) != 0 || v.PagerSummary != "" || len(v.PageChoices) != 0 {
			t.Fatal("candidate zero-record pager fabricated page contents", err)
		}
		body := webContentDisplayRender(t, p)
		container := webContentDisplayByID(t, body, "AspNetPager1-container")
		if container.FirstChild != nil || strings.Contains(body, "id=\"AspNetPager1\"") {
			t.Fatal("candidate empty pager wrapper rendered navigation/input")
		}
		for _, id := range []string{"tb_page", "tb_pagecount", "bt_go"} {
			webContentDisplayByID(t, body, id)
		}
	}
	items := nativeAdminForumWebContentDisplayPagerOf(1, 1, 5, func(p int) string { return "?page=" + strconv.Itoa(p) })
	if len(items) != 5 || !items[0].Disabled || !items[1].Disabled || !items[2].Selected || !items[3].Disabled || !items[4].Disabled {
		t.Fatal("candidate single-page current/disabled navigation changed")
	}
}

func TestNativeAdminForumWebContentDisplayRealSharedCommandCSRFAndQueryOnlyFrame(t *testing.T) {
	for _, global := range []bool{true, false} {
		p := webContentDisplayFixture(global)
		webContentDisplayRender(t, p)
		for i := range p.Commands {
			p.Commands[i].Token = "fixture-independent-command-" + strconv.Itoa(i)
		}
		webContentDisplayRender(t, p)
		for i := range p.Commands {
			p.Commands[i].Token = "fixture-real-shared-command-csrf"
		}
		p.Controls.ClassID = "777"
		body := webContentDisplayRender(t, p)
		form := webContentDisplayByID(t, body, "form1")
		u, err := url.Parse(webContentDisplayAttr(form, "action"))
		if err != nil || u.Query().Get("classid") != "42" || u.Query().Get("tositeid") != "" {
			t.Fatal("query-only request frame copied from editable controls", err)
		}
		for _, n := range webContentDisplayNodes(t, body, func(n *html.Node) bool { return n.Data == "input" }) {
			if webContentDisplayAttr(n, "name") == "classid" {
				t.Fatal("query-only classid reintroduced as form field")
			}
			if webContentDisplayAttr(n, "data-command") != "" && webContentDisplayAttr(n, "data-command-token") != "fixture-real-shared-command-csrf" {
				t.Fatal("genuine shared command csrf rejected or rewritten")
			}
		}
		p.Commands[1].Token = p.QueryToken
		if out, err := NewNativeAdminForumWebContentDisplayPresenter(webContentDisplayRoutes())(p); err == nil || out != "" {
			t.Fatal("shared command csrf relaxed query-token separation")
		}
	}
}

func webContentDisplayStableURLs(v nativeAdminForumWebContentDisplayView) []string {
	urls := []string{v.FirstURL, v.PreviousURL, v.NextURL, v.LastURL, v.PageBaseURL}
	for _, c := range v.Columns {
		if c.SortURL != "" {
			urls = append(urls, c.SortURL)
		}
	}
	for _, p := range v.NumericPager {
		urls = append(urls, p.URL)
	}
	for _, p := range v.PageChoices {
		urls = append(urls, p.URL)
	}
	return urls
}

func TestNativeAdminForumWebContentDisplayRequestSiteSearchControlSeparation(t *testing.T) {
	p := webContentDisplayFixture(true)
	p.Controls.SiteID = "2000"
	siteFilter := int64(2000)
	p.Page.Filter.SiteID, p.Page.Filter.SearchEvent = &siteFilter, true
	webContentDisplayRender(t, p)
	p.Controls.RequestSiteID = "1000"
	before := webContentDisplayClone(p)
	v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
	if err != nil || !reflect.DeepEqual(p, before) || v.Controls.SiteID != "2000" || *v.Page.Filter.SiteID != 2000 || !v.Page.Filter.SearchEvent {
		t.Fatal("request echo changed editable search state/filter", err)
	}
	u, err := url.Parse(v.Action)
	if err != nil || u.Query().Get("tositeid") != "1000" || u.Query().Get("classid") != "42" || v.ContentURL != "/bbs/admin_userlist.html" {
		t.Fatal("global action replaced request site with editable site", err)
	}
	for _, target := range webContentDisplayStableURLs(v) {
		u, err := url.Parse(target)
		if err != nil || u.Query().Get("tositeid") != "1000" || u.Query().Get("classid") != "42" {
			t.Fatal("sort/pager rewrote original request alias", target, err)
		}
	}
	body := webContentDisplayRender(t, p)
	if webContentDisplayAttr(webContentDisplayByID(t, body, "TextBox3"), "value") != "2000" {
		t.Fatal("request alias overwrote the displayed search textbox")
	}
	for _, n := range webContentDisplayNodes(t, body, func(n *html.Node) bool { return n.Data == "input" }) {
		if name := webContentDisplayAttr(n, "name"); name == "tositeid" || name == "classid" {
			t.Fatal("request-only action state leaked into posted form", name)
		}
	}
}

func TestNativeAdminForumWebContentDisplayEmptyRequestSiteNeverManufactured(t *testing.T) {
	p := webContentDisplayFixture(true)
	p.Controls.SiteID = "2000"
	webContentDisplayRender(t, p)
	v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
	if err != nil || v.Controls.RequestSiteID != "" || v.Controls.SiteID != "2000" {
		t.Fatal("missing request echo changed control state", err)
	}
	for _, target := range append(webContentDisplayStableURLs(v), v.Action) {
		u, err := url.Parse(target)
		if err != nil || u.Query().Has("tositeid") {
			t.Fatal("empty request-site fabricated from editable textbox", target, err)
		}
	}
}

func TestNativeAdminForumWebContentDisplayRequestSiteRawTextRoundTrip(t *testing.T) {
	for _, raw := range []string{"0007", " 0007 ", "\t0007\t", "*07", "value &+=/?"} {
		p := webContentDisplayFixture(true)
		p.Controls.SiteID = "9"
		webContentDisplayRender(t, p)
		p.Controls.RequestSiteID = raw
		v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
		if err != nil || v.Controls.RequestSiteID != raw || v.ContentURL != "/bbs/admin_userlist.html" {
			t.Fatal("qualified decoded request text was normalized", raw, err)
		}
		for _, target := range append(webContentDisplayStableURLs(v), v.Action) {
			u, err := url.Parse(target)
			if err != nil || u.Query().Get("tositeid") != raw {
				t.Fatal("request text failed URL encoding round-trip", raw, target, err)
			}
		}
		for _, c := range v.Rows[0].Cells {
			if c.Key == "userid" && c.URL != "/bbs/admin_userlist.html?tositeid=1000" {
				t.Fatal("request echo replaced original per-row userid link")
			}
		}
		body := webContentDisplayRender(t, p)
		u, err := url.Parse(webContentDisplayAttr(webContentDisplayByID(t, body, "form1"), "action"))
		if err != nil || u.Query().Get("tositeid") != raw || u.Query().Get("classid") != "42" {
			t.Fatal("encoded original action lost either independent request alias", err)
		}
	}
}

func TestNativeAdminForumWebContentDisplayRejectsScopedOrMalformedRequestSite(t *testing.T) {
	for _, raw := range []string{"1000", " ", "\t"} {
		p := webContentDisplayFixture(false)
		webContentDisplayRender(t, p)
		p.Controls.RequestSiteID = raw
		if out, err := NewNativeAdminForumWebContentDisplayPresenter(webContentDisplayRoutes())(p); err == nil || out != "" {
			t.Fatal("scoped presentation admitted global request-site state", raw)
		}
	}
	for _, raw := range []string{"invalid\x00text", string([]byte{0xff})} {
		p := webContentDisplayFixture(true)
		webContentDisplayRender(t, p)
		p.Controls.RequestSiteID = raw
		if out, err := NewNativeAdminForumWebContentDisplayPresenter(webContentDisplayRoutes())(p); err == nil || out != "" {
			t.Fatal("request alias bypassed common text qualification")
		}
	}
}

func TestNativeAdminForumWebContentDisplayNativeWAPRowQueryRoundTrip(t *testing.T) {
	for _, rawClass := range []string{"42", "00042", " 00042 ", "value &+=/?"} {
		p := webContentDisplayFixture(false)
		p.Controls.ClassID = "777"
		p.Controls.RequestClassID = "888"
		for i := range p.Page.Rows {
			for j, name := range repository.NativeAdminGlobalForumColumns() {
				if name == "book_classid" {
					p.Page.Rows[i].Cells[j] = sql.NullString{Valid: true, String: rawClass}
				}
			}
		}
		before := webContentDisplayClone(p)
		v, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
		if err != nil || !reflect.DeepEqual(p, before) {
			t.Fatal("native WAP destination altered input frame", err)
		}
		checkURL := func(target, id string) {
			t.Helper()
			u, err := url.Parse(target)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			want := url.Values{"siteid": {"1000"}, "classid": {rawClass}, "id": {id}, "sid": {"-2-0-0-0-400"}}
			if u.Scheme != "" || u.Host != "" || u.Path != "/bbs/view.html" || u.Fragment != "" || !reflect.DeepEqual(q, want) {
				t.Fatal("native WAP path or original row query changed", target)
			}
		}
		for _, row := range v.Rows {
			found := 0
			for _, cell := range row.Cells {
				if cell.Key == "wap" {
					found++
					checkURL(cell.URL, row.ID)
					if string(cell.Value) != nativeAdminForumWebContentDisplayLabel("wapview") {
						t.Fatal("original WAP visible label changed")
					}
				}
			}
			if found != 1 {
				t.Fatal("original WAP cell removed or duplicated")
			}
		}
		body := webContentDisplayRender(t, p)
		links := webContentDisplayNodes(t, body, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "a" && strings.HasPrefix(webContentDisplayAttr(n, "href"), "/bbs/view.html?")
		})
		if len(links) != len(v.Rows) {
			t.Fatal("rendered original WAP links hidden, disabled or duplicated")
		}
		for i, link := range links {
			checkURL(webContentDisplayAttr(link, "href"), v.Rows[i].ID)
		}
	}
}

func TestNativeAdminForumWebContentDisplayRejectsUnregisteredWAPDestinations(t *testing.T) {
	p := webContentDisplayFixture(false)
	webContentDisplayRender(t, p)
	for _, destination := range []string{
		"/bbs/book_view.html", "/bbs/book_view.aspx", "/bbs/view.aspx", "/BBS/view.html",
		" /bbs/view.html", "/bbs/view.html ", "/bbs/view.html?siteid=9", "/bbs/view.html#fragment",
		"/bbs/%76iew.html", "//fixture.invalid/bbs/view.html", "https://fixture.invalid/bbs/view.html",
	} {
		routes := webContentDisplayRoutes()
		routes.WAP = destination
		if out, err := NewNativeAdminForumWebContentDisplayPresenter(routes)(p); err == nil || out != "" {
			t.Fatal("unregistered, normalized or foreign WAP destination emitted", destination)
		}
	}
}
