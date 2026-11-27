package frontend

import (
	"context"
	"errors"
	"html/template"
	"io"
	"net/http"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const LogoutPath = "/waplogout.html"

const logoutOriginalCSS = `
.kl-native #main.kl-logout-page{display:block;width:100%;max-width:none;margin:0;padding:0;min-width:0}
.kl-logout-page .kl-logout-mains{padding:0;min-width:0}
.kl-logout-page #logout-form{margin:0}
.kl-native .kl-logout-page .kl-logout-confirm{box-sizing:border-box;height:32px;min-height:32px;max-width:100%;padding:0 12px;border:0;border-radius:0;background:transparent;color:inherit;font:inherit;cursor:pointer}
.kl-logout-page .tip{overflow-wrap:anywhere}
`

type LogoutOutcome string

const (
	LogoutForm   LogoutOutcome = "FORM"
	LogoutDenied LogoutOutcome = "DENIED"
)

type LogoutView struct {
	PageContext
	Outcome      LogoutOutcome
	Message      string
	HiddenFields []NativeHiddenField
	CustomLayout *NativePageLayout
}

type LogoutResult struct {
	Status      int
	View        LogoutView
	SetCookies  []string
	RedirectURL string
}

// Only the real service clears the member's database identity, cookies and
// Session keys. A confirmation document is not evidence of completed logout.
type LogoutPageService interface {
	LoadLogoutPage(context.Context, *http.Request) (LogoutResult, error)
}

type LogoutFrontend struct{ service LogoutPageService }

func NewLogoutFrontend(service LogoutPageService) (*LogoutFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native logout page service is required")
	}
	return &LogoutFrontend{service: service}, nil
}

func (f *LogoutFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native logout frontend service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *LogoutFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, LogoutPath, f.logout}, {http.MethodPost, LogoutPath, f.logout}}
}

func (f *LogoutFrontend) logout(c *gin.Context) {
	result, err := f.service.LoadLogoutPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, LogoutView{}) {
			unavailable(c, errors.New("native logout redirect must not carry a confirmation document"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Outcome == LogoutForm && result.Status != http.StatusOK ||
		result.View.Outcome == LogoutDenied && result.Status != http.StatusUnauthorized && result.Status != http.StatusForbidden {
		unavailable(c, errors.New("inconsistent native logout page status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderLogout(w, result.View)
	})
}

type logoutLabels struct{ Title, Confirm, Warning string }

func logoutLabelsFor(lang string) logoutLabels {
	switch lang {
	case "0":
		return logoutLabels{"\u5b89\u5168\u9000\u51fa", "\u786e\u5b9a\u8981\u5b89\u5168\u9000\u51fa\uff1f", "\u63d0\u793a\uff1a\u5b89\u5168\u9000\u51fa\u540e\u9700\u8981\u91cd\u65b0\u767b\u5f55\uff01"}
	case "1":
		return logoutLabels{"\u5b89\u5168\u9000\u51fa", "\u78ba\u5b9a\u8981\u5b89\u5168\u9000\u51fa\uff1f", "\u63d0\u793a\uff1a\u5b89\u5168\u9000\u51fa\u5f8c\u9700\u8981\u91cd\u65b0\u767b\u5165\uff01"}
	default:
		return logoutLabels{"Security exit", "Confirm security exit?", "You need to log in again after signing out."}
	}
}

var logoutTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/logout.html"))

type logoutTemplateData struct {
	LogoutView
	Layout    pageLayout
	Labels    logoutLabels
	ShowForm  bool
	ActionURL string
}

func ValidateLogoutView(view LogoutView) error { return RenderLogout(io.Discard, view) }

func validateLogoutFields(view LogoutView) error {
	if view.PageContext.SiteID == "" || view.PageContext.ClassID == "" || view.PageContext.SID == "" {
		return errors.New("native logout confirmation context is incomplete")
	}
	required := map[string]string{"siteid": view.SiteID, "classid": view.ClassID, "sid": view.SID, "isgo": "OK"}
	seen := make(map[string]bool)
	for _, field := range view.HiddenFields {
		if !nativeHiddenFieldName(field.Name) || !utf8.ValidString(field.Value) {
			return errors.New("native logout hidden field is invalid")
		}
		name := strings.ToLower(field.Name)
		if seen[name] {
			return errors.New("native logout hidden context is duplicated")
		}
		seen[name] = true
		switch name {
		case "password", "needpassword", "logpass", "go", "g", "n", "backurl":
			return errors.New("native logout cannot reflect credentials or alternate actions")
		case "csrf":
			if strings.TrimSpace(field.Value) == "" {
				return errors.New("native logout backend CSRF token is empty")
			}
		}
		if value, ok := required[name]; ok {
			exactName := name
			if name == "isgo" {
				exactName = "isGO"
			}
			if field.Name != exactName || field.Value != value {
				return errors.New("native logout hidden context does not match its page")
			}
		}
	}
	for name := range required {
		if !seen[name] {
			return errors.New("native logout hidden context is incomplete")
		}
	}
	return nil
}

func RenderLogout(w io.Writer, view LogoutView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if view.Outcome == LogoutForm {
		view.InlineCSS = append(view.InlineCSS, logoutOriginalCSS)
	}
	if view.Outcome == LogoutDenied {
		page, err := nativeDeniedPageContext(view.PageContext)
		if err != nil {
			return err
		}
		view.PageContext = page
	}
	if view.Outcome == LogoutForm && view.Navigation != nil && view.Navigation.State != NativeAccountMember {
		return errors.New("logout confirmation navigation requires confirmed member state")
	}
	labels := logoutLabelsFor(view.Lang)
	layout, err := newPageLayout(view.PageContext, labels.Title)
	if err != nil {
		return err
	}
	switch view.Outcome {
	case LogoutForm:
		if err := validateLogoutFields(view); err != nil {
			return err
		}
		view.HiddenFields = append([]NativeHiddenField(nil), view.HiddenFields...)
	case LogoutDenied:
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("native logout denial message is missing")
		}
		view.HiddenFields = nil
	default:
		return errors.New("unknown native logout outcome")
	}
	custom := view.CustomLayout
	if custom != nil {
		copy := *custom
		custom = &copy
	}
	data := logoutTemplateData{LogoutView: view, Layout: layout, Labels: labels, ShowForm: view.Outcome == LogoutForm, ActionURL: LogoutPath}
	return renderNativeLayout(w, logoutTemplate, "logout.html", custom, nativeLayoutData{Layout: layout, Page: data})
}
