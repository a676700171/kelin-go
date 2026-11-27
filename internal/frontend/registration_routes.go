package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type RegistrationFrontend struct{ service RegistrationPageService }

func NewRegistrationFrontend(service RegistrationPageService) (*RegistrationFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native registration page service is required")
	}
	return &RegistrationFrontend{service: service}, nil
}

func (f *RegistrationFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native registration page service is required")
	}
	if r == nil {
		return errors.New("native registration engine is required")
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	common := 0
	for _, path := range []string{StylesheetPath, LoginLogoPath, LoginBackgroundPath} {
		if existing[http.MethodGet+" "+path] {
			common++
		}
	}
	if common == 0 {
		return registerNativeRoutes(r, f.nativeRoutes())
	}
	if common != 3 {
		return errors.New("native registration requires the complete Site asset batch")
	}
	// An existing Site owns its assets; add only this complete page/CSS batch.
	routes := f.nativeRoutes()
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native registration route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func (f *RegistrationFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, RegistrationPath, f.registration},
		{http.MethodPost, RegistrationPath, f.registration},
		{http.MethodGet, RegistrationStylesheetPath, registrationStylesheet},
	}
}

func registrationStylesheet(c *gin.Context) {
	data, err := registrationAssets.ReadFile("assets/registration.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func registrationStatusMatches(outcome RegistrationOutcome, status int) bool {
	switch outcome {
	case RegistrationForm, RegistrationCreated, RegistrationActivationSucceeded, RegistrationActivationFailed:
		return status == http.StatusOK
	case RegistrationWaiting:
		return status == http.StatusOK || status == http.StatusTooManyRequests
	case RegistrationClosed:
		return status == http.StatusOK || status == http.StatusForbidden
	case RegistrationDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case RegistrationPending:
		return status == http.StatusServiceUnavailable
	case RegistrationReviewRequired:
		return status == http.StatusOK || status == http.StatusConflict || status == http.StatusServiceUnavailable
	case RegistrationInvitationError, RegistrationRequiredFields, RegistrationEmailError,
		RegistrationCaptchaError, RegistrationUsernameFormat, RegistrationUsernameLength,
		RegistrationUsernameExists, RegistrationNicknameExists, RegistrationEmailExists:
		return status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	default:
		return false
	}
}

func (f *RegistrationFrontend) registration(c *gin.Context) {
	// Admission, writes, mail and activation stay in the real service for both
	// methods; this adapter neither parses credentials nor simulates success.
	result, err := f.service.LoadRegistrationPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, RegistrationView{}) {
			unavailable(c, errors.New("native registration redirect must carry a zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !registrationStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("inconsistent native registration page status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderRegistration(w, result.View)
	})
}
