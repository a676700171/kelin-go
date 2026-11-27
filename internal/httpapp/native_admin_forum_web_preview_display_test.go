package httpapp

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

var _ NativeAdminForumWebPreviewPresenter = NewNativeAdminForumWebPreviewDisplayPresenter()

func nativeAdminForumWebPreviewDisplayFixture() NativeAdminForumWebPreviewPresentation {
	cell := func(value string) sql.NullString { return sql.NullString{String: value, Valid: true} }
	return NativeAdminForumWebPreviewPresentation{
		SiteID: 12, ActorID: 34, PagerToken: "pager<&token", LoadTime: "12.5",
		Page: repository.NativeAdminForumWebPreviewPage{
			BookID: 700, Page: 2, PageSize: 30, Pages: 3, Total: 61,
			Post: &repository.NativeAdminForumWebPreviewPost{ID: 700, SiteID: 99,
				Title: cell("<b>title&amp;$</b>"), Author: cell("author&amp;"), Publisher: cell("<i>publisher</i>"),
				Date: cell("2026-11-20 01:02:03"), ReplyCount: cell("61"), SignInPoints: cell("5"), RewardPoints: cell("6"), Content: cell("<p>raw&amp; [b]not UBB[/b]</p>"),
			},
			Replies: []repository.NativeAdminForumWebPreviewReply{
				{ID: 902, BookID: 700, Floor: 31, Nickname: cell("<b>nick&amp;</b>"), Date: cell("2026-11-20 02:03:04"), IsCheck: cell("1"), Content: cell("reply&amp; [url]literal[/url]")},
				{ID: 901, BookID: 700, Floor: 32, Nickname: cell("second"), Date: cell("2026-11-20 02:04:05"), IsCheck: cell("0"), Content: cell("<div>second</div>")},
			},
		},
	}
}

func TestNativeAdminForumWebPreviewDisplayOriginalStructure(t *testing.T) {
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(nativeAdminForumWebPreviewDisplayFixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<title>&#26597;&#30475;&#24086;&#23376;&#22238;&#22797;</title>`, "/NetCSS/style.css", "/NetImages/main_title_01.gif", "/NetImages/main_title_02.gif", "/NetImages/main_title_03.gif", "/NetImages/i08.gif", "/NetImages/icon_post_show.gif", "/NetImages/user_IsOffline.gif", `class="TABLE6"`, `class="tableBorder"`, `class="threadSeparator"`, `colsan="2"`, `width="210" rowspan="2"`, `<img height="50px" src="/NetImages/spacer.gif" width="1" />`, `id="_ctPostSubject"`, `id="_ThreadStats"`, `id="AspNetPager1"`, `id="bt_return"`, `onclick="return bt_return_onclick()"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing original structure %q", want)
		}
	}
	if strings.Count(body, `id="Table1"`) != 2 {
		t.Fatal("original repeated Table1 ID was repaired")
	}
	for _, absent := range []string{"BookView.html", "needpassword", "tb_title", "tb_rec", "bt_revert", "ViewState", "data-review-command", "data-delete-token", "DoWML", "UBBTo"} {
		if strings.Contains(body, absent) {
			t.Fatalf("invented editor/password/public transport %q", absent)
		}
	}
}

