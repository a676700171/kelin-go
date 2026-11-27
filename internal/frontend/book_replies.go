package frontend

import (
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const BookRepliesStylesheetVersion = "20261117-replies-v4-original-display"

//go:embed assets/book-replies.css
var bookRepliesAssets embed.FS

var bookRepliesTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/book_replies.html"))

type bookRepliesRowDisplay struct {
	BookRepliesRow
	ContentHTML                         template.HTML
	OriginalAuthor                      *bookViewOriginalAuthor
	IconDisplays                        []bookRepliesIconDisplay
	DisplayDate, DisplayFloor, RowClass string
}

type bookRepliesTemplateData struct {
	BookRepliesView
	Layout                                              pageLayout
	Ready                                               bool
	ShowList, OrdinarySuccess, ActionReward, Standalone bool
	PasswordLabels                                      memberPasswordLabels
	Labels                                              map[string]string
	TopHTML, BottomHTML, FooterHTML, DownHTML           template.HTML
	RowDisplays                                         []bookRepliesRowDisplay
	SuccessDisplay                                      bookRepliesSuccessDisplay
}

func bookRepliesLabelsFor(lang string) map[string]string {
	index := 2
	if lang == "0" {
		index = 0
	} else if lang == "1" {
		index = 1
	}
	values := map[string][3]string{
		"Title":        {"\u5e16\u5b50\u56de\u590d", "\u5e16\u5b50\u56de\u8986", "Post replies"},
		"PublishReply": {"\u53d1\u8868\u56de\u590d", "\u767c\u8868\u56de\u8986", "Publish reply"},
		"Replies":      {"\u56de\u590d", "\u56de\u8986", "Replies"},
		"Class":        {"\u680f\u76ee", "\u6b04\u76ee", "Column"},
		"Filter":       {"\u53ea\u770b\u4f5c\u8005", "\u53ea\u770b\u4f5c\u8005", "Selected author"},
		"Sort":         {"\u6392\u5e8f", "\u6392\u5e8f", "Sort"},
		"Latest":       {"\u6700\u65b0", "\u6700\u65b0", "Latest"},
		"Earliest":     {"\u6700\u65e9", "\u6700\u65e9", "Earliest"},
		"Reward":       {"\u5f97\u91d1", "\u5f97\u91d1", "Reward"},
		"Attachments":  {"\u9644\u4ef6", "\u9644\u4ef6", "Attachments"},
		"Page":         {"\u9875\u7801", "\u9801\u78bc", "Page"},
		"Return":       {"\u8fd4\u56de", "\u8fd4\u56de", "Return"},
		"Jumping":      {"\u8df3\u8f6c\u4e2d...", "\u8df3\u8f49\u4e2d...", "Redirecting..."},
		"TipTitle":     {"\u6e29\u99a8\u63d0\u793a\uff1a", "\u6eab\u99a8\u63d0\u793a\uff1a", "Notice:"},
		"Home":         {"\u8fd4\u56de\u9996\u9875", "\u8fd4\u56de\u9996\u9801", "Return home"},
		"Author":       {"\u4f5c\u8005", "\u4f5c\u8005", "Author"},
		"StoredCount":  {"\u539f\u8bb0\u5f55\u56de\u590d\u6570", "\u539f\u8a18\u9304\u56de\u8986\u6578", "Stored reply count"},
		"Count":        {"\u5b9e\u9645\u56de\u590d\u6570", "\u5be6\u969b\u56de\u8986\u6578", "Actual reply count"},
	}
	labels := make(map[string]string, len(values))
	for key, texts := range values {
		labels[key] = texts[index]
	}
	return labels
}

func bookRepliesNumber(value string, allowZero bool) bool {
	if value == "" {
		return false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && (n > 0 || allowZero && n == 0)
}

// An author filter is a signed lookup value, never an authenticated actor ID.
// Keep its canonical Int64 domain separate from site/post/page/count domains.
func bookRepliesAuthorFilter(value string) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && strconv.FormatInt(n, 10) == value
}

// Normalize individual query values once. Decoding a whole URL would promote
// encoded reserved characters in a search key into new navigation components.
func bookRepliesOriginalQuery(value, siteID string) (normalized, listPage string, ok bool) {
	if !bookViewReturnURL(value, siteID) {
		return "", "", false
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", "", false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", "", false
	}
	listPage = "1"
	if values, exists := query["page"]; exists {
		if len(values) != 1 || !bookRepliesNumber(values[0], false) {
			return "", "", false
		}
		listPage = values[0]
	}
	return u.Path + "?" + query.Encode(), listPage, true
}

func bookRepliesOriginalState(query url.Values, originalURL, siteID string) bool {
	expected, listPage, ok := bookRepliesOriginalQuery(originalURL, siteID)
	if !ok || len(query["return"]) != 1 || len(query["lpage"]) != 1 || query.Get("lpage") != listPage {
		return false
	}
	actual, _, ok := bookRepliesOriginalQuery(query.Get("return"), siteID)
	return ok && actual == expected
}

// This typed seam is also needed by layoutURLHasLegacyTarget at integration.
// Only a verified BookList return may carry a literal .aspx search term.
func bookRepliesReadURL(value, siteID, postID string) bool {
	native, err := NativePageURL(value)
	if err != nil {
		return false
	}
	u, err := url.Parse(native)
	if err != nil || u.Path != BookRepliesPath || u.Fragment != "" {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || !bookRepliesNumber(siteID, false) || !bookRepliesNumber(postID, false) || query.Get("siteid") != siteID || query.Get("id") != postID {
		return false
	}
	if !bookRepliesOriginalState(query, query.Get("return"), siteID) {
		return false
	}
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "id": true, "lpage": true, "ot": true, "mainuserid": true, "getTotal": true, "return": true, "page": true, "reply": true, "replyid": true, "touserid": true}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 || !utf8.ValidString(values[0]) || strings.ContainsAny(values[0], "\x00\r\n\t") {
			return false
		}
		if key == "return" {
			if !bookViewReturnURL(values[0], siteID) {
				return false
			}
			continue
		}
		if layoutURLHasLegacyTarget("/bbs/book_re.html?" + url.Values{key: values}.Encode()) {
			return false
		}
		switch key {
		case "action":
			if values[0] != "" && values[0] != "class" {
				return false
			}
		case "ot":
			if values[0] != "" && values[0] != "0" && values[0] != "1" {
				return false
			}
		case "mainuserid", "reply":
			if !bookRepliesAuthorFilter(values[0]) {
				return false
			}
		case "classid", "getTotal", "replyid", "touserid":
			if !bookRepliesNumber(values[0], true) {
				return false
			}
		case "lpage":
			if values[0] != "" && !bookRepliesNumber(values[0], true) {
				return false
			}
		case "page":
			if !bookRepliesNumber(values[0], false) {
				return false
			}
		}
	}
	return true
}

