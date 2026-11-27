package frontend

import (
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type BookRepliesFrontend struct{ service BookRepliesPageService }

func NewBookRepliesFrontend(service BookRepliesPageService) (*BookRepliesFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native book replies page service is required")
	}
	return &BookRepliesFrontend{service: service}, nil
}

func (f *BookRepliesFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native book replies page service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *BookRepliesFrontend) nativeRoutes() []nativeRoute {
	routes := []nativeRoute{
		{http.MethodGet, BookRepliesPath, f.replies},
		{http.MethodGet, BookRepliesStylesheetPath, bookRepliesStylesheet},
	}
	if submit, ok := f.service.(BookRepliesSubmitService); ok && !nativeServiceMissing(submit) {
		routes = append(routes, nativeRoute{http.MethodPost, BookRepliesPath, f.replies})
	}
	return routes
}

func bookRepliesStylesheet(c *gin.Context) {
	data, err := bookRepliesAssets.ReadFile("assets/book-replies.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func bookRepliesStatusMatches(outcome BookViewOutcome, status int) bool {
	switch outcome {
	case BookViewReady:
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

func (f *BookRepliesFrontend) replies(c *gin.Context) {
	var result BookRepliesResult
	var err error
	if c.Request.Method == http.MethodPost {
		submit, ok := f.service.(BookRepliesSubmitService)
		if !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native book replies POST capability is missing"))
			return
		}
		result, err = submit.SubmitBookRepliesPage(c.Request.Context(), c.Request)
	} else {
		result, err = f.service.LoadBookRepliesPage(c.Request.Context(), c.Request)
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, BookRepliesView{}) {
			unavailable(c, errors.New("native book replies redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !bookRepliesStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("inconsistent native book replies page status"))
		return
	}
	if result.View.Success != nil && result.View.Success.Kind == BookRepliesSubmitted && c.Request.Method != http.MethodPost {
		unavailable(c, errors.New("native book replies success is a POST terminal result"))
		return
	}
	if result.View.Outcome == BookViewReady && (result.View.ReplyForm != nil || result.View.PasswordPrompt != nil) {
		submit, ok := f.service.(BookRepliesSubmitService)
		if !ok || nativeServiceMissing(submit) {
			unavailable(c, errors.New("native book replies form has no POST service"))
			return
		}
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderBookReplies(w, result.View)
	})
}
