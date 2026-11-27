// Structure checks are not original-page browser or business acceptance.
package render

import (
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	htmltoken "golang.org/x/net/html"
	"kelin-go/internal/repository"
)

func nativeAdminForumReadTestPage() AdminForumPage {
	return AdminForumPage{
		SiteID: "1000", Token: "must-not-render-token", CanAudit: true,
		Filter:  repository.AdminForumFilter{Keyword: "raw&%_keyword", Status: "pending", ClassID: 7, Page: 2, PageSize: 80, Restricted: true, AllowedClasses: []int64{7}},
		Classes: []repository.AdminForumClass{{ID: 7, Name: "A&amp;B&lt;forum&gt;", Admin: "must-not-render-class-admin"}},
		List: repository.AdminForumList{Total: 30, Page: 2, PageSize: 10, Pages: 3, Posts: []repository.AdminForumPost{
			{ID: 91, SiteID: 1000, ClassID: 7, Title: "First &amp; &lt;title&gt;", ClassName: "A&amp;B&lt;forum&gt;", Author: "must-not-add-author-column", AuthorID: "1003", Replies: 2, Clicks: 3, Check: 1, Date: "2026-11-15 01:02:03"},
			{ID: 80, SiteID: 1000, ClassID: 7, Title: "Second", ClassName: "forum", Author: "second author", AuthorID: "1004", Replies: 4, Clicks: 5, Check: 1, Top: 2, Good: 1, Lock: 1},
		}},
	}
}

func nativeAdminForumReadTestClass(n *htmltoken.Node, value string) bool {
	return slices.Contains(strings.Fields(nativeAdminShellTestAttr(n, "class")), value)
}

func nativeAdminForumReadTestHasAttr(n *htmltoken.Node, name string) bool {
	for _, attr := range n.Attr {
		if attr.Key == name {
			return true
		}
	}
	return false
}

func TestNativeAdminForumReadOnlyGETAndDisabledOriginalOperations(t *testing.T) {
	p := nativeAdminForumReadTestPage()
	storage := "must-not-render-storage-keyword"
	p.Filter.StorageKeyword = &storage
	body := NativeAdminForumRead(p)
	root := nativeAdminShellTestRoot(t, body)
	forms, pending, submits, contentButtons, styles := 0, 0, 0, 0, 0
	fields := map[string]bool{}
	nativeAdminShellTestWalk(root, func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		for _, attr := range n.Attr {
			if attr.Key == "formaction" || attr.Key == "formmethod" {
				t.Fatal("read renderer exposed an action override", attr)
			}
			if strings.HasPrefix(attr.Key, "on") {
				content := n.Data == "input" && attr.Key == "onclick" && attr.Val == "window.location.href='/admin/forum.html'" && nativeAdminShellTestAttr(n, "value") == nativeAdminForumReadLabel("content")
				jump := n.Data == "select" && nativeAdminShellTestAttr(n, "id") == "AspNetPager1" && attr.Key == "onchange" && attr.Val == "if(this.value){window.location.href=this.value}"
				if !content && !jump {
					t.Fatal("nonconstant/original-navigation event exposed", n.Data, attr)
				}
			}
		}
		switch n.Data {
		case "script", "iframe", "object", "embed", "button":
			t.Fatal("unexpected active dependency/new button", n.Data)
		case "form":
			forms++
			if nativeAdminShellTestAttr(n, "method") != "get" || nativeAdminShellTestAttr(n, "action") != "/admin/forum.html" || nativeAdminShellTestAttr(n, "accept-charset") != "utf-8" {
				t.Fatal("renderer exposed a nonnative/write form")
			}
		case "input", "select":
			name := nativeAdminShellTestAttr(n, "name")
			if name != "" {
				if !slices.Contains([]string{"q", "classid", "status", "pagesize", "page", "tositeid", "chkAll", "chkSelect"}, name) {
					t.Fatal("unexpected command/authority field", name)
				}
				fields[name] = true
			}
			if slices.Contains([]string{"tositeid", "chkAll", "chkSelect"}, name) && !nativeAdminForumReadTestHasAttr(n, "disabled") {
				t.Fatal("unimplemented authority/bulk field became active", name)
			}
			if n.Data == "input" && nativeAdminShellTestAttr(n, "type") == "submit" {
				submits++
			}
			if n.Data == "input" && nativeAdminShellTestAttr(n, "type") == "button" && !nativeAdminForumReadTestHasAttr(n, "disabled") {
				contentButtons++
				if nativeAdminShellTestAttr(n, "value") != nativeAdminForumReadLabel("content") {
					t.Fatal("moderation button became active")
				}
			}
		case "style":
			if nativeAdminShellTestAttr(n, "id") == "native-admin-forum-read-layout" {
				styles++
			}
		case "a":
			href := nativeAdminShellTestAttr(n, "href")
			if href == "" {
				if nativeAdminShellTestAttr(n, "aria-disabled") != "true" || nativeAdminShellTestAttr(n, "data-pending") != "1" {
					t.Fatal("missing link was not an explicitly disabled original control")
				}
				break
			}
			u, err := url.Parse(href)
			if err != nil || u.Scheme != "" || u.Host != "" || u.Fragment != "" || (u.Path != "/admin/forum.html" && u.Path != "/bbs/view.html") || u.Query().Has("action") {
				t.Fatal("unimplemented/write link exposed", href, err)
			}
		}
		if nativeAdminShellTestAttr(n, "data-pending") != "" {
			pending++
			if nativeAdminShellTestAttr(n, "aria-disabled") != "true" || nativeAdminShellTestAttr(n, "href") != "" || (n.Data != "a" && (n.Data != "input" || !nativeAdminForumReadTestHasAttr(n, "disabled"))) {
				t.Fatal("pending original control was actionable", n.Data)
			}
		}
	})
	if forms != 2 || submits != 2 || contentButtons != 1 || len(fields) != 8 || pending < 15 || styles != 1 {
		t.Fatal("GET/disabled original-control contract changed", forms, submits, contentButtons, fields, pending, styles)
	}
	for _, forbidden := range []string{p.Token, storage, p.Classes[0].Admin, p.List.Posts[0].Author, "name=\"csrf\"", "name=\"action\"", "method=\"post\"", "/bbs/adduser.html", "/bbs/admin_guestlist.html", "/admin/forum/flag.html"} {
		if strings.Contains(body, forbidden) {
			t.Fatal("unused capability or unregistered destination exposed", forbidden)
		}
	}
}