func TestNativeAdminForumWebPreviewDisplayRawPostAndClone(t *testing.T) {
	input := nativeAdminForumWebPreviewDisplayFixture()
	view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
	if err != nil {
		t.Fatal(err)
	}
	if view.Post == nil || view.Post.Raw != *input.Page.Post || view.Page.Post == input.Page.Post {
		t.Fatal("raw top DTO replaced or aliased")
	}
	for _, field := range []struct {
		raw     sql.NullString
		display string
	}{
		{input.Page.Post.Title, string(view.Post.Title)}, {input.Page.Post.Author, string(view.Post.Author)},
		{input.Page.Post.Publisher, string(view.Post.Publisher)}, {input.Page.Post.Date, string(view.Post.Date)},
		{input.Page.Post.ReplyCount, string(view.Post.ReplyCount)}, {input.Page.Post.SignInPoints, string(view.Post.SignInPoints)},
		{input.Page.Post.RewardPoints, string(view.Post.RewardPoints)}, {input.Page.Post.Content, string(view.Post.Content)},
	} {
		if field.display != field.raw.String {
			t.Fatal("direct Eval was escaped/decoded/formatted")
		}
	}
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(input)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "<b>title&amp;$</b>") || !strings.Contains(body, "&nbsp;&nbsp;&nbsp;&nbsp;<p>raw&amp; [b]not UBB[/b]</p>") || !strings.Contains(body, "2026-11-20 01:02:03") {
		t.Fatal("original raw markup/date/four nbsp content changed")
	}
	view.Page.Post.Title.String = "changed"
	view.Page.Replies[0].Content.String = "changed"
	view.Post.Raw.Title.String = "changed"
	view.Replies[0].Raw.Content.String = "changed"
	if input.Page.Post.Title.String != "<b>title&amp;$</b>" || input.Page.Replies[0].Content.String != "reply&amp; [url]literal[/url]" {
		t.Fatal("display mutated source DTO")
	}
}

func TestNativeAdminForumWebPreviewDisplayNilTopRetainsBookOnlyReplies(t *testing.T) {
	input := nativeAdminForumWebPreviewDisplayFixture()
	input.Page.Post = nil
	view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
	if err != nil || view.Post != nil || len(view.Replies) != 2 {
		t.Fatal("empty scoped TopRepeater hid bookid-only replies")
	}
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, `id="_ctPostSubject"`) || strings.Count(body, `id="Table1"`) != 1 || !strings.Contains(body, "reply&amp; [url]literal[/url]") || !strings.Contains(body, `id="AspNetPager1"`) || !strings.Contains(body, `id="bt_return"`) {
		t.Fatal("nil top became public fallback/404/empty page")
	}
	if !strings.Contains(body, `name="bookid" value="700"`) {
		t.Fatal("nil top lost selected book ID")
	}
}

func TestNativeAdminForumWebPreviewDisplayRawNullStatusAndDate(t *testing.T) {
	input := nativeAdminForumWebPreviewDisplayFixture()
	input.Page.Post.Date = sql.NullString{String: "invalid-stale-date", Valid: false}
	input.Page.Post.ReplyCount = sql.NullString{}
	input.Page.Post.SignInPoints = sql.NullString{}
	input.Page.Replies[1].Nickname = sql.NullString{String: "invalid-stale-nick", Valid: false}
	input.Page.Replies[1].Date = sql.NullString{}
	input.Page.Replies[1].Content = sql.NullString{}
	input.Page.Replies[1].IsCheck = sql.NullString{}
	view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
	if err != nil {
		t.Fatal(err)
	}
	if view.Post.Date != "" || view.Post.ReplyCount != "" || view.Post.SignInPoints != "" || view.Replies[1].Nickname != "" || view.Replies[1].Date != "" || view.Replies[1].Content != "" || view.Replies[1].StatusImage != "/NetImages/.gif" {
		t.Fatal("DBNull was not empty or received WAP model defaults")
	}
	if view.Replies[0].StatusImage != "/NetImages/1.gif" || string(view.Replies[0].Date) != "2026-11-20 02:03:04" || !reflect.DeepEqual(view.Replies[1].Raw, input.Page.Replies[1]) {
		t.Fatal("raw reply data transformed")
	}
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(input)
	if err != nil || strings.Contains(body, "invalid-stale-") || !strings.Contains(body, `src="/NetImages/.gif"`) {
		t.Fatal("invalid raw nullable payload leaked into display")
	}
}

