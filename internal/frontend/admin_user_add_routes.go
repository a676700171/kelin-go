package frontend

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Add-only availability does not fabricate the missing modify-page service.
type AdminUserAddFrontend struct{ add AdminUserAddPageService }

func NewAdminUserAddFrontend(add AdminUserAddPageService) (*AdminUserAddFrontend, error) {
	if nativeServiceMissing(add) {
		return nil, errors.New("native admin user add service is required")
	}
	return &AdminUserAddFrontend{add: add}, nil
}

func (f *AdminUserAddFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.add) {
		return errors.New("native admin user add service is required")
	}
	return registerAdminUserEditorRoutes(r, []nativeRoute{
		{http.MethodGet, AdminUserAddPath, f.userAdd},
		{http.MethodPost, AdminUserAddPath, f.userAdd},
		{http.MethodGet, AdminUserEditorsCSSPath, adminUserEditorsCSS},
		{http.MethodGet, AdminUserEditorsJSPath, adminUserEditorsJS},
	})
}

func (f *AdminUserAddFrontend) userAdd(c *gin.Context) {
	serveAdminUserAdd(c, f.add)
}