func TestNativeAdminForumReadEscapesStoredLayerWithoutAddingNonOriginalColumns(t *testing.T) {
	p := nativeAdminForumReadTestPage()
	p.SiteID = "1000&action=delete\"><script>site</script>"
	p.Message = "must-not-render-generic-migration-notice"
	p.Error = "<script>error</script>"
	p.Filter.Keyword = "\"><svg onload=bad> &amp; %_"
	p.List.Posts = p.List.Posts[:1]
	p.List.Posts[0].Title = "Title &amp; &#39; &lt;script&gt;bad&lt;/script&gt;"
	p.List.Posts[0].ClassName = "A&amp;B&lt;forum&gt;"
	p.List.Posts[0].Author = "must-not-render-author"
	p.List.Posts[0].AuthorID = "must-not-render-author-id"
	p.List.Posts[0].Date = "<b>raw-date</b>"
	p.List.Posts[0].WhyLock = "must-not-render-lock-history"
	body := NativeAdminForumRead(p)
	root := nativeAdminShellTestRoot(t, body)
	var keyword, site, title, viewURL, problem string
	allowedImages := []string{"/NetImages/main_title_01.gif", "/NetImages/main_title_03.gif", "/NetImages/i08.gif", "/NetImages/1.gif"}
	nativeAdminShellTestWalk(root, func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if slices.Contains([]string{"script", "svg", "iframe", "b", "details", "pre"}, n.Data) {
			t.Fatal("untrusted/nonoriginal text became markup", n.Data)
		}
		if n.Data == "img" && !slices.Contains(allowedImages, nativeAdminShellTestAttr(n, "src")) {
			t.Fatal("untrusted text became an image")
		}
		switch nativeAdminShellTestAttr(n, "id") {
		case "native-admin-forum-q":
			keyword = nativeAdminShellTestAttr(n, "value")
		case "native-admin-forum-siteid":
			site = nativeAdminShellTestAttr(n, "value")
		}
		if n.Data == "a" && strings.HasPrefix(nativeAdminShellTestAttr(n, "href"), "/bbs/view.html?") {
			title, viewURL = nativeAdminShellTestText(n), nativeAdminShellTestAttr(n, "href")
		}
		if nativeAdminShellTestAttr(n, "role") == "alert" {
			problem = nativeAdminShellTestText(n)
		}
	})
	if keyword != p.Filter.Keyword || site != p.SiteID || title != "Title & ' <script>bad</script>" || problem != p.Error {
		t.Fatal("stored single decode/raw input escaping changed", keyword, site, title, problem)
	}
	u, err := url.Parse(viewURL)
	if err != nil || u.Path != "/bbs/view.html" || u.Query().Get("siteid") != p.SiteID || u.Query().Get("id") != "91" || u.Query().Get("classid") != "7" || len(u.Query()) != 3 {
		t.Fatal("site text injected another view parameter", viewURL, err)
	}
	text := nativeAdminShellTestText(root)
	if !strings.Contains(text, "A&B<forum>") || !strings.Contains(text, p.List.Posts[0].Date) {
		t.Fatal("original display field lost")
	}
	for _, forbidden := range []string{p.Message, p.List.Posts[0].Author, p.List.Posts[0].AuthorID, p.List.Posts[0].WhyLock} {
		if strings.Contains(body, forbidden) {
			t.Fatal("nonoriginal author/history/migration block returned", forbidden)
		}
	}
}

