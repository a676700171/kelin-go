package main

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

type replySharedHandlerFingerprint struct {
	name    string
	pointer uintptr
}

func replySharedSnapshot(engine *gin.Engine) map[string]replySharedHandlerFingerprint {
	result := make(map[string]replySharedHandlerFingerprint)
	for _, route := range engine.Routes() {
		var pointer uintptr
		if route.HandlerFunc != nil {
			pointer = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
		result[route.Method+" "+route.Path] = replySharedHandlerFingerprint{route.Handler, pointer}
	}
	return result
}

func replySharedFixture(t *testing.T) (*nativeAccountForumReplyRegistrar, *gin.Engine, map[string]gin.HandlerFunc) {
	t.Helper()
	service := &httpapp.NativeForumReplyService{}
	front, err := frontend.NewBookRepliesFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	standalone := gin.New()
	if err := front.RegisterNativeRoutes(standalone); err != nil {
		t.Fatal(err)
	}
	common := make(map[string]gin.HandlerFunc)
	for _, route := range standalone.Routes() {
		switch route.Path {
		case frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath:
			common[route.Path] = route.HandlerFunc
		}
	}
	if len(common) != 4 {
		t.Fatal("actual standalone did not provide four common owners")
	}
	engine := gin.New()
	engine.GET(frontend.BookViewPath, func(*gin.Context) {})
	engine.GET(frontend.BookListPath, func(*gin.Context) {})
	engine.GET(frontend.MemberUserInfoPath, func(*gin.Context) {})
	engine.POST(frontend.MemberUserInfoPath, func(*gin.Context) {})
	return &nativeAccountForumReplyRegistrar{service: service, frontend: front}, engine, common
}

func replySharedSeedCommon(engine *gin.Engine, common map[string]gin.HandlerFunc) {
	for _, path := range []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath} {
		engine.GET(path, common[path])
	}
}

func replySharedAssertPriorOwners(t *testing.T, before map[string]replySharedHandlerFingerprint, engine *gin.Engine) {
	t.Helper()
	after := replySharedSnapshot(engine)
	for key, owner := range before {
		if after[key] != owner {
			t.Fatalf("existing detail/list/profile/shared owner replaced: %s", key)
		}
	}
}

func TestNativeForumRepliesFinalSharedAssetsCompleteCompositionAddsOnlyOwnedThree(t *testing.T) {
	r, engine, common := replySharedFixture(t)
	replySharedSeedCommon(engine, common)
	before := replySharedSnapshot(engine)
	service, front := r.service, r.frontend
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatalf("actual four-common shared composition failed: %v", err)
	}
	if len(engine.Routes()) != len(before)+3 || !r.service.ProfileReady || !r.service.RoutesInstalled || r.engine != engine || r.service != service || r.frontend != front {
		t.Fatal("shared registration broadened ownership or replaced the native stack")
	}
	replySharedAssertPriorOwners(t, before, engine)
	for _, pair := range []struct{ method, path string }{{http.MethodGet, frontend.BookRepliesPath}, {http.MethodPost, frontend.BookRepliesPath}, {http.MethodGet, frontend.BookRepliesStylesheetPath}} {
		if !nativeAccountForumReplyHasRoute(engine, pair.method, pair.path) {
			t.Fatalf("readiness omitted actual reply-owned route: %s %s", pair.method, pair.path)
		}
	}
	installed := replySharedSnapshot(engine)
	if err := r.RegisterNativeRoutes(engine); err == nil || !reflect.DeepEqual(installed, replySharedSnapshot(engine)) {
		t.Fatal("replay mutated the installed shared engine")
	}
}

func TestNativeForumRepliesFinalSharedAssetsAbsentCommonRetainsOriginalStandaloneBatch(t *testing.T) {
	r, engine, _ := replySharedFixture(t)
	before := replySharedSnapshot(engine)
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if len(engine.Routes()) != len(before)+7 || !r.service.RoutesInstalled || !r.service.ProfileReady {
		t.Fatal("none-common case lost original complete standalone behavior")
	}
	replySharedAssertPriorOwners(t, before, engine)
	for _, path := range []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath} {
		if !nativeAccountForumReplyHasRoute(engine, http.MethodGet, path) {
			t.Fatal("standalone common asset absent")
		}
	}
}

func TestNativeForumRepliesFinalSharedAssetsPartialForeignAndNonGETAreAtomic(t *testing.T) {
	for _, mode := range []string{"partial-one", "partial-three", "foreign-owner", "extra-post", "extra-head", "foreign-last-handler", "genuine-last-handler-with-prefix"} {
		t.Run(mode, func(t *testing.T) {
			r, engine, common := replySharedFixture(t)
			paths := []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath}
			for i, path := range paths {
				if mode == "partial-one" && i >= 1 || mode == "partial-three" && i >= 3 {
					continue
				}
				if path == frontend.StylesheetPath && mode == "foreign-owner" {
					engine.GET(path, func(*gin.Context) {})
					continue
				}
				if path == frontend.StylesheetPath && mode == "foreign-last-handler" {
					engine.GET(path, common[path], func(*gin.Context) {})
					continue
				}
				if path == frontend.StylesheetPath && mode == "genuine-last-handler-with-prefix" {
					engine.GET(path, func(*gin.Context) {}, common[path])
					continue
				}
				engine.GET(path, common[path])
			}
			if mode == "extra-post" {
				engine.POST(frontend.StylesheetPath, common[frontend.StylesheetPath])
			}
			if mode == "extra-head" {
				engine.HEAD(frontend.LoginLogoPath, common[frontend.LoginLogoPath])
			}
			before := replySharedSnapshot(engine)
			err := r.RegisterNativeRoutes(engine)
			if mode == "genuine-last-handler-with-prefix" {
				if err != nil || len(engine.Routes()) != len(before)+3 || !r.service.RoutesInstalled || !r.service.ProfileReady {
					t.Fatalf("genuine terminal owner rejected: %v", err)
				}
				replySharedAssertPriorOwners(t, before, engine)
			} else if err == nil || !reflect.DeepEqual(before, replySharedSnapshot(engine)) || r.engine != nil || r.service.RoutesInstalled || r.service.ProfileReady {
				t.Fatalf("foreign/partial/method rejection changed engine or readiness: %v", err)
			}
		})
	}
}

func TestNativeForumRepliesFinalSharedAssetsWholeTreeCollisionNeverInstallsPrefix(t *testing.T) {
	for _, mode := range []string{"reply-get", "reply-post", "reply-css", "none-common-wildcard"} {
		t.Run(mode, func(t *testing.T) {
			r, engine, common := replySharedFixture(t)
			if mode != "none-common-wildcard" {
				replySharedSeedCommon(engine, common)
			}
			switch mode {
			case "reply-get":
				engine.GET(frontend.BookRepliesPath, func(*gin.Context) {})
			case "reply-post":
				engine.POST(frontend.BookRepliesPath, func(*gin.Context) {})
			case "reply-css":
				engine.GET(frontend.BookRepliesStylesheetPath, func(*gin.Context) {})
			case "none-common-wildcard":
				engine.GET("/Template/unified/*foreign", func(*gin.Context) {})
			}
			before := replySharedSnapshot(engine)
			if err := r.RegisterNativeRoutes(engine); err == nil || !reflect.DeepEqual(before, replySharedSnapshot(engine)) || r.engine != nil || r.service.RoutesInstalled || r.service.ProfileReady {
				t.Fatal("whole-tree collision installed a reply prefix or readiness")
			}
		})
	}
}
