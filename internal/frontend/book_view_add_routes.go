package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type BookViewAddFrontend struct{ service BookViewAddPageService }

func NewBookViewAddFrontend(service BookViewAddPageService) (*BookViewAddFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native ordinary post page service is required")
	}
	return &BookViewAddFrontend{service: service}, nil
}

func (f *BookViewAddFrontend) nativeRoutes() []nativeRoute {
	routes := []nativeRoute{
		{http.MethodGet, BookViewAddPath, f.page},
		{http.MethodGet, BookViewAddStylesheetPath, bookViewAddStylesheet},
		{http.MethodGet, BookViewAddScriptPath, bookViewAddScript},
	}
	if submit, ok := f.service.(BookViewAddSubmitService); ok && !nativeServiceMissing(submit) {
		routes = append(routes, nativeRoute{http.MethodPost, BookViewAddPath, f.page})
	}
	if help, ok := f.service.(BookViewUBBPageService); ok && !nativeServiceMissing(help) {
		routes = append(routes, nativeRoute{http.MethodGet, BookViewUBBPath, f.ubb})
	}
	return routes
}

func (f *BookViewAddFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native ordinary post requires its service and engine")
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	common := 0
	for _, path := range []string{StylesheetPath, HeaderInteractionScriptPath, LoginLogoPath, LoginBackgroundPath} {
		if existing[http.MethodGet+" "+path] {
			common++
		}
	}
	if common == 0 {
		return registerNativeRoutes(r, f.nativeRoutes())
	}
	if common != 4 {
		return errors.New("native ordinary post requires a complete existing Site asset batch")
	}
	// The already registered Site owns all common assets. Preflight only this batch.
	routes := f.nativeRoutes()
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native ordinary post route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func bookViewAddStylesheet(c *gin.Context) {
	bookViewAddAsset(c, "assets/book-view-add.css", "text/css; charset=utf-8")
}

func bookViewAddScript(c *gin.Context) {
	bookViewAddAsset(c, "assets/book-view-add.js", "application/javascript; charset=utf-8")
}

func bookViewAddAsset(c *gin.Context, path, kind string) {
	data, err := bookViewAddAssets.ReadFile(path)
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, kind, data)
}

func bookViewAddStatusMatches(outcome BookViewAddOutcome, status int) bool {
	switch outcome {
	case BookViewAddForm, BookViewAddCreated:
		return status == http.StatusOK
	case BookViewAddInvalid:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	case BookViewAddDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case BookViewAddPending:
		return status == http.StatusServiceUnavailable
	}
	return false
}

func (f *BookViewAddFrontend) page(c *gin.Context) {
	var result BookViewAddResult
	var err error
	if c.Request.Method == http.MethodPost {
		submit, ok := f.service.(BookViewAddSubmitService)
		if !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native ordinary post submit service is missing"))
			return
		}
		// Preserve the exact original request/body/files for backend admission.
		result, err = submit.SubmitBookViewAddPage(c.Request.Context(), c.Request)
	} else {
		result, err = f.service.LoadBookViewAddPage(c.Request.Context(), c.Request)
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, BookViewAddView{}) {
			unavailable(c, errors.New("native ordinary post redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !bookViewAddStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("inconsistent native ordinary post page status"))
		return
	}
	if result.View.Outcome == BookViewAddForm || result.View.Outcome == BookViewAddInvalid {
		if submit, ok := f.service.(BookViewAddSubmitService); !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native ordinary post form has no submit service"))
			return
		}
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderBookViewAdd(w, result.View)
	})
}