func TestNativeAdminForumWebPreviewDisplayPostPagerTransportOnly(t *testing.T) {
	input := nativeAdminForumWebPreviewDisplayFixture()
	view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(view.Action)
	if err != nil || u.Path != "/bbs/viewUser.html" || len(u.Query()) != 1 || u.Query().Get("bookid") != "700" {
		t.Fatal("pager action query ID mismatch")
	}
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`method="post" action="/bbs/viewUser.html?bookid=700"`, `enctype="application/x-www-form-urlencoded"`, `accept-charset="utf-8"`, `name="action" value="page"`, `name="bookid" value="700"`, `name="csrf" value="pager&lt;&amp;token"`, `name="CommandType" value=""`, `name="hidHangBiaoShis" value=""`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing pager transport %q", want)
		}
	}
	if len(view.Pager) == 0 || !strings.Contains(body, `data-page=`) || strings.Count(body, `name="page"`) != 1 {
		t.Fatal("missing original pager position or duplicate page transport")
	}
	if !nativeAdminForumWebPreviewPagerNavigationValid(body) || strings.Contains(body, "__doPostBack") {
		t.Fatal("introduced GET paging/legacy ViewState click")
	}
	for _, button := range view.Pager {
		if button.Page < 1 || button.Page > input.Page.Pages {
			t.Fatal("pager index outside backend page")
		}
	}
	pager := strings.Split(strings.Split(body, `<div id="AspNetPager1">`)[1], "</div>")[0]
	if strings.Count(pager, "&nbsp;") != 21 {
		t.Fatal("original summary/navigation/numeric/common/trailing NBSP spacing changed")
	}
}

func TestNativeAdminForumWebPreviewDisplayFloorAndIDOrder(t *testing.T) {
	input := nativeAdminForumWebPreviewDisplayFixture()
	view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
	if err != nil || view.Replies[0].ID != 902 || view.Replies[1].ID != 901 || view.Replies[0].Floor != 31 || view.Replies[1].Floor != 32 {
		t.Fatal("original idDESC/floor reordered")
	}
	mutations := []func(*NativeAdminForumWebPreviewPresentation){
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.PageSize = 25 },
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.Page = 0 },
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.Pages++ },
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.Replies[1].ID = p.Page.Replies[0].ID },
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.Replies[0].Floor = 1 },
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.Replies[0].BookID++ },
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.Post.ID++ },
		func(p *NativeAdminForumWebPreviewPresentation) { p.PagerToken = "" },
		func(p *NativeAdminForumWebPreviewPresentation) { p.PagerInput = "\xff" },
		func(p *NativeAdminForumWebPreviewPresentation) { p.Page.Replies[0].Nickname.String = "\xff" },
	}
	for i, mutate := range mutations {
		input := nativeAdminForumWebPreviewDisplayFixture()
		mutate(&input)
		if _, err := nativeAdminForumWebPreviewDisplayViewOf(input); !errors.Is(err, ErrNativeAdminForumWebPreviewDisplay) {
			t.Fatalf("accepted malformed case %d", i)
		}
	}
}

func TestNativeAdminForumWebPreviewDisplayEmptyPageAndReturn(t *testing.T) {
	input := nativeAdminForumWebPreviewDisplayFixture()
	input.Page.Post, input.Page.Replies = nil, nil
	input.Page.Page, input.Page.Pages, input.Page.Total = 1, 1, 0
	view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
	if err != nil || view.Post != nil || len(view.Replies) != 0 {
		t.Fatal("empty preview invented content")
	}
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(input)
	if err != nil || !strings.Contains(body, `id="bt_return"`) || !strings.Contains(body, "12.5") || strings.Contains(body, "user_IsOffline.gif") {
		t.Fatal("empty preview lost outer structure/elapsed time")
	}
	returnScript := strings.Split(nativeAdminForumWebPreviewDisplayJS, "document.addEventListener")[0]
	if !strings.Contains(returnScript, "history.go(-1);") || strings.Contains(returnScript, "location") || strings.Contains(returnScript, "fetch") || strings.Contains(returnScript, "submit") {
		t.Fatal("return invented navigation or business effects")
	}
	if len(view.Pager) != 0 || view.Summary != "" || view.ShowInputBox {
		t.Fatal("Total0 rendered a fake one-page pager")
	}
}