func bookRepliesReturnURL(value, siteID, postID string) bool {
	if bookViewURLHasSID(value) {
		return false
	}
	u, err := url.Parse(value)
	if err != nil {
		return false
	}
	if u.Path == BookListPath {
		_, _, ok := bookRepliesOriginalQuery(value, siteID)
		return ok
	}
	if _, err := NativePageURL(value); err != nil || u.Path != BookViewPath || u.Fragment != "" || layoutURLHasLegacyTarget(value) {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || query.Get("siteid") != siteID || query.Get("id") != postID || !bookRepliesNumber(postID, false) {
		return false
	}
	if !bookRepliesOriginalState(query, query.Get("return"), siteID) {
		return false
	}
	allowed := map[string]bool{"siteid": true, "classid": true, "id": true, "page": true, "lpage": true, "return": true}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 || !utf8.ValidString(values[0]) || strings.ContainsAny(values[0], "\x00\r\n\t") {
			return false
		}
		if key == "return" {
			if !bookViewReturnURL(values[0], siteID) {
				return false
			}
		} else if key == "lpage" && values[0] == "" {
			continue
		} else if !bookRepliesNumber(values[0], key == "classid" || key == "lpage") {
			return false
		}
	}
	return true
}

func bookRepliesReadMatchesView(value string, view BookRepliesView) bool {
	if !bookRepliesReadURL(value, view.SiteID, view.PostID) {
		return false
	}
	u, _ := url.Parse(value)
	query, _ := url.ParseQuery(u.RawQuery)
	return query.Get("classid") == view.ClassID && bookRepliesOriginalState(query, view.OriginalQueryURL, view.SiteID)
}

