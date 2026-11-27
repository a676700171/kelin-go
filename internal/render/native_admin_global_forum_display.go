package render

import (
	_ "embed"
	"errors"
	"html"
	"html/template"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/repository"
)

var ErrNativeAdminGlobalForumDisplay = errors.New("invalid native global forum display input")

// Capabilities are supplied only after the backend installs the actual route.
// A token or URL is never inferred from the displayed actor or row state.
type NativeAdminGlobalForumDisplayExtras struct {
	RepliesURL string
	PostURL    func(repository.NativeAdminGlobalForumRow) (string, error)
	Delete     *NativeAdminGlobalForumDeleteDisplay
	LoadTime   string
}

type NativeAdminGlobalForumDeleteDisplay struct {
	Action, Token string
}

// Original TextBoxes retain their display strings before WHERE conversion.
// The backend binds these under the same admitted request as Page.Filter.
type NativeAdminGlobalForumQueryDisplay struct {
	SiteID, ClassID, Keyword string
}

type NativeAdminGlobalForumDisplay struct {
	SiteID, ActorID         int64
	Page                    repository.NativeAdminGlobalForumPage
	QueryToken, ReviewToken string
	Message                 string
	Extras                  NativeAdminGlobalForumDisplayExtras
	Query                   *NativeAdminGlobalForumQueryDisplay
}

type nativeAdminGlobalForumDisplayRow struct {
	ID, Sequence, SiteID, ClassID           string
	SiteURL, ClassURL, ViewURL, CheckImage  string
	Title, ClassName, Replies, Clicks, Date string
}

type nativeAdminGlobalForumDisplayChoice struct {
	Label, URL string
	Selected   bool
}

type nativeAdminGlobalForumDisplayView struct {
	NativeAdminGlobalForumDisplay
	QuerySite, QueryClass, QueryCheck       string
	QueryKeyword                            string
	CSS                                     string
	Rows                                    []nativeAdminGlobalForumDisplayRow
	Choices                                 []nativeAdminGlobalForumDisplayChoice
	SortURLs                                map[string]string
	FirstURL, PreviousURL, NextURL, LastURL string
	DeleteAction, DeleteToken               string
	Style                                   template.CSS
	Script                                  template.JS
}

//go:embed assets/native-admin-global-forum.css
var nativeAdminGlobalForumDisplayCSS string

//go:embed assets/native-admin-global-forum.js
var nativeAdminGlobalForumDisplayJS string

//go:embed assets/native_admin_global_forum.html
var nativeAdminGlobalForumDisplayHTML string

var nativeAdminGlobalForumDisplayTemplate = template.Must(template.New("native-admin-global-forum-display").Funcs(template.FuncMap{
	"text": nativeAdminGlobalForumDisplayLabel,
}).Parse(nativeAdminGlobalForumDisplayHTML))

func nativeAdminGlobalForumDisplayLabel(key string) string {
	if value, ok := map[string]string{
		"title":          "\u575b\u8bba\u5185\u5bb9",
		"runtime":        "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a",
		"milliseconds":   "\u6beb\u79d2\uff01",
		"approveempty":   "\u8bf7\u9009\u62e9\u9700\u8981\u5ba1\u6838\u7684\u8bb0\u5f55\uff01",
		"unapproveempty": "\u8bf7\u9009\u62e9\u9700\u8981\u5f03\u5ba1\u7684\u8bb0\u5f55\uff01",
		"deleteempty":    "\u8bf7\u9009\u62e9\u5220\u9664\u9879\uff01",
		"deleteconfirm":  "\u8bf7\u786e\u8ba4\u5220\u9664\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?",
		"first":          "\u9996\u9875", "last": "\u5c3e\u9875",
	}[key]; ok {
		return value
	}
	return nativeAdminForumReadLabel(key)
}

