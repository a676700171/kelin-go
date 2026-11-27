package main

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

func TestNativeHomepageSigninMountedIndexDescriptorUsesOnlyNativeOwner(t *testing.T) {
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	page := frontend.PageContext{SiteID: "1000", ClassID: "885"}
	combined := nativeAccountCombinedHomepageTargets{Signin: &r}
	if got, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), "Signin/index.aspx", page); err == nil || got != "" {
		t.Fatal("unmounted original index descriptor activated")
	}
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"Signin/index.aspx", "signin/index.html", "Signin/index.aspx?Action=Page&Mod=New&Mod2=del&id=00042"} {
		got, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
		u, parseErr := url.Parse(got)
		if err != nil || parseErr != nil || u.Path != frontend.SigninPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "885" || u.Query().Has("sid") {
			t.Fatalf("mounted index target unavailable: %v", err)
		}
		original, _ := url.Parse(raw)
		for key, values := range original.Query() {
			if u.Query().Get(key) != values[0] {
				t.Fatal("index descriptor changed original dispatch values")
			}
		}
	}
	for _, route := range engine.Routes() {
		if strings.Contains(route.Path, ".aspx") || route.Path == "/signin/index.html" {
			t.Fatal("stored descriptor was registered as a compatibility route")
		}
	}
	if calls != 0 || !nativeAccountHomepageSigninPair(engine) {
		t.Fatal("menu lookup performed business or lost actual route owners")
	}
}
