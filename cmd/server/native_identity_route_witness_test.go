package main

import (
	"context"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

func TestNativeAccountIdentityRouteWitnessRequiresRealSettingsAndObservesEngine(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	witness, navigation, err := nativeAccountIdentityNavigation(settings)
	if err != nil || navigation.LegacyAdminPath != "admin" || navigation.AdminReturnPath != "/admin/siteinfo.html" {
		t.Fatal(navigation, err)
	}
	if installed, err := navigation.Installed(context.Background(), navigation.AdminReturnPath); err != nil || installed {
		t.Fatal("unregistered path advertised", installed, err)
	}
	engine := gin.New()
	engine.GET(navigation.AdminReturnPath, func(*gin.Context) {})
	if err := witness.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("missing real settings POST admitted")
	}
	engine.POST(navigation.AdminReturnPath, func(*gin.Context) {})
	if err := witness.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if installed, err := navigation.Installed(context.Background(), navigation.AdminReturnPath); err != nil || !installed {
		t.Fatal(installed, err)
	}
	if installed, err := navigation.Installed(context.Background(), "/admin/absent.html"); err != nil || installed {
		t.Fatal("guessed path advertised", installed, err)
	}
	if err := witness.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("repeat route observation admitted")
	}
}

func TestNativeAccountIdentityNavigationPreservesConfiguredOriginalAdminPath(t *testing.T) {
	path := "hjw"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_Admin_Path": &path})
	if err != nil {
		t.Fatal(err)
	}
	_, navigation, err := nativeAccountIdentityNavigation(settings)
	if err != nil || navigation.LegacyAdminPath != path {
		t.Fatal(navigation, err)
	}
	if _, _, err := nativeAccountIdentityNavigation(nil); err == nil {
		t.Fatal("missing settings admitted")
	}
}