func bookRepliesReturnMatchesView(value string, view BookRepliesView) bool {
	if !bookRepliesReturnURL(value, view.SiteID, view.PostID) {
		return false
	}
	u, _ := url.Parse(value)
	if u.Path == BookListPath {
		expected, _, ok := bookRepliesOriginalQuery(view.OriginalQueryURL, view.SiteID)
		actual, _, valid := bookRepliesOriginalQuery(value, view.SiteID)
		return ok && valid && actual == expected
	}
	query, _ := url.ParseQuery(u.RawQuery)
	return bookRepliesOriginalState(query, view.OriginalQueryURL, view.SiteID)
}

func validateBookRepliesLink(link BookListLink, view BookRepliesView, returnsOnly bool) error {
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" && !returnsOnly {
		return nil
	}
	if bookRepliesReturnMatchesView(link.URL, view) || !returnsOnly && bookRepliesReadMatchesView(link.URL, view) {
		return nil
	}
	return errors.New("book replies link is not a same-site read-only target")
}

func validateBookRepliesLinks(links []BookListLink, view BookRepliesView, returnsOnly bool) error {
	seen := make(map[string]bool, len(links))
	for _, link := range links {
		if seen[link.Key] {
			return errors.New("book replies navigation key is duplicated")
		}
		seen[link.Key] = true
		if err := validateBookRepliesLink(link, view, returnsOnly); err != nil {
			return err
		}
	}
	return nil
}

func validateBookRepliesAuthor(author BookViewAuthor, view BookRepliesView) error {
	base := author
	base.Fields, base.Links = nil, nil
	if err := validateBookViewAuthor(base); err != nil {
		return err
	}
	seen := make(map[string]bool, len(author.Fields))
	for _, field := range author.Fields {
		if err := bookViewRequired(field.Key, field.Label); err != nil {
			return err
		}
		if seen[field.Key] || (field.Link == nil) == (field.Text == "") {
			return errors.New("book replies author field is duplicated or ambiguous")
		}
		seen[field.Key] = true
		if err := bookViewText(field.Text); err != nil {
			return err
		}
		if field.Link != nil {
			if err := validateBookRepliesLink(*field.Link, view, false); err != nil {
				return err
			}
		}
	}
	seen = make(map[string]bool, len(author.Links))
	for _, link := range author.Links {
		if seen[link.Key] {
			return errors.New("book replies author navigation key is duplicated")
		}
		seen[link.Key] = true
		if err := validateBookRepliesAuthorLink(link, author, view); err != nil {
			return err
		}
	}
	return nil
}

func bookRepliesQueryMatchesPage(query url.Values, view BookRepliesView) bool {
	if query.Get("classid") != view.ClassID || query.Get("mainuserid") != view.FilterAuthorID || !bookRepliesOriginalState(query, view.OriginalQueryURL, view.SiteID) {
		return false
	}
	return (query.Get("ot") == "1") == (view.Sort == BookRepliesEarliest)
}

func validateBookRepliesPagination(view BookRepliesView) error {
	if err := validateBookRepliesLinks(view.PageLinks, view, false); err != nil {
		return err
	}
	for _, link := range view.PageLinks {
		if link.URL == "" {
			continue
		}
		if !bookRepliesReadMatchesView(link.URL, view) {
			return errors.New("book replies pagination leaves the reply query")
		}
		u, _ := url.Parse(link.URL)
		query, _ := url.ParseQuery(u.RawQuery)
		page, err := strconv.ParseInt(query.Get("page"), 10, 64)
		if err != nil || page < 1 || page > view.Pages || !bookRepliesQueryMatchesPage(query, view) {
			return errors.New("book replies pagination disagrees with verified page facts")
		}
		switch link.Key {
		case "next":
			if view.Page >= view.Pages || page != view.Page+1 {
				return errors.New("book replies next page is not real")
			}
		case "previous", "prev":
			if view.Page <= 1 || page != view.Page-1 {
				return errors.New("book replies previous page is not real")
			}
		case "first":
			if page != 1 {
				return errors.New("book replies first page is not real")
			}
		case "last":
			if page != view.Pages {
				return errors.New("book replies last page is not real")
			}
		}
	}
	jump := view.PageJump
	if jump == nil {
		return nil
	}
	if err := bookViewRequired(jump.ActionURL, jump.PageLabel, jump.SubmitLabel); err != nil {
		return err
	}
	if jump.ActionURL != BookRepliesPath || view.Pages < 1 {
		return errors.New("book replies jump requires a canonical native GET action")
	}
	query := make(url.Values, len(jump.Hidden))
	for key, value := range jump.Hidden {
		if key == "page" {
			return errors.New("book replies jump shadows its sole page input")
		}
		query.Set(key, value)
	}
	if !bookRepliesReadURL(BookRepliesPath+"?"+query.Encode(), view.SiteID, view.PostID) || !bookRepliesQueryMatchesPage(query, view) {
		return errors.New("book replies jump hidden query is invalid or changes its source")
	}
	return nil
}