func nativeAdminGlobalForumDisplayText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func nativeAdminGlobalForumDisplayURL(value string) bool {
	if !nativeAdminGlobalForumDisplayText(value) || strings.ContainsAny(value, "\\\r\n") {
		return false
	}
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "" && u.Host == "" && u.User == nil && u.Opaque == "" && u.Fragment == "" && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//") && path.Clean(u.Path) == u.Path && strings.HasSuffix(strings.ToLower(u.Path), ".html") && !strings.Contains(strings.ToLower(u.Path), ".aspx")
}

func nativeAdminGlobalForumDisplayOrder(field string) bool {
	switch field {
	case "id", "ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date":
		return true
	}
	return false
}

func nativeAdminGlobalForumDisplayPageURL(filter repository.NativeAdminGlobalForumFilter, page int, sort string, direction int) string {
	query := url.Values{
		"page": {strconv.Itoa(page)}, "pagesize": {strconv.Itoa(filter.PageSize)},
		"q": {filter.Keyword}, "sort": {sort}, "direction": {strconv.Itoa(direction)},
	}
	if filter.Check != nil {
		query.Set("status", strconv.FormatInt(*filter.Check, 10))
	}
	if filter.ClassID != nil {
		query.Set("classid", strconv.FormatInt(*filter.ClassID, 10))
	}
	if filter.SiteID != nil {
		query.Set("tositeid", strconv.FormatInt(*filter.SiteID, 10))
	}
	return "/admin/forum.html?" + query.Encode()
}