func TestNativeAdminForumWebPreviewDisplayExactOldPagerDefaults(t *testing.T) {
	for _, item := range []struct {
		page, pages, start, end int
		left, right, input      bool
	}{
		{1, 3, 1, 3, false, false, false}, {10, 29, 1, 10, false, true, false},
		{11, 29, 11, 20, true, true, false}, {21, 29, 21, 29, true, false, false},
		{1, 30, 1, 10, false, true, true}, {30, 30, 21, 30, true, false, true},
	} {
		input := nativeAdminForumWebPreviewDisplayFixture()
		input.Page.Page, input.Page.Pages, input.Page.Total = item.page, item.pages, int64(item.pages)*30
		input.Page.Replies = nil
		view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
		if err != nil {
			t.Fatal(err)
		}
		if view.ShowInputBox != item.input {
			t.Fatal("input is Auto threshold30 pages, not current page or Always-dropdown")
		}
		var numeric []int
		left, right := false, false
		for _, button := range view.Pager {
			if button.Label == "..." {
				if button.Page == item.start-1 {
					left = true
				}
				if button.Page == item.end+1 {
					right = true
				}
			} else if !strings.Contains(string(button.Label), "font") {
				numeric = append(numeric, button.Page)
			}
		}
		if left != item.left || right != item.right || len(numeric) != item.end-item.start+1 || numeric[0] != item.start || numeric[len(numeric)-1] != item.end {
			t.Fatalf("wrong PageButtonCount10 block %+v", item)
		}
		body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, glyph := range []string{`<font face="webdings">9</font>`, `<font face="webdings">3</font>`, `<font face="webdings">4</font>`, `<font face="webdings">:</font>`} {
			if !strings.Contains(body, glyph) {
				t.Fatal("lost original webdings navigation")
			}
		}
		if !strings.Contains(body, `<font color="Red"><b>`) || strings.Contains(body, `<select`) {
			t.Fatal("original current font/input changed to button/dropdown")
		}
		if strings.Contains(body, `name="AspNetPager1_input"`) != item.input {
			t.Fatal("Auto input display differs")
		}
		if item.input && !strings.Contains(body, `name="AspNetPager1_input" style="width:30px" value=""`) {
			t.Fatal("original default empty InputPageNumber replaced with current page")
		}
		if !strings.Contains(string(view.Summary), "&nbsp;&nbsp;&nbsp;&nbsp;") {
			t.Fatal("original record summary lost spacing")
		}
	}
}

func TestNativeAdminForumWebPreviewDisplayPagerScriptSinglePostAndHistory(t *testing.T) {
	for _, want := range []string{"history.go(-1);", "form.elements.namedItem('AspNetPager1_input')", "form.elements.namedItem('AspNetPager1')", "page.disabled = false;", "page.disabled = true;", "form.requestSubmit();", "form.requestSubmit(go);", "#AspNetPager1 a[data-page]", "event.preventDefault();", "submitPage(link.getAttribute('data-page'))", "event.key === 'Enter'"} {
		if !strings.Contains(nativeAdminForumWebPreviewDisplayJS, want) {
			t.Fatalf("lost single POST/fragment prevention %q", want)
		}
	}
	for _, absent := range []string{"window.location", "location.hash", "fetch(", "XMLHttpRequest", "IncrementInitialClick", "__doPostBack", "needpassword"} {
		if strings.Contains(nativeAdminForumWebPreviewDisplayJS, absent) {
			t.Fatalf("invented navigation/business transport %q", absent)
		}
	}
}

