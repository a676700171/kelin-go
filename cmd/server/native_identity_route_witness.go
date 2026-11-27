package main

import (
	"context"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// This observer owns no URL and adds no route. It only reads the final engine
// after the actual native site settings registrar has installed both methods.
type nativeAccountIdentityRouteWitness struct {
	mu     sync.RWMutex
	engine *gin.Engine
}

func (w *nativeAccountIdentityRouteWitness) Installed(ctx context.Context, path string) (bool, error) {
	if ctx == nil || w == nil || path == "" {
		return false, repository.ErrNativeAdminUserModify
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	w.mu.RLock()
	engine := w.engine
	w.mu.RUnlock()
	if engine == nil {
		return false, nil
	}
	for _, route := range engine.Routes() {
		if route.Method == http.MethodGet && route.Path == path {
			return true, nil
		}
	}
	return false, nil
}

func (w *nativeAccountIdentityRouteWitness) RegisterNativeRoutes(engine *gin.Engine) error {
	if w == nil || engine == nil {
		return repository.ErrNativeAdminUserModify
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.engine != nil {
		return repository.ErrNativeAdminUserModify
	}
	methods := map[string]bool{}
	for _, route := range engine.Routes() {
		if route.Path == "/admin/siteinfo.html" {
			methods[route.Method] = true
		}
	}
	if !methods[http.MethodGet] || !methods[http.MethodPost] {
		return repository.ErrNativeAdminUserModify
	}
	w.engine = engine
	return nil
}

func nativeAccountIdentityNavigation(settings *legacy.AppSettings) (*nativeAccountIdentityRouteWitness, httpapp.NativeIdentityDefinitionsNavigation, error) {
	if settings == nil {
		return nil, httpapp.NativeIdentityDefinitionsNavigation{}, repository.ErrNativeAdminUserModify
	}
	path, err := settings.GetAppString(legacy.TextFromString("KL_Admin_Path"))
	if err != nil {
		return nil, httpapp.NativeIdentityDefinitionsNavigation{}, err
	}
	adminPath := path.String()
	if adminPath == "" {
		// This is the original GetWAPReferenceNavigation normalization.
		adminPath = "admin"
	}
	witness := &nativeAccountIdentityRouteWitness{}
	return witness, httpapp.NativeIdentityDefinitionsNavigation{
		LegacyAdminPath: adminPath, AdminReturnPath: "/admin/siteinfo.html", Installed: witness.Installed,
	}, nil
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountIdentityRouteWitness)(nil)
