package frontend

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type nativeRoute struct {
	method, path string
	handler      gin.HandlerFunc
}

// Frontend registers the available native pages with one shared asset route.
// Adding a page requires its real service; there is no optional fake fallback.
type Frontend struct {
	login  *LoginFrontend
	search *SearchFrontend
}

func NewFrontend(login LoginPageService, search SearchPageService) (*Frontend, error) {
	l, err := NewLoginFrontend(login)
	if err != nil {
		return nil, err
	}
	s, err := NewSearchFrontend(search)
	if err != nil {
		return nil, err
	}
	return &Frontend{login: l, search: s}, nil
}

func (f *Frontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || f.login == nil || f.search == nil {
		return errors.New("native frontend page services are required")
	}
	routes := append(f.login.nativeRoutes(), f.search.nativeRoutes()...)
	return registerNativeRoutes(r, routes)
}

func nativeServiceMissing(service any) bool {
	if service == nil {
		return true
	}
	v := reflect.ValueOf(service)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func registerNativeRoutes(r *gin.Engine, pages []nativeRoute) error {
	if r == nil {
		return errors.New("native frontend engine is required")
	}
	routes := append(append([]nativeRoute(nil), pages...),
		nativeRoute{http.MethodGet, StylesheetPath, frontendStylesheet},
		nativeRoute{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction},
		nativeRoute{http.MethodGet, LoginLogoPath, frontendLoginLogo},
		nativeRoute{http.MethodGet, LoginBackgroundPath, frontendLoginBackground})
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	// Check the entire batch before mutating the shared engine.
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native frontend route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func frontendStylesheet(c *gin.Context) {
	data, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func frontendLoginLogo(c *gin.Context) {
	data, err := files.ReadFile("assets/login-logo.gif")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "image/gif", data)
}

func frontendLoginBackground(c *gin.Context) {
	data, err := files.ReadFile("assets/login-background.jpg")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "image/jpeg", data)
}

func respondNativePage(c *gin.Context, status int, cookies []string, render func(io.Writer) error) {
	if status < 200 || status > 599 || status >= 300 && status < 400 ||
		status == http.StatusNoContent || status == http.StatusResetContent {
		unavailable(c, errors.New("invalid native page status"))
		return
	}
	for _, cookie := range cookies {
		if strings.ContainsAny(cookie, "\r\n") {
			unavailable(c, errors.New("invalid native page cookie line"))
			return
		}
		if _, err := http.ParseSetCookie(cookie); err != nil {
			unavailable(c, fmt.Errorf("invalid native page cookie: %w", err))
			return
		}
	}
	var body bytes.Buffer
	if err := render(&body); err != nil {
		unavailable(c, err)
		return
	}
	for _, cookie := range cookies {
		c.Writer.Header().Add("Set-Cookie", cookie)
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "same-origin")
	c.Data(status, "text/html; charset=utf-8", body.Bytes())
}
