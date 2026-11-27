package frontend

import (
	"context"
	"errors"
	"html/template"
	"image/color"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/gifpalette"

	"github.com/gin-gonic/gin"
)

const (
	GuestSkinPath      = "/wapstyle/skin.html"
	GuestSkinColorPath = "/wapstyle/showColor.html"
)

type GuestSkinStyle struct {
	ID, Label, Color, ColorURL, URL string
	RowClass                        string
	Selected                        bool
}

type GuestSkinView struct {
	PageContext
	Outcome                   GuestLanguageOutcome
	Version, SelectedCSS      string
	Title, Prompt             string
	BackLabel, BackURL        string
	WAP2Label                 string
	HTML5Label, WebLabel      string
	TabletLabel, DefaultLabel string
	Message                   string
	WAP2Styles, HTML5Styles   []GuestSkinStyle
	WebStyles                 []GuestSkinStyle
	HTML5Default, WebDefault  GuestSkinStyle
	TabletDefault             GuestSkinStyle
	CustomLayout              *NativePageLayout
}

type GuestSkinResult struct {
	Status     int
	View       GuestSkinView
	SetCookies []string
}

type GuestSkinPageService interface {
	LoadGuestSkinPage(context.Context, *http.Request) (GuestSkinResult, error)
}

type GuestSkinFrontend struct{ service GuestSkinPageService }

func NewGuestSkinFrontend(service GuestSkinPageService) (*GuestSkinFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native guest skin page service is required")
	}
	return &GuestSkinFrontend{service: service}, nil
}

func (f *GuestSkinFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, GuestSkinPath, f.page}, {http.MethodGet, GuestSkinColorPath, guestSkinColor}}
}

func (f *GuestSkinFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native guest skin page service and engine are required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func guestSkinChoiceSID(source, version, css string) (string, error) {
	parts := strings.Split(source, "-")
	if len(parts) != 6 {
		return "", errors.New("guest skin source SID shape is invalid")
	}
	if version == "" || css == "" {
		return "", errors.New("guest skin choice SID is incomplete")
	}
	parts[1], parts[2] = version, css
	return strings.Join(parts, "-"), nil
}

func validateGuestSkinChoice(choice GuestSkinStyle, version, css string, page GuestSkinView) error {
	if choice.ID == "" || choice.Label == "" || choice.ColorURL == "" || choice.URL == "" ||
		profileViewText(choice.ID, choice.Label, choice.Color, choice.ColorURL, choice.URL) != nil {
		return errors.New("guest skin choice is incomplete")
	}
	if _, ok := parseGuestSkinColor(choice.Color); !ok {
		return errors.New("guest skin color is not supported by the original swatch format")
	}
	u, err := url.Parse(choice.URL)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" || u.Path != GuestSkinPath {
		return errors.New("guest skin choice does not target the native skin route")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || !guestSkinSingleQueryValue(query, "siteid", page.SiteID) ||
		!guestSkinSingleQueryValue(query, "classid", page.ClassID) || !guestSkinSingleQueryValue(query, "selCSS", css) {
		return errors.New("guest skin choice changes site, class or selected CSS")
	}
	wantSID, err := guestSkinChoiceSID(page.SID, version, css)
	if err != nil || !guestSkinSingleQueryValue(query, "sid", wantSID) {
		return errors.New("guest skin choice changes non-style display SID fields")
	}
	if len(guestSkinQueryValues(query, "backurl")) != 1 {
		return errors.New("guest skin choice loses original backurl")
	}
	colorURL, err := url.Parse(choice.ColorURL)
	if err != nil || colorURL.IsAbs() || colorURL.Host != "" || colorURL.Path != GuestSkinColorPath {
		return errors.New("guest skin swatch target is invalid")
	}
	colorQuery, queryErr := url.ParseQuery(colorURL.RawQuery)
	if queryErr != nil || !guestSkinSingleQueryValue(colorQuery, "sc", choice.Color) {
		return errors.New("guest skin swatch target is invalid")
	}
	return nil
}

func validateGuestSkinReturnChoice(choice GuestSkinStyle, version, css string, page GuestSkinView) error {
	if choice.ID == "" || choice.Label == "" || choice.URL == "" || profileViewText(choice.ID, choice.Label, choice.URL) != nil {
		return errors.New("guest skin return choice is incomplete")
	}
	u, err := url.Parse(choice.URL)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" || strings.HasPrefix(u.Path, "//") {
		return errors.New("guest skin return target is not local")
	}
	query, err := url.ParseQuery(u.RawQuery)
	siteValues := guestSkinQueryValues(query, "siteid")
	if err != nil || len(siteValues) > 1 || len(siteValues) == 1 && siteValues[0] != page.SiteID {
		return errors.New("guest skin return target changes site")
	}
	wantSID, err := guestSkinChoiceSID(page.SID, version, css)
	if err != nil || !guestSkinSingleQueryValue(query, "sid", wantSID) {
		return errors.New("guest skin return target changes non-style display SID fields")
	}
	if _, err := NativePageURL(choice.URL); err != nil {
		return err
	}
	return nil
}

func guestSkinQueryValues(query url.Values, name string) []string {
	var values []string
	for key, items := range query {
		if strings.EqualFold(key, name) {
			values = append(values, items...)
		}
	}
	return values
}

