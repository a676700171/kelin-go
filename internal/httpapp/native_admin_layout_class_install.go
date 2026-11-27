package httpapp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

type NativeAdminLayoutClassRegistrar struct {
	provider *NativeAdminLayoutClassProvider
	frontend *frontend.AdminLayoutClassFrontend
	admin    *NativeAdminSite
	engine   *gin.Engine
}

func (admin *NativeAdminSite) InstallNativeAdminLayoutClassPages(provider *NativeAdminLayoutClassProvider) (*NativeAdminLayoutClassRegistrar, error) {
	if admin == nil || provider == nil || provider.Class == nil || admin.layoutClassRoutes != nil ||
		admin.dependencies.Sessions != provider.Class.Sessions || admin.dependencies.Settings != provider.Class.Pages.Settings {
		return nil, ErrNativeAdminWAPClass
	}
	accounts, ok := admin.dependencies.Accounts.(repository.NativeAdminDirectAccountsRepository)
	if !ok || accounts.Pool != provider.Class.Store.Pool {
		return nil, ErrNativeAdminWAPClass
	}
	view, err := frontend.NewAdminLayoutClassFrontend(provider)
	if err != nil {
		return nil, err
	}
	owner := &NativeAdminLayoutClassRegistrar{provider: provider, frontend: view, admin: admin}
	admin.layoutClassRoutes = owner
	return owner, nil
}

func (owner *NativeAdminLayoutClassRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if owner == nil || owner.admin == nil || owner.admin.layoutClassRoutes != owner || owner.frontend == nil || owner.provider == nil || engine == nil || owner.engine != nil || owner.admin.registeredEngine != engine {
		return ErrNativeAdminWAPClass
	}
	// Preflight all eight paths before installing any handler. A duplicate
	// mobile route must not leave a partially installed editor capability.
	if owner.provider.Class == nil {
		return ErrNativeAdminWAPClass
	}
	if _, err := NewNativeAdminWAPClassService(owner.provider.Class.Pages, owner.provider.Class.Sessions, owner.provider.Class.Store, owner.provider.Class.Gate); err != nil {
		return err
	}
	for _, route := range engine.Routes() {
		if (route.Method == http.MethodGet || route.Method == http.MethodPost) && (route.Path == NativeAdminWAPSettingsPath || nativeAdminWAPPageKind(route.Path) != "") {
			return ErrNativeAdminWAPClass
		}
	}
	if err := owner.frontend.RegisterNativeRoutes(engine); err != nil {
		return err
	}
	engine.GET(NativeAdminWAPSettingsPath, owner.mobileSettingsHandler)
	engine.POST(NativeAdminWAPSettingsPath, owner.mobileSettingsHandler)
	owner.engine = engine
	if !owner.registered() {
		return ErrNativeAdminWAPClass
	}
	return nil
}

func (owner *NativeAdminLayoutClassRegistrar) registered() bool {
	if owner == nil || owner.engine == nil || owner.admin == nil || owner.admin.layoutClassRoutes != owner || owner.admin.registeredEngine != owner.engine {
		return false
	}
	for _, required := range []struct{ method, path string }{
		{http.MethodGet, NativeAdminWAPLayoutPath},
		{http.MethodPost, NativeAdminWAPLayoutPath},
		{http.MethodGet, NativeAdminWAPClassAddPath}, {http.MethodPost, NativeAdminWAPClassAddPath},
		{http.MethodGet, NativeAdminWAPClassModifyPath}, {http.MethodPost, NativeAdminWAPClassModifyPath},
	} {
		found := false
		for _, route := range owner.engine.Routes() {
			found = found || route.Method == required.method && route.Path == required.path
		}
		if !found {
			return false
		}
	}
	return true
}
