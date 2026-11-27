package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type AdminUserEditorsFrontend struct {
	modify AdminUserModifyPageService
	add    AdminUserAddPageService
}

func NewAdminUserEditorsFrontend(modify AdminUserModifyPageService, add AdminUserAddPageService) (*AdminUserEditorsFrontend, error) {
	if nativeServiceMissing(modify) || nativeServiceMissing(add) {
		return nil, errors.New("both native admin user editor services are required")
	}
	return &AdminUserEditorsFrontend{modify: modify, add: add}, nil
}

func (f *AdminUserEditorsFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.modify) || nativeServiceMissing(f.add) {
		return errors.New("both native admin user editor services are required")
	}
	if r == nil {
		return errors.New("native admin user editors engine is required")
	}
	routes := []nativeRoute{
		{http.MethodGet, AdminUserModifyPath, f.userModify},
		{http.MethodPost, AdminUserModifyPath, f.userModify},
		{http.MethodGet, AdminUserAddPath, f.userAdd},
		{http.MethodPost, AdminUserAddPath, f.userAdd},
		{http.MethodGet, AdminUserEditorsCSSPath, adminUserEditorsCSS},
		{http.MethodGet, AdminUserEditorsJSPath, adminUserEditorsJS},
	}
	return registerAdminUserEditorRoutes(r, routes)
}

func registerAdminUserEditorRoutes(r *gin.Engine, routes []nativeRoute) error {
	if r == nil {
		return errors.New("native admin user editors engine is required")
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native admin user editor route already registered: %s", key)
		}
		existing[key] = true
	}
	// Site owns common assets; this atomic batch never replaces its routes.
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func adminUserEditorsCSS(c *gin.Context) {
	adminUserEditorsAsset(c, "assets/admin_user_editors.css", "text/css; charset=utf-8")
}
func adminUserEditorsJS(c *gin.Context) {
	adminUserEditorsAsset(c, "assets/admin_user_editors.js", "text/javascript; charset=utf-8")
}
func adminUserEditorsAsset(c *gin.Context, name, contentType string) {
	data, err := adminUserEditorFiles.ReadFile(name)
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, contentType, data)
}

func (f *AdminUserEditorsFrontend) userModify(c *gin.Context) {
	result, err := f.modify.LoadAdminUserModifyPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, AdminUserModifyView{}) {
			unavailable(c, errors.New("admin modify redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.Status != http.StatusOK && result.Status != http.StatusBadRequest && result.Status != http.StatusUnprocessableEntity && result.Status != http.StatusConflict {
		unavailable(c, errors.New("admin modify denial or pending state must not expose an editor view"))
		return
	}
	if result.Status != http.StatusOK && result.View.Message == "" {
		unavailable(c, errors.New("admin modify failure requires a real message"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderAdminUserModify(w, result.View) })
}

func (f *AdminUserEditorsFrontend) userAdd(c *gin.Context) {
	serveAdminUserAdd(c, f.add)
}

func serveAdminUserAdd(c *gin.Context, service AdminUserAddPageService) {
	result, err := service.LoadAdminUserAddPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, AdminUserAddView{}) {
			unavailable(c, errors.New("admin add redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !adminUserAddStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("admin add outcome/status mismatch"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderAdminUserAdd(w, result.View) })
}

func adminUserAddStatusMatches(outcome AdminUserAddOutcome, status int) bool {
	switch outcome {
	case AdminUserAddPasswordRequired:
		return status == http.StatusOK
	case AdminUserAddPasswordRejected:
		return status == http.StatusForbidden
	case AdminUserAddForm, AdminUserAddCreated:
		return status == http.StatusOK
	case AdminUserAddWaiting:
		return status == http.StatusOK || status == http.StatusTooManyRequests
	case AdminUserAddRequired, AdminUserAddCaptchaError, AdminUserAddUsernameFormat, AdminUserAddUsernameLength, AdminUserAddUsernameExists, AdminUserAddNicknameExists:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	default:
		return false
	}
}