func TestNativeAdminForumReadOriginalTenColumnsRealIDsSequenceAndOrder(t *testing.T) {
	p := nativeAdminForumReadTestPage()
	p.List.Posts[1].SiteID = 1009
	p.List.Posts[1].ClassID = 8
	p.List.Posts[1].ClassName = "second class"
	root := nativeAdminShellTestRoot(t, NativeAdminForumRead(p))
	var heads, ids []string
	var rows [][]string
	pages := map[string]string{}
	nativeAdminShellTestWalk(root, func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "th" {
			if nativeAdminShellTestAttr(n, "scope") != "col" {
				t.Fatal("column scope lost")
			}
			heads = append(heads, nativeAdminShellTestText(n))
		}
		if n.Data == "tr" && nativeAdminShellTestAttr(n, "data-post-id") != "" {
			ids = append(ids, nativeAdminShellTestAttr(n, "data-post-id"))
			var cells []string
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				if child.Type == htmltoken.ElementNode && child.Data == "td" {
					cells = append(cells, nativeAdminShellTestText(child))
				}
			}
			rows = append(rows, cells)
		}
		if n.Data == "a" && nativeAdminShellTestAttr(n, "rel") != "" {
			pages[nativeAdminShellTestAttr(n, "rel")] = nativeAdminShellTestAttr(n, "href")
		}
	})
	wantHeads := []string{"", "\u5e8f\u53f7", "\u72b6\u6001", "\u7f51\u7ad9ID", "\u680f\u76eeID", "\u680f\u76ee\u540d\u79f0", "\u6807\u9898", "\u56de\u590d", "\u70b9\u51fb", "\u6dfb\u52a0\u65f6\u95f4"}
	if !slices.Equal(heads, wantHeads) || !slices.Equal(ids, []string{"91", "80"}) || len(rows) != 2 || len(rows[0]) != 10 || len(rows[1]) != 10 {
		t.Fatal("original columns/order lost", heads, ids, rows)
	}
	if rows[0][1] != "11" || rows[1][1] != "12" || rows[0][3] != "1000" || rows[1][3] != "1009" || rows[0][4] != "7" || rows[1][4] != "8" || rows[0][7] != "2" || rows[0][8] != "3" || rows[0][9] != p.List.Posts[0].Date {
		t.Fatal("sequence or separate real DTO columns fabricated", rows)
	}
	for relation, number := range map[string]string{"prev": "1", "next": "3"} {
		u, err := url.Parse(pages[relation])
		if err != nil || u.Path != "/admin/forum.html" || u.Query().Get("page") != number || u.Query().Get("pagesize") != "10" || u.Query().Get("q") != p.Filter.Keyword || u.Query().Get("status") != "pending" || u.Query().Get("classid") != "7" || len(u.Query()) != 5 {
			t.Fatal("pagination failed to preserve native filters", relation, pages[relation], err)
		}
	}
}

