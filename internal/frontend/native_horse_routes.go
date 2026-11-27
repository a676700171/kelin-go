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

type HorseFrontend struct{ service HorsePageService }

func NewHorseFrontend(service HorsePageService) (*HorseFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("horse actual original provider required")
	}
	return &HorseFrontend{service: service}, nil
}

func (f *HorseFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("horse provider and engine required")
	}
	var routes []nativeRoute
	for _, kind := range horseKinds {
		k := kind
		h := func(c *gin.Context) { f.page(c, k) }
		routes = append(routes, nativeRoute{http.MethodGet, horsePath(k), h})
		// Index POST is only the actual manager-password continuation; the
		// backend must reject unproven intent before any original action=del.
		if k == HorseIndex || k == HorseDoit || k == HorseConfig {
			routes = append(routes, nativeRoute{http.MethodPost, horsePath(k), h})
		}
	}
	shared := map[string]bool{StylesheetPath: true, HeaderInteractionScriptPath: true, LoginLogoPath: true, LoginBackgroundPath: true}
	for _, old := range r.Routes() {
		if shared[old.Path] {
			return registerMemberNativeRoutesWithSharedAssets(r, routes)
		}
	}
	prospective := append(append([]nativeRoute(nil), routes...),
		nativeRoute{http.MethodGet, StylesheetPath, frontendStylesheet},
		nativeRoute{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction},
		nativeRoute{http.MethodGet, LoginLogoPath, frontendLoginLogo},
		nativeRoute{http.MethodGet, LoginBackgroundPath, frontendLoginBackground})
	if err := memberEditorPreflight(r, prospective); err != nil {
		return err
	}
	return registerNativeRoutes(r, routes)
}

func horseRedirect(target string, depth int) error {
	if depth > 2 {
		return errors.New("horse redirect nesting exceeds limit")
	}
	if _, err := NativePageURL(target); err != nil {
		return err
	}
	if layoutURLHasLegacyTarget(target) {
		return errors.New("horse redirect legacy target")
	}
	u, err := url.Parse(target)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("horse invalid native redirect")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || !horseID(q.Get("siteid")) {
		return errors.New("horse redirect missing site context")
	}
	for key, values := range q {
		if len(values) != 1 {
			return errors.New("horse redirect duplicate field")
		}
		switch strings.ToLower(key) {
		case "n", "sid", "csrf", "token", "password", "passwd", "needpassword", "logpass", "session", "sessionid":
			return errors.New("horse redirect contains credentials")
		case "backurl":
			if err := horseRedirect("/"+strings.TrimPrefix(values[0], "/"), depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func ValidateHorsePageResult(result HorsePageResult, kind HorsePageKind) error {
	if horsePath(kind) == "" {
		return errors.New("horse result route unknown")
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if (result.Status != 302 && result.Status != 303) || !reflect.DeepEqual(result.View, HorsePageView{}) || result.Terminal != nil {
			return errors.New("horse redirect carries private or terminal view")
		}
		return horseRedirect(result.RedirectURL, 0)
	}
	if result.Terminal != nil {
		if !reflect.DeepEqual(result.View, HorsePageView{}) || result.Terminal.Page != kind {
			return errors.New("horse terminal carries ordinary view or wrong route")
		}
		if result.Status != 200 && result.Status != 400 && result.Status != 401 && result.Status != 403 && result.Status != 422 {
			return errors.New("horse terminal status unknown")
		}
		return ValidateHorseTerminalView(*result.Terminal)
	}
	if (result.Status == 401 || result.Status == 403) && reflect.DeepEqual(result.View, HorsePageView{}) {
		return nil
	}
	if result.Status != 200 && result.Status != 400 && result.Status != 422 || result.View.Kind != kind {
		return errors.New("horse result status/kind mismatch")
	}
	if o := horseOutcome(result.View); o != nil && o.Info == "OK" && result.Status != 200 {
		return errors.New("horse source OK requires success status")
	}
	return ValidateHorsePageView(result.View)
}

func (f *HorseFrontend) page(c *gin.Context, kind HorsePageKind) {
	result, err := f.service.ResolveHorsePage(c.Request.Context(), c.Request, kind)
	if err != nil {
		unavailable(c, err)
		return
	}
	if err := ValidateHorsePageResult(result, kind); err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" {
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.Terminal != nil {
		respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
			return RenderHorseTerminalWithShell(w, c.Request.Context(), *result.Terminal, f.service)
		})
		return
	}
	if result.Status == 401 || result.Status == 403 {
		respondNativePage(c, result.Status, result.SetCookies, func(io.Writer) error { return nil })
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderHorsePageWithWhole(w, c.Request.Context(), result.View, f.service)
	})
}
