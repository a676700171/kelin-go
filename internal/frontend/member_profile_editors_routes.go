package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"

	"github.com/gin-gonic/gin"
)

type MemberProfileEditorsFrontend struct {
	service MemberProfileEditorPageService
}

func NewMemberProfileEditorsFrontend(service MemberProfileEditorPageService) (*MemberProfileEditorsFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native member profile editor service is required")
	}
	return &MemberProfileEditorsFrontend{service: service}, nil
}

// Registration is a startup-only operation. Validate Gin's wildcard tree on
// an isolated engine before changing any route on the shared engine.
func memberEditorPreflight(r *gin.Engine, routes []nativeRoute) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = errors.New("native member profile editor route tree conflicts")
		}
	}()
	probe := gin.New()
	seen := map[string]bool{}
	noop := func(*gin.Context) {}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		seen[key] = true
		probe.Handle(route.Method, route.Path, noop)
	}
	for _, route := range routes {
		key := route.method + " " + route.path
		if seen[key] {
			return fmt.Errorf("native member profile editor route already registered: %s", key)
		}
		seen[key] = true
		probe.Handle(route.method, route.path, noop)
	}
	return nil
}

func (f *MemberProfileEditorsFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native member profile editor service and engine are required")
	}
	routes := make([]nativeRoute, 0, 14)
	for _, kind := range memberEditorOrder {
		kind := kind
		handler := func(c *gin.Context) { f.page(c, kind) }
		routes = append(routes, nativeRoute{http.MethodGet, memberEditorPaths[kind], handler})
		if kind != MemberEditorDevice {
			routes = append(routes, nativeRoute{http.MethodPost, memberEditorPaths[kind], handler})
		}
	}
	routes = append(routes, nativeRoute{http.MethodGet, MemberProfileEditorsStylesheetPath, memberEditorStylesheet})
	if err := memberEditorPreflight(r, routes); err != nil {
		return err
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func memberEditorUnavailable(c *gin.Context) {
	unavailable(c, errors.New("native member profile editor unavailable"))
}
func memberEditorStylesheet(c *gin.Context) {
	data, err := memberEditorAssets.ReadFile("assets/member-profile-editors.css")
	if err != nil {
		memberEditorUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}
func memberEditorRedirect(target string, depth int) bool {
	if depth > 2 {
		return false
	}
	native, err := NativePageURL(target)
	if err != nil {
		return false
	}
	u, err := url.Parse(native)
	if err != nil || u.Fragment != "" || u.ForceQuery {
		return false
	}
	allowed := u.Path == LoginPath || u.Path == GeneralLoginPath || u.Path == MyFilePath || u.Path == MemberProfileDirectoryPath || u.Path == "/wapindex.html"
	for _, path := range memberEditorPaths {
		allowed = allowed || u.Path == path
	}
	if !allowed {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key, values := range query {
		if len(values) != 1 {
			return false
		}
		switch key {
		case "siteid", "classid", "sysimg":
		case "backurl":
			if !memberEditorRedirect(values[0], depth+1) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func memberEditorStatus(outcome MemberProfileEditorOutcome, status int) bool {
	switch outcome {
	case MemberEditorForm, MemberEditorUpdated, MemberEditorAdded, MemberEditorPasswordRequired:
		return status == http.StatusOK
	case MemberEditorInvalid:
		return status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	case MemberEditorPasswordRejected:
		return status == http.StatusForbidden || status == http.StatusUnauthorized
	case MemberEditorDenied:
		return status == http.StatusForbidden || status == http.StatusUnauthorized
	case MemberEditorPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}
func (f *MemberProfileEditorsFrontend) page(c *gin.Context, kind MemberProfileEditorKind) {
	result, err := f.service.LoadMemberProfileEditorPage(c.Request.Context(), c.Request, kind)
	if err != nil || !profileViewCookiesValid(result.SetCookies) {
		memberEditorUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberProfileEditorView{}) || !memberEditorRedirect(result.RedirectURL, 0) {
			memberEditorUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Kind != kind || !memberEditorStatus(result.View.Outcome, result.Status) {
		memberEditorUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberProfileEditor(w, result.View); err != nil {
			return errors.New("native member profile editor presentation unavailable")
		}
		return nil
	})
}
