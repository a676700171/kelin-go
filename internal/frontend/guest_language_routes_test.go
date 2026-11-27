package frontend

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type guestLanguageRouteService func(context.Context, *http.Request) (GuestLanguageResult, error)

func (s guestLanguageRouteService) LoadGuestLanguagePage(ctx context.Context, r *http.Request) (GuestLanguageResult, error) {
	return s(ctx, r)
}

func TestGuestLanguageRouteIsNativeGetAndUsesResolvedDisplayView(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := guestLanguageRouteService(func(_ context.Context, r *http.Request) (GuestLanguageResult, error) {
		if r.URL.Path != GuestLanguagePath {
			t.Fatalf("service path = %q", r.URL.Path)
		}
		return GuestLanguageResult{Status: http.StatusOK, View: guestLanguageFixture("1")}, nil
	})
	page, err := NewGuestLanguageFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	if err := page.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, GuestLanguagePath+"?siteid=1000", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "<p><b>请选择:</b><br/>") || !strings.Contains(response.Body.String(), "/wapindex.html?classid=0&amp;sid=-1-29-0-804-360&amp;siteid=1000") {
		t.Fatalf("guest language route = %d: %s", response.Code, response.Body.String())
	}
	post := httptest.NewRecorder()
	router.ServeHTTP(post, httptest.NewRequest(http.MethodPost, GuestLanguagePath, strings.NewReader("x=y")))
	if post.Code != http.StatusNotFound {
		t.Fatalf("unexpected guest language method route: %d", post.Code)
	}
}

func TestGuestLanguageRoutePreflightDoesNotPartiallyRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := guestLanguageRouteService(func(context.Context, *http.Request) (GuestLanguageResult, error) {
		return GuestLanguageResult{Status: http.StatusOK, View: guestLanguageFixture("1")}, nil
	})
	page, err := NewGuestLanguageFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET(GuestLanguagePath, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	before := len(router.Routes())
	if err := page.RegisterNativeRoutes(router); err == nil || len(router.Routes()) != before {
		t.Fatal("duplicate guest language registration partially mutated the engine")
	}
}
