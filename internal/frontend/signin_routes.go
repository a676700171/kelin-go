package frontend

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type SigninFrontend struct{ service SigninPageService }

func NewSigninFrontend(service SigninPageService) (*SigninFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("real native signin service is required")
	}
	return &SigninFrontend{service: service}, nil
}
func (f *SigninFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, SigninPath, f.page}, {http.MethodPost, SigninPath, f.page}}
}
func (f *SigninFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("real native signin service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

// Requires the separately sealed shared-assets helper, not a copied/repaired
// generic registrar. Startup registration remains serial and conflict-failing.
func (f *SigninFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("real native signin service is required")
	}
	return registerMemberNativeRoutesWithSharedAssets(r, f.nativeRoutes())
}
func signinRedirect(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(value, "\r\n\x00\\") {
		return false
	}
	if u.Path != LoginPath && u.Path != GeneralLoginPath && u.Path != MyFilePath && u.Path != "/wapindex.html" && u.Path != SigninPath {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key, values := range q {
		if len(values) != 1 {
			return false
		}
		switch key {
		case "siteid", "classid":
			if !signinNumber(values[0]) {
				return false
			}
		case "sid":
			if (u.Path != LoginPath && u.Path != GeneralLoginPath) || values[0] == "" || strings.ContainsAny(values[0], "\r\n\x00\\") {
				return false
			}
		case "Action":
			if u.Path != SigninPath || values[0] != "index" {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func (f *SigninFrontend) page(c *gin.Context) {
	// No frontend dispatch into a second legacy request owner. Resolve sees the
	// actual method and raw query/form once, including Mod2=del on a GET.
	result, err := f.service.ResolveSigninPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, errors.New("native signin service unavailable"))
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, SigninView{}) || !signinRedirect(result.RedirectURL) {
			unavailable(c, errors.New("native signin redirect unavailable"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	valid := result.Status == http.StatusOK
	if result.View.Outcome == SigninDenied {
		valid = result.Status == http.StatusUnauthorized || result.Status == http.StatusForbidden
	}
	if result.View.Outcome == SigninInvalid {
		valid = valid || result.Status == http.StatusBadRequest || result.Status == http.StatusUnprocessableEntity
	}
	if !valid {
		unavailable(c, errors.New("native signin status unavailable"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderSignin(w, result.View) })
}