func nativeAdminGlobalForumDisplayViewOf(input NativeAdminGlobalForumDisplay) (nativeAdminGlobalForumDisplayView, error) {
	fail := func() (nativeAdminGlobalForumDisplayView, error) {
		return nativeAdminGlobalForumDisplayView{}, ErrNativeAdminGlobalForumDisplay
	}
	p, f := input.Page.List, input.Page.Filter
	if input.SiteID <= 0 || input.ActorID <= 0 || input.QueryToken == "" || !nativeAdminGlobalForumDisplayText(input.QueryToken) || !nativeAdminGlobalForumDisplayText(input.ReviewToken) || !nativeAdminGlobalForumDisplayText(input.Message) || !nativeAdminGlobalForumDisplayText(input.Extras.LoadTime) || !nativeAdminGlobalForumDisplayText(f.Keyword) || p.Total < 0 || p.Total > 2147483647 || p.Page < 1 || p.PageSize < 1 || int64(p.PageSize) > 2147483647 || p.Pages < p.Page || int64(p.Pages) > 2147483647 || f.PageSize != p.PageSize || f.Page != p.Page || !nativeAdminGlobalForumDisplayOrder(f.OrderField) || f.OrderType != 0 && f.OrderType != 1 || len(input.Page.Rows) != len(p.Posts) || len(p.Posts) > p.PageSize || int64(len(p.Posts)) > p.Total {
		return fail()
	}
	if f.Check != nil && *f.Check != 0 && *f.Check != 1 {
		return fail()
	}
	if input.Query != nil {
		query := *input.Query
		if !nativeAdminGlobalForumDisplayText(query.SiteID) || !nativeAdminGlobalForumDisplayText(query.ClassID) || !nativeAdminGlobalForumDisplayText(query.Keyword) {
			return fail()
		}
		input.Query = &query
	}
	if input.Extras.RepliesURL != "" && !nativeAdminGlobalForumDisplayURL(input.Extras.RepliesURL) {
		return fail()
	}
	if input.Extras.Delete != nil && (input.Extras.Delete.Token == "" || !nativeAdminGlobalForumDisplayText(input.Extras.Delete.Token) || !nativeAdminGlobalForumDisplayURL(input.Extras.Delete.Action)) {
		return fail()
	}
	// Clone before invoking an optional per-row URL producer. The callback cannot
	// mutate the page which the backend will use after this presentation returns.
	input.Page = repository.CloneNativeAdminGlobalForumPage(input.Page)
	out := nativeAdminGlobalForumDisplayView{NativeAdminGlobalForumDisplay: input, CSS: nativeAdminCompactCSS, SortURLs: map[string]string{}, Style: template.CSS(nativeAdminGlobalForumDisplayCSS), Script: template.JS(nativeAdminGlobalForumDisplayJS)}
	out.QueryKeyword = f.Keyword
	if f.SiteID != nil {
		out.QuerySite = strconv.FormatInt(*f.SiteID, 10)
	}
	if f.ClassID != nil {
		out.QueryClass = strconv.FormatInt(*f.ClassID, 10)
	}
	if f.Check != nil {
		out.QueryCheck = strconv.FormatInt(*f.Check, 10)
	}
	if input.Query != nil {
		out.QuerySite, out.QueryClass, out.QueryKeyword = input.Query.SiteID, input.Query.ClassID, input.Query.Keyword
	}
	if input.Extras.Delete != nil {
		out.DeleteAction, out.DeleteToken = input.Extras.Delete.Action, input.Extras.Delete.Token
	}
	for _, field := range []string{"ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date"} {
		direction := f.OrderType
		if field == f.OrderField {
			direction = 1 - direction
		}
		out.SortURLs[field] = nativeAdminGlobalForumDisplayPageURL(f, p.Page, field, direction)
	}
	for i, post := range p.Posts {
		raw := input.Page.Rows[i]
		for _, value := range []string{post.Title, post.ClassName, post.Date} {
			if !nativeAdminGlobalForumDisplayText(value) {
				return fail()
			}
		}
		id, ok := raw.Column("id")
		if !ok || !id.Valid || id.String != strconv.FormatInt(post.ID, 10) {
			return fail()
		}
		row := nativeAdminGlobalForumDisplayRow{
			ID: strconv.FormatInt(post.ID, 10), Sequence: strconv.FormatInt(int64(p.Page-1)*int64(p.PageSize)+int64(i)+1, 10),
			SiteID: strconv.FormatInt(post.SiteID, 10), ClassID: strconv.FormatInt(post.ClassID, 10),
			Title: html.UnescapeString(post.Title), ClassName: html.UnescapeString(post.ClassName),
			Replies: strconv.FormatInt(post.Replies, 10), Clicks: strconv.FormatInt(post.Clicks, 10), Date: post.Date,
			CheckImage: "/NetImages/" + strconv.Itoa(post.Check) + ".gif",
		}
		// Original quick links start a new filter rather than retaining a hidden
		// current-site constraint. The Session still supplies authorization.
		row.SiteURL = "/admin/forum.html?tositeid=" + url.QueryEscape(row.SiteID)
		row.ClassURL = "/admin/forum.html?classid=" + url.QueryEscape(row.ClassID)
		if input.Extras.PostURL != nil {
			var err error
			row.ViewURL, err = input.Extras.PostURL(raw)
			if err != nil || !nativeAdminGlobalForumDisplayURL(row.ViewURL) {
				return fail()
			}
		}
		out.Rows = append(out.Rows, row)
	}
	pageURL := func(page int) string { return nativeAdminGlobalForumDisplayPageURL(f, page, f.OrderField, f.OrderType) }
	if p.Page > 1 {
		out.FirstURL, out.PreviousURL = pageURL(1), pageURL(p.Page-1)
	}
	if p.Page < p.Pages {
		out.NextURL, out.LastURL = pageURL(p.Page+1), pageURL(p.Pages)
	}
	for page := 1; page <= p.Pages; page++ {
		out.Choices = append(out.Choices, nativeAdminGlobalForumDisplayChoice{Label: strconv.Itoa(page), URL: pageURL(page), Selected: page == p.Page})
	}
	return out, nil
}

// NativeAdminGlobalForumDisplayPage is a pure renderer, not a permission gate.
// The callback does no SQL, HTTP, Session or business mutation.
func NativeAdminGlobalForumDisplayPage(input NativeAdminGlobalForumDisplay) (string, error) {
	view, err := nativeAdminGlobalForumDisplayViewOf(input)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	if err := nativeAdminGlobalForumDisplayTemplate.Execute(&out, view); err != nil {
		return "", err
	}
	return out.String(), nil
}