func validateBookRepliesReady(view BookRepliesView) error {
	if err := bookViewRequired(view.PostID, view.PostTitle, view.ClassID, view.ClassName, view.OriginalQueryURL, view.StoredReplyCount, view.PageSummary); err != nil {
		return err
	}
	if view.ReplyForm == nil {
		if err := bookViewRequired(view.ReplyPendingReason); err != nil {
			return err
		}
	} else {
		if view.ReplyPendingReason != "" {
			return errors.New("book replies form and pending capability are ambiguous")
		}
		if err := validateBookRepliesForm(view.ReplyForm, view); err != nil {
			return err
		}
	}
	if _, _, ok := bookRepliesOriginalQuery(view.OriginalQueryURL, view.SiteID); !ok {
		return errors.New("book replies original query is not a same-site typed list query")
	}
	if !bookRepliesNumber(view.PostID, false) || !bookRepliesNumber(view.ClassID, true) || view.Sort != BookRepliesLatest && view.Sort != BookRepliesEarliest {
		return errors.New("book replies identity or sort is invalid")
	}
	if err := bookViewText(view.Message, view.FilterAuthorID, view.FilterAuthorLabel, view.ReplyMessage, view.ReplySummary, view.CountMessage); err != nil {
		return err
	}
	if (view.FilterAuthorID == "") != (strings.TrimSpace(view.FilterAuthorLabel) == "") || view.FilterAuthorID != "" && !bookRepliesAuthorFilter(view.FilterAuthorID) {
		return errors.New("book replies filter requires a real author and label")
	}
	if view.Page < 1 || view.Size < 1 || view.Total < 0 {
		return errors.New("book replies pagination facts are invalid")
	}
	if view.Total == 0 {
		if view.Page != 1 || view.Pages != 0 && view.Pages != 1 {
			return errors.New("book replies zero count has invalid pagination")
		}
	} else if view.Pages != 1+(view.Total-1)/view.Size || view.Page > view.Pages {
		return errors.New("book replies page count differs from the ordinary COUNT")
	}
	stored, err := strconv.ParseInt(view.StoredReplyCount, 10, 64)
	if err != nil || stored != view.Total && strings.TrimSpace(view.CountMessage) == "" {
		return errors.New("book replies stored count is invalid or hides its drift")
	}
	switch view.State {
	case BookViewRepliesRecords:
		if len(view.Rows) == 0 {
			return errors.New("book replies record state has no rows")
		}
	case BookViewRepliesEmpty, BookViewRepliesPending:
		if len(view.Rows) != 0 || strings.TrimSpace(view.ReplyMessage) == "" || view.State == BookViewRepliesEmpty && view.Total != 0 {
			return errors.New("book replies empty or pending state is ambiguous")
		}
	default:
		return errors.New("book replies source state is missing")
	}
	seen := make(map[string]bool, len(view.Rows))
	ordinary := int64(0)
	for _, row := range view.Rows {
		if err := bookViewRequired(row.ID, row.Floor, row.Date); err != nil {
			return err
		}
		if seen[row.ID] || row.Content == nil || row.Pinned && view.Page != 1 {
			return errors.New("book replies row is duplicated, missing content, or repeats a pin on later pages")
		}
		seen[row.ID] = true
		if !row.Pinned {
			ordinary++
		}
		if err := bookViewText(row.Reward); err != nil {
			return err
		}
		if err := validateBookRepliesAuthor(row.Author, view); err != nil {
			return err
		}
		if row.Attachments != nil {
			if err := validateBookRepliesLink(*row.Attachments, view, false); err != nil {
				return err
			}
		}
		if err := validateBookRepliesLinks(row.Actions, view, false); err != nil {
			return err
		}
	}
	if ordinary > view.Size || ordinary > view.Total {
		return errors.New("book replies ordinary rows exceed their real page/count")
	}
	if err := validateBookRepliesLinks(view.TopToolbar, view, false); err != nil {
		return err
	}
	if err := validateBookRepliesPagination(view); err != nil {
		return err
	}
	return validateBookRepliesReturns(view, view.DownNavigation != nil)
}

