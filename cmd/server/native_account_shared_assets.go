package main

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

type nativeAccountFrontendFamily interface {
	RegisterNativeRoutes(*gin.Engine) error
	RegisterNativeRoutesWithSharedAssets(*gin.Engine) error
}

// Presence chooses the explicit entry; only that entry proves terminal owners.
// A partial or wrong-method set is never treated as an absent standalone set.
func registerNativeAccountFrontendFamily(engine *gin.Engine, family nativeAccountFrontendFamily) error {
	if engine == nil || family == nil {
		return errors.New("native frontend family and engine are required")
	}
	assets := map[string]bool{
		frontend.StylesheetPath:              false,
		frontend.HeaderInteractionScriptPath: false,
		frontend.LoginLogoPath:               false,
		frontend.LoginBackgroundPath:         false,
	}
	anyAsset := false
	for _, route := range engine.Routes() {
		if _, wanted := assets[route.Path]; !wanted {
			continue
		}
		anyAsset = true
		if route.Method != http.MethodGet {
			return errors.New("native shared frontend asset has a non-GET route")
		}
		assets[route.Path] = true
	}
	if !anyAsset {
		return family.RegisterNativeRoutes(engine)
	}
	for _, present := range assets {
		if !present {
			return errors.New("native shared frontend assets are incomplete")
		}
	}
	return family.RegisterNativeRoutesWithSharedAssets(engine)
}

// Adapt a frontend family to the final engine's existing shared asset owners.
type nativeAccountSharedFrontendRegistrar struct {
	family nativeAccountFrontendFamily
}

func (r nativeAccountSharedFrontendRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	return registerNativeAccountFrontendFamily(engine, r.family)
}
