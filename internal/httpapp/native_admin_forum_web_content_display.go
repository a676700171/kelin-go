package httpapp

import (
	_ "embed"
	"errors"
	"html/template"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/repository"
)

var ErrNativeAdminForumWebContentDisplay = errors.New("invalid original WEB forum content display input")

// Only parent-confirmed installed native destinations may become active links.
type NativeAdminForumWebContentDisplayRoutes struct {
	GlobalReplies, ScopedReplies, Preview, WAP string
}

type nativeAdminForumWebContentDisplayColumn struct {
	Key, Label, SortURL string
	Width               int
}
type nativeAdminForumWebContentDisplayCell struct {
	Key, URL, Image string
	Width           int
	Value           template.HTML
}
type nativeAdminForumWebContentDisplayRow struct {
	Raw          repository.NativeAdminGlobalForumRow
	ID, Sequence string
	Alternate    bool
	Cells        []nativeAdminForumWebContentDisplayCell
}
type nativeAdminForumWebContentDisplayCommand struct {
	Command, Token, PendingReason string
	Implemented                   bool
}
type nativeAdminForumWebContentDisplayButton struct {
	State                                          nativeAdminForumWebContentDisplayCommand
	ID, Label, Empty, Confirm, Choice, ChoiceEmpty string
}
type nativeAdminForumWebContentDisplayChoice struct {
	Label, URL string
	Selected   bool
}
type nativeAdminForumWebContentDisplayPager struct {
	URL                  string
	Label, Before, After template.HTML
	Selected, Disabled   bool
}
type nativeAdminForumWebContentDisplayView struct {
	NativeAdminForumWebContentPresentation
	Action, ContentURL, Title, Heading, ReplyURL, ClassInput, KeywordInput string
	ColumnCount, KeywordWidth                                              int
	Columns                                                                []nativeAdminForumWebContentDisplayColumn
	Rows                                                                   []nativeAdminForumWebContentDisplayRow
	CommandStates                                                          map[string]nativeAdminForumWebContentDisplayCommand
	Buttons                                                                map[string]nativeAdminForumWebContentDisplayButton
	PageChoices                                                            []nativeAdminForumWebContentDisplayChoice
	NumericPager                                                           []nativeAdminForumWebContentDisplayPager
	PagerSummary                                                           template.HTML
	FirstURL, PreviousURL, NextURL, LastURL, PageBaseURL                   string
	Style                                                                  template.CSS
	Script                                                                 template.JS
}

//go:embed assets/native_admin_forum_web_content.html
var nativeAdminForumWebContentDisplayHTML string

//go:embed assets/native-admin-forum-web-content.css
var nativeAdminForumWebContentDisplayCSS string

//go:embed assets/native-admin-forum-web-content.js
var nativeAdminForumWebContentDisplayJS string

var nativeAdminForumWebContentDisplayTemplate = template.Must(template.New("original-web-forum-content").Funcs(template.FuncMap{
	"text": nativeAdminForumWebContentDisplayLabel,
}).Parse(nativeAdminForumWebContentDisplayHTML))