func validateBookRepliesReturns(view BookRepliesView, hasDown bool) error {
	if _, _, ok := bookRepliesOriginalQuery(view.OriginalQueryURL, view.SiteID); !ok {
		return errors.New("book replies returns have no safe original query")
	}
	if hasDown {
		if len(view.ReturnLinks) != 0 {
			return errors.New("book replies custom down duplicates return navigation")
		}
		return nil
	}
	if len(view.ReturnLinks) == 0 {
		return errors.New("book replies has no real return navigation")
	}
	return validateBookRepliesLinks(view.ReturnLinks, view, true)
}

func CloneBookRepliesView(view BookRepliesView) BookRepliesView {
	view.PageContext = ClonePageContext(view.PageContext)
	view.ReplyForm = cloneBookRepliesForm(view.ReplyForm)
	if view.PasswordPrompt != nil {
		value := *view.PasswordPrompt
		value.MemberPasswordPrompt = *cloneMemberPasswordPrompt(&view.PasswordPrompt.MemberPasswordPrompt)
		view.PasswordPrompt = &value
	}
	if view.Success != nil {
		value := *view.Success
		view.Success = &value
	}
	view.Rows = append([]BookRepliesRow(nil), view.Rows...)
	for i := range view.Rows {
		row := &view.Rows[i]
		row.Author = cloneBookViewAuthor(row.Author)
		if row.Content != nil {
			value := *row.Content
			row.Content = &value
		}
		if row.Attachments != nil {
			value := *row.Attachments
			row.Attachments = &value
		}
		row.Actions = append([]BookListLink(nil), row.Actions...)
	}
	for _, links := range []*[]BookListLink{&view.TopToolbar, &view.PageLinks, &view.ReturnLinks} {
		*links = append([]BookListLink(nil), (*links)...)
	}
	if view.PageJump != nil {
		value := *view.PageJump
		if value.Hidden != nil {
			value.Hidden = make(map[string]string, len(view.PageJump.Hidden))
			for key, text := range view.PageJump.Hidden {
				value.Hidden[key] = text
			}
		}
		view.PageJump = &value
	}
	for _, fragment := range []**BookListFragment{&view.TopAd, &view.BottomAd, &view.FooterNote, &view.DownNavigation} {
		*fragment = cloneBookViewFragment(*fragment)
	}
	if view.CustomLayout != nil {
		value := *view.CustomLayout
		view.CustomLayout = &value
	}
	return view
}

func renderBookRepliesDefinition(fragment *BookListFragment, page PageContext) (string, error) {
	if strings.TrimSpace(fragment.Template) == "" || len(fragment.Template) > maxLayoutSource || !utf8.ValidString(fragment.Template) || strings.Contains(strings.ToLower(fragment.Template), ".aspx") || strings.Contains(fragment.Template, "<%") {
		return "", errors.New("book replies fragment is not a migrated Go definition")
	}
	values := make(map[string]string, len(fragment.Values))
	for key, value := range fragment.Values {
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			return "", errors.New("book replies fragment data is not UTF-8")
		}
		values[key] = value
	}
	t, err := template.New("book-replies-fragment").Parse(fragment.Template)
	if err != nil {
		return "", err
	}
	var body layoutBuffer
	if err := t.Execute(&body, struct {
		Context PageContext
		Values  map[string]string
	}{page, values}); err != nil {
		return "", err
	}
	return body.String(), nil
}

