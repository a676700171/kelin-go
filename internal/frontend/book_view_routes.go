package frontend

import (
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type BookViewFrontend struct{ service BookViewPageService }

func NewBookViewFrontend(service BookViewPageService) (*BookViewFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native book view page service is required")
	}
	return &BookViewFrontend{service: service}, nil
}

func (f *BookViewFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native book view page service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *BookViewFrontend) nativeRoutes() []nativeRoute {
	routes := []nativeRoute{
		{http.MethodGet, BookViewPath, f.view},
		{http.MethodGet, BookViewStylesheetPath, bookViewStylesheet},
		{http.MethodGet, BookViewScriptPath, bookViewScript},
	}
	if submit, ok := f.service.(BookViewSubmitService); ok && !nativeServiceMissing(submit) {
		routes = append(routes, nativeRoute{http.MethodPost, BookViewPath, f.view})
	}
	return routes
}

func bookViewStylesheet(c *gin.Context) {
	data, err := bookViewAssets.ReadFile("assets/book-view.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func bookViewScript(c *gin.Context) {
	data, err := bookViewAssets.ReadFile("assets/book-view.js")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/javascript; charset=utf-8", data)
}

func (f *BookViewFrontend) view(c *gin.Context) {
	var result BookViewResult
	var err error
	if c.Request.Method == http.MethodPost {
		submit, ok := f.service.(BookViewSubmitService)
		if !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native book view POST capability is missing"))
			return
		}
		result, err = submit.SubmitBookViewPage(c.Request.Context(), c.Request)
	} else {
		result, err = f.service.LoadBookViewPage(c.Request.Context(), c.Request)
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, BookViewView{}) {
			unavailable(c, errors.New("native book view redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !bookViewStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("inconsistent native book view page status"))
		return
	}
	// Rendering a form without its complete service would create an active dead
	// end. Ignore dirty private forms in denied/locked/unavailable page outcomes.
	if result.View.Outcome == BookViewReady && result.View.ReplyForm != nil || result.View.Outcome == BookViewConfirm && result.View.Confirmation != nil {
		submit, ok := f.service.(BookViewSubmitService)
		if !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native book view form has no POST service"))
			return
		}
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderBookView(w, result.View) })
}

func bookViewStatusMatches(outcome BookViewOutcome, status int) bool {
	switch outcome {
	case BookViewReady, BookViewConfirm:
		return status == http.StatusOK
	case BookViewDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case BookViewLocked:
		return status == http.StatusForbidden
	case BookViewPending:
		return status == http.StatusServiceUnavailable
	case BookViewNotFound:
		return status == http.StatusNotFound
	default:
		return false
	}
}
