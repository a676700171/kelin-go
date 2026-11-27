package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type NativeSelBankWAPFrontend struct{ service NativeSelBankWAPPageService }

func NewNativeSelBankWAPFrontend(service NativeSelBankWAPPageService) (*NativeSelBankWAPFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("selbank requires its real common-admission display provider")
	}
	return &NativeSelBankWAPFrontend{service: service}, nil
}

func nativeSelBankWAPRouteOverlap(existing, target string) bool {
	old, next := strings.Split(existing, "/"), strings.Split(target, "/")
	for i, segment := range old {
		if strings.HasPrefix(segment, "*") {
			return true
		}
		if i >= len(next) || segment != next[i] && !strings.HasPrefix(segment, ":") {
			return false
		}
	}
	return len(old) == len(next)
}

func (f *NativeSelBankWAPFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("selbank requires its provider and engine")
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	common := 0
	for _, asset := range []string{StylesheetPath, HeaderInteractionScriptPath, LoginLogoPath, LoginBackgroundPath} {
		if existing[http.MethodGet+" "+asset] {
			common++
		}
	}
	if common != 0 && common != 4 {
		return errors.New("selbank requires the whole existing common asset batch")
	}
	routes := []nativeRoute{{http.MethodGet, NativeSelBankWAPPath, f.page}, {http.MethodPost, NativeSelBankWAPPath, f.page}, {http.MethodGet, NativeSelBankWAPStylesheetPath, f.stylesheet}}
	prospective := append([]nativeRoute(nil), routes...)
	if common == 0 {
		prospective = append(prospective,
			nativeRoute{http.MethodGet, StylesheetPath, frontendStylesheet},
			nativeRoute{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction},
			nativeRoute{http.MethodGet, LoginLogoPath, frontendLoginLogo},
			nativeRoute{http.MethodGet, LoginBackgroundPath, frontendLoginBackground})
	}
	for _, old := range r.Routes() {
		for _, route := range prospective {
			if old.Method == route.method && nativeSelBankWAPRouteOverlap(old.Path, route.path) {
				return fmt.Errorf("selbank native route conflicts: %s %s", route.method, route.path)
			}
		}
	}
	if common == 0 {
		return registerNativeRoutes(r, routes)
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func (f *NativeSelBankWAPFrontend) stylesheet(c *gin.Context) {
	data, err := nativeSelBankWAPFiles.ReadFile("assets/native-selbank-wap.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func nativeSelBankWAPRedirect(raw string) error {
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	if layoutURLHasLegacyTarget(raw) {
		return errors.New("selbank redirect cannot target a legacy page")
	}
	u, err := url.Parse(raw)
	if err != nil || u.RawPath != "" || u.Fragment != "" {
		return errors.New("selbank redirect is invalid")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") == "" {
		return errors.New("selbank redirect lacks actual site context")
	}
	site, err := strconv.ParseInt(query.Get("siteid"), 10, 64)
	if err != nil || site <= 0 || strconv.FormatInt(site, 10) != query.Get("siteid") {
		return errors.New("selbank redirect site context is invalid")
	}
	for key := range query {
		switch strings.ToLower(key) {
		case "sid", "csrf", "token", "password", "passwd", "session", "sessionid":
			return errors.New("selbank redirect carries credentials")
		}
	}
	return nil
}

func (f *NativeSelBankWAPFrontend) page(c *gin.Context) {
	result, err := f.service.ResolveNativeSelBankWAP(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if (result.Status != http.StatusFound && result.Status != http.StatusSeeOther) || !reflect.DeepEqual(result.View, NativeSelBankWAPView{}) {
			unavailable(c, errors.New("selbank redirect requires actual 302/303 and zero private view"))
			return
		}
		if err := nativeSelBankWAPRedirect(result.RedirectURL); err != nil {
			unavailable(c, err)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if (result.Status == http.StatusUnauthorized || result.Status == http.StatusForbidden) && reflect.DeepEqual(result.View, NativeSelBankWAPView{}) {
		// Preserve a common provider's actual empty denial; do not invent a
		// selector-specific gate, expose an account balance, or label it READY.
		respondNativePage(c, result.Status, result.SetCookies, func(io.Writer) error { return nil })
		return
	}
	if result.Status != http.StatusOK {
		unavailable(c, errors.New("selbank normal display requires actual status 200"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderNativeSelBankWAPPage(w, result.View) })
}
