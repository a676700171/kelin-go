package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type PasswordRecoveryFrontend struct{ service PasswordRecoveryPageService }

func NewPasswordRecoveryFrontend(service PasswordRecoveryPageService) (*PasswordRecoveryFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native password recovery page service is required")
	}
	return &PasswordRecoveryFrontend{service: service}, nil
}

func (f *PasswordRecoveryFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native password recovery page service is required")
	}
	if r == nil {
		return errors.New("native password recovery engine is required")
	}
	routes := f.nativeRoutes()
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	// The complete Site layer owns common assets. Validate this entire five-
	// route batch before touching its engine, without appending common routes.
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native password recovery route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func (f *PasswordRecoveryFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, PasswordRecoveryPath, f.recovery},
		{http.MethodPost, PasswordRecoveryPath, f.recovery},
		{http.MethodGet, PasswordRecoveryGeneralPath, f.recovery},
		{http.MethodPost, PasswordRecoveryGeneralPath, f.recovery},
		{http.MethodGet, PasswordRecoveryStylesheetPath, passwordRecoveryStylesheet},
	}
}

func passwordRecoveryStylesheet(c *gin.Context) {
	data, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func passwordRecoveryStatusMatches(outcome PasswordRecoveryOutcome, status int) bool {
	switch outcome {
	case PasswordRecoveryForm, PasswordRecoveryMailAttempted, PasswordRecoveryResetConfirmed:
		return status == http.StatusOK
	case PasswordRecoveryRequired, PasswordRecoveryNotFound:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	case PasswordRecoveryExpired:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusGone
	case PasswordRecoveryDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case PasswordRecoveryPending:
		return status == http.StatusServiceUnavailable
	case PasswordRecoveryReviewRequired:
		return status == http.StatusOK || status == http.StatusConflict || status == http.StatusServiceUnavailable
	default:
		return false
	}
}

func (f *PasswordRecoveryFrontend) recovery(c *gin.Context) {
	// The service owns both methods, Host selection and every mail/reset effect.
	// The adapter never consumes form bodies or invents a recovery result.
	result, err := f.service.LoadPasswordRecoveryPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, PasswordRecoveryView{}) {
			unavailable(c, errors.New("native password recovery redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !passwordRecoveryStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("inconsistent native password recovery page status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderPasswordRecovery(w, result.View)
	})
}
