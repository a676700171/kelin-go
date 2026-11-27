package httpapp

import (
	_ "embed"
	"errors"
	"html/template"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/repository"
)

var ErrNativeAdminForumRepliesDisplay = errors.New("invalid native admin forum replies display input")

// The integration owner supplies a path only after installing that native
// handler. Empty paths keep the original controls visible but disconnected.
type NativeAdminForumRepliesDisplayRoutes struct {
	GlobalContent, ScopedContent, Preview, Modify string
}

type nativeAdminForumRepliesDisplayRow struct {
	Raw                                       repository.NativeAdminForumReplyRow
	ID, Sequence, DevID, ClassID, BookID      string
	SiteURL, ClassURL, PreviewURL, CheckImage string
	Content, Nickname, Date                   template.HTML
	Alternate                                 bool
}

type nativeAdminForumRepliesDisplayChoice struct {
	Label, URL string
	Selected   bool
}

type nativeAdminForumRepliesDisplayView struct {
	NativeAdminForumRepliesPresentation
	Action, Title, Heading, ContentURL, ContentInput, RepliesInput, ModifyURL string
	KeywordWidth, ContentWidth, NicknameWidth, ColumnCount                    int
	Rows                                                                      []nativeAdminForumRepliesDisplayRow
	Choices                                                                   []nativeAdminForumRepliesDisplayChoice
	SortURLs                                                                  map[string]string
	FirstURL, PreviousURL, NextURL, LastURL                                   string
	Style                                                                     template.CSS
	Script                                                                    template.JS
}

//go:embed assets/native_admin_forum_replies.html
var nativeAdminForumRepliesDisplayHTML string

//go:embed assets/native-admin-forum-replies.css
var nativeAdminForumRepliesDisplayCSS string

//go:embed assets/native-admin-forum-replies.js
var nativeAdminForumRepliesDisplayJS string

var nativeAdminForumRepliesDisplayTemplate = template.Must(template.New("native-admin-forum-replies").Funcs(template.FuncMap{
	"text": nativeAdminForumRepliesDisplayLabel,
}).Parse(nativeAdminForumRepliesDisplayHTML))

func nativeAdminForumRepliesDisplayLabel(key string) string {
	return map[string]string{
		"globaltitle": "\u8bba\u575b\u56de\u590d\u7ba1\u7406", "scopedtitle": "\u8bba\u575b\u56de\u590d",
		"globalheading": "\u5185\u5bb9\u5ba1\u6838 >> \u575b\u8bba\u56de\u590d\u5ba1\u6838",
		"scopedheading": "\u7f51\u7ad9\u7ba1\u7406 >> \u5185\u5bb9\u7ba1\u7406 >>\u8bba\u575b\u56de\u590d\u5185\u5bb9",
		"query":         "\u67e5\u8be2\u6761\u4ef6", "check": "\u5ba1\u6838\u72b6\u6001\uff1a",
		"unselected": "\u672a\u9009", "checked": "\u5ba1\u6838", "unchecked": "\u672a\u5ba1\u6838",
		"querysite": "\u7f51\u7ad9ID\uff1a", "queryclass": "\u680f\u76eeID\uff1a",
		"querycontent": "\u5185\u5bb9ID\uff1a", "querybook": "\u5e16\u5b50ID\uff1a",
		"keyword": "\u5173\u952e\u5b57\uff1a", "scopedkeyword": "\u6807\u9898/\u5185\u5bb9\u5173\u952e\u5b57\uff1a",
		"find": "\u67e5 \u8be2", "contentmanage": "\u5185\u5bb9\u7ba1\u7406", "replymanage": "\u56de\u590d\u7ba1\u7406",
		"approve": " \u5ba1 \u6838 ", "unapprove": "\u53d6\u6d88\u5ba1\u6838",
		"modify": " \u4fee \u6539 ", "delete": " \u5220 \u9664 ",
		"approveempty":   "\u8bf7\u9009\u62e9\u9700\u8981\u5ba1\u6838\u7684\u8bb0\u5f55\uff01",
		"unapproveempty": "\u8bf7\u9009\u62e9\u9700\u8981\u5f03\u5ba1\u7684\u8bb0\u5f55\uff01",
		"deleteempty":    "\u8bf7\u9009\u62e9\u5220\u9664\u9879\uff01",
		"deleteconfirm":  "\u8bf7\u786e\u8ba4\u5220\u9664\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?",
		"modifyempty":    "\u8bf7\u9009\u62e9\u9700\u8981\u4fee\u6539\u7684\u7528\u6237\uff01",
		"modifymultiple": "\u4fee\u6539\u6570\u636e\u65f6\u4e0d\u80fd\u591a\u9009\uff01",
		"notwired":       "\u539f\u540e\u53f0\u529f\u80fd\u5c1a\u672a\u63a5\u5165",
		"sequence":       "\u5e8f\u53f7", "state": "\u72b6\u6001", "site": "\u7f51\u7ad9ID",
		"class": "\u680f\u76eeID", "book": "\u5e16\u5b50ID", "replycontent": "\u56de\u590d\u5185\u5bb9",
		"nickname": "\u56de\u590d\u4eba", "date": "\u56de\u590d\u65f6\u95f4",
		"selectall": "\u5168\u9009", "selectreply": "\u9009\u62e9\u56de\u590d",
		"checkalt": "\u5ba1\u6838\u72b6\u6001", "quickclass": "\u5feb\u901f\u8fdb\u5165\u6b64\u680f\u76ee",
		"view": "\u67e5\u770b\u6216\u4fee\u6539", "first": "\u9996\u9875", "previous": "\u4e0a\u9875",
		"next": "\u4e0b\u9875", "last": "\u5c3e\u9875", "goto": "\u8f6c\u5230:", "eachpage": "\u6bcf\u9875:",
		"runtime": "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a", "milliseconds": "\u6beb\u79d2\uff01",
	}[key]
}