func nativeAdminForumWebContentDisplayLabel(key string) string {
	return map[string]string{
		"globaltitle": "\u575b\u8bba\u5185\u5bb9", "scopedtitle": "\u8bba\u575b\u5185\u5bb9",
		"globalheading": "\u5185\u5bb9\u5ba1\u6838 >> \u8bba\u575b\u5185\u5bb9\u5ba1\u6838",
		"scopedheading": "\u7f51\u7ad9\u7ba1\u7406 >> \u5185\u5bb9\u7ba1\u7406 >>\u8bba\u575b\u5185\u5bb9",
		"query":         "\u67e5\u8be2\u6761\u4ef6", "check": "\u5ba1\u6838\u72b6\u6001\uff1a",
		"unselected": "\u672a\u9009", "checked": "\u5ba1\u6838", "unchecked": "\u672a\u5ba1\u6838", "recycled": "\u56de\u6536\u5e16",
		"site": "\u7f51\u7ad9ID", "class": "\u680f\u76eeID", "topic": "\u4e13\u9898ID",
		"keyword": "\u6807\u9898/\u5185\u5bb9\u5173\u952e\u5b57\uff1a", "find": "\u67e5 \u8be2",
		"contentmanage": "\u5185\u5bb9\u7ba1\u7406", "replymanage": "\u56de\u590d\u7ba1\u7406",
		"recyclemanage": "\u56de\u6536\u7ad9\u7ba1\u7406", "cache": "\u3010\u66f4\u65b0\u7f13\u5b58-\u7f13\u5b58",
		"cacheopen": "\u5f00\u542f\u4e2d", "cacheclosed": "\u5173\u95ed\u4e2d",
		"ad": "\u3010\u63d2\u653e\u5e7f\u544a\u3011", "properties": "\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u8bbe\u7f6e\u3011",
		"approve": " \u5ba1 \u6838 ", "unapprove": "\u53d6\u6d88\u5ba1\u6838",
		"report": "\u4e3e\u62a5\u7ba1\u7406", "new1": "\u65b0 \u589e1", "new2": "\u65b0 \u589e2",
		"upload": "\u4e0a \u4f20", "directoryupload": "\u670d\u52a1\u5668\u76ee\u5f55\u4e0a\u4f20",
		"modify": "\u4fee \u6539", "delete": "\u5220 \u9664", "globaldelete": " \u5220 \u9664 ",
		"top": "\u9876\u7f6e", "canceltop": "\u53d6\u6d88\u9876\u7f6e", "good": "\u52a0\u7cbe", "cancelgood": "\u53d6\u6d88\u7cbe\u534e",
		"import": "\u6279\u91cf\u5bfc\u5165", "myitem": "\u8f6c\u79fb\u6211\u7684\u680f\u76ee", "mytopic": "\u8f6c\u79fb\u8bba\u575b\u4e13\u9898",
		"notwired":     "\u539f\u540e\u53f0\u529f\u80fd\u5f85\u63a5\u5165\uff0c\u672a\u5b8c\u6210",
		"pagerpending": "\u5206\u9875\u7ec4\u4ef6\u8fd0\u884c\u65f6\u7ed1\u5b9a\u5f85\u786e\u8ba4",
		"sequence":     "\u5e8f\u53f7", "state": "\u72b6\u6001", "classname": "\u680f\u76ee\u540d\u79f0", "title": "\u6807\u9898",
		"thumbnail": "\u7f29\u653e\u56fe", "WAP": "WAP", "author": "\u4f5c\u8005", "replies": "\u56de\u590d", "clicks": "\u70b9\u51fb",
		"goodstate": "\u7cbe\u534e", "topstate": "\u9876\u7f6e", "lock": "\u9501/\u7ed3", "date": "\u6dfb\u52a0\u65f6\u95f4",
		"selectall": "\u5168\u9009", "selectpost": "\u9009\u62e9\u5e16\u5b50", "checkalt": "\u5ba1\u6838\u72b6\u6001",
		"goodalt": "\u7cbe\u534e\u72b6\u6001", "topalt": "\u9876\u7f6e\u72b6\u6001", "lockalt": "\u7ed3\u5e16",
		"quickclass": "\u5feb\u901f\u8fdb\u5165\u6b64\u680f\u76ee", "view": "\u67e5\u770b\u6587\u7ae0\u53ca\u56de\u590d", "viewpost": "\u67e5\u770b\u5e16\u5b50\u53ca\u56de\u590d", "wapview": "\u67e5\u770b",
		"first": "\u9996\u9875", "previous": "\u4e0a\u9875", "next": "\u4e0b\u9875", "last": "\u5c3e\u9875",
		"goto": "\u8f6c\u5230:", "eachpage": "\u6bcf\u9875:", "runtime": "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a", "milliseconds": "\u6beb\u79d2\uff01",
		"empty":       "\u8bf7\u9009\u62e9\u9700\u8981\u64cd\u4f5c\u7684\u8bb0\u5f55\uff01",
		"deleteempty": "\u8bf7\u9009\u62e9\u5220\u9664\u9879\uff01", "deleteconfirm": "\u8bf7\u786e\u8ba4\u5220\u9664\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?",
		"approveempty": "\u8bf7\u9009\u62e9\u9700\u8981\u5ba1\u6838\u7684\u8bb0\u5f55\uff01", "unapproveempty": "\u8bf7\u9009\u62e9\u9700\u8981\u5f03\u5ba1\u7684\u8bb0\u5f55\uff01",
		"topempty": "\u8bf7\u9009\u62e9\u8981\u9876\u7f6e\u9879\uff01", "topconfirm": "\u8bf7\u786e\u8ba4\u771f\u7684\u9700\u8981\u9876\u7f6e\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?",
		"canceltopempty": "\u8bf7\u9009\u62e9\u53d6\u6d88\u9876\u7f6e\u9879\uff01", "canceltopconfirm": "\u8bf7\u786e\u8ba4\u53d6\u6d88\u9876\u7f6e\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?",
		"goodempty": "\u8bf7\u9009\u62e9\u8981\u52a0\u7cbe\u9879\uff01", "goodconfirm": "\u8bf7\u786e\u8ba4\u52a0\u7cbe\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?",
		"cancelgoodempty": "\u8bf7\u9009\u62e9\u53d6\u6d88\u7cbe\u534e\u9879\uff01", "cancelgoodconfirm": "\u8bf7\u786e\u8ba4\u53d6\u6d88\u7cbe\u534e\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?",
		"transferempty": "\u8bf7\u9009\u62e9\u8981\u8f6c\u79fb\u9879\uff01", "classemtpy": "\u8bf7\u9009\u62e9\u8981\u8f6c\u79fb\u5230\u7684\u680f\u76ee\uff01",
		"topicempty": "\u8bf7\u9009\u62e9\u8981\u8f6c\u79fb\u5230\u7684\u8bba\u575b\u4e13\u9898\uff01",
	}[key]
}

