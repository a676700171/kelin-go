package frontend

import (
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type AdminClassDeleteFrontend struct{ service AdminClassDeletePageService }

func NewAdminClassDeleteFrontend(service AdminClassDeletePageService) (*AdminClassDeleteFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("admin class deletion real page provider required")
	}
	return &AdminClassDeleteFrontend{service: service}, nil
}

func (f *AdminClassDeleteFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("admin class deletion provider/engine required")
	}
	h := func(c *gin.Context) { f.page(c) }
	routes := []nativeRoute{{http.MethodGet, adminClassDeletePath, h}, {http.MethodPost, adminClassDeletePath, h}}
	shared := map[string]bool{StylesheetPath: true, HeaderInteractionScriptPath: true, LoginLogoPath: true, LoginBackgroundPath: true}
	for _, old := range r.Routes() {
		if shared[old.Path] {
			return registerMemberNativeRoutesWithSharedAssets(r, routes)
		}
	}
	prospective := append(append([]nativeRoute(nil), routes...), nativeRoute{http.MethodGet, StylesheetPath, frontendStylesheet}, nativeRoute{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction}, nativeRoute{http.MethodGet, LoginLogoPath, frontendLoginLogo}, nativeRoute{http.MethodGet, LoginBackgroundPath, frontendLoginBackground})
	if err := memberEditorPreflight(r, prospective); err != nil {
		return err
	}
	return registerNativeRoutes(r, routes)
}

func (f *AdminClassDeleteFrontend) page(c *gin.Context) {
	result, err := f.service.ResolveAdminClassDeletePage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	zero := reflect.DeepEqual(result.View, AdminClassDeletePageView{})
	if p := result.Gate; p != nil {
		if (result.Status != 200 && result.Status != 403) || !zero || result.RedirectURL != "" || p.State != AdminClassDeleteAccessDenied && result.Status != 200 {
			unavailable(c, errors.New("admin class deletion gate mixed with private view"))
			return
		}
		respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderAdminClassDeleteGate(w, c.Request.Context(), *p) })
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if (result.Status != 302 && result.Status != 303) || !zero {
			unavailable(c, errors.New("admin class deletion redirect requires zero view"))
			return
		}
		if err := adminLayoutClassRedirect(result.RedirectURL); err != nil {
			unavailable(c, err)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if (result.Status == 401 || result.Status == 403 || result.Status == 415) && zero {
		respondNativePage(c, result.Status, result.SetCookies, func(io.Writer) error { return nil })
		return
	}
	if result.Status != 200 && result.Status != 400 && result.Status != 422 || result.View.Info == "OK" && result.Status != 200 {
		unavailable(c, errors.New("admin class deletion status/outcome mismatch"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderAdminClassDeletePage(w, c.Request.Context(), result.View) })
}
