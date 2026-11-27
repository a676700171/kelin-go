package main

import (
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

type nativeAdminUserAddMainRoutesFixture struct{ incomplete bool }

func (f nativeAdminUserAddMainRoutesFixture) RegisterNativeRoutes(engine *gin.Engine) error {
	engine.GET(frontend.AdminUserAddPath, func(*gin.Context) {})
	if !f.incomplete {
		engine.POST(frontend.AdminUserAddPath, func(*gin.Context) {})
		engine.GET(frontend.AdminUserEditorsCSSPath, func(*gin.Context) {})
		engine.GET(frontend.AdminUserEditorsJSPath, func(*gin.Context) {})
	}
	return nil
}

func TestNativeAdminUserAddFinalMainAdvertisesOnlyActualCompleteBatch(t *testing.T) {
	for _, incomplete := range []bool{false, true} {
		registrar := &nativeAccountAdminUserAddRegistrar{frontend: nativeAdminUserAddMainRoutesFixture{incomplete: incomplete}}
		if target, ready := registrar.NativeAdminUserAddURL(1000); target != "" || ready {
			t.Fatal("unregistered add capability advertised")
		}
		engine := gin.New()
		err := registrar.RegisterNativeRoutes(engine)
		if incomplete {
			if err == nil {
				t.Fatal("incomplete route batch accepted")
			}
			if target, ready := registrar.NativeAdminUserAddURL(1000); target != "" || ready {
				t.Fatal("failed batch advertised an add URL")
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			target, ready := registrar.NativeAdminUserAddURL(1000)
			u, err := url.Parse(target)
			if err != nil || !ready || u.Path != frontend.AdminUserAddPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "0" || u.Query().Has("sid") {
				t.Fatal("actual add target lost source context")
			}
			if _, ready := registrar.NativeAdminUserAddURL(0); ready {
				t.Fatal("invalid site advertised")
			}
			if err := registrar.RegisterNativeRoutes(engine); err == nil {
				t.Fatal("second registration admitted")
			}
		}
	}
}

func TestNativeAdminUserAddFinalMainRejectsMissingQualifiedDependencies(t *testing.T) {
	registrar, err := nativeAccountAdminUserAddRoutes(httpapp.NativeMemberPages{}, repository.NativeAdminDirectPool{}, nil, nil, auth.WAPCultureSteps{}, auth.NativeMemberPasswordGate{}, nil)
	if err == nil || registrar != nil {
		t.Fatal("missing native stack published an add registrar")
	}
	var zero *nativeAccountAdminUserAddRegistrar
	if err := zero.RegisterNativeRoutes(gin.New()); err == nil {
		t.Fatal("nil add registrar accepted")
	}
	if target, ready := zero.NativeAdminUserAddURL(1000); target != "" || ready {
		t.Fatal("nil registrar advertised an add target")
	}
	if err := (&nativeAccountAdminUserAddRegistrar{}).RegisterNativeRoutes(gin.New()); err == nil {
		t.Fatal("missing add frontend accepted")
	}
}
