package main

import (
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

type nativeAccountSharedAssetsSelectionProbe struct {
	standalone, shared int
	err                error
}

func (p *nativeAccountSharedAssetsSelectionProbe) RegisterNativeRoutes(*gin.Engine) error {
	p.standalone++
	return p.err
}
func (p *nativeAccountSharedAssetsSelectionProbe) RegisterNativeRoutesWithSharedAssets(*gin.Engine) error {
	p.shared++
	return p.err
}

func TestNativeAccountSharedAssetsSelectsExplicitEntryWithoutRetry(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	paths := []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath}
	rejected := errors.New("actual selected registrar rejected ownership")
	for count := 0; count <= len(paths); count++ {
		engine := gin.New()
		for _, path := range paths[:count] {
			engine.GET(path, func(*gin.Context) {})
		}
		probe := &nativeAccountSharedAssetsSelectionProbe{err: rejected}
		before := len(engine.Routes())
		err := registerNativeAccountFrontendFamily(engine, probe)
		if err == nil || len(engine.Routes()) != before {
			t.Fatal("selection swallowed a rejection or mutated the engine", count, err)
		}
		switch count {
		case 0:
			if err != rejected || probe.standalone != 1 || probe.shared != 0 {
				t.Fatal("empty set did not retain exact standalone error", probe, err)
			}
		case len(paths):
			if err != rejected || probe.shared != 1 || probe.standalone != 0 {
				t.Fatal("full presence did not delegate once to owner validation", probe, err)
			}
		default:
			if probe.shared != 0 || probe.standalone != 0 {
				t.Fatal("partial set reached a registrar or retried", count, probe)
			}
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodHead} {
		engine := gin.New()
		for _, path := range paths {
			engine.Handle(method, path, func(*gin.Context) {})
		}
		probe := &nativeAccountSharedAssetsSelectionProbe{}
		if registerNativeAccountFrontendFamily(engine, probe) == nil || probe.shared != 0 || probe.standalone != 0 {
			t.Fatal("wrong methods became absent or GET ownership", method, probe)
		}
	}
}

func TestNativeAccountSharedAssetsMissingEngineOrFamilyDoesNotDelegate(t *testing.T) {
	probe := &nativeAccountSharedAssetsSelectionProbe{}
	if registerNativeAccountFrontendFamily(nil, probe) == nil || probe.shared != 0 || probe.standalone != 0 {
		t.Fatal("missing engine reached a registrar")
	}
	engine := gin.New()
	if registerNativeAccountFrontendFamily(engine, nil) == nil || len(engine.Routes()) != 0 {
		t.Fatal("missing family changed the engine")
	}
}
