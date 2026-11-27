package frontend

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	SearchPath              = "/bbs/book_search.html"
	BookListPath            = "/bbs/book_list.html"
	SearchStylesheetPath    = "/Template/unified/kelin-search.css"
	SearchStylesheetVersion = "20261116-search-reference-v1"
)

//go:embed assets/search.css
var searchAssets embed.FS

var searchTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/search.html"))

type SearchOutcome string

const (
	SearchForm   SearchOutcome = "FORM"
	SearchDenied SearchOutcome = "DENIED"
)

type SearchView struct {
	PageContext
	Outcome      SearchOutcome
	Message      string
	CustomLayout *NativePageLayout
}

type SearchResult struct {
	Status      int
	View        SearchView
	SetCookies  []string
	RedirectURL string
}

// The backend admits the actual site/class/SID/session and completes its
// required effects. This page only presents the original GET search form.
type SearchPageService interface {
	LoadSearchPage(context.Context, *http.Request) (SearchResult, error)
}

type SearchFrontend struct{ service SearchPageService }

func NewSearchFrontend(service SearchPageService) (*SearchFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native search page service is required")
	}
	return &SearchFrontend{service: service}, nil
}

func (f *SearchFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native search frontend service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *SearchFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, SearchPath, f.search}, {http.MethodGet, SearchStylesheetPath, searchStylesheet}}
}

func searchStylesheet(c *gin.Context) {
	data, err := searchAssets.ReadFile("assets/search.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func (f *SearchFrontend) search(c *gin.Context) {
	result, err := f.service.LoadSearchPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, SearchView{}) {
			unavailable(c, errors.New("native search redirect must not carry a page document"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Outcome == SearchForm && result.Status != http.StatusOK ||
		result.View.Outcome == SearchDenied && result.Status != http.StatusUnauthorized && result.Status != http.StatusForbidden {
		unavailable(c, errors.New("inconsistent native search page status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderSearch(w, result.View)
	})
}

type searchLabels struct {
	Title, Keyword, Type, Submit, Parent string
	PostTitle, Author, MemberID, Days    string
	DocumentTitle, BodyTitle, Home       string
}

func searchLabelsFor(lang string) searchLabels {
	// The latest HTML form has fixed Chinese body text; only showTop is GetLang.
	labels := searchLabels{
		BodyTitle: "\u8bba\u575b\u641c\u7d22", Keyword: "\u8bf7\u8f93\u5165\u5173\u952e\u5b57\uff1a", Type: "\u9009\u62e9\u641c\u7d22\u9879\uff1a", Submit: "\u5feb\u901f\u641c\u7d22",
		Parent: "\u8fd4\u56de\u4e0a\u7ea7", Home: "\u8fd4\u56de\u9996\u9875",
		PostTitle: "\u5e16\u5b50\u6807\u9898", Author: "\u5e16\u5b50\u4f5c\u8005", MemberID: "\u4f1a\u5458ID", Days: "N\u5929\u524d(\u4e0a\u9762\u8f93\u5165\u5929\u6570)",
	}
	switch lang {
	case "0":
		labels.Title, labels.DocumentTitle = "\u8bba\u575b\u641c\u7d22", "\u5e16\u5b50\u641c\u7d22"
	case "1":
		labels.Title, labels.DocumentTitle = "\u8ad6\u58c7\u641c\u5c0b", "\u8cbc\u5b50\u641c\u7d22"
	default:
		labels.Title, labels.DocumentTitle = "Forum search", "Search"
	}
	return labels
}

type searchTemplateData struct {
	SearchView
	Layout                        pageLayout
	Labels                        searchLabels
	SubmitURL, ParentURL, HomeURL string
	ShowForm                      bool
}

func ValidateSearchView(view SearchView) error { return RenderSearch(io.Discard, view) }

func RenderSearch(w io.Writer, view SearchView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	switch view.Outcome {
	case SearchForm:
		if strings.TrimSpace(view.ClassID) == "" {
			return errors.New("native search form class context is missing")
		}
	case SearchDenied:
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("native search denial message is missing")
		}
		view.SID, view.ClassID = "", ""
	default:
		return errors.New("unknown native search outcome")
	}
	for _, value := range []string{view.SiteID, view.ClassID, view.SID, view.SiteName, view.Lang, view.Message} {
		if !utf8.ValidString(value) {
			return errors.New("native search display context is not UTF-8")
		}
	}
	labels := searchLabelsFor(view.Lang)
	page := view.PageContext
	page.Stylesheets = append(append([]string(nil), page.Stylesheets...), SearchStylesheetPath+"?v="+SearchStylesheetVersion)
	layout, err := newPageLayout(page, labels.DocumentTitle)
	if err != nil {
		return err
	}
	// The latest form's return links use site/class only, not the current SID.
	parent := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}
	home := url.Values{"siteid": {view.SiteID}}
	data := searchTemplateData{
		SearchView: view, Layout: layout, Labels: labels,
		SubmitURL: BookListPath, ParentURL: "/wapindex.html?" + parent.Encode(), HomeURL: "/wapindex.html?" + home.Encode(),
		ShowForm: view.Outcome == SearchForm,
	}
	return renderNativeLayout(w, searchTemplate, "search.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data})
}
