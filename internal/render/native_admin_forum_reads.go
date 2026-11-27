// Staged native GET renderer. The controller owns every authorization decision.
package render

import (
	htmltext "html"
	"html/template"
	"net/url"
	"strconv"
	"strings"
)

type nativeAdminForumReadChoice struct {
	Value, Label string
	Selected     bool
}

type nativeAdminForumReadPost struct {
	ID, Sequence, SiteID, ClassID, ClassURL, ViewURL string
	Title, ClassName, Replies, Clicks, Date          string
	Check, CheckImage                                string
}

type nativeAdminForumReadPage struct {
	Page                                  AdminForumPage
	CSS                                   string
	Statuses, PageChoices                 []nativeAdminForumReadChoice
	Posts                                 []nativeAdminForumReadPost
	QueryPageSize                         int
	PreviousURL, NextURL                  string
	ValidPagination, PageChoicesAvailable bool
	Scoped, ReviewEnabled                 bool
}

// Only constant UI labels are selected here. No input becomes trusted markup.
var nativeAdminForumReadLabels = map[string]string{
	"title":              "\u575b\u8bba\u5185\u5bb9",
	"querytitle":         "\u6807\u9898",
	"count":              "\u5171",
	"records":            "\u6761",
	"page":               "\u7b2c",
	"pages":              "\u9875",
	"tablelabel":         "\u8bba\u575b\u5e16\u5b50\u5217\u8868\uff0c\u53ef\u5de6\u53f3\u6eda\u52a8",
	"empty":              "\u6ca1\u6709\u7b26\u5408\u6761\u4ef6\u7684\u5e16\u5b50\u3002",
	"pagination":         "\u5206\u9875",
	"previous":           "\u4e0a\u4e00\u9875",
	"next":               "\u4e0b\u4e00\u9875",
	"heading":            "\u5185\u5bb9\u5ba1\u6838 >> \u8bba\u575b\u5185\u5bb9\u5ba1\u6838",
	"query":              "\u67e5\u8be2\u6761\u4ef6",
	"check":              "\u5ba1\u6838\u72b6\u6001\uff1a",
	"checkalt":           "\u5ba1\u6838\u72b6\u6001",
	"querysite":          "\u7f51\u7ad9ID\uff1a",
	"queryclass":         "\u680f\u76eeID\uff1a",
	"keyword":            "\u6807\u9898/\u5185\u5bb9\u5173\u952e\u5b57\uff1a",
	"find":               "\u67e5 \u8be2",
	"content":            "\u5185\u5bb9\u7ba1\u7406",
	"replymanage":        "\u56de\u590d\u7ba1\u7406",
	"approve":            " \u5ba1 \u6838 ",
	"unapprove":          "\u53d6\u6d88\u5ba1\u6838",
	"delete":             " \u5220 \u9664 ",
	"sequence":           "\u5e8f\u53f7",
	"state":              "\u72b6\u6001",
	"site":               "\u7f51\u7ad9ID",
	"classid":            "\u680f\u76eeID",
	"classname":          "\u680f\u76ee\u540d\u79f0",
	"reply":              "\u56de\u590d",
	"click":              "\u70b9\u51fb",
	"date":               "\u6dfb\u52a0\u65f6\u95f4",
	"goto":               "\u8f6c\u5230:",
	"eachpage":           "\u6bcf\u9875:",
	"notwired":           "\u5c1a\u672a\u63a5\u5165\uff1b\u672a\u6267\u884c\u64cd\u4f5c",
	"sortpending":        "\u539f\u5217\u6392\u5e8f\u5c1a\u672a\u63a5\u5165",
	"sitepending":        "\u8de8\u7f51\u7ad9ID\u67e5\u8be2\u5c1a\u672a\u63a5\u5165",
	"quickclass":         "\u5feb\u901f\u8fdb\u5165\u6b64\u680f\u76ee",
	"view":               "\u67e5\u770b\u5e16\u5b50\u53ca\u56de\u590d",
	"selectall":          "\u5168\u9009",
	"selectpost":         "\u9009\u62e9\u5e16\u5b50",
	"pagechoicespending": "\u9875\u7801\u5217\u8868\u8fc7\u5927\uff0c\u8bf7\u4f7f\u7528\u8f6c\u5230\u6587\u672c\u6846",
}

func nativeAdminForumReadLabel(key string) string { return nativeAdminForumReadLabels[key] }

