package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type GroupViewPermissionFrontend struct {
	service GroupViewPermissionPageService
}

func NewGroupViewPermissionFrontend(service GroupViewPermissionPageService) (*GroupViewPermissionFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native group view requires real load and search services")
	}
	return &GroupViewPermissionFrontend{service: service}, nil
}

func (f *GroupViewPermissionFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, GroupViewPermissionPath, f.page}, {http.MethodPost, GroupViewPermissionPath, f.page}}
}

func groupViewPermissionRouteOverlap(existing, target string) bool {
	old, next := strings.Split(existing, "/"), strings.Split(target, "/")
	for i, segment := range old {
		if strings.HasPrefix(segment, "*") {
			return true
		}
		if i >= len(next) || segment != next[i] && !strings.HasPrefix(segment, ":") {
			return false
		}
	}
	return len(old) == len(next)
}

func (f *GroupViewPermissionFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native group view requires its service and engine")
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	common := 0
	for _, asset := range []string{StylesheetPath, HeaderInteractionScriptPath, LoginLogoPath, LoginBackgroundPath} {
		if existing[http.MethodGet+" "+asset] {
			common++
		}
	}
	if common != 0 && common != 4 {
		return errors.New("native group view requires the complete existing Site asset batch")
	}
	routes := f.nativeRoutes()
	prospective := append([]nativeRoute(nil), routes...)
	if common == 0 {
		prospective = append(prospective, nativeRoute{http.MethodGet, StylesheetPath, frontendStylesheet}, nativeRoute{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction}, nativeRoute{http.MethodGet, LoginLogoPath, frontendLoginLogo}, nativeRoute{http.MethodGet, LoginBackgroundPath, frontendLoginBackground})
	}
	// Preflight the whole batch, including common assets, against parameter
	// and catch-all routes before Gin can panic after a partial registration.
	for _, old := range r.Routes() {
		for _, route := range prospective {
			if old.Method == route.method && groupViewPermissionRouteOverlap(old.Path, route.path) {
				return fmt.Errorf("native group view route conflicts: %s %s", route.method, route.path)
			}
		}
	}
	if common == 0 {
		return registerNativeRoutes(r, routes)
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func (f *GroupViewPermissionFrontend) page(c *gin.Context) {
	var result GroupViewPermissionResult
	var err error
	if c.Request.Method == http.MethodPost {
		result, err = f.service.SubmitGroupViewPermissionPage(c.Request.Context(), c.Request)
	} else {
		result, err = f.service.LoadGroupViewPermissionPage(c.Request.Context(), c.Request)
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.Ended {
		if result.Status != http.StatusOK || result.RedirectURL != "" || !reflect.DeepEqual(result.View, GroupViewPermissionView{}) {
			unavailable(c, errors.New("native group view early End requires status 200 and zero view"))
			return
		}
		respondNativePage(c, result.Status, result.SetCookies, func(io.Writer) error { return nil })
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, GroupViewPermissionView{}) {
			unavailable(c, errors.New("native group view redirect requires zero view"))
			return
		}
		u, parseErr := url.Parse(result.RedirectURL)
		if parseErr != nil || !groupViewPermissionNumber(u.Query().Get("siteid")) {
			unavailable(c, errors.New("native group view redirect lacks actual site context"))
			return
		}
		if err := groupViewPermissionURL(result.RedirectURL, "", u.Query().Get("siteid"), nil); err != nil {
			unavailable(c, err)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	ready := result.View.Outcome == GroupViewPermissionReady && result.Status == http.StatusOK
	denied := result.View.Outcome == GroupViewPermissionDenied && (result.Status == http.StatusUnauthorized || result.Status == http.StatusForbidden)
	if !ready && !denied {
		unavailable(c, errors.New("native group view outcome and HTTP status disagree"))
		return
	}
	// HTML aciont is not action. Verify its effective current-document target
	// before publishing a modern form; do not redirect or rewrite the request.
	if ready && (result.View.SourceVersion == "2" || result.View.SourceVersion == "3") && result.View.List != nil && result.View.List.Search.ActionURL != c.Request.URL.RequestURI() {
		unavailable(c, errors.New("native group view modern form must submit to the actual current URL"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderGroupViewPermissionPage(w, result.View) })
}