func TestNativeAdminForumReadOriginalTextControlsPreserveNativeQueryABI(t *testing.T) {
	for _, status := range []string{"", "active", "published", "pending", "locked", "top", "good", "deleted"} {
		t.Run(status, func(t *testing.T) {
			p := nativeAdminForumReadTestPage()
			p.Filter.Status = status
			root := nativeAdminShellTestRoot(t, NativeAdminForumRead(p))
			var selected, keyword, classID, size string
			var options []string
			nativeAdminShellTestWalk(root, func(n *htmltoken.Node) {
				if n.Type != htmltoken.ElementNode {
					return
				}
				if n.Data == "option" && n.Parent != nil && nativeAdminShellTestAttr(n.Parent, "name") == "status" {
					options = append(options, nativeAdminShellTestText(n))
					if nativeAdminForumReadTestHasAttr(n, "selected") {
						if selected != "" {
							t.Fatal("multiple selected statuses")
						}
						selected = nativeAdminShellTestAttr(n, "value")
					}
				}
				switch nativeAdminShellTestAttr(n, "id") {
				case "native-admin-forum-q":
					keyword = nativeAdminShellTestAttr(n, "value")
					if n.Data != "input" || nativeAdminShellTestAttr(n, "type") != "text" || nativeAdminShellTestAttr(n, "maxlength") != "200" {
						t.Fatal("approved keyword search/text control changed")
					}
				case "native-admin-forum-classid":
					classID = nativeAdminShellTestAttr(n, "value")
					if n.Data != "input" || nativeAdminShellTestAttr(n, "type") != "text" || nativeAdminShellTestAttr(n, "maxlength") != "8" {
						t.Fatal("original class ID textbox became a redesigned selector")
					}
				case "native-admin-forum-pagesize":
					size = nativeAdminShellTestAttr(n, "value")
					if n.Data != "input" || nativeAdminShellTestAttr(n, "type") != "text" {
						t.Fatal("original per-page textbox changed type")
					}
				}
			})
			want := status
			if want == "" {
				want = "active"
			}
			count := 3
			if slices.Contains([]string{"locked", "top", "good", "deleted"}, status) {
				count++
			}
			if selected != want || classID != "7" || size != "10" || keyword != p.Filter.Keyword || len(options) != count || !slices.Equal(options[:3], []string{"\u672a\u9009", "\u5ba1\u6838", "\u672a\u5ba1\u6838"}) {
				t.Fatal("original visible labels/native query values drifted", selected, classID, size, options)
			}
		})
	}
}

func TestNativeAdminForumReadOriginalTitleToolbarSortAndJumpPositions(t *testing.T) {
	p := nativeAdminForumReadTestPage()
	root := nativeAdminShellTestRoot(t, NativeAdminForumRead(p))
	var queryFields, toolbar, sorts, images []string
	jumpSeen := false
	nativeAdminShellTestWalk(root, func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "input" || n.Data == "select" {
			id := nativeAdminShellTestAttr(n, "id")
			if slices.Contains([]string{"native-admin-forum-status", "native-admin-forum-siteid", "native-admin-forum-classid", "native-admin-forum-q"}, id) {
				queryFields = append(queryFields, id)
			}
		}
		if n.Data == "input" && nativeAdminShellTestAttr(n, "type") == "button" {
			toolbar = append(toolbar, nativeAdminShellTestAttr(n, "value"))
		}
		if n.Data == "a" && nativeAdminShellTestAttr(n, "data-sort") != "" {
			sorts = append(sorts, nativeAdminShellTestAttr(n, "data-sort"))
			if nativeAdminShellTestAttr(n, "href") != "" || nativeAdminShellTestAttr(n, "aria-disabled") != "true" {
				t.Fatal("unimplemented sorting looked active")
			}
		}
		if n.Data == "img" && n.Parent != nil && n.Parent.Data == "td" && nativeAdminShellTestAttr(n, "src") != "/NetImages/1.gif" {
			images = append(images, nativeAdminShellTestAttr(n, "src"))
		}
		if n.Data == "form" && nativeAdminShellTestAttr(n, "id") == "forum-page-jump" {
			jumpSeen = true
			for _, id := range []string{"AspNetPager1", "native-admin-forum-page", "native-admin-forum-pagesize"} {
				found := false
				nativeAdminShellTestWalk(n, func(child *htmltoken.Node) {
					if nativeAdminShellTestAttr(child, "id") == id {
						found = true
					}
				})
				if !found {
					t.Fatal("jump control left original bottom grouping", id)
				}
			}
		}
	})
	if !slices.Equal(queryFields, []string{"native-admin-forum-status", "native-admin-forum-siteid", "native-admin-forum-classid", "native-admin-forum-q"}) || !slices.Equal(toolbar, []string{nativeAdminForumReadLabel("content"), nativeAdminForumReadLabel("replymanage"), nativeAdminForumReadLabel("approve"), nativeAdminForumReadLabel("unapprove"), nativeAdminForumReadLabel("delete")}) || !slices.Equal(sorts, []string{"ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date"}) || !slices.Equal(images, []string{"/NetImages/main_title_01.gif", "/NetImages/i08.gif", "/NetImages/main_title_03.gif"}) || !jumpSeen {
		t.Fatal("original title/query/toolbar/sort/jump sequence changed", queryFields, toolbar, sorts, images, jumpSeen)
	}
	text := nativeAdminShellTestText(root)
	if !strings.Contains(text, nativeAdminForumReadLabel("heading")) || !strings.Contains(text, "Go To Page:") || !strings.Contains(text, nativeAdminForumReadLabel("goto")) || !strings.Contains(text, nativeAdminForumReadLabel("eachpage")) {
		t.Fatal("original labels missing")
	}
}