func nativeAdminForumWebContentDisplayText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
func nativeAdminForumWebContentDisplayViewOf(input NativeAdminForumWebContentPresentation, routes NativeAdminForumWebContentDisplayRoutes) (nativeAdminForumWebContentDisplayView, error) {
	fail := func() (nativeAdminForumWebContentDisplayView, error) {
		return nativeAdminForumWebContentDisplayView{}, ErrNativeAdminForumWebContentDisplay
	}
	for _, route := range []struct{ supplied, wanted string }{
		{routes.GlobalReplies, "/bbs/admin_guestlist.html"}, {routes.ScopedReplies, "/bbs/guestlist.html"}, {routes.Preview, "/bbs/viewUser.html"}, {routes.WAP, "/bbs/view.html"},
	} {
		if route.supplied != "" && route.supplied != route.wanted {
			return fail()
		}
	}
	p, c, f := input.Page.List, input.Controls, input.Page.Filter
	if input.SiteID <= 0 || input.ActorID <= 0 || input.QueryToken == "" || !nativeAdminForumWebContentDisplayText(input.QueryToken) ||
		!nativeAdminForumWebContentDisplayText(input.Message) || input.LoadTime == "" || !nativeAdminForumWebContentDisplayText(input.LoadTime) ||
		f.Global != input.Global || !input.Global && f.ScopeSiteID != input.SiteID ||
		!input.Global && c.RequestSiteID != "" ||
		p.Total < 0 || p.Total > math.MaxInt32 || p.Page < 1 || p.PageSize < 1 || int64(p.PageSize) > math.MaxInt32 ||
		p.Page != f.Page || p.PageSize != f.PageSize || p.Page != c.Page || p.PageSize != c.PageSize ||
		c.OrderField != f.OrderField || c.OrderType != f.OrderType || c.OrderType != 0 && c.OrderType != 1 ||
		!repository.NativeAdminForumWebContentOrder(input.Global, c.OrderField) ||
		len(input.Page.Rows) != len(p.Posts) || len(p.Posts) > p.PageSize || int64(len(p.Posts)) > p.Total {
		return fail()
	}
	pages := p.Total / int64(p.PageSize)
	if input.Global && input.Cache != (NativeAdminForumWebContentCache{}) ||
		!input.Global && (!input.Cache.Qualified || input.Cache.Enabled != (input.Cache.Raw == "1") || !nativeAdminForumWebContentDisplayText(input.Cache.Raw)) {
		return fail()
	}
	if p.Total%int64(p.PageSize) != 0 {
		pages++
	}
	if pages < 1 {
		pages = 1
	}
	if int64(p.Pages) != pages || p.Page > p.Pages {
		return fail()
	}
	for _, s := range []string{c.Check, c.SiteID, c.ClassID, c.TopicID, c.Keyword, c.RequestClassID, c.RequestSiteID, c.TransferClassID, c.TransferTopicID, f.Keyword} {
		if !nativeAdminForumWebContentDisplayText(s) {
			return fail()
		}
	}
	check := c.Check
	if !input.Global && check == " " {
		check = ""
	}
	if check != "" && check != "0" && check != "1" && (input.Global || check != "2") {
		return fail()
	}
	input.Page = repository.CloneNativeAdminForumWebContentPage(input.Page)
	input.Choices = repository.CloneNativeAdminForumWebContentChoices(input.Choices)
	if !input.Global && (len(input.Choices.Classes) == 0 || len(input.Choices.Topics) == 0) {
		return fail()
	}
	input.Commands = slices.Clone(input.Commands)
	v := nativeAdminForumWebContentDisplayView{NativeAdminForumWebContentPresentation: input, Action: NativeAdminScopedForumWebContentPath,
		Title: nativeAdminForumWebContentDisplayLabel("scopedtitle"), Heading: nativeAdminForumWebContentDisplayLabel("scopedheading"),
		ReplyURL: routes.ScopedReplies, ClassInput: "TextBox4", KeywordInput: "TextBox5", ColumnCount: 15, KeywordWidth: 156,
		CommandStates: map[string]nativeAdminForumWebContentDisplayCommand{}, Style: template.CSS(nativeAdminForumWebContentDisplayCSS), Script: template.JS(nativeAdminForumWebContentDisplayJS)}
	if input.Global {
		v.Action = NativeAdminGlobalForumWebContentPath
		v.Title = nativeAdminForumWebContentDisplayLabel("globaltitle")
		v.Heading = nativeAdminForumWebContentDisplayLabel("globalheading")
		v.ReplyURL = routes.GlobalReplies
		v.ClassInput = "TextBox1"
		v.KeywordInput = "TextBox2"
		v.ColumnCount = 10
		v.KeywordWidth = 100
	}
	allowed := map[string]bool{"edit": true, "reback": true, "check": true, "uncheck": true, "del": true}
	if !input.Global {
		for _, s := range []string{"top", "canceltop", "good", "cancelgood", "myitem", "mytopic"} {
			allowed[s] = true
		}
	}
	for _, state := range input.Commands {
		name := strings.ToLower(state.Command)
		if !allowed[name] || v.CommandStates[name].Command != "" || !nativeAdminForumWebContentDisplayText(state.Command) ||
			!nativeAdminForumWebContentDisplayText(state.Token) || !nativeAdminForumWebContentDisplayText(state.PendingReason) ||
			state.Implemented && (state.Token == "" || state.PendingReason != "") || !state.Implemented && state.PendingReason == "" {
			return fail()
		}
		if state.Token != "" && state.Token == input.QueryToken {
			return fail()
		}
		v.CommandStates[name] = nativeAdminForumWebContentDisplayCommand{Command: state.Command, Token: state.Token, Implemented: state.Implemented, PendingReason: state.PendingReason}
	}
	for name := range allowed {
		if v.CommandStates[name].Command == "" {
			v.CommandStates[name] = nativeAdminForumWebContentDisplayCommand{Command: name, PendingReason: "BACKEND_COMMAND_UNAVAILABLE"}
		}
	}
	v.Buttons = map[string]nativeAdminForumWebContentDisplayButton{}
	for _, b := range []struct{ name, id, label, empty, confirm, choice, choiceEmpty string }{
		{"check", "Button16", "approve", "approveempty", "", "", ""}, {"uncheck", "Button17", "unapprove", "unapproveempty", "", "", ""},
		{"del", "Button4", "delete", "deleteempty", "deleteconfirm", "", ""},
		{"top", "Button2", "top", "topempty", "topconfirm", "", ""}, {"canceltop", "Button1", "canceltop", "canceltopempty", "canceltopconfirm", "", ""},
		{"good", "Button3", "good", "goodempty", "goodconfirm", "", ""}, {"cancelgood", "Button10", "cancelgood", "cancelgoodempty", "cancelgoodconfirm", "", ""},
		{"myitem", "Button9", "myitem", "transferempty", "", "DropDownList2", "classemtpy"}, {"mytopic", "Button15", "mytopic", "transferempty", "", "DropDownList3", "topicempty"},
	} {
		if input.Global && b.name != "check" && b.name != "uncheck" && b.name != "del" {
			continue
		}
		if input.Global {
			if b.name == "check" {
				b.id = "Button5"
			}
			if b.name == "uncheck" {
				b.id = "Button2"
			}
			if b.name == "del" {
				b.label = "globaldelete"
			}
		}
		v.Buttons[b.name] = nativeAdminForumWebContentDisplayButton{State: v.CommandStates[b.name], ID: b.id, Label: nativeAdminForumWebContentDisplayLabel(b.label), Empty: nativeAdminForumWebContentDisplayLabel(b.empty), Confirm: nativeAdminForumWebContentDisplayLabel(b.confirm), Choice: b.choice, ChoiceEmpty: nativeAdminForumWebContentDisplayLabel(b.choiceEmpty)}
	}
	for _, options := range [][]repository.NativeAdminForumWebContentOption{input.Choices.Classes, input.Choices.Topics} {
		seen := map[string]bool{}
		for _, option := range options {
			if seen[option.Value] || !nativeAdminForumWebContentDisplayText(option.Value) || !nativeAdminForumWebContentDisplayText(option.Text) {
				return fail()
			}
			seen[option.Value] = true
		}
	}
	columns := []nativeAdminForumWebContentDisplayColumn{
		{Key: "selection", Width: 20}, {Key: "sequence", Label: "sequence"}, {Key: "ischeck", Label: "state"}, {Key: "userid", Label: "site"},
		{Key: "book_classid", Label: "class"}, {Key: "classname", Label: "classname"}, {Key: "book_title", Label: "title"},
		{Key: "book_re", Label: "replies"}, {Key: "book_click", Label: "clicks"}, {Key: "book_date", Label: "date"},
	}
	if !input.Global {
		columns = []nativeAdminForumWebContentDisplayColumn{
			{Key: "selection", Width: 20}, {Key: "sequence", Label: "sequence", Width: 40}, {Key: "ischeck", Label: "state", Width: 40},
			{Key: "book_classid", Label: "class", Width: 50}, {Key: "wap", Label: "WAP", Width: 40}, {Key: "book_img", Label: "thumbnail", Width: 100},
			{Key: "book_title", Label: "title"}, {Key: "book_author", Label: "author", Width: 100}, {Key: "book_re", Label: "replies", Width: 40},
			{Key: "book_click", Label: "clicks", Width: 40}, {Key: "book_good", Label: "goodstate", Width: 30}, {Key: "book_top", Label: "topstate", Width: 30},
			{Key: "topic", Label: "topic", Width: 80}, {Key: "islock", Label: "lock", Width: 30}, {Key: "book_date", Label: "date", Width: 120},
		}
	}
	getURL := func(page int, field string, direction int) string {
		q := url.Values{"page": {strconv.Itoa(page)}, "sort": {field}, "direction": {strconv.Itoa(direction)}}
		if c.RequestClassID != "" {
			q.Set("classid", c.RequestClassID)
		}
		if input.Global && c.RequestSiteID != "" {
			q.Set("tositeid", c.RequestSiteID)
		}
		return v.Action + "?" + q.Encode()
	}
	for i := range columns {
		col := &columns[i]
		if col.Key == "wap" {
			col.Label = "WAP"
		}
		if repository.NativeAdminForumWebContentOrder(input.Global, col.Key) {
			direction := c.OrderType
			if col.Key == c.OrderField {
				direction = 1 - direction
			}
			col.SortURL = getURL(p.Page, col.Key, direction)
		}
	}
	v.Columns = columns
	seenIDs := map[string]bool{}
	for i, raw := range input.Page.Rows {
		for _, cell := range raw.Cells {
			if !nativeAdminForumWebContentDisplayText(cell.String) || !cell.Valid && cell.String != "" {
				return fail()
			}
		}
		cell := func(name string) string { x, _ := raw.Column(name); return x.String }
		id, _ := raw.Column("id")
		n, err := strconv.ParseInt(id.String, 10, 64)
		if err != nil || !id.Valid || n <= 0 || strconv.FormatInt(n, 10) != id.String || seenIDs[id.String] || p.Posts[i].ID != n {
			return fail()
		}
		seenIDs[id.String] = true
		if !input.Global {
			site, _ := raw.Column("userid")
			if !site.Valid || site.String != strconv.FormatInt(input.SiteID, 10) {
				return fail()
			}
		}
		row := nativeAdminForumWebContentDisplayRow{Raw: raw, ID: id.String, Sequence: strconv.FormatInt(int64(p.Page-1)*int64(p.PageSize)+int64(i)+1, 10), Alternate: i%2 == 1}
		for _, col := range columns {
			x := nativeAdminForumWebContentDisplayCell{Key: col.Key, Width: col.Width, Value: template.HTML(cell(col.Key))}
			switch col.Key {
			case "ischeck":
				x.Image = "/NetImages/" + cell(col.Key) + ".gif"
			case "book_good", "book_top", "islock":
				x.Image = "/NetImages/f" + cell(col.Key) + ".gif"
			case "userid", "book_classid":
				value, _ := raw.Column(col.Key)
				if value.Valid && value.String != "" {
					q := url.Values{"classid": {value.String}}
					if col.Key == "userid" {
						q = url.Values{"tositeid": {value.String}}
					}
					x.URL = v.Action + "?" + q.Encode()
				}
			case "book_title":
				if routes.Preview != "" {
					x.URL = routes.Preview + "?bookid=" + url.QueryEscape(id.String)
				}
			case "wap":
				x.Value = template.HTML(nativeAdminForumWebContentDisplayLabel("wapview"))
				if routes.WAP != "" {
					q := url.Values{"siteid": {cell("userid")}, "classid": {cell("book_classid")}, "id": {id.String}, "sid": {"-2-0-0-0-400"}}
					x.URL = routes.WAP + "?" + q.Encode()
				}
			case "book_img":
				// Original GetShowPic directly emits the stored URL, with 100x50 geometry.
				x.Value = ""
				if cell(col.Key) != "" {
					x.Value = template.HTML("<img src=\"" + cell(col.Key) + "\" width=\"100\" height=\"50\" alt=\"\u56fe\"/>")
				}
			}
			row.Cells = append(row.Cells, x)
		}
		v.Rows = append(v.Rows, row)
	}
	pageURL := func(page int) string { return getURL(page, c.OrderField, c.OrderType) }
	if p.Page > 1 {
		v.FirstURL = pageURL(1)
		v.PreviousURL = pageURL(p.Page - 1)
	}
	if p.Page < p.Pages {
		v.NextURL = pageURL(p.Page + 1)
		v.LastURL = pageURL(p.Pages)
	}
	v.PageBaseURL = pageURL(p.Page)
	if p.Total > 0 {
		count := 10
		if !input.Global {
			count = 5
		}
		v.NumericPager = nativeAdminForumWebContentDisplayPagerOf(p.Page, p.Pages, count, pageURL)
		v.PagerSummary = template.HTML("\u5171" + strconv.FormatInt(p.Total, 10) + "\u6761\u8bb0\u5f55\uff01\u5171" + strconv.Itoa(p.Pages) + "\u9875\uff0c\u7b2c" + strconv.Itoa(p.Page) + "\u9875\uff0c\u6bcf\u9875" + strconv.Itoa(p.PageSize) + "\u6761\u3002&nbsp;&nbsp;&nbsp;&nbsp;")
	}
	if input.Global && p.Total > 0 {
		for page := 1; page <= p.Pages; page++ {
			v.PageChoices = append(v.PageChoices, nativeAdminForumWebContentDisplayChoice{Label: strconv.Itoa(page), URL: pageURL(page), Selected: page == p.Page})
		}
	}
	// Request classid is an original query-only frame, not an editable control.
	v.ContentURL = v.Action
	var err error
	v.Action, err = nativeAdminForumWebContentReturnURL(input.Global, c)
	if err != nil {
		return fail()
	}
	return v, nil
}

