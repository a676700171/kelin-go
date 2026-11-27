package frontend

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

// RegisterNativeRoutesWithSharedAssets requires the four original shared asset
// handlers on this engine. Call during serial startup registration, not concurrently.
func (f *MemberMessageFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.Service) {
		return errors.New("native member message service is required")
	}
	return registerMemberNativeRoutesWithSharedAssets(r, f.MemberMessageRoutes())
}

// RegisterNativeRoutesWithSharedAssets registers album-owned routes only, after
// checking the original shared asset owners. Startup registration must be serial.
func (f *MemberAlbumFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native member album service is required")
	}
	return registerMemberNativeRoutesWithSharedAssets(r, f.nativeRoutes())
}

func registerMemberNativeRoutesWithSharedAssets(r *gin.Engine, routes []nativeRoute) error {
	if r == nil {
		return errors.New("native frontend engine is required")
	}
	owners := map[string]gin.HandlerFunc{
		StylesheetPath:              frontendStylesheet,
		HeaderInteractionScriptPath: frontendHeaderInteraction,
		LoginLogoPath:               frontendLoginLogo,
		LoginBackgroundPath:         frontendLoginBackground,
	}
	existing := r.Routes()
	seen := make(map[string]bool, len(existing)+len(routes))
	sharedCount := make(map[string]int, len(owners))
	for _, route := range existing {
		seen[route.Method+" "+route.Path] = true
		owner, shared := owners[route.Path]
		if !shared {
			continue
		}
		// These four owners are plain named functions, not closure identities.
		if route.Method != http.MethodGet || route.HandlerFunc == nil ||
			reflect.ValueOf(route.HandlerFunc).Pointer() != reflect.ValueOf(owner).Pointer() {
			return fmt.Errorf("native shared asset owner or method differs: %s %s", route.Method, route.Path)
		}
		sharedCount[route.Path]++
	}
	for path := range owners {
		if sharedCount[path] != 1 {
			return fmt.Errorf("native shared asset requires exactly one original GET handler: %s", path)
		}
	}
	for _, route := range routes {
		validMethod := route.method != ""
		for i := 0; i < len(route.method); i++ {
			if route.method[i] < 'A' || route.method[i] > 'Z' {
				validMethod = false
				break
			}
		}
		if !validMethod || !strings.HasPrefix(route.path, "/") || route.handler == nil {
			return fmt.Errorf("invalid native member route: %q %q", route.method, route.path)
		}
		key := route.method + " " + route.path
		if seen[key] {
			return fmt.Errorf("native frontend route already registered: %s", key)
		}
		seen[key] = true
	}
	// Exact keys cannot detect Gin wildcard/normalized-path conflicts. Rebuild the
	// tree without touching the real engine; only this disposable tree may recover.
	if err := func() (err error) {
		defer func() {
			if cause := recover(); cause != nil {
				err = fmt.Errorf("native member route tree preflight failed: %v", cause)
			}
		}()
		scratch := gin.New()
		for _, route := range existing {
			scratch.Handle(route.Method, route.Path, route.HandlerFunc)
		}
		candidateGroup := scratch.Group(r.BasePath())
		candidateGroup.Handlers = append(gin.HandlersChain(nil), r.Handlers...)
		for _, route := range routes {
			candidateGroup.Handle(route.method, route.path, route.handler)
		}
		return nil
	}(); err != nil {
		return err
	}
	// No recovery here: serial registration keeps the preflight and commit inputs
	// identical. Gin itself does not support concurrent route registration.
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}
