package frontend

import (
	"embed"
	"errors"
	"html/template"
)

const (
	StylesheetPath    = "/Template/unified/kelin-frontend.css"
	CompactStylesheet = "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3"
	StylesheetVersion = "20261118-native-v16-icon-padding"
)

//go:embed templates/*.html assets/frontend.css assets/login-logo.gif assets/login-background.jpg
var files embed.FS

var loginTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/login.html"))

type PageContext struct {
	SiteID, ClassID, SID, SiteName, Lang string
	Stylesheets                          []string
	InlineCSS                            []string
	Navigation                           *NativeAccountNavigation
	Header                               *NativeHeaderPresentation
	Breadcrumbs                          []NativeBreadcrumbItem
	Footer                               *NativeFooterPresentation
}

type layoutLabels struct{ Home, Register, Search, Login, MyFile, Logout string }

type pageLayout struct {
	SiteName, Title, HTMLLang         string
	SiteID                            string
	HomeURL, RegisterURL, SearchURL   string
	FrontendCSS, CompactCSS           string
	Stylesheets                       []string
	InlineCSS                         []template.CSS
	Labels                            layoutLabels
	HasAccountNavigation, Member      bool
	LoginURL, MyFileURL, LogoutURL    string
	RegistrationPendingReason         string
	Header                            *NativeHeaderPresentation
	MenuLabel                         string
	Breadcrumbs                       []NativeBreadcrumbItem
	Footer                            *NativeFooterPresentation
	PartnerInContent                  bool
	BreadcrumbLabel                   string
	HeaderSiteID, HeaderClassID       string
	HeaderScriptURL, HeaderCloseLabel string
	HeaderSearchForm                  *nativeHeaderSearchForm
}

func newPageLayout(page PageContext, title string) (pageLayout, error) {
	page = ClonePageContext(page)
	if page.SiteID == "" {
		return pageLayout{}, errors.New("native page site context is missing")
	}
	for _, stylesheet := range page.Stylesheets {
		if !stylesheetURL(stylesheet) {
			return pageLayout{}, errors.New("native page stylesheet must be a local CSS asset")
		}
	}
	inlineCSS := make([]template.CSS, 0, len(page.InlineCSS))
	size := 0
	for _, css := range page.InlineCSS {
		size += len(css)
		if size > maxLayoutSource {
			return pageLayout{}, errors.New("native inline styles exceed display limit")
		}
		if err := ValidateNativeInlineCSS(css); err != nil {
			return pageLayout{}, err
		}
		inlineCSS = append(inlineCSS, template.CSS(css))
	}
	if err := ValidatePageContextNavigation(page); err != nil {
		return pageLayout{}, err
	}
	if err := validatePageHeader(page); err != nil {
		return pageLayout{}, err
	}
	if err := ValidateNativeBreadcrumbs(page.Breadcrumbs, page.SiteID); err != nil {
		return pageLayout{}, err
	}
	if err := ValidateNativeFooterPresentation(page.Footer, page.SiteID); err != nil {
		return pageLayout{}, err
	}
	labels, language := labelsFor(page.Lang)
	layout := pageLayout{
		SiteName: page.SiteName, Title: title, HTMLLang: language,
		HomeURL:     pageURL("/wapindex.html", page, false),
		RegisterURL: pageURL("/wapreg.html", page, true),
		SearchURL:   pageURL(SearchPath, page, true),
		FrontendCSS: StylesheetPath + "?v=" + StylesheetVersion, CompactCSS: CompactStylesheet,
		Stylesheets: append([]string(nil), page.Stylesheets...), InlineCSS: inlineCSS,
		Header: page.Header, MenuLabel: headerMenuLabel(page.Lang),
		Breadcrumbs: page.Breadcrumbs, Footer: page.Footer, BreadcrumbLabel: labels.Home,
		SiteID:       page.SiteID,
		HeaderSiteID: page.SiteID, HeaderClassID: page.ClassID,
		HeaderCloseLabel: headerCloseLabel(page.Lang), HeaderSearchForm: newNativeHeaderSearchForm(page),
		Labels: layoutLabels{Home: labels.Home, Register: labels.Register, Search: labels.Search,
			Login: labels.Login, MyFile: myFileLabelsFor(page.Lang).PageTitle, Logout: logoutLabelsFor(page.Lang).Title},
	}
	if nav := page.Navigation; nav != nil {
		// Account URLs and membership still come only from confirmed Navigation.
		layout.HasAccountNavigation, layout.Member = true, nav.State == NativeAccountMember
		layout.LoginURL, layout.MyFileURL, layout.LogoutURL = nav.LoginURL, nav.MyFileURL, nav.LogoutURL
		layout.RegisterURL, layout.RegistrationPendingReason = nav.RegistrationURL, nav.RegistrationPendingReason
	}
	if page.Header != nil {
		layout.HeaderScriptURL = HeaderInteractionScriptPath + "?v=" + HeaderInteractionScriptVersion
	}
	return layout, nil
}
