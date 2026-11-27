package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/staticassets"
)

// Frontend owns page registration; business services and Session are supplied
// by the configured backend. No historical router is used as a fallback.
type NativeRouteRegistrar interface {
	RegisterNativeRoutes(*gin.Engine) error
}

type nativeAdminShellFlow interface {
	ServeNativeAdminLogin(context.Context, *http.Request) (Response, error)
	ServeAdminCaptcha(context.Context, *http.Request) (Response, error)
	ServeNativeAdminIndex(context.Context, *http.Request) (Response, error)
	ServeNativeAdminTop(context.Context, *http.Request) (Response, error)
	ServeNativeAdminLeft(context.Context, *http.Request) (Response, error)
	ServeNativeAdminMid(context.Context, *http.Request) (Response, error)
	ServeNativeAdminCountTree(context.Context, *http.Request) (Response, error)
}

type nativeAdminDomainFlow interface {
	ServeNativeAdminDomain(context.Context, *http.Request) (Response, error)
}

type nativeAdminRegistrationPolicyFlow interface {
	ServeNativeAdminRegistrationPolicy(context.Context, *http.Request) (Response, error)
}

type nativeAdminDefaultsFlow interface {
	ServeNativeAdminDefaults(context.Context, *http.Request) (Response, error)
}

type nativeAdminRoute struct {
	serve   desktopAdminResponseFlow
	methods []string
}

func nativeAdminRoutes(backend LoginFlow) map[string]nativeAdminRoute {
	routes := make(map[string]nativeAdminRoute)
	for path, serve := range desktopAdminRoutes(backend) {
		routes[path] = nativeAdminRoute{serve, []string{http.MethodGet, http.MethodPost}}
	}
	if flow, ok := backend.(nativeAdminDefaultsFlow); ok {
		routes["/admin/sitedefaults.html"] = nativeAdminRoute{flow.ServeNativeAdminDefaults, []string{http.MethodGet, http.MethodPost}}
	}
	if flow, ok := backend.(nativeAdminDomainFlow); ok {
		routes["/admin/domain.html"] = nativeAdminRoute{flow.ServeNativeAdminDomain, []string{http.MethodGet, http.MethodPost}}
	}
	if flow, ok := backend.(nativeAdminRegistrationPolicyFlow); ok {
		routes["/admin/sms_close.html"] = nativeAdminRoute{flow.ServeNativeAdminRegistrationPolicy, []string{http.MethodGet, http.MethodPost}}
	}
	if flow, ok := backend.(nativeAdminShellFlow); ok {
		routes["/admin/login.html"] = nativeAdminRoute{flow.ServeNativeAdminLogin, []string{http.MethodGet, http.MethodPost}}
		get := map[string]desktopAdminResponseFlow{
			"/admin/captcha.gif":          flow.ServeAdminCaptcha,
			"/admin/index.html":           flow.ServeNativeAdminIndex,
			"/admin/top.html":             flow.ServeNativeAdminTop,
			"/admin/left.html":            flow.ServeNativeAdminLeft,
			"/admin/mid.html":             flow.ServeNativeAdminMid,
			"/visitecount/counttree.html": flow.ServeNativeAdminCountTree,
		}
		for path, serve := range get {
			routes[path] = nativeAdminRoute{serve, []string{http.MethodGet}}
		}
	}
	return routes
}

// NativeRouter is a separate Go request chain. It neither rewrites HTML into
// ASPX requests nor rewrites responses emitted by another router.
func NativeRouter(backend LoginFlow, frontend NativeRouteRegistrar) (router *gin.Engine, err error) {
	if backend == nil {
		return nil, errors.New("native backend is required")
	}
	defer func() {
		if failure := recover(); failure != nil {
			router, err = nil, fmt.Errorf("native route registration failed: %v", failure)
		}
	}()
	r := gin.New()
	r.RedirectTrailingSlash, r.RedirectFixedPath = false, false
	_ = r.SetTrustedProxies(nil)
	r.Use(func(c *gin.Context) {
		if strings.HasSuffix(strings.ToLower(c.Request.URL.Path), ".aspx") {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		defer func() {
			if failure := recover(); failure != nil {
				recordLegacyRequestPanic(c, failure)
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	})
	r.Use(bindOriginalIISClientIP())
	admin := nativeAdminRoutes(backend)
	for path, route := range admin {
		for _, method := range route.methods {
			r.Handle(method, path, func(c *gin.Context) { serveNativeAdminResult(c, route.serve) })
		}
	}
	if frontend != nil {
		if err := frontend.RegisterNativeRoutes(r); err != nil {
			return nil, err
		}
	}
	for _, route := range r.Routes() {
		if strings.Contains(strings.ToLower(route.Path), ".aspx") {
			return nil, fmt.Errorf("ASPX route is not permitted in native mode: %s", route.Path)
		}
	}
	r.NoRoute(func(c *gin.Context) {
		if route, ok := admin[strings.ToLower(c.Request.URL.Path)]; ok {
			for _, method := range route.methods {
				if c.Request.Method == method {
					serveNativeAdminResult(c, route.serve)
					return
				}
			}
		}
		if c.Request.Method == http.MethodGet {
			if data, kind, ok := staticassets.Read(c.Request.URL.Path); ok {
				c.Header("Cache-Control", "no-cache")
				c.Data(http.StatusOK, kind, data)
				return
			}
		}
		c.Status(http.StatusNotFound)
	})
	return r, nil
}

func serveNativeAdminResult(c *gin.Context, serve desktopAdminResponseFlow) {
	result, err := serve(c.Request.Context(), c.Request)
	if err != nil {
		recordLegacyRequestError(c, c.Request.URL.Path, "native-admin", err)
	}
	if err != nil || result.Status < 200 || result.Status > 599 {
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("FUNCTION_UNAVAILABLE\n"))
		c.Abort()
		return
	}
	for name, values := range result.Header {
		c.Writer.Header()[name] = append([]string(nil), values...)
	}
	c.Data(result.Status, result.Header.Get("Content-Type"), result.Body)
	c.Abort()
}
