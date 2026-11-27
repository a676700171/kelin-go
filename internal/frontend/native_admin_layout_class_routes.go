package frontend

import (
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type AdminLayoutClassFrontend struct{ service AdminLayoutClassPageService }

func NewAdminLayoutClassFrontend(service AdminLayoutClassPageService) (*AdminLayoutClassFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("admin layout real page/whole converter provider required")
	}
	return &AdminLayoutClassFrontend{service: service}, nil
}

func (f *AdminLayoutClassFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("admin layout provider/engine required")
	}
	var routes []nativeRoute
	for _, kind := range []AdminLayoutClassPageKind{AdminLayoutClassLayout, AdminLayoutClassAdd, AdminLayoutClassModify} {
		k := kind
		h := func(c *gin.Context) { f.page(c, k) }
		routes = append(routes, nativeRoute{http.MethodGet, adminLayoutClassPath(k), h})
		// Page_Load also receives the original same-page password confirmation.
		routes = append(routes, nativeRoute{http.MethodPost, adminLayoutClassPath(k), h})
	}
	shared := map[string]bool{StylesheetPath: true, HeaderInteractionScriptPath: true, LoginLogoPath: true, LoginBackgroundPath: true}
	for _, old := range r.Routes() {
		if shared[old.Path] {
			return registerMemberNativeRoutesWithSharedAssets(r, routes)
		}
	}
	prospective := append(append([]nativeRoute(nil), routes...), nativeRoute{http.MethodGet, StylesheetPath, frontendStylesheet}, nativeRoute{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction}, nativeRoute{http.MethodGet, LoginLogoPath, frontendLoginLogo}, nativeRoute{http.MethodGet, LoginBackgroundPath, frontendLoginBackground})
	if err := memberEditorPreflight(r, prospective); err != nil {
		return err
	}
	return registerNativeRoutes(r, routes)
}

func adminLayoutClassRedirect(raw string) error {
	return adminLayoutClassRedirectDepth(raw, 0)
}

func adminLayoutClassRedirectDepth(raw string, depth int) error {
	if depth > 4 {
		return errors.New("admin layout nested redirect too deep")
	}
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || layoutURLHasLegacyTarget(raw) {
		return errors.New("admin layout invalid native redirect")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || !adminLayoutClassID(q.Get("siteid"), true) {
		return errors.New("admin layout redirect actual site required")
	}
	for key := range q {
		switch strings.ToLower(key) {
		case "sid", "csrf", "token", "password", "needpassword", "logpass", "n", "passwd", "session", "sessionid":
			return errors.New("admin layout redirect carries credentials")
		}
	}
	if values := q["backurl"]; len(values) > 0 {
		if len(values) != 1 {
			return errors.New("admin layout duplicate redirect backurl")
		}
		if err := adminLayoutClassRedirectDepth(values[0], depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (f *AdminLayoutClassFrontend) page(c *gin.Context, kind AdminLayoutClassPageKind) {
	result, err := f.service.ResolveAdminLayoutClassPage(c.Request.Context(), c.Request, kind)
	if err != nil {
		unavailable(c, err)
		return
	}
	zero := reflect.DeepEqual(result.View, AdminLayoutClassPageView{})
	if p := result.Gate; p != nil {
		if result.Status != 200 && result.Status != 403 || !zero || result.RedirectURL != "" || result.ModuleUnavailable != nil || p.State != AdminLayoutClassAccessDenied && result.Status != 200 {
			unavailable(c, errors.New("admin layout standalone gate result mixed with private view"))
			return
		}
		respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderAdminLayoutClassGate(w, c.Request.Context(), kind, *p) })
		return
	}
	if p := result.ModuleUnavailable; p != nil {
		if kind == AdminLayoutClassLayout || result.Status != 200 || !zero || result.RedirectURL != "" || !p.Confirmed || adminLayoutClassScalar(reflect.ValueOf(p.TypeID)) != nil {
			unavailable(c, errors.New("admin layout original module terminal receipt invalid"))
			return
		}
		body := "\u529f\u80fd\u6a21\u5757ID:" + html.EscapeString(p.TypeID) + " \u53d6\u4e0d\u5230\u3002"
		respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { _, e := io.WriteString(w, body); return e })
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if (result.Status != 302 && result.Status != 303) || !zero {
			unavailable(c, errors.New("admin layout redirect requires zero private view"))
			return
		}
		if err = adminLayoutClassRedirect(result.RedirectURL); err != nil {
			unavailable(c, err)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if (result.Status == 401 || result.Status == 403) && zero {
		respondNativePage(c, result.Status, result.SetCookies, func(io.Writer) error { return nil })
		return
	}
	if (result.Status != 200 && result.Status != 400 && result.Status != 422) || result.View.Kind != kind {
		unavailable(c, errors.New("admin layout status/page mismatch"))
		return
	}
	if p := adminLayoutClassEditor(result.View); p != nil && p.Info == "OK" && result.Status != 200 {
		unavailable(c, errors.New("admin layout non-success status carries OK"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderAdminLayoutClassPage(w, c.Request.Context(), result.View, f.service)
	})
}
