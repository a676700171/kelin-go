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

type IdentityDefinitionsFrontend struct {
	service IdentityDefinitionsPageService
}

func NewIdentityDefinitionsFrontend(service IdentityDefinitionsPageService) (*IdentityDefinitionsFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native identity definitions page service is required")
	}
	return &IdentityDefinitionsFrontend{service: service}, nil
}

func identityDefinitionsPageForPath(path string) IdentityDefinitionsPage {
	switch path {
	case IdentityDefinitionsPath:
		return IdentityDefinitionsListPage
	case IdentityDefinitionsModifyPath:
		return IdentityDefinitionsModifyPage
	case IdentityDefinitionsDeletePath:
		return IdentityDefinitionsDeletePage
	case IdentityDefinitionsColorPath:
		return IdentityDefinitionsColorPage
	}
	return ""
}

func identityDefinitionsPathForPage(page IdentityDefinitionsPage) string {
	switch page {
	case IdentityDefinitionsListPage:
		return IdentityDefinitionsPath
	case IdentityDefinitionsModifyPage:
		return IdentityDefinitionsModifyPath
	case IdentityDefinitionsDeletePage:
		return IdentityDefinitionsDeletePath
	case IdentityDefinitionsColorPage:
		return IdentityDefinitionsColorPath
	}
	return ""
}

func (f *IdentityDefinitionsFrontend) nativeRoutes() []nativeRoute {
	routes := []nativeRoute{
		{http.MethodGet, IdentityDefinitionsPath, f.page},
		{http.MethodGet, IdentityDefinitionsModifyPath, f.page},
		{http.MethodGet, IdentityDefinitionsDeletePath, f.page},
		{http.MethodGet, IdentityDefinitionsColorPath, f.page},
		{http.MethodGet, IdentityDefinitionsCSSPath, identityDefinitionsStylesheet},
	}
	if submit, ok := f.service.(IdentityDefinitionsSubmitService); ok && !nativeServiceMissing(submit) {
		for _, path := range []string{IdentityDefinitionsPath, IdentityDefinitionsModifyPath, IdentityDefinitionsDeletePath} {
			routes = append(routes, nativeRoute{http.MethodPost, path, f.page})
		}
	}
	return routes
}

func (f *IdentityDefinitionsFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native identity definitions requires its service and engine")
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	common := 0
	for _, path := range []string{StylesheetPath, HeaderInteractionScriptPath, LoginLogoPath, LoginBackgroundPath} {
		if existing[http.MethodGet+" "+path] {
			common++
		}
	}
	if common == 0 {
		return registerNativeRoutes(r, f.nativeRoutes())
	}
	if common != 4 {
		return errors.New("native identity definitions requires a complete existing Site asset batch")
	}
	routes := f.nativeRoutes()
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native identity definition route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func identityDefinitionsStylesheet(c *gin.Context) {
	data, err := identityDefinitionsAssets.ReadFile("assets/identity-definitions.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func identityDefinitionsStatusMatches(outcome IdentityDefinitionsOutcome, status int) bool {
	switch outcome {
	case IdentityDefinitionsReady, IdentityDefinitionsPasswordRequired:
		return status == http.StatusOK
	case IdentityDefinitionsPasswordRejected:
		return status == http.StatusOK || status == http.StatusForbidden
	case IdentityDefinitionsDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case IdentityDefinitionsPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}

func (f *IdentityDefinitionsFrontend) page(c *gin.Context) {
	var result IdentityDefinitionsResult
	var err error
	if c.Request.Method == http.MethodPost {
		submit, ok := f.service.(IdentityDefinitionsSubmitService)
		if !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native identity definition submit service is missing"))
			return
		}
		// Backend parser owns all scalar values and actual multipart FileHeaders.
		result, err = submit.SubmitIdentityDefinitionsPage(c.Request.Context(), c.Request)
	} else {
		result, err = f.service.LoadIdentityDefinitionsPage(c.Request.Context(), c.Request)
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.Ended {
		if result.Status != http.StatusOK || result.RedirectURL != "" || !reflect.DeepEqual(result.View, IdentityDefinitionsView{}) {
			unavailable(c, errors.New("native identity definition End must have zero view and status 200"))
			return
		}
		respondNativePage(c, result.Status, result.SetCookies, func(io.Writer) error { return nil })
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, IdentityDefinitionsView{}) {
			unavailable(c, errors.New("native identity definition redirect must have zero view"))
			return
		}
		u, parseErr := url.Parse(result.RedirectURL)
		if parseErr != nil || !identityDefinitionsNumber(u.Query().Get("siteid"), true) {
			unavailable(c, errors.New("native identity definition redirect lacks its selected site"))
			return
		}
		if _, err := identityDefinitionsNavigation(result.RedirectURL, u.Query().Get("siteid"), false); err != nil {
			unavailable(c, err)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Page != identityDefinitionsPageForPath(c.Request.URL.Path) || !identityDefinitionsStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("inconsistent native identity definition page or status"))
		return
	}
	if identityDefinitionsHasSubmission(result.View) {
		if submit, ok := f.service.(IdentityDefinitionsSubmitService); !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native identity definition form has no submit service"))
			return
		}
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderIdentityDefinitions(w, result.View) })
}

func identityDefinitionsHasSubmission(view IdentityDefinitionsView) bool {
	if view.Outcome == IdentityDefinitionsPasswordRequired || view.Outcome == IdentityDefinitionsPasswordRejected {
		return true
	}
	return view.Outcome == IdentityDefinitionsReady && (view.Page == IdentityDefinitionsListPage ||
		view.Page == IdentityDefinitionsModifyPage && view.INFO != "MODOK" || view.Page == IdentityDefinitionsDeletePage && view.INFO != "OK")
}
