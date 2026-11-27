package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"kelin-go/internal/httpapp"

	"github.com/gin-gonic/gin"
)

type nativeCandidateRegistrar func(*gin.Engine) error

func (f nativeCandidateRegistrar) RegisterNativeRoutes(r *gin.Engine) error { return f(r) }

func TestConfiguredNativeSiteOnlyUsesExplicitRegistrars(t *testing.T) {
	if _, err := configuredNativeSiteHandler(nil, nil, "", ""); err == nil {
		t.Fatal("native candidate silently selected historical application")
	}
	h, err := configuredNativeSiteHandler([]httpapp.NativeRouteRegistrar{nativeCandidateRegistrar(func(r *gin.Engine) error {
		r.GET("/native-probe.html", func(c *gin.Context) { c.String(200, "native probe") })
		return nil
	})}, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path   string
		status int
	}{{"/native-probe.html", 200}, {"/waplogout.html", 404}, {"/waplogout.aspx", 404}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.status || w.Header().Get("Location") != "" {
			t.Fatalf("candidate fell back outside explicit module: %s %d", tc.path, w.Code)
		}
	}
}