// Pinned candidate DLL source uses blocks, not a centered/all-page numeric list.
// Its runtime binding/newer markup property conflict remains explicitly pending.
func nativeAdminForumWebContentDisplayPagerOf(page, pages, count int, pageURL func(int) string) []nativeAdminForumWebContentDisplayPager {
	button := func(target int, label template.HTML, disabled bool) nativeAdminForumWebContentDisplayPager {
		if target < 1 {
			target = 1
		}
		if target > pages {
			target = pages
		}
		return nativeAdminForumWebContentDisplayPager{URL: pageURL(target), Label: label, After: "&nbsp;&nbsp;", Disabled: disabled}
	}
	out := []nativeAdminForumWebContentDisplayPager{button(1, "<font face=\"webdings\">9</font>", page == 1), button(page-1, "<font face=\"webdings\">3</font>", page == 1)}
	base := (page - 1) / count * count
	end := base + count
	if end > pages {
		end = pages
	}
	if page > count {
		left := button(base, "...", false)
		left.After = "&nbsp;"
		out = append(out, left)
	}
	for n := base + 1; n <= end; n++ {
		out = append(out, nativeAdminForumWebContentDisplayPager{URL: pageURL(n), Label: template.HTML(strconv.Itoa(n)), After: "&nbsp;", Selected: n == page})
	}
	if end < pages {
		right := button(end+1, "...", false)
		right.After = ""
		out = append(out, right)
	}
	next := button(page+1, "<font face=\"webdings\">4</font>", page == pages)
	next.Before = "&nbsp;&nbsp;"
	return append(out, next, button(pages, "<font face=\"webdings\">:</font>", page == pages))
}

// Display-only: the service owns fresh admission, commands, persistence and receipts.
func NewNativeAdminForumWebContentDisplayPresenter(routes NativeAdminForumWebContentDisplayRoutes) NativeAdminForumWebContentPresenter {
	return func(input NativeAdminForumWebContentPresentation) (string, error) {
		view, err := nativeAdminForumWebContentDisplayViewOf(input, routes)
		if err != nil {
			return "", err
		}
		var out strings.Builder
		if err := nativeAdminForumWebContentDisplayTemplate.Execute(&out, view); err != nil {
			return "", err
		}
		return out.String(), nil
	}
}