func nativeAdminForumRepliesDisplayText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func nativeAdminForumRepliesDisplayViewOf(input NativeAdminForumRepliesPresentation, routes NativeAdminForumRepliesDisplayRoutes) (nativeAdminForumRepliesDisplayView, error) {
	fail := func() (nativeAdminForumRepliesDisplayView, error) {
		return nativeAdminForumRepliesDisplayView{}, ErrNativeAdminForumRepliesDisplay
	}
	for _, route := range []struct{ supplied, original string }{
		{routes.GlobalContent, "/bbs/admin_userlist.html"}, {routes.ScopedContent, "/bbs/userlist.html"},
		{routes.Preview, "/bbs/viewUser.html"}, {routes.Modify, "/bbs/admin_modifyUser.html"},
	} {
		if route.supplied != "" && route.supplied != route.original {
			return fail()
		}
	}
	p, c := input.Page, input.Controls
	f := p.Filter
	if input.SiteID <= 0 || input.ActorID <= 0 || input.QueryToken == "" ||
		!nativeAdminForumRepliesDisplayText(input.QueryToken) || !nativeAdminForumRepliesDisplayText(input.ReviewToken) ||
		!nativeAdminForumRepliesDisplayText(input.DeleteToken) ||
		input.ReviewToken != "" && input.QueryToken == input.ReviewToken ||
		input.DeleteToken != "" && (input.QueryToken == input.DeleteToken || input.ReviewToken == input.DeleteToken) ||
		!nativeAdminForumRepliesDisplayText(input.Message) || !nativeAdminForumRepliesDisplayText(input.LoadTime) ||
		f.Global != input.Global || f.SiteID != input.SiteID || p.Total < 0 || p.Total > math.MaxInt32 ||
		p.Page < 1 || p.PageSize < 1 || int64(p.PageSize) > math.MaxInt32 ||
		p.Page != f.Page || p.PageSize != f.PageSize || p.Page != c.Page || p.PageSize != c.PageSize ||
		c.OrderField != f.OrderField || c.OrderType != f.OrderType || c.OrderType != 0 && c.OrderType != 1 ||
		len(p.Rows) > p.PageSize || int64(len(p.Rows)) > p.Total {
		return fail()
	}
	pages := p.Total / int64(p.PageSize)
	if p.Total%int64(p.PageSize) != 0 {
		pages++
	}
	if pages < 1 {
		pages = 1
	}
	if int64(p.Pages) != pages || p.Page > p.Pages {
		return fail()
	}
	for _, value := range []string{c.Check, c.DevID, c.ClassID, c.BookID, c.Keyword, f.Keyword} {
		if !nativeAdminForumRepliesDisplayText(value) {
			return fail()
		}
	}
	if c.Check != "" && c.Check != "0" && c.Check != "1" {
		return fail()
	}
	allowed := map[string]bool{"id": true, "ischeck": true, "classid": true, "bookid": true, "nickname": true, "redate": true}
	if input.Global {
		allowed["devid"] = true
	}
	if !allowed[c.OrderField] {
		return fail()
	}

	input.Page = repository.CloneNativeAdminForumRepliesPage(input.Page)
	out := nativeAdminForumRepliesDisplayView{
		NativeAdminForumRepliesPresentation: input, Action: NativeAdminScopedForumRepliesPath,
		Title: nativeAdminForumRepliesDisplayLabel("scopedtitle"), Heading: nativeAdminForumRepliesDisplayLabel("scopedheading"),
		ContentURL: routes.ScopedContent, ContentInput: "TextBox1", RepliesInput: "TextBox4", ModifyURL: routes.Modify,
		KeywordWidth: 191, ContentWidth: 250, NicknameWidth: 100, ColumnCount: 8,
		SortURLs: map[string]string{}, Style: template.CSS(nativeAdminForumRepliesDisplayCSS), Script: template.JS(nativeAdminForumRepliesDisplayJS),
	}
	if input.Global {
		out.Action, out.Title, out.Heading = NativeAdminGlobalForumRepliesPath, nativeAdminForumRepliesDisplayLabel("globaltitle"), nativeAdminForumRepliesDisplayLabel("globalheading")
		out.ContentURL, out.ContentInput, out.RepliesInput, out.ModifyURL = routes.GlobalContent, "", "", ""
		out.KeywordWidth, out.ContentWidth, out.NicknameWidth, out.ColumnCount = 100, 300, 130, 9
	}
	for field := range allowed {
		if field != "id" {
			out.SortURLs[field] = out.Action + "?sort=" + url.QueryEscape(field)
		}
	}
	for i, raw := range input.Page.Rows {
		for _, cell := range raw.Cells {
			if !utf8.ValidString(cell.String) || !cell.Valid && cell.String != "" {
				return fail()
			}
		}
		id, ok := raw.Column("id")
		if !ok || !id.Valid {
			return fail()
		}
		cell := func(name string) string { value, _ := raw.Column(name); return value.String }
		row := nativeAdminForumRepliesDisplayRow{
			Raw: raw, ID: id.String, Sequence: strconv.FormatInt(int64(p.Page-1)*int64(p.PageSize)+int64(i)+1, 10),
			DevID: cell("devid"), ClassID: cell("classid"), BookID: cell("bookid"), Alternate: i%2 == 1,
			CheckImage: "/NetImages/" + cell("ischeck") + ".gif",
			// The original TemplateColumns emit DataBinder.Eval without encoding.
			// Keep those exact stored bytes, including entities and NULL-as-empty.
			Content: template.HTML(cell("content")), Nickname: template.HTML(cell("nickname")), Date: template.HTML(cell("redate")),
		}
		row.SiteURL, row.ClassURL = out.Action+"?tositeid="+url.QueryEscape(row.DevID), out.Action+"?classid="+url.QueryEscape(row.ClassID)
		if routes.Preview != "" {
			row.PreviewURL = routes.Preview + "?bookid=" + url.QueryEscape(row.BookID)
		}
		out.Rows = append(out.Rows, row)
	}
	// A pager must not repeat sort: the backend toggles direction on every sort
	// GET. Session controls own sorting and search/bind event distinctions.
	pageURL := func(page int) string { return out.Action + "?page=" + strconv.Itoa(page) }
	if p.Page > 1 {
		out.FirstURL, out.PreviousURL = pageURL(1), pageURL(p.Page-1)
	}
	if p.Page < p.Pages {
		out.NextURL, out.LastURL = pageURL(p.Page+1), pageURL(p.Pages)
	}
	for page := 1; page <= p.Pages; page++ {
		out.Choices = append(out.Choices, nativeAdminForumRepliesDisplayChoice{Label: strconv.Itoa(page), URL: pageURL(page), Selected: page == p.Page})
	}
	return out, nil
}

// This presenter is display-only. Admission, review permissions and mutation
// remain in the freshly revalidated page service; a token is not a role proof.
func NewNativeAdminForumRepliesDisplayPresenter(routes NativeAdminForumRepliesDisplayRoutes) NativeAdminForumRepliesPresenter {
	return func(input NativeAdminForumRepliesPresentation) (string, error) {
		view, err := nativeAdminForumRepliesDisplayViewOf(input, routes)
		if err != nil {
			return "", err
		}
		var out strings.Builder
		if err := nativeAdminForumRepliesDisplayTemplate.Execute(&out, view); err != nil {
			return "", err
		}
		return out.String(), nil
	}
}
