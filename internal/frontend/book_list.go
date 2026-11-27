package frontend

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	BookListStylesheetPath    = "/Template/unified/kelin-book-list.css"
	BookListStylesheetVersion = "20261116-list-v3-original-rows"
)

//go:embed assets/book-list.css
var bookListAssets embed.FS

var bookListTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/book_list.html"))

type BookListOutcome string

const (
	BookListReady  BookListOutcome = "READY"
	BookListDenied BookListOutcome = "DENIED"
)

type BookListState string

const (
	BookListRecords BookListState = "RECORDS"
	BookListEmpty   BookListState = "EMPTY"
)

type BookListLink struct{ Key, Label, URL, PendingReason string }

type BookListTag string

const (
	BookTagPinned     BookListTag = "PINNED"
	BookTagGlobal     BookListTag = "GLOBAL_PINNED"
	BookTagHot        BookListTag = "HOT"
	BookTagTopic      BookListTag = "TOPIC"
	BookTagGood       BookListTag = "GOOD"
	BookTagLocked     BookListTag = "LOCKED"
	BookTagEnded      BookListTag = "ENDED"
	BookTagBounty     BookListTag = "BOUNTY"
	BookTagVote       BookListTag = "VOTE"
	BookTagAttachment BookListTag = "ATTACHMENT"
	BookTagSunk       BookListTag = "SUNK"
	BookTagGift       BookListTag = "GIFT"
	BookTagLottery    BookListTag = "LOTTERY"
)

// Display values and tag selection come from the real query and site policy.
type BookListPost struct {
	ID, Sequence, Date, Views, TitleColor, AuthorColor string
	AuthorPlain                                        bool
	Title, Author, Replies                             BookListLink
	Tags                                               []BookListTag
}

// Template is a migrated Go display fragment, not old rendered Page markup.
type BookListFragment struct {
	Template string
	Values   map[string]string
}

type BookListView struct {
	PageContext
	Outcome                                   BookListOutcome
	Message, ClassName, Action, TopicID       string
	State                                     BookListState
	Pinned, Posts                             []BookListPost
	EmptyMessage, PageSummary, LogoURL        string
	TopToolbar, BottomToolbar, AdminLinks     []BookListLink
	PageLinks, ModeLinks, ReturnLinks         []BookListLink
	Introduction, TopAd, BottomAd, FooterNote *BookListFragment
	DownNavigation                            *BookListFragment
	PageJump                                  *BookListFragment
	CustomLayout                              *NativePageLayout
}

type BookListResult struct {
	Status      int
	View        BookListView
	SetCookies  []string
	RedirectURL string
}

type BookListPageService interface {
	LoadBookListPage(context.Context, *http.Request) (BookListResult, error)
}

type BookListFrontend struct{ service BookListPageService }

func NewBookListFrontend(service BookListPageService) (*BookListFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native book list page service is required")
	}
	return &BookListFrontend{service: service}, nil
}

func (f *BookListFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native book list page service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *BookListFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, BookListPath, f.list}, {http.MethodGet, BookListStylesheetPath, bookListStylesheet}}
}