func TestNativeAdminForumReadOriginalTableScrollingDoesNotRedesignMobile(t *testing.T) {
	root := nativeAdminShellTestRoot(t, NativeAdminForumRead(nativeAdminForumReadTestPage()))
	var css string
	dataTables, columns := 0, 0
	nativeAdminShellTestWalk(root, func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "style" && nativeAdminShellTestAttr(n, "id") == "native-admin-forum-read-layout" {
			css = nativeAdminShellTestText(n)
		}
		if n.Data == "th" {
			columns++
		}
		if n.Data == "table" && nativeAdminShellTestAttr(n, "id") == "DataGrid1" {
			dataTables++
			if n.Parent == nil || !nativeAdminForumReadTestClass(n.Parent, "table-scroll") || nativeAdminShellTestAttr(n.Parent, "role") != "region" || nativeAdminShellTestAttr(n.Parent, "tabindex") != "0" {
				t.Fatal("original wide table lost local accessible overflow")
			}
		}
	})
	for _, wanted := range []string{".native-admin-forum-read .table-scroll{box-sizing:border-box;width:100%;max-width:100%;min-width:0;overflow-x:auto", ".native-admin-forum-read .forum-posts{width:100%;min-width:900px", "background:#78ABDE", "background:#DDEEFF", "tbody tr:nth-child(even){background:white}", "width:64px!important", "width:100px!important", "width:30px!important"} {
		if !strings.Contains(css, wanted) {
			t.Fatal("original colors/compact control/local overflow lost", wanted)
		}
	}
	for _, forbidden := range []string{"display:grid", "100vw", "body{", "overflow-x:hidden", ".post-column", ".action-column"} {
		if strings.Contains(css, forbidden) {
			t.Fatal("global overflow fix/redesigned layout reintroduced", forbidden)
		}
	}
	if dataTables != 1 || columns != 10 || css == "" {
		t.Fatal("original ten-column table changed", dataTables, columns)
	}
}

func TestNativeAdminForumReadPageChoicesAndJumpRetainAllQueryValues(t *testing.T) {
	p := nativeAdminForumReadTestPage()
	view := nativeAdminForumReadView(p)
	if !view.ValidPagination || !view.PageChoicesAvailable || len(view.PageChoices) != 3 {
		t.Fatal("original page dropdown missing")
	}
	for i, choice := range view.PageChoices {
		u, err := url.Parse(choice.Value)
		if err != nil || u.Path != "/admin/forum.html" || u.Query().Get("page") != strconv.Itoa(i+1) || u.Query().Get("pagesize") != "10" || u.Query().Get("q") != p.Filter.Keyword || u.Query().Get("status") != p.Filter.Status || u.Query().Get("classid") != "7" || choice.Selected != (i == 1) {
			t.Fatal("dropdown changed filter/page selection", choice, err)
		}
	}
	var jump *htmltoken.Node
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, NativeAdminForumRead(p)), func(n *htmltoken.Node) {
		if n.Type == htmltoken.ElementNode && n.Data == "form" && nativeAdminShellTestAttr(n, "id") == "forum-page-jump" {
			jump = n
		}
	})
	if jump == nil {
		t.Fatal("direct jump missing")
	}
	fields := map[string]string{}
	nativeAdminShellTestWalk(jump, func(n *htmltoken.Node) {
		if n.Type == htmltoken.ElementNode && n.Data == "input" && nativeAdminShellTestAttr(n, "name") != "" {
			fields[nativeAdminShellTestAttr(n, "name")] = nativeAdminShellTestAttr(n, "value")
		}
	})
	if !reflect.DeepEqual(fields, map[string]string{"q": p.Filter.Keyword, "classid": "7", "status": "pending", "page": "2", "pagesize": "10"}) {
		t.Fatal("direct jump did not preserve exact native GET inputs", fields)
	}
}