func guestSkinSingleQueryValue(query url.Values, name, want string) bool {
	values := guestSkinQueryValues(query, name)
	return len(values) == 1 && values[0] == want
}

func ValidateGuestSkinView(view GuestSkinView) error {
	if view.SiteID == "" || view.Title == "" || profileViewText(view.Title, view.Prompt, view.Message, view.SiteName, view.SID, view.SelectedCSS) != nil {
		return errors.New("guest skin page context or labels are incomplete")
	}
	if view.Outcome == GuestLanguageDenied {
		if view.Message == "" || view.BackURL != "" || len(view.WAP2Styles)+len(view.HTML5Styles)+len(view.WebStyles) != 0 {
			return errors.New("denied guest skin page leaks controls")
		}
		return nil
	}
	if view.Outcome != GuestLanguageReady || view.Prompt == "" || view.BackLabel == "" || view.BackURL == "" ||
		view.WAP2Label == "" || view.HTML5Label == "" || view.WebLabel == "" ||
		view.TabletLabel == "" || view.DefaultLabel == "" || view.Version == "" {
		return errors.New("guest skin page context or labels are incomplete")
	}
	parts := strings.Split(view.SID, "-")
	if len(parts) != 6 {
		return errors.New("guest skin page SID is not the admitted native shape")
	}
	if err := validateGuestSkinReturnChoice(GuestSkinStyle{ID: "back", Label: view.BackLabel, URL: view.BackURL}, parts[1], parts[2], view); err != nil {
		return err
	}
	for _, item := range view.WAP2Styles {
		if err := validateGuestSkinChoice(item, "2", item.ID, view); err != nil {
			return err
		}
		if item.RowClass != "line1" && item.RowClass != "line2" {
			return errors.New("guest skin row class is invalid")
		}
	}
	for _, item := range view.HTML5Styles {
		version := "5"
		if view.Version == "1" {
			version = "2"
		}
		if err := validateGuestSkinChoice(item, version, item.ID, view); err != nil {
			return err
		}
		if item.RowClass != "line1" && item.RowClass != "line2" {
			return errors.New("guest skin row class is invalid")
		}
	}
	for _, item := range view.WebStyles {
		if err := validateGuestSkinChoice(item, "3", item.ID, view); err != nil {
			return err
		}
		if item.RowClass != "line1" && item.RowClass != "line2" {
			return errors.New("guest skin row class is invalid")
		}
	}
	for _, item := range []struct {
		choice  GuestSkinStyle
		ver, id string
	}{{view.HTML5Default, "5", "0"}, {view.WebDefault, "3", "0"}, {view.TabletDefault, "4", "0"}} {
		if item.choice.URL == "" {
			return errors.New("guest skin default option is missing")
		}
		if err := validateGuestSkinChoice(item.choice, item.ver, item.id, view); err != nil {
			return err
		}
	}
	return nil
}

var guestSkinTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/guest_skin.html"))

type guestSkinTemplateData struct {
	GuestSkinView
	Layout pageLayout
}

func RenderGuestSkin(w io.Writer, view GuestSkinView) error {
	if w == nil || ValidateGuestSkinView(view) != nil {
		return errors.New("native guest skin page is invalid")
	}
	view.PageContext = ClonePageContext(view.PageContext)
	title, err := newPageLayout(view.PageContext, view.Title)
	if err != nil {
		return err
	}
	return renderNativeLayout(w, guestSkinTemplate, "guest_skin.html", view.CustomLayout,
		nativeLayoutData{Layout: title, Page: guestSkinTemplateData{GuestSkinView: view, Layout: title}})
}

func (f *GuestSkinFrontend) page(c *gin.Context) {
	result, err := f.service.LoadGuestSkinPage(c.Request.Context(), c.Request)
	if err != nil || result.Status != http.StatusOK && result.Status != http.StatusForbidden ||
		(result.View.Outcome == GuestLanguageDenied) != (result.Status == http.StatusForbidden) || !profileViewCookiesValid(result.SetCookies) {
		unavailable(c, errors.New("native guest skin service unavailable"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderGuestSkin(w, result.View) })
}

func guestSkinColor(c *gin.Context) {
	var value string
	count := 0
	for key, values := range c.Request.URL.Query() {
		if !strings.EqualFold(key, "sc") {
			continue
		}
		count += len(values)
		if len(values) > 0 {
			value = values[0]
		}
	}
	if count > 1 {
		c.Status(http.StatusBadRequest)
		return
	}
	rgba, ok := parseGuestSkinColor(value)
	if !ok {
		c.Status(http.StatusBadRequest)
		return
	}
	output, err := gifpalette.EncodeGuestSkin(rgba)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "image/gif", output)
}

func parseGuestSkinColor(value string) (color.Color, bool) {
	if strings.TrimSpace(value) == "" {
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}, true
	}
	if strings.HasPrefix(value, "#") {
		value = value[1:]
	}
	if len(value) > 0 && len(value) < 6 {
		if _, err := strconv.ParseUint(value, 16, 20); err == nil {
			return color.Black, true
		}
	}
	if len(value) == 6 {
		n, err := strconv.ParseUint(value, 16, 24)
		if err == nil {
			return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, true
		}
	}
	if len(value) == 8 {
		n, err := strconv.ParseUint(value, 16, 32)
		if err == nil {
			return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: uint8(n >> 24)}, true
		}
	}
	return nil, false
}
