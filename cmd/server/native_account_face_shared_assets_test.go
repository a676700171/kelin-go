package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

func TestNativeFaceSharedCompositionMountsOnlyOwnedAssets(t *testing.T) {
	for _, shared := range []bool{false, true} {
		engine := rankRulesMainTestEngine()
		if shared {
			if err := rankRulesMainTestRegistrar(t).RegisterNativeRoutes(engine); err != nil {
				t.Fatal(err)
			}
		}
		before := len(engine.Routes())
		adapter := nativeAccountSharedFrontendRegistrar{frontend.BookRepliesFaceAssetsFrontend{}}
		if err := adapter.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		added := 6
		if shared {
			added = 2
		}
		if len(engine.Routes()) != before+added {
			t.Fatal("unexpected asset composition")
		}
		for _, path := range []string{frontend.BookRepliesFaceStylesheetPath, frontend.BookRepliesFaceScriptPath} {
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
			if recorder.Code != http.StatusOK || recorder.Body.Len() == 0 || recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("actual Face asset handler missing")
			}
		}
		before = len(engine.Routes())
		if err := adapter.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before {
			t.Fatal("asset replay was not rejected atomically")
		}
	}
}

func TestNativeFaceSharedCompositionRejectsMissingOrForeignOwners(t *testing.T) {
	noop := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	for _, fixture := range []string{"nil", "partial", "foreign", "wrong-method", "face-collision"} {
		t.Run(fixture, func(t *testing.T) {
			engine := gin.New()
			switch fixture {
			case "nil":
				engine = nil
			case "partial":
				engine.GET(frontend.StylesheetPath, noop)
			case "foreign":
				for _, path := range []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath} {
					engine.GET(path, noop)
				}
			case "wrong-method":
				engine.POST(frontend.StylesheetPath, noop)
			case "face-collision":
				engine = rankRulesMainTestEngine()
				if err := rankRulesMainTestRegistrar(t).RegisterNativeRoutes(engine); err != nil {
					t.Fatal(err)
				}
				engine.GET(frontend.BookRepliesFaceScriptPath, noop)
			}
			before := 0
			if engine != nil {
				before = len(engine.Routes())
			}
			adapter := nativeAccountSharedFrontendRegistrar{frontend.BookRepliesFaceAssetsFrontend{}}
			if err := adapter.RegisterNativeRoutes(engine); err == nil {
				t.Fatal("invalid composition accepted")
			}
			if engine != nil && len(engine.Routes()) != before {
				t.Fatal("invalid composition mutated the final engine")
			}
		})
	}
}
