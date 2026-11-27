package httpapp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

type NativeAdminClassDeleteRegistrar struct {
	provider *NativeAdminClassDeleteService
	frontend *frontend.AdminClassDeleteFrontend
	admin    *NativeAdminSite
	engine   *gin.Engine
}

var _ NativeRouteRegistrar = (*NativeAdminClassDeleteRegistrar)(nil)

func (admin *NativeAdminSite) InstallNativeAdminClassDeletePages(provider *NativeAdminClassDeleteService) (*NativeAdminClassDeleteRegistrar, error) {
	if admin == nil || provider == nil || admin.classDeleteRoutes != nil || admin.layoutClassRoutes == nil || admin.layoutClassRoutes.provider == nil ||
		provider.Common == nil || provider.Common != admin.layoutClassRoutes.provider.Class {
		return nil, ErrNativeAdminClassDelete
	}
	// One actual shared owner proves Sessions/Pages/pool/password identity;
	// neither a new read pool nor a self-attested route map is accepted.
	if _, err := NewNativeAdminClassDeleteService(provider.Common); err != nil {
		return nil, err
	}
	view, err := frontend.NewAdminClassDeleteFrontend(provider)
	if err != nil {
		return nil, err
	}
	owner := &NativeAdminClassDeleteRegistrar{provider: provider, frontend: view, admin: admin}
	admin.classDeleteRoutes = owner
	return owner, nil
}

func (owner *NativeAdminClassDeleteRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if owner == nil || owner.admin == nil || owner.admin.classDeleteRoutes != owner || owner.frontend == nil || owner.provider == nil ||
		engine == nil || owner.engine != nil || owner.admin.registeredEngine != engine || !owner.boundCommon() || owner.admin.layoutClassRoutes.engine != engine || !owner.admin.layoutClassRoutes.registered() {
		return ErrNativeAdminClassDelete
	}
	if _, err := NewNativeAdminClassDeleteService(owner.provider.Common); err != nil {
		return err
	}
	if err := owner.frontend.RegisterNativeRoutes(engine); err != nil {
		return err
	}
	owner.engine = engine
	if !owner.registered() {
		return ErrNativeAdminClassDelete
	}
	return nil
}

func (owner *NativeAdminClassDeleteRegistrar) registered() bool {
	if owner == nil || owner.admin == nil || owner.admin.classDeleteRoutes != owner || owner.engine == nil || owner.admin.registeredEngine != owner.engine ||
		!owner.boundCommon() || owner.admin.layoutClassRoutes.engine != owner.engine || !owner.admin.layoutClassRoutes.registered() {
		return false
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		found := false
		for _, route := range owner.engine.Routes() {
			found = found || route.Method == method && route.Path == NativeAdminClassDeletePath
		}
		if !found {
			return false
		}
	}
	return true
}

func (owner *NativeAdminClassDeleteRegistrar) boundCommon() bool {
	return owner != nil && owner.admin != nil && owner.provider != nil && owner.provider.Common != nil &&
		owner.admin.layoutClassRoutes != nil && owner.admin.layoutClassRoutes.admin == owner.admin &&
		owner.admin.layoutClassRoutes.provider != nil && owner.provider.Common == owner.admin.layoutClassRoutes.provider.Class
}
