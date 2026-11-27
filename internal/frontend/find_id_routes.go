package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type FindIDFrontend struct{ service FindIDPageService }

func NewFindIDFrontend(service FindIDPageService) (*FindIDFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native find ID page service is required")
	}
	return &FindIDFrontend{service: service}, nil
}

func (f *FindIDFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native find ID page service is required")
	}
	if r == nil {
		return errors.New("native find ID engine is required")
	}
	routes := f.nativeRoutes()
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	// The complete Site owns common assets. Preflight this three-route batch
	// before mutation, without registerNativeRoutes appending them a second time.
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native find ID route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func (f *FindIDFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, FindIDPath, f.findID},
		{http.MethodPost, FindIDPath, f.findID},
		{http.MethodGet, FindIDStylesheetPath, findIDStylesheet},
	}
}

func findIDStylesheet(c *gin.Context) {
	data, err := findIDAssets.ReadFile("assets/find-id.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func findIDStatusMatches(outcome FindIDOutcome, status int) bool {
	switch outcome {
	case FindIDForm, FindIDQueryConfirmed:
		return status == http.StatusOK
	case FindIDRequired, FindIDNotFound:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	case FindIDDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case FindIDPending:
		return status == http.StatusServiceUnavailable
	case FindIDReviewRequired:
		return status == http.StatusOK || status == http.StatusConflict || status == http.StatusServiceUnavailable
	default:
		return false
	}
}

func (f *FindIDFrontend) findID(c *gin.Context) {
	// Delegate the original request once, without consuming its form body or
	// choosing site, mailbox, admission or side-effect policy in the adapter.
	result, err := f.service.LoadFindIDPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, FindIDView{}) {
			unavailable(c, errors.New("native find ID redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !findIDStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("inconsistent native find ID page status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderFindID(w, result.View)
	})
}
