package httpapp

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/staticassets"
)

// NativeApplication composes actual native registrars without requiring an old
// LoginFlow or constructing a Page runtime. It does not add missing modules.
func NativeApplication(registrars ...NativeRouteRegistrar) (router *gin.Engine, err error) {
	if len(registrars) == 0 {
		return nil, errors.New("native application registrars are required")
	}
	for _, registrar := range registrars {
		if nativeMemberLoginMissing(registrar) {
			return nil, errors.New("native application registrar is missing")
		}
	}
	defer func() {
		if failure := recover(); failure != nil {
			router, err = nil, fmt.Errorf("native application route registration failed: %v", failure)
		}
	}()
	r := gin.New()
	r.RedirectTrailingSlash, r.RedirectFixedPath = false, false
	_ = r.SetTrustedProxies(nil)
	r.Use(func(c *gin.Context) {
		if strings.Contains(strings.ToLower(c.Request.URL.Path), ".aspx") {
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
		for _, failure := range c.Errors {
			recordLegacyRequestError(c, c.FullPath(), nativeRequestFailureStage(failure.Err), failure.Err)
		}
	})
	r.Use(bindOriginalIISClientIP())
	for _, registrar := range registrars {
		if err := registrar.RegisterNativeRoutes(r); err != nil {
			return nil, err
		}
	}
	for _, route := range r.Routes() {
		if strings.Contains(strings.ToLower(route.Path), ".aspx") {
			return nil, fmt.Errorf("ASPX route is not permitted in native application: %s", route.Path)
		}
	}
	r.NoRoute(func(c *gin.Context) {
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

// Follow joined errors to the deepest typed stage without logging error text,
// request values, SQL, cookies or credentials.
func nativeRequestFailureStage(failure error) string {
	stage, deepest, remaining := "native-page", -1, 64
	var visit func(error, int)
	visit = func(err error, depth int) {
		if err == nil || remaining == 0 || depth > 32 {
			return
		}
		remaining--
		current := ""
		switch e := err.(type) {
		case *NativeHomepageError:
			current = e.Stage
		case *NativeMemberLoginError:
			current = e.Stage
		case *NativeMemberPageSourceError:
			current = e.Stage
		case *NativeMemberVisitError:
			current = e.Stage
		case *NativeRegistrationError:
			if e == nil {
				return
			}
			switch e.Stage {
			case "request", "common native admission and Visit",
				"selected latest registration policy", "native activation",
				"original-order admission", "selected native creation sequence",
				"successful captcha and CSRF consumption", "original native auto-login",
				"registration OK mail boundary":
				current = e.Stage
			}
		case *NativePasswordRecoveryError:
			if e == nil {
				return
			}
			switch e.Stage {
			case "dependencies", "request", "shared native page admission",
				"native POST/CSRF binding", "site-local match and original SID write",
				"recovery mail after SID mutation",
				"site-local rank/email match and original password write",
				"password mail after reset":
				current = e.Stage
			}
		}
		if current != "" && depth >= deepest {
			stage, deepest = current, depth
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, child := range joined.Unwrap() {
				visit(child, depth+1)
			}
		} else {
			visit(errors.Unwrap(err), depth+1)
		}
	}
	visit(failure, 0)
	return stage
}