func TestNativeAdminForumReadEmptyBoundaryInvalidAndLargePagination(t *testing.T) {
	for _, scenario := range []struct {
		page, pages       int
		prev, next, valid bool
	}{{1, 1, false, false, true}, {1, 3, false, true, true}, {3, 3, true, false, true}, {0, 0, false, false, false}, {4, 3, false, false, false}} {
		p := nativeAdminForumReadTestPage()
		p.List.Page, p.List.Pages = scenario.page, scenario.pages
		p.List.Total, p.List.Posts = 0, nil
		view := nativeAdminForumReadView(p)
		if (view.PreviousURL != "") != scenario.prev || (view.NextURL != "") != scenario.next || view.ValidPagination != scenario.valid || (!scenario.valid && len(view.PageChoices) != 0) {
			t.Fatal("invalid/boundary DTO fabricated paging", scenario, view)
		}
		body := NativeAdminForumRead(p)
		if !strings.Contains(body, "colspan=\"10\"") || !strings.Contains(body, nativeAdminForumReadLabel("empty")) {
			t.Fatal("empty original table became synthetic data")
		}
	}
	p := nativeAdminForumReadTestPage()
	p.List.Total, p.List.Pages, p.List.Page = 21474836470, 2147483647, 2
	view := nativeAdminForumReadView(p)
	if !view.ValidPagination || view.PageChoicesAvailable || len(view.PageChoices) != 1 || view.PageChoices[0].Label != "2" {
		t.Fatal("large page DTO caused unbounded markup or fake selectable pages")
	}
	root := nativeAdminShellTestRoot(t, NativeAdminForumRead(p))
	dropdownDisabled, jumpEnabled := false, false
	nativeAdminShellTestWalk(root, func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		switch nativeAdminShellTestAttr(n, "id") {
		case "AspNetPager1":
			dropdownDisabled = nativeAdminForumReadTestHasAttr(n, "disabled")
		case "native-admin-forum-page":
			jumpEnabled = !nativeAdminForumReadTestHasAttr(n, "disabled")
		}
	})
	if !dropdownDisabled || !jumpEnabled {
		t.Fatal("large totals lost bounded dropdown/direct jump disclosure")
	}
}

func TestNativeAdminForumReadStateImagesRemainDisplayOnly(t *testing.T) {
	for _, check := range []int{0, 1, 2, 3, -1} {
		p := nativeAdminForumReadTestPage()
		p.List.Posts = []repository.AdminForumPost{{ID: 91, SiteID: 1000, ClassID: 7, Check: check, Lock: 2, Top: 2, Good: 1}}
		view := nativeAdminForumReadView(p)
		if len(view.Posts) != 1 || view.Posts[0].Check != strconv.Itoa(check) {
			t.Fatal("raw state display lost")
		}
		wantImage := ""
		if check >= 0 && check <= 2 {
			wantImage = "/NetImages/" + strconv.Itoa(check) + ".gif"
		}
		if view.Posts[0].CheckImage != wantImage {
			t.Fatal("unknown state fabricated a missing image/transition", view.Posts[0])
		}
		body := NativeAdminForumRead(p)
		if strings.Contains(body, "method=\"post\"") || strings.Contains(body, "name=\"action\"") || strings.Contains(body, p.Token) || strings.Contains(body, "class=\"pending-action\"") {
			t.Fatal("flags revived moderation/new operation columns", check)
		}
	}
}

func TestNativeAdminForumReadDoesNotMutateOrBecomeAnAuthorizationProvider(t *testing.T) {
	p := nativeAdminForumReadTestPage()
	p.Classes = append(p.Classes, repository.AdminForumClass{ID: 8, Name: "must-not-add-unrequested-class-selector"})
	before := p
	before.Classes = slices.Clone(p.Classes)
	before.Filter.AllowedClasses = slices.Clone(p.Filter.AllowedClasses)
	before.List.Posts = slices.Clone(p.List.Posts)
	body := NativeAdminForumRead(p)
	if !reflect.DeepEqual(p, before) {
		t.Fatal("renderer mutated upstream authority/filter/list DTO")
	}
	if strings.Contains(body, p.Classes[1].Name) {
		t.Fatal("original class textbox became an independent permission menu")
	}
	for _, post := range p.List.Posts {
		if !strings.Contains(body, "data-post-id=\""+strconv.FormatInt(post.ID, 10)+"\"") {
			t.Fatal("renderer hid a supplied row instead of requiring controller rejection")
		}
	}
}