func renderBookRepliesFragment(fragment *BookListFragment, view BookRepliesView, down bool) (template.HTML, error) {
	if fragment == nil {
		return "", nil
	}
	page := view.PageContext
	if down {
		var err error
		page, err = bookViewPublicContext(page)
		if err != nil {
			return "", err
		}
	}
	source, err := renderBookRepliesDefinition(fragment, page)
	if err != nil {
		return "", err
	}
	if len(source) > maxBookViewContentSource || !bookViewContentText(source) {
		return "", ErrBookViewContent
	}
	// Inspect raw executed tokens before any HTML tree repair. Only fully
	// validated typed hrefs are substituted for the shared strict validator.
	typed := make(map[string]string)
	var scratch strings.Builder
	consumed := 0
	z := html.NewTokenizer(strings.NewReader(source))
	z.SetMaxBuf(maxBookViewContentSource)
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		consumed += len(z.Raw())
		token := z.Token()
		if kind == html.EndTagToken && len(token.Attr) != 0 {
			return "", ErrBookViewContent
		}
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			for i, attr := range token.Attr {
				if strings.HasPrefix(attr.Key, "data-replies-") || strings.HasPrefix(attr.Key, "data-view-") || attr.Key == "data-book-state" || attr.Key == "id" && bookRepliesOriginalReservedID(attr.Val) {
					return "", errors.New("book replies fragment overrides a protected slot")
				}
				if (attr.Key == "href" || attr.Key == "action" || attr.Key == "src") && down && bookViewURLHasSID(attr.Val) {
					return "", errors.New("book replies down navigation carries SID")
				}
				if attr.Key != "href" || token.Data != "a" {
					continue
				}
				validReturn := bookRepliesReturnMatchesView(attr.Val, view)
				validRead := bookRepliesReadMatchesView(attr.Val, view)
				if target, err := url.Parse(attr.Val); err == nil && (target.Path == BookViewPath || target.Path == BookListPath || target.Path == BookRepliesPath) && !validReturn && !validRead {
					return "", errors.New("book replies fragment navigation changes its original query")
				}
				if validReturn || validRead {
					key := "/bbs/book_re.html?typed-fragment-slot=" + strconv.Itoa(len(typed))
					typed[key] = attr.Val
					token.Attr[i].Val = key
				}
			}
		}
		scratch.WriteString(token.String())
	}
	if z.Err() != io.EOF || consumed != len(source) {
		return "", ErrBookViewContent
	}
	safe, err := RenderBookViewContent(&BookViewContent{HTML: scratch.String()})
	if err != nil {
		return "", err
	}
	if len(typed) == 0 && !down {
		if err := validateBookRepliesContextMarkup(safe, view); err != nil {
			return "", err
		}
		return safe, nil
	}
	clean, err := html.ParseFragment(strings.NewReader(string(safe)), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	returns := 0
	var restore func(*html.Node)
	restore = func(n *html.Node) {
		for i, attr := range n.Attr {
			if attr.Key == "href" && n.Data == "a" {
				if original, ok := typed[attr.Val]; ok {
					if down && bookRepliesReturnMatchesView(original, view) && strings.TrimSpace(bookRepliesNodeText(n)) != "" {
						returns++
					}
					n.Attr[i].Val = original
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			restore(child)
		}
	}
	var output strings.Builder
	for _, node := range clean {
		restore(node)
		if err := html.Render(&output, node); err != nil {
			return "", err
		}
	}
	if down && returns == 0 {
		return "", errors.New("book replies down fragment omits a same-site topic/query return")
	}
	value := template.HTML(output.String())
	if err := validateBookRepliesContextMarkup(value, view); err != nil {
		return "", err
	}
	return value, nil
}

func bookRepliesNodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var value strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		value.WriteString(bookRepliesNodeText(child))
	}
	return value.String()
}

func renderBookRepliesContent(content *BookViewContent) (template.HTML, error) {
	value, err := RenderBookViewContent(content)
	if err != nil {
		return "", err
	}
	z := html.NewTokenizer(strings.NewReader(string(value)))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		for _, attr := range z.Token().Attr {
			if attr.Key == "id" && bookRepliesOriginalReservedID(attr.Val) {
				return "", errors.New("book replies content overrides a protected control")
			}
		}
	}
	if z.Err() != io.EOF {
		return "", z.Err()
	}
	return value, nil
}

func ValidateBookRepliesView(view BookRepliesView) error { return RenderBookReplies(io.Discard, view) }