func nativeAdminForumReadPageURL(p AdminForumPage, page int) string {
	values := url.Values{
		"page": {strconv.Itoa(page)}, "pagesize": {strconv.Itoa(p.List.PageSize)},
		"q": {p.Filter.Keyword}, "status": {p.Filter.Status},
	}
	if p.Filter.ClassID > 0 {
		values.Set("classid", strconv.FormatInt(p.Filter.ClassID, 10))
	}
	return "/admin/forum.html?" + values.Encode()
}

func nativeAdminForumReadView(p AdminForumPage) nativeAdminForumReadPage {
	out := nativeAdminForumReadPage{Page: p, CSS: nativeAdminCompactCSS, QueryPageSize: p.List.PageSize}
	if out.QueryPageSize < 1 || out.QueryPageSize > 100 {
		out.QueryPageSize = p.Filter.PageSize
		if out.QueryPageSize < 1 || out.QueryPageSize > 100 {
			out.QueryPageSize = 20
		}
	}
	// The original WEB control is a class ID textbox, not a class selector.
	// Keep the current native query ABI; the controller still owns permissions.
	for _, item := range [][2]string{
		{"active", "\u672a\u9009"}, {"published", "\u5ba1\u6838"}, {"pending", "\u672a\u5ba1\u6838"},
	} {
		out.Statuses = append(out.Statuses, nativeAdminForumReadChoice{Value: item[0], Label: item[1], Selected: p.Filter.Status == item[0] || p.Filter.Status == "" && item[0] == "active"})
	}
	// An existing native deep link must not silently reset a non-WEB filter.
	for _, item := range [][2]string{{"locked", "\u5df2\u9501\u5b9a"}, {"top", "\u7f6e\u9876"}, {"good", "\u7cbe\u534e"}, {"deleted", "\u5df2\u5220\u9664"}} {
		if p.Filter.Status == item[0] {
			out.Statuses = append(out.Statuses, nativeAdminForumReadChoice{Value: item[0], Label: item[1], Selected: true})
		}
	}
	out.ValidPagination = p.List.Total >= 0 && p.List.PageSize >= 1 && p.List.PageSize <= 100 && p.List.Page >= 1 && p.List.Pages >= p.List.Page
	for i, post := range p.List.Posts {
		values := url.Values{
			"siteid": {p.SiteID}, "classid": {strconv.FormatInt(post.ClassID, 10)}, "id": {strconv.FormatInt(post.ID, 10)},
		}
		row := nativeAdminForumReadPost{
			ID: strconv.FormatInt(post.ID, 10), ViewURL: "/bbs/view.html?" + values.Encode(),
			Title: htmltext.UnescapeString(post.Title), ClassName: htmltext.UnescapeString(post.ClassName),
			SiteID: strconv.FormatInt(post.SiteID, 10), ClassID: strconv.FormatInt(post.ClassID, 10),
			Replies: strconv.FormatInt(post.Replies, 10), Clicks: strconv.FormatInt(post.Clicks, 10),
			Check: strconv.Itoa(post.Check), Date: post.Date,
		}
		if out.ValidPagination {
			row.Sequence = strconv.FormatInt(int64(p.List.Page-1)*int64(p.List.PageSize)+int64(i)+1, 10)
		}
		if post.Check >= 0 && post.Check <= 2 {
			row.CheckImage = "/NetImages/" + row.Check + ".gif"
		}
		classPage := p
		classPage.Filter.ClassID = post.ClassID
		row.ClassURL = nativeAdminForumReadPageURL(classPage, 1)
		out.Posts = append(out.Posts, row)
	}
	// Invalid pagination DTOs get no fabricated navigation. This is display
	// validation, not authorization; the parent must reject invalid records.
	if out.ValidPagination {
		if p.List.Page > 1 {
			out.PreviousURL = nativeAdminForumReadPageURL(p, p.List.Page-1)
		}
		if p.List.Page < p.List.Pages {
			out.NextURL = nativeAdminForumReadPageURL(p, p.List.Page+1)
		}
		// Bound markup work for large valid totals; direct jump stays available.
		out.PageChoicesAvailable = p.List.Pages <= 1000
		if out.PageChoicesAvailable {
			for page := 1; page <= p.List.Pages; page++ {
				out.PageChoices = append(out.PageChoices, nativeAdminForumReadChoice{Value: nativeAdminForumReadPageURL(p, page), Label: strconv.Itoa(page), Selected: page == p.List.Page})
			}
		} else {
			out.PageChoices = append(out.PageChoices, nativeAdminForumReadChoice{Value: nativeAdminForumReadPageURL(p, p.List.Page), Label: strconv.Itoa(p.List.Page), Selected: true})
		}
	}
	return out
}

