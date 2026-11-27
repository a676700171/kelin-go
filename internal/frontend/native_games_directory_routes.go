package frontend

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

type NativeGamesDirectoryFrontend struct {
	service NativeGamesDirectoryPageService
}

func NewNativeGamesDirectoryFrontend(service NativeGamesDirectoryPageService) (*NativeGamesDirectoryFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("real native games directory page service is required")
	}
	return &NativeGamesDirectoryFrontend{service: service}, nil
}

// Register only this document. Shared assets are owned by the joint registrar.
// Register serially; inspect duplicates before changing the engine.
func (f *NativeGamesDirectoryFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native games directory engine and real service are required")
	}
	for _, route := range r.Routes() {
		if route.Method == http.MethodGet && route.Path == NativeGamesDirectoryPath {
			return errors.New("native games directory GET route is already registered")
		}
	}
	r.GET(NativeGamesDirectoryPath, f.handle)
	return nil
}

func nativeGamesDirectoryStatus(outcome NativeGamesDirectoryOutcome, status int) bool {
	switch outcome {
	case NativeGamesDirectoryReady:
		return status == http.StatusOK
	case NativeGamesDirectoryDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusNotFound
	case NativeGamesDirectoryPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}

func (f *NativeGamesDirectoryFrontend) handle(c *gin.Context) {
	result, err := f.service.LoadNativeGamesDirectoryPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if !nativeGamesDirectoryStatus(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("native games directory status differs from actual outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderNativeGamesDirectory(w, result.View)
	})
}