func TestNativeAdminForumWebPreviewDisplayOriginalInputStateIndependent(t *testing.T) {
	input := nativeAdminForumWebPreviewDisplayFixture()
	input.Page.Total, input.Page.Pages = 1050, 35
	input.PagerInput = " 0005 "
	view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
	if err != nil || view.PagerInput != input.PagerInput || view.Page.Page != 2 {
		t.Fatal("input state was fabricated from current page or normalized")
	}
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`name="AspNetPager1_input" style="width:30px" value=" 0005 "`, `type="Submit" name="AspNetPager1" value="GO"`, `id="AspNetPager1_page" name="page" value="2" disabled="disabled"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("lost independent raw input/GO transport %q", want)
		}
	}
	if strings.Count(body, `name="page"`) != 1 || strings.Contains(body, `id="AspNetPager1_input"`) || strings.Contains(body, "__VIEWSTATE") {
		t.Fatal("invented input ID, ViewState or duplicate page field")
	}
}

func nativeAdminForumWebPreviewPagerNavigationValid(body string) bool {
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return false
	}
	var pagers []*html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		for _, attr := range n.Attr {
			if n.Type == html.ElementNode && attr.Key == "id" && attr.Val == "AspNetPager1" {
				pagers = append(pagers, n)
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			find(child)
		}
	}
	find(root)
	if len(pagers) != 1 {
		return false
	}
	valid, anchors := true, 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			anchors++
			attrs := make(map[string]string)
			for _, attr := range n.Attr {
				if attr.Key != "href" && attr.Key != "data-page" && attr.Key != "disabled" {
					continue
				}
				if _, duplicate := attrs[attr.Key]; duplicate {
					valid = false
				}
				attrs[attr.Key] = attr.Val
			}
			href, hasHref := attrs["href"]
			target, hasTarget := attrs["data-page"]
			disabled, hasDisabled := attrs["disabled"]
			if hasDisabled {
				if disabled != "true" || hasHref || hasTarget {
					valid = false
				}
			} else {
				page, err := strconv.Atoi(target)
				if !hasHref || href != "#AspNetPager1" || !hasTarget || err != nil || page < 1 || strconv.Itoa(page) != target {
					valid = false
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(pagers[0])
	return valid && anchors > 0
}

// A stylesheet link or raw post link is not a generated paging anchor.
func TestNativeAdminForumWebPreviewPagerNavigationOracleScopesActualAnchors(t *testing.T) {
	body, err := NewNativeAdminForumWebPreviewDisplayPresenter()(nativeAdminForumWebPreviewDisplayFixture())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `href="/NetCSS/style.css"`) || !nativeAdminForumWebPreviewPagerNavigationValid(body) {
		t.Fatal("legal POST pager with original stylesheet was rejected")
	}
	outside := strings.Replace(body, "</body>", `<a href="/manual.html?page=1">raw post link</a></body>`, 1)
	if !nativeAdminForumWebPreviewPagerNavigationValid(outside) {
		t.Fatal("non-pager link was treated as generated paging")
	}
	const anchor = `href="#AspNetPager1" data-page="1"`
	if !strings.Contains(body, anchor) {
		t.Fatal("expected original first-page paging anchor")
	}
	for _, changed := range []string{
		`href="/bbs/viewUser.html?bookid=700&page=1" data-page="1"`,
		`href="?page=1" data-page="1"`,
		`href="/bbs/viewUser.aspx?page=1" data-page="1"`,
		`href="#other" data-page="1"`,
		`href="#AspNetPager1" data-page="0"`,
		`href="#AspNetPager1" data-page="01"`,
		`href="#AspNetPager1" href="?page=1" data-page="1"`,
	} {
		if nativeAdminForumWebPreviewPagerNavigationValid(strings.Replace(body, anchor, changed, 1)) {
			t.Fatalf("single paging navigation mutation accepted: %q", changed)
		}
	}
}
