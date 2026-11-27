package frontend

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	HomepagePath              = "/wapindex.html"
	HomepageStylesheetPath    = "/Template/unified/kelin-homepage.css"
	HomepageStylesheetVersion = "20261124-home-v12-original-search-metrics"
	HomepageTabsScriptPath    = "/Template/unified/kelin-homepage-tabs.js"
	HomepageTabsScriptVersion = "20261116-tabs-v1"
)

//go:embed assets/homepage.css assets/homepage-tabs.js
var homepageAssets embed.FS

var homepageTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/homepage.html"))

type HomepageOutcome string

const (
	HomepageReady            HomepageOutcome = "READY"
	HomepageDenied           HomepageOutcome = "DENIED"
	HomepagePasswordRequired HomepageOutcome = "PASSWORD_REQUIRED"
	HomepagePasswordRejected HomepageOutcome = "PASSWORD_REJECTED"
)

// A migrated Go content definition consumes actual formatted values and ordered
// query results. It is not an old rendered Page or a built-in sample homepage.
type HomepageContent struct {
	Template string
	Values   map[string]string
	Lists    map[string][]HomepageItem
}

type HomepageItem struct {
	Key, Label, Detail, URL, ExternalURL, PendingReason, ImageURL, ImageAlt string
}

type HomepageView struct {
	PageContext
	Outcome        HomepageOutcome
	Title, Message string
	Content        *HomepageContent
	Prompt         *MemberPasswordPrompt
	CustomLayout   *NativePageLayout
	// Supplied only by the producer's selected original content/footer structure.
	PartnerInContent bool
}

type HomepageResult struct {
	Status      int
	View        HomepageView
	SetCookies  []string
	RedirectURL string
	// A configured outbound path is distinct from an internal page.
	ExternalRedirectURL string
	// Nil means a page, while "null" and "[]" retain distinct query results.
	JSON json.RawMessage
}

type HomepagePageService interface {
	LoadHomepagePage(context.Context, *http.Request) (HomepageResult, error)
}

type HomepageFrontend struct{ service HomepagePageService }

func NewHomepageFrontend(service HomepagePageService) (*HomepageFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native homepage service is required")
	}
	return &HomepageFrontend{service: service}, nil
}

func (f *HomepageFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, HomepagePath, f.homepage}, {http.MethodPost, HomepagePath, f.homepage},
		{http.MethodGet, "/", f.homepage}, {http.MethodPost, "/", f.homepage},
		{http.MethodGet, HomepageStylesheetPath, homepageStylesheet},
		{http.MethodGet, HomepageTabsScriptPath, homepageTabsScript},
	}
}

