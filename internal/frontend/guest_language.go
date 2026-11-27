package frontend

import (
	"context"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

const GuestLanguagePath = "/wapstyle/lang.html"

type GuestLanguageOutcome string

const (
	GuestLanguageReady  GuestLanguageOutcome = "READY"
	GuestLanguageDenied GuestLanguageOutcome = "DENIED"
)

type GuestLanguageChoice struct {
	Code, Label, URL string
}

type GuestLanguageView struct {
	PageContext
	Outcome      GuestLanguageOutcome
	Version      string
	Title        string
	Prompt       string
	Message      string
	Choices      []GuestLanguageChoice
	CustomLayout *NativePageLayout
}

type GuestLanguageResult struct {
	Status     int
	View       GuestLanguageView
	SetCookies []string
}

type GuestLanguagePageService interface {
	LoadGuestLanguagePage(context.Context, *http.Request) (GuestLanguageResult, error)
}

type GuestLanguageFrontend struct{ service GuestLanguagePageService }

func NewGuestLanguageFrontend(service GuestLanguagePageService) (*GuestLanguageFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native guest language page service is required")
	}
	return &GuestLanguageFrontend{service: service}, nil
}

func (f *GuestLanguageFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, GuestLanguagePath, f.page}}
}

func (f *GuestLanguageFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native guest language page service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func validateGuestLanguageChoice(choice GuestLanguageChoice, page GuestLanguageView) error {
	u, err := url.Parse(choice.URL)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || !strings.HasPrefix(u.Path, "/") {
		return errors.New("guest language choice is not a local native URL")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return errors.New("guest language choice changes or duplicates request context")
	}
	var sites, sids []string
	for key, values := range query {
		switch {
		case strings.EqualFold(key, "siteid"):
			sites = append(sites, values...)
		case strings.EqualFold(key, "sid"):
			sids = append(sids, values...)
		}
	}
	if len(sites) > 1 || len(sites) == 1 && sites[0] != page.SiteID || len(sites) == 0 && u.Path != "/" ||
		len(sids) != 1 || sids[0] != guestLanguageSelectedSID(page.SID, choice.Code) {
		return errors.New("guest language choice changes or duplicates request context")
	}
	if _, err := NativePageURL(choice.URL); err != nil {
		return err
	}
	return nil
}

func guestLanguageSelectedSID(sourceSID, language string) string {
	if language != "0" && language != "1" && language != "2" {
		return ""
	}
	parts := strings.Split(sourceSID, "-")
	if len(parts) != 6 {
		return ""
	}
	parts[3] = language
	return strings.Join(parts, "-")
}

func ValidateGuestLanguageView(view GuestLanguageView) error {
	if view.PageContext.SiteID == "" || view.Title == "" || view.Prompt == "" ||
		profileViewText(view.Title, view.Prompt, view.Message, view.Version, view.PageContext.SiteName, view.PageContext.SID) != nil {
		return errors.New("guest language page lacks valid page context")
	}
	switch view.Outcome {
	case GuestLanguageReady:
		if view.Version == "" || view.Message != "" || len(view.Choices) != 3 {
			return errors.New("guest language page lacks its three original choices")
		}
		for i, code := range []string{"0", "1", "2"} {
			choice := view.Choices[i]
			if choice.Code != code || choice.Label == "" || profileViewText(choice.Code, choice.Label) != nil {
				return errors.New("guest language choices are incomplete or reordered")
			}
			if err := validateGuestLanguageChoice(choice, view); err != nil {
				return err
			}
		}
	case GuestLanguageDenied:
		if view.Message == "" || len(view.Choices) != 0 || view.CustomLayout != nil {
			return errors.New("denied guest language page leaks controls or custom layout")
		}
	default:
		return errors.New("guest language page has unknown outcome")
	}
	return nil
}

var guestLanguageTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/guest_language.html"))

type guestLanguageTemplateData struct {
	GuestLanguageView
	Layout pageLayout
}

func RenderGuestLanguage(w io.Writer, view GuestLanguageView) error {
	if w == nil || ValidateGuestLanguageView(view) != nil {
		return errors.New("native guest language page is invalid")
	}
	view.PageContext = ClonePageContext(view.PageContext)
	layout, err := newPageLayout(view.PageContext, view.Title)
	if err != nil {
		return err
	}
	data := guestLanguageTemplateData{GuestLanguageView: view, Layout: layout}
	return renderNativeLayout(w, guestLanguageTemplate, "guest_language.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data})
}

func (f *GuestLanguageFrontend) page(c *gin.Context) {
	result, err := f.service.LoadGuestLanguagePage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.Status != http.StatusOK && result.Status != http.StatusForbidden ||
		(result.View.Outcome == GuestLanguageDenied) != (result.Status == http.StatusForbidden) {
		unavailable(c, errors.New("native guest language status/outcome mismatch"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderGuestLanguage(w, result.View) })
}