func RenderBookReplies(w io.Writer, source BookRepliesView) error {
	view := CloneBookRepliesView(source)
	if !bookRepliesNumber(view.SiteID, false) {
		return errors.New("book replies site identity is invalid")
	}
	if err := bookViewText(view.SiteName, view.ClassID, view.SID, view.Lang); err != nil {
		return err
	}
	if err := ValidatePageContextNavigation(view.PageContext); err != nil {
		return err
	}
	custom := view.CustomLayout
	if err := validateBookRepliesPresentation(view); err != nil {
		return err
	}
	if view.Success != nil {
		if err := validateBookRepliesSuccess(view); err != nil {
			return err
		}
		if view.ListPresentation == BookRepliesListShown {
			if err := validateBookRepliesReady(view); err != nil {
				return err
			}
		} else {
			view = bookRepliesTerminalView(view)
		}
	} else if view.PasswordPrompt != nil {
		if err := validateBookRepliesPasswordPrompt(view); err != nil {
			return err
		}
		view = bookRepliesTerminalView(view)
	} else if view.Outcome == BookViewReady {
		if view.ListPresentation == BookRepliesListHidden {
			view = bookRepliesTerminalView(view)
		} else {
			if err := validateBookRepliesReady(view); err != nil {
				return err
			}
		}
	} else {
		switch view.Outcome {
		case BookViewDenied, BookViewLocked, BookViewPending, BookViewNotFound:
		default:
			return errors.New("unknown book replies outcome")
		}
		if err := bookViewRequired(view.Message); err != nil {
			return err
		}
		if err := validateBookRepliesReturns(view, false); err != nil {
			return err
		}
		page, err := bookViewPublicContext(view.PageContext)
		if err != nil {
			return err
		}
		page.ClassID = ""
		view = BookRepliesView{PageContext: page, Outcome: view.Outcome, Message: view.Message, OriginalQueryURL: view.OriginalQueryURL, ReturnLinks: view.ReturnLinks}
		custom = nil
	}
	view.CustomLayout = nil
	page := ClonePageContext(view.PageContext)
	page.Stylesheets = append(page.Stylesheets, BookRepliesStylesheetPath+"?v="+BookRepliesStylesheetVersion)
	labels := bookRepliesLabelsFor(view.Lang)
	title := labels["Title"]
	if view.Outcome == BookViewReady {
		title = view.PostTitle
	}
	layout, err := newPageLayout(page, title)
	if err != nil {
		return err
	}
	data := bookRepliesTemplateData{BookRepliesView: view, Layout: layout, Ready: view.Outcome == BookViewReady, Labels: labels}
	data.ShowList = data.Ready && view.ListPresentation != BookRepliesListHidden
	data.OrdinarySuccess = view.Success != nil && view.Success.Kind == BookRepliesSubmitted
	data.ActionReward = view.Success != nil && view.Success.Kind == BookRepliesActionReward
	data.Standalone = data.ActionReward || view.PasswordPrompt != nil
	data.PasswordLabels = memberPasswordLabelsFor(view.Lang)
	if view.Success != nil {
		data.SuccessDisplay = bookRepliesOriginalSuccessText(view.Success.Message, view.Lang)
	}
	if data.Ready {
		for index, row := range view.Rows {
			content, err := renderBookRepliesContextContent(row.Content, view)
			if err != nil {
				return err
			}
			rowClass := "line4"
			if index%2 != 0 {
				rowClass = "line5"
			}
			floor := row.Floor
			if !row.Pinned {
				floor = bookViewOriginalReplyFloor(row.Floor, view.Lang)
			}
			data.RowDisplays = append(data.RowDisplays, bookRepliesRowDisplay{
				BookRepliesRow: row, ContentHTML: content, OriginalAuthor: bookViewOriginalAuthorDisplay(&row.Author),
				IconDisplays: bookRepliesOriginalIcons(row.Author.Icons), DisplayDate: bookViewOriginalReplyDate(row.Date),
				DisplayFloor: floor, RowClass: rowClass,
			})
		}
		for i, fragment := range []*BookListFragment{view.TopAd, view.BottomAd, view.FooterNote, view.DownNavigation} {
			value, err := renderBookRepliesFragment(fragment, view, i == 3)
			if err != nil {
				return fmt.Errorf("book replies display fragment %d: %w", i, err)
			}
			*[]*template.HTML{&data.TopHTML, &data.BottomHTML, &data.FooterHTML, &data.DownHTML}[i] = value
		}
	}
	return renderNativeLayout(w, bookRepliesTemplate, "book_replies.html", custom, nativeLayoutData{Layout: layout, Page: data})
}