func (f *HomepageFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native homepage service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func homepageStylesheet(c *gin.Context) {
	data, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func homepageTabsScript(c *gin.Context) {
	data, err := homepageAssets.ReadFile("assets/homepage-tabs.js")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/javascript; charset=utf-8", data)
}

func (f *HomepageFrontend) homepage(c *gin.Context) {
	result, err := f.service.LoadHomepagePage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.ExternalRedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if result.JSON != nil || !reflect.DeepEqual(result.View, HomepageView{}) {
			unavailable(c, errors.New("homepage redirect must not carry page or JSON data"))
			return
		}
		if result.ExternalRedirectURL != "" {
			if result.RedirectURL != "" {
				unavailable(c, errors.New("ambiguous homepage redirect"))
				return
			}
			respondHomepageExternalRedirect(c, result.Status, result.SetCookies, result.ExternalRedirectURL)
		} else {
			respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		}
		return
	}
	if result.JSON != nil {
		if result.Status != http.StatusOK || !reflect.DeepEqual(result.View, HomepageView{}) || ValidateHomepageJSON(result.JSON) != nil {
			unavailable(c, errors.New("invalid native homepage JSON result"))
			return
		}
		data := append(json.RawMessage(nil), result.JSON...)
		// The original output=json endpoint uses text/html and no page chrome.
		respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { _, err := w.Write(data); return err })
		return
	}
	denied := result.View.Outcome == HomepageDenied
	if denied && result.Status != http.StatusUnauthorized && result.Status != http.StatusForbidden || !denied && result.Status != http.StatusOK {
		unavailable(c, errors.New("inconsistent native homepage status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderHomepage(w, result.View) })
}

func ValidateHomepageJSON(data json.RawMessage) error {
	trimmed := strings.TrimSpace(string(data))
	if !json.Valid(data) || (trimmed != "null" && !strings.HasPrefix(trimmed, "[")) {
		return errors.New("native homepage JSON must be the actual class-list array or null")
	}
	return nil
}

func CloneHomepageContent(content *HomepageContent) *HomepageContent {
	if content == nil {
		return nil
	}
	copy := &HomepageContent{Template: content.Template, Values: make(map[string]string, len(content.Values)), Lists: make(map[string][]HomepageItem, len(content.Lists))}
	for key, value := range content.Values {
		copy.Values[key] = value
	}
	for key, items := range content.Lists {
		copy.Lists[key] = append([]HomepageItem(nil), items...)
	}
	return copy
}

type homepageTemplateData struct {
	HomepageView
	Layout          pageLayout
	ContentHTML     template.HTML
	TabsScriptURL   string
	Ready, Password bool
	PasswordLabels  memberPasswordLabels
}

func ValidateHomepageView(view HomepageView) error { return RenderHomepage(io.Discard, view) }

func RenderHomepage(w io.Writer, view HomepageView) error {
	if view.PartnerInContent && (view.Outcome != HomepageReady || view.Footer == nil ||
		strings.TrimSpace(view.Footer.PartnerTitle) == "" || len(view.Footer.Partners)+len(view.Footer.PartnerTools) == 0) {
		return errors.New("native homepage partner placement lacks ready content or real partner parts")
	}
	for _, value := range []string{view.SiteID, view.ClassID, view.SID, view.SiteName, view.Lang, view.Title, view.Message} {
		if !utf8.ValidString(value) {
			return errors.New("native homepage context is not UTF-8")
		}
	}
	custom := view.CustomLayout
	view.CustomLayout = nil
	view.PageContext = ClonePageContext(view.PageContext)
	view.Prompt = cloneMemberPasswordPrompt(view.Prompt)
	password := view.Outcome == HomepagePasswordRequired || view.Outcome == HomepagePasswordRejected
	switch {
	case view.Outcome == HomepageReady:
		if strings.TrimSpace(view.Title) == "" || view.ClassID == "" || view.Content == nil || view.Prompt != nil || view.Message != "" {
			return errors.New("native homepage ready display is incomplete")
		}
		view.Content = CloneHomepageContent(view.Content)
	case view.Outcome == HomepageDenied:
		if strings.TrimSpace(view.Message) == "" || view.Prompt != nil {
			return errors.New("native homepage denial is incomplete")
		}
		page, err := nativeDeniedPageContext(view.PageContext)
		if err != nil {
			return err
		}
		view = HomepageView{PageContext: page, Outcome: HomepageDenied, Message: view.Message}
	case password:
		if err := validateMemberPasswordPrompt(view.Prompt, view.PageContext, HomepagePath); err != nil {
			return err
		}
		view.Content, view.Title = nil, ""
	default:
		return errors.New("native homepage outcome is missing")
	}
	view.Stylesheets = append(view.Stylesheets, HomepageStylesheetPath+"?v="+HomepageStylesheetVersion)
	labels, _ := labelsFor(view.Lang)
	title := view.Title
	if title == "" {
		title = labels.Home
	}
	if password {
		title = memberPasswordLabelsFor(view.Lang).Title
	}
	layout, err := newPageLayout(view.PageContext, title)
	if err != nil {
		return err
	}
	layout.PartnerInContent = view.PartnerInContent
	data := homepageTemplateData{HomepageView: view, Layout: layout, Ready: view.Outcome == HomepageReady, Password: password, PasswordLabels: memberPasswordLabelsFor(view.Lang)}
	if data.Ready {
		data.TabsScriptURL = HomepageTabsScriptPath + "?v=" + HomepageTabsScriptVersion
		data.ContentHTML, err = renderHomepageContent(view.Content, view.PageContext)
		if err != nil {
			return err
		}
		if view.PartnerInContent && homepageContentHasPartnerSection(data.ContentHTML) {
			return errors.New("native homepage content duplicates protected partners")
		}
	}
	return renderNativeLayout(w, homepageTemplate, "homepage.html", custom, nativeLayoutData{Layout: layout, Page: data})
}