// This path never renders AdminForum's write forms or subsequently strips DOM.
// Token and CanAudit cannot create a POST, csrf field, or action endpoint.
func NativeAdminForumRead(p AdminForumPage) string {
	var out strings.Builder
	if err := nativeAdminForumReadTemplate.Execute(&out, nativeAdminForumReadView(p)); err != nil {
		panic("native admin forum read template execution failed")
	}
	return out.String()
}

// The original readonly entry point remains readonly even with Token/CanAudit.
// This explicit scoped entry point is used only by the installed native service.
func NativeAdminScopedForumRead(p AdminForumPage) string {
	view := nativeAdminForumReadView(p)
	view.Scoped, view.ReviewEnabled = true, p.CanAudit && p.Token != ""
	var out strings.Builder
	if err := nativeAdminForumReadTemplate.Execute(&out, view); err != nil {
		panic("native scoped forum template execution failed")
	}
	return out.String()
}

var nativeAdminForumReadTemplate = template.Must(template.New("native-admin-forum-read").Funcs(template.FuncMap{"text": nativeAdminForumReadLabel}).Parse(`<!doctype html>
<html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{text "title"}}</title><link rel="stylesheet" href="/NetCSS/style.css"><link rel="stylesheet" id="kelin-unified-style" href="{{.CSS}}">
<style id="native-admin-forum-read-layout">
.native-admin-forum-read{box-sizing:border-box;width:100%;min-width:0;font:12px Arial,sans-serif}
.native-admin-forum-read .forum-title{width:100%;border-collapse:collapse;margin-bottom:6px}
.native-admin-forum-read .forum-title td{padding:0;height:24px}.native-admin-forum-read .forum-title img{display:inline-block;vertical-align:middle}
.native-admin-forum-read .forum-title .title-center{background-image:url('/NetImages/main_title_02.gif')}
.native-admin-forum-read .query-table{width:100%;margin-bottom:6px}.native-admin-forum-read .query-controls{line-height:28px}
.native-admin-forum-read .query-controls label{display:inline;white-space:nowrap;margin-right:4px}
html[data-kelin-unified="1"] .native-admin-forum-read #native-admin-forum-siteid,html[data-kelin-unified="1"] .native-admin-forum-read #native-admin-forum-classid{box-sizing:border-box!important;width:64px!important;min-width:0!important;max-width:64px!important}
html[data-kelin-unified="1"] .native-admin-forum-read #native-admin-forum-q{box-sizing:border-box!important;width:100px!important;min-width:0!important;max-width:100px!important}
html[data-kelin-unified="1"] .native-admin-forum-read #native-admin-forum-status{width:auto!important;min-width:0!important;max-width:100%!important}
html[data-kelin-unified="1"] .native-admin-forum-read :is(#native-admin-forum-page,#native-admin-forum-pagesize){box-sizing:border-box!important;width:30px!important;min-width:0!important;max-width:30px!important}
.native-admin-forum-read .query-submit{width:60px}.native-admin-forum-read .toolbar .bt{margin-right:12px}
.native-admin-forum-read .table-scroll{box-sizing:border-box;width:100%;max-width:100%;min-width:0;overflow-x:auto;overscroll-behavior-x:contain}
.native-admin-forum-read .forum-posts{width:100%;min-width:900px;border-collapse:collapse}
.native-admin-forum-read .forum-posts th,.native-admin-forum-read .forum-posts td{padding:3px;border:1px solid #78ABDE;text-align:left;vertical-align:top;white-space:normal;overflow-wrap:anywhere}
.native-admin-forum-read .forum-posts th{background:#78ABDE;font-size:9pt;font-weight:bold}.native-admin-forum-read .forum-posts tbody tr{background:#DDEEFF}.native-admin-forum-read .forum-posts tbody tr:nth-child(even){background:white}
.native-admin-forum-read .forum-posts .select-column{width:20px}.native-admin-forum-read .forum-posts .state-column{text-align:center}
.native-admin-forum-read a[aria-disabled="true"]{cursor:not-allowed;color:inherit}.native-admin-forum-read .pagination{line-height:28px;margin-top:4px}.native-admin-forum-read .pagination a{margin-right:8px}
</style></head><body><main class="native-admin-forum-read"><table class="forum-title" cellspacing="0" cellpadding="0"><tbody><tr><td width="12"><img src="/NetImages/main_title_01.gif" width="12" height="24" alt=""></td><td class="title-center"><img src="/NetImages/i08.gif" width="16" height="16" alt=""> {{text "heading"}}</td><td width="13"><img src="/NetImages/main_title_03.gif" width="13" height="24" alt=""></td></tr></tbody></table>
{{if .Page.Error}}<p role="alert">{{.Page.Error}}</p>{{end}}
{{if and .Scoped .Page.Message}}<p role="status">{{.Page.Message}}</p>{{end}}
<form id="form1" class="query-form" method="get" action="/admin/forum.html" accept-charset="utf-8"><input type="hidden" name="page" value="1"><input type="hidden" name="pagesize" value="{{.QueryPageSize}}"><table class="tableBorder query-table" cellspacing="1" cellpadding="3"><tbody><tr><td class="column">{{text "query"}}</td></tr><tr><td class="fh query-controls">
<label for="native-admin-forum-status">{{text "check"}}<select id="native-admin-forum-status" name="status">{{range .Statuses}}<option value="{{.Value}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>{{end}}</select></label>
<label for="native-admin-forum-siteid">{{text "querysite"}}<input type="text" id="native-admin-forum-siteid" name="tositeid" value="{{.Page.SiteID}}" disabled aria-disabled="true" data-pending="1" title="{{text "sitepending"}}"></label>
<label for="native-admin-forum-classid">{{text "queryclass"}}<input type="text" id="native-admin-forum-classid" name="classid" value="{{.Page.Filter.ClassID}}" size="20" maxlength="8"></label>
<label for="native-admin-forum-q">{{text "keyword"}}<input type="text" id="native-admin-forum-q" name="q" value="{{.Page.Filter.Keyword}}" size="20" maxlength="200"></label><input type="submit" class="bt query-submit" value="{{text "find"}}"></td></tr>
<tr><td class="fh toolbar"><input type="button" class="bt" value="{{text "content"}}" onclick="window.location.href='/admin/forum.html'">
<input type="button" class="bt" value="{{text "replymanage"}}" disabled aria-disabled="true" data-pending="1" title="{{text "notwired"}}">
<input type="button" class="bt" value="{{text "approve"}}" {{if .ReviewEnabled}}onclick="nativeAdminScopedForumSubmit('check')"{{else}}disabled aria-disabled="true" data-pending="1" title="{{text "notwired"}}"{{end}}>
<input type="button" class="bt" value="{{text "unapprove"}}" {{if .ReviewEnabled}}onclick="nativeAdminScopedForumSubmit('uncheck')"{{else}}disabled aria-disabled="true" data-pending="1" title="{{text "notwired"}}"{{end}}>
<input type="button" class="bt" value="{{text "delete"}}" disabled aria-disabled="true" data-pending="1" title="{{text "notwired"}}"></td></tr></tbody></table></form>
{{if .ReviewEnabled}}<form id="native-scoped-forum-review" method="post" action="/admin/forum.html" accept-charset="utf-8">
<input type="hidden" name="csrf" value="{{.Page.Token}}"><input type="hidden" name="CommandType" value=""><input type="hidden" name="hidHangBiaoShis" value="">
<input type="hidden" name="q" value="{{.Page.Filter.Keyword}}"><input type="hidden" name="status" value="{{.Page.Filter.Status}}"><input type="hidden" name="classid" value="{{.Page.Filter.ClassID}}"><input type="hidden" name="page" value="{{.Page.List.Page}}"><input type="hidden" name="pagesize" value="{{.Page.List.PageSize}}">
</form><script>function nativeAdminScopedForumSubmit(command){var form=document.getElementById('native-scoped-forum-review');if(!form||(command!=='check'&&command!=='uncheck'))return;var ids=Array.from(document.querySelectorAll('input[name=chkSelect]:checked')).map(function(input){return input.value;});if(ids.length===0){window.alert('\u8bf7\u9009\u62e9\u9700\u8981\u5ba1\u6838\u6216\u53d6\u6d88\u5ba1\u6838\u7684\u8bb0\u5f55\uff01');return;}form.elements.CommandType.value=command;form.elements.hidHangBiaoShis.value=ids.join(',');form.submit();}</script>{{end}}
<div class="table-scroll" role="region" aria-label="{{text "tablelabel"}}" tabindex="0"><table id="DataGrid1" class="tableBorder forum-posts"><thead><tr>
<th scope="col" class="column select-column"><input type="checkbox" id="chkAll" name="chkAll" {{if .ReviewEnabled}}onclick="document.querySelectorAll('input[name=chkSelect]').forEach(function(input){input.checked=this.checked;},this)"{{else}}disabled aria-disabled="true" data-pending="1" title="{{text "notwired"}}"{{end}} aria-label="{{text "selectall"}}"></th><th scope="col" class="column">{{text "sequence"}}</th>
<th scope="col" class="column state-column"><a aria-disabled="true" data-pending="1" data-sort="ischeck" title="{{text "sortpending"}}">{{text "state"}}</a></th>
<th scope="col" class="column"><a aria-disabled="true" data-pending="1" data-sort="userid" title="{{text "sortpending"}}">{{text "site"}}</a></th>
<th scope="col" class="column"><a aria-disabled="true" data-pending="1" data-sort="book_classid" title="{{text "sortpending"}}">{{text "classid"}}</a></th>
<th scope="col" class="column"><a aria-disabled="true" data-pending="1" data-sort="classname" title="{{text "sortpending"}}">{{text "classname"}}</a></th><th scope="col" class="column">{{text "querytitle"}}</th>
<th scope="col" class="column"><a aria-disabled="true" data-pending="1" data-sort="book_re" title="{{text "sortpending"}}">{{text "reply"}}</a></th>
<th scope="col" class="column"><a aria-disabled="true" data-pending="1" data-sort="book_click" title="{{text "sortpending"}}">{{text "click"}}</a></th>
<th scope="col" class="column"><a aria-disabled="true" data-pending="1" data-sort="book_date" title="{{text "sortpending"}}">{{text "date"}}</a></th></tr></thead><tbody>
{{range .Posts}}<tr data-post-id="{{.ID}}"><td><input type="checkbox" name="chkSelect" value="{{.ID}}" {{if not $.ReviewEnabled}}disabled aria-disabled="true" data-pending="1" title="{{text "notwired"}}"{{end}} aria-label="{{text "selectpost"}} {{.ID}}"></td><td>{{.Sequence}}</td><td class="state-column">{{if .CheckImage}}<img src="{{.CheckImage}}" alt="{{text "checkalt"}}" title="{{.Check}}">{{else}}{{.Check}}{{end}}</td><td><a aria-disabled="true" data-pending="1" title="{{text "sitepending"}}">{{.SiteID}}</a></td><td><a href="{{.ClassURL}}" title="{{text "quickclass"}}">{{.ClassID}}</a></td><td>{{.ClassName}}</td><td><a href="{{.ViewURL}}" title="{{text "view"}}">{{.Title}}</a></td><td>{{.Replies}}</td><td>{{.Clicks}}</td><td>{{.Date}}</td></tr>{{else}}<tr><td colspan="10">{{text "empty"}}</td></tr>{{end}}
</tbody><tfoot><tr><td colspan="10"></td></tr></tfoot></table></div>
<div class="pagination"><nav aria-label="{{text "pagination"}}">{{text "count"}} {{.Page.List.Total}} {{text "records"}} {{text "page"}} {{.Page.List.Page}} / {{.Page.List.Pages}} {{text "pages"}} {{if .PreviousURL}}<a rel="prev" href="{{.PreviousURL}}">{{text "previous"}}</a>{{end}}{{if .NextURL}}<a rel="next" href="{{.NextURL}}">{{text "next"}}</a>{{end}}</nav>
<form id="forum-page-jump" method="get" action="/admin/forum.html" accept-charset="utf-8"><input type="hidden" name="q" value="{{.Page.Filter.Keyword}}"><input type="hidden" name="classid" value="{{.Page.Filter.ClassID}}"><input type="hidden" name="status" value="{{.Page.Filter.Status}}">
<label for="AspNetPager1">Go To Page: </label><select id="AspNetPager1"{{if not .PageChoicesAvailable}} disabled aria-disabled="true" title="{{text "pagechoicespending"}}"{{end}} onchange="if(this.value){window.location.href=this.value}">{{range .PageChoices}}<option value="{{.Value}}"{{if .Selected}} selected{{end}}>{{.Label}}</option>{{end}}</select>
<label for="native-admin-forum-page">{{text "goto"}}<input type="text" id="native-admin-forum-page" name="page" value="{{.Page.List.Page}}"{{if not .ValidPagination}} disabled{{end}}></label>
<label for="native-admin-forum-pagesize">{{text "eachpage"}}<input type="text" id="native-admin-forum-pagesize" name="pagesize" value="{{.QueryPageSize}}"{{if not .ValidPagination}} disabled{{end}}></label><input type="submit" class="bt" value="Go"{{if not .ValidPagination}} disabled{{end}}></form></div></main></body></html>`))