func bookListStylesheet(c *gin.Context) {
	data, err := bookListAssets.ReadFile("assets/book-list.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func (f *BookListFrontend) list(c *gin.Context) {
	result, err := f.service.LoadBookListPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, BookListView{}) {
			unavailable(c, errors.New("native book list redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Outcome == BookListReady && result.Status != http.StatusOK ||
		result.View.Outcome == BookListDenied && result.Status != http.StatusUnauthorized && result.Status != http.StatusForbidden {
		unavailable(c, errors.New("inconsistent native book list page status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderBookList(w, result.View) })
}

func validateBookListLink(link BookListLink) error {
	for _, value := range []string{link.Key, link.Label, link.URL, link.PendingReason} {
		if !utf8.ValidString(value) {
			return errors.New("book list link is not UTF-8")
		}
	}
	if link.Key == "" || strings.TrimSpace(link.Label) == "" {
		return errors.New("book list link identity is missing")
	}
	if link.URL == "" {
		if strings.TrimSpace(link.PendingReason) == "" {
			return errors.New("book list link requires a native target or explicit pending reason")
		}
		return nil
	}
	if link.PendingReason != "" {
		return errors.New("pending book list link must not be active")
	}
	_, err := NativePageURL(link.URL)
	return err
}

func validateBookListLinks(links []BookListLink, keys []string) error {
	if keys != nil && len(keys) != len(links) {
		return errors.New("book list navigation group is incomplete")
	}
	seen := map[string]bool{}
	for i, link := range links {
		if seen[link.Key] || keys != nil && link.Key != keys[i] {
			return errors.New("book list navigation keys/order are invalid")
		}
		seen[link.Key] = true
		if err := validateBookListLink(link); err != nil {
			return err
		}
	}
	return nil
}

func bookListColor(value string) bool {
	if value == "" {
		return true
	}
	if len(value) != 3 && len(value) != 6 {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

func validateBookListPost(post BookListPost, pinned bool) error {
	for _, value := range []string{post.ID, post.Date, post.Views} {
		if strings.TrimSpace(value) == "" || !utf8.ValidString(value) {
			return errors.New("book list record display field is missing or invalid")
		}
	}
	if !utf8.ValidString(post.Sequence) || !bookListColor(post.TitleColor) || !bookListColor(post.AuthorColor) {
		return errors.New("invalid book list record formatting")
	}
	for _, link := range []BookListLink{post.Title, post.Replies} {
		if err := validateBookListLink(link); err != nil {
			return err
		}
	}
	if post.AuthorPlain {
		if post.Author.URL != "" || post.Author.PendingReason != "" || post.Author.Key == "" || strings.TrimSpace(post.Author.Label) == "" || !utf8.ValidString(post.Author.Label) {
			return errors.New("invalid plain book list author")
		}
	} else if err := validateBookListLink(post.Author); err != nil {
		return err
	}
	seen := map[BookListTag]bool{}
	for _, tag := range post.Tags {
		if _, ok := bookListTagLabels[tag]; !ok || seen[tag] {
			return errors.New("invalid or duplicate book list tag")
		}
		seen[tag] = true
	}
	if seen[BookTagPinned] && seen[BookTagGlobal] || seen[BookTagLocked] && seen[BookTagEnded] || seen[BookTagAttachment] && seen[BookTagSunk] {
		return errors.New("mutually exclusive book list tags")
	}
	if !pinned && (seen[BookTagPinned] || seen[BookTagGlobal]) {
		return errors.New("ordinary book list records must not add pin tags")
	}
	return nil
}

func validateBookListFields(view BookListView) error {
	for _, value := range []string{view.SiteID, view.ClassID, view.SID, view.SiteName, view.Lang, view.Message, view.ClassName, view.Action, view.TopicID, view.EmptyMessage, view.PageSummary} {
		if !utf8.ValidString(value) {
			return errors.New("book list display is not UTF-8")
		}
	}
	if view.Outcome == BookListDenied {
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("book list denial message is missing")
		}
		return nil
	}
	if view.Outcome != BookListReady || strings.TrimSpace(view.ClassID) == "" || strings.TrimSpace(view.ClassName) == "" || strings.TrimSpace(view.PageSummary) == "" {
		return errors.New("book list ready context is incomplete")
	}
	if view.State == BookListRecords {
		if len(view.Posts) == 0 || view.EmptyMessage != "" {
			return errors.New("book list records state is inconsistent")
		}
	} else if view.State == BookListEmpty {
		if len(view.Posts) != 0 || strings.TrimSpace(view.EmptyMessage) == "" {
			return errors.New("book list empty state is not explicitly confirmed")
		}
	} else {
		return errors.New("book list query state is missing")
	}
	for i, posts := range [][]BookListPost{view.Pinned, view.Posts} {
		for _, post := range posts {
			if err := validateBookListPost(post, i == 0); err != nil {
				return err
			}
		}
	}
	ordinary := (view.Action == "" || view.Action == "class") && view.TopicID == ""
	if ordinary {
		if err := validateBookListLinks(view.TopToolbar, []string{"post", "moderation", "good", "topic", "rank"}); err != nil {
			return err
		}
		if err := validateBookListLinks(view.BottomToolbar, []string{"search", "today", "log", "online", "prison"}); err != nil {
			return err
		}
	} else if len(view.TopToolbar)+len(view.BottomToolbar) != 0 {
		return errors.New("filtered book list must not carry ordinary toolbars")
	}
	modeKeys := []string{}
	if view.Action == "search" {
		modeKeys = []string{"return-search"}
	} else if view.Action == "good" && view.ClassID != "0" {
		modeKeys = []string{"all-good"}
	}
	if err := validateBookListLinks(view.ModeLinks, modeKeys); err != nil {
		return err
	}
	for _, links := range [][]BookListLink{view.PageLinks, view.AdminLinks} {
		if err := validateBookListLinks(links, nil); err != nil {
			return err
		}
	}
	if view.DownNavigation == nil {
		if err := validateBookListLinks(view.ReturnLinks, []string{"parent", "home"}); err != nil {
			return err
		}
	} else if len(view.ReturnLinks) != 0 {
		return errors.New("custom down navigation must not duplicate default returns")
	}
	for _, links := range [][]BookListLink{view.ModeLinks, view.ReturnLinks} {
		for _, link := range links {
			if link.URL == "" {
				continue
			}
			u, err := url.Parse(link.URL)
			if err != nil || u.Query().Has("sid") {
				return errors.New("book list return links must not carry SID")
			}
		}
	}
	if view.LogoURL != "" && !myFileImageURL(view.LogoURL) {
		return errors.New("invalid book list logo asset")
	}
	return nil
}

func renderBookListFragment(fragment *BookListFragment, page PageContext) (template.HTML, error) {
	if fragment == nil {
		return "", nil
	}
	if strings.TrimSpace(fragment.Template) == "" || len(fragment.Template) > maxLayoutSource || !utf8.ValidString(fragment.Template) || strings.Contains(strings.ToLower(fragment.Template), ".aspx") || strings.Contains(fragment.Template, "<%") {
		return "", errors.New("book list fragment is not a migrated Go definition")
	}
	values := make(map[string]string, len(fragment.Values))
	for key, value := range fragment.Values {
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			return "", errors.New("book list fragment data is not UTF-8")
		}
		values[key] = value
	}
	t, err := template.New("book-list-fragment").Parse(fragment.Template)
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
	z := html.NewTokenizer(strings.NewReader(body.String()))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		token := z.Token()
		if (kind == html.StartTagToken || kind == html.EndTagToken || kind == html.SelfClosingTagToken) && (token.Data == "html" || token.Data == "head" || token.Data == "body" || token.Data == "base" || token.Data == "meta" || token.Data == "title") {
			return "", errors.New("book list fragment must not override document metadata")
		}
	}
	if z.Err() != io.EOF {
		return "", z.Err()
	}
	nodes, err := html.ParseFragment(strings.NewReader(body.String()), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	var visit func(*html.Node) error
	visit = func(n *html.Node) error {
		if nodeAttr(n, "data-native-slot") != "" || nodeAttr(n, "id") == "main" || strings.HasPrefix(nodeAttr(n, "id"), "book-list-") {
			return errors.New("book list fragment overrides a protected display slot")
		}
		if err := validateLayoutURLs(n); err != nil {
			return err
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	var normalized strings.Builder
	for _, node := range nodes {
		if err := visit(node); err != nil {
			return "", err
		}
		if err := html.Render(&normalized, node); err != nil {
			return "", err
		}
	}
	return template.HTML(normalized.String()), nil
}

var bookListTagLabels = map[BookListTag][3]string{
	BookTagPinned: {"\u7f6e\u9876", "\u7f6e\u9802", "Pinned"}, BookTagGlobal: {"\u5168\u9876", "\u5168\u9802", "Global pin"},
	BookTagHot: {"\u70ed\u95e8", "\u71b1\u9580", "Hot"}, BookTagTopic: {"\u4e13\u9898", "\u5c08\u984c", "Topic"},
	BookTagGood: {"\u7cbe\u534e", "\u7cbe\u83ef", "Featured"}, BookTagLocked: {"\u9501\u5b9a", "\u9396\u5b9a", "Locked"},
	BookTagEnded: {"\u7ed3\u675f", "\u7d50\u675f", "Ended"}, BookTagBounty: {"\u60ac\u8d4f", "\u61f8\u8cde", "Bounty"},
	BookTagVote: {"\u6295\u7968", "\u6295\u7968", "Poll"}, BookTagAttachment: {"\u9644\u4ef6", "\u9644\u4ef6", "Attachment"},
	BookTagSunk: {"\u6c89\u5e16", "\u6c89\u5e16", "Sunk"}, BookTagGift: {"\u9001\u793c", "\u9001\u79ae", "Gift"},
	BookTagLottery: {"\u4e2d\u5f69", "\u4e2d\u5f69", "Lottery win"},
}

// Original CSS hooks only; business tag selection stays with the producer.
var bookListTagClasses = map[BookListTag]string{
	BookTagPinned: "zhiding", BookTagGlobal: "quanding",
	BookTagHot: "hot", BookTagTopic: "zhuanti",
	BookTagGood: "jinghua", BookTagLocked: "suoding",
	BookTagEnded: "jieshu", BookTagBounty: "xuanshang",
	BookTagVote: "toupiao", BookTagAttachment: "fujian",
	BookTagSunk: "chentie", BookTagGift: "hot", BookTagLottery: "hot",
}

type bookListTagDisplay struct {
	Key          BookListTag
	Label, Class string
}
type bookListPostDisplay struct {
	BookListPost
	Labels                             []bookListTagDisplay
	RepliesLabel, ViewsLabel, RowClass string
}

type bookListTemplateData struct {
	BookListView
	Layout                                               pageLayout
	Ready                                                bool
	PinnedRows, PostRows                                 []bookListPostDisplay
	IntroHTML, TopHTML, BottomHTML, FooterHTML, DownHTML template.HTML
	PageJumpHTML                                         template.HTML
	RepliesLabel, ViewsLabel                             string
}

func ValidateBookListView(view BookListView) error { return RenderBookList(io.Discard, view) }

func RenderBookList(w io.Writer, view BookListView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if err := validateBookListFields(view); err != nil {
		return err
	}
	custom := view.CustomLayout
	if view.Outcome == BookListDenied {
		page := view.PageContext
		page.SID, page.ClassID = "", ""
		view = BookListView{PageContext: page, Outcome: view.Outcome, Message: view.Message}
	}
	view.CustomLayout = nil
	page := view.PageContext
	page.Stylesheets = append(append([]string(nil), page.Stylesheets...), BookListStylesheetPath+"?v="+BookListStylesheetVersion)
	title := view.ClassName
	if title == "" {
		title = searchLabelsFor(view.Lang).Title
	}
	layout, err := newPageLayout(page, title)
	if err != nil {
		return err
	}
	data := bookListTemplateData{BookListView: view, Layout: layout, Ready: view.Outcome == BookListReady}
	index := 2
	if view.Lang == "0" {
		index = 0
	} else if view.Lang == "1" {
		index = 1
	}
	data.RepliesLabel = [3]string{"\u56de\u590d", "\u56de\u8986", "Replies"}[index]
	data.ViewsLabel = [3]string{"\u9605\u8bfb", "\u95b1\u8b80", "Views"}[index]
	for i, posts := range [][]BookListPost{view.Pinned, view.Posts} {
		for rowIndex, post := range posts {
			row := bookListPostDisplay{BookListPost: post, RepliesLabel: data.RepliesLabel, ViewsLabel: data.ViewsLabel, RowClass: "bbsline1"}
			if rowIndex%2 == 1 {
				row.RowClass = "bbsline2"
			}
			for _, tag := range post.Tags {
				row.Labels = append(row.Labels, bookListTagDisplay{Key: tag, Label: bookListTagLabels[tag][index], Class: bookListTagClasses[tag]})
			}
			if i == 0 {
				data.PinnedRows = append(data.PinnedRows, row)
			} else {
				data.PostRows = append(data.PostRows, row)
			}
		}
	}
	for i, fragment := range []*BookListFragment{view.Introduction, view.TopAd, view.BottomAd, view.FooterNote, view.DownNavigation, view.PageJump} {
		value, err := renderBookListFragment(fragment, view.PageContext)
		if err != nil {
			return fmt.Errorf("book list content fragment %d: %w", i, err)
		}
		*[]*template.HTML{&data.IntroHTML, &data.TopHTML, &data.BottomHTML, &data.FooterHTML, &data.DownHTML, &data.PageJumpHTML}[i] = value
	}
	return renderNativeLayout(w, bookListTemplate, "book_list.html", custom, nativeLayoutData{Layout: layout, Page: data})
}
