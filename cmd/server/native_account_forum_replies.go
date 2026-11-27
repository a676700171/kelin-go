package main

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAccountForumReplyRegistrar struct {
	service  *httpapp.NativeForumReplyService
	frontend *frontend.BookRepliesFrontend
	engine   *gin.Engine
}

func nativeAccountForumReplyHasRoute(engine *gin.Engine, method, path string) bool {
	if engine == nil {
		return false
	}
	for _, route := range engine.Routes() {
		if route.Method == method && route.Path == path {
			return true
		}
	}
	return false
}

func nativeAccountForumReplySameHandler(actual, expected gin.RouteInfo) bool {
	return actual.Method == expected.Method && actual.Path == expected.Path && actual.Handler == expected.Handler &&
		actual.HandlerFunc != nil && expected.HandlerFunc != nil &&
		reflect.ValueOf(actual.HandlerFunc).Pointer() == reflect.ValueOf(expected.HandlerFunc).Pointer()
}

func nativeAccountForumReplyPreflight(engine *gin.Engine, routes []gin.RouteInfo) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("native reply route tree conflicts")
		}
	}()
	probe := gin.New()
	probe.Use(engine.Handlers...)
	for _, route := range engine.Routes() {
		probe.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	for _, route := range routes {
		probe.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	return nil
}

func (r *nativeAccountForumReplyRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.service == nil || r.frontend == nil || engine == nil || r.engine != nil || r.service.RoutesInstalled ||
		!nativeAccountForumReplyHasRoute(engine, http.MethodGet, frontend.BookViewPath) ||
		!nativeAccountForumReplyHasRoute(engine, http.MethodGet, frontend.BookListPath) ||
		!nativeAccountForumReplyHasRoute(engine, http.MethodGet, frontend.MemberUserInfoPath) ||
		!nativeAccountForumReplyHasRoute(engine, http.MethodPost, frontend.MemberUserInfoPath) {
		return errors.New("native reply requires the same installed detail/list/profile owners")
	}
	// Obtain the actual bound handlers without executing pages or making a
	// second service. Shared asset ownership is the exact final Gin handler.
	standalone := gin.New()
	if err := r.frontend.RegisterNativeRoutes(standalone); err != nil {
		return err
	}
	common := []string{frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath}
	pairs := []struct{ method, path string }{
		{http.MethodGet, frontend.BookRepliesPath}, {http.MethodPost, frontend.BookRepliesPath},
		{http.MethodGet, frontend.BookRepliesStylesheetPath},
		{http.MethodGet, frontend.StylesheetPath}, {http.MethodGet, frontend.HeaderInteractionScriptPath},
		{http.MethodGet, frontend.LoginLogoPath}, {http.MethodGet, frontend.LoginBackgroundPath},
	}
	actual := make(map[string]gin.RouteInfo)
	for _, route := range standalone.Routes() {
		actual[route.Method+" "+route.Path] = route
	}
	if len(actual) != len(pairs) {
		return errors.New("native reply standalone batch differs")
	}
	for _, pair := range pairs {
		route, found := actual[pair.method+" "+pair.path]
		if !found || route.HandlerFunc == nil || route.Handler == "" {
			return errors.New("native reply actual handler missing")
		}
	}
	isCommon := make(map[string]bool)
	for _, path := range common {
		isCommon[path] = true
	}
	shared := 0
	for _, route := range engine.Routes() {
		if !isCommon[route.Path] {
			continue
		}
		if route.Method != http.MethodGet || !nativeAccountForumReplySameHandler(route, actual[http.MethodGet+" "+route.Path]) {
			return errors.New("native reply shared common asset has a foreign owner or method")
		}
		shared++
	}
	if shared != 0 && shared != len(common) {
		return errors.New("native reply shared common asset batch is partial")
	}
	install := make([]gin.RouteInfo, 0, len(pairs))
	for _, pair := range pairs {
		if shared != 0 && isCommon[pair.path] {
			continue
		}
		install = append(install, actual[pair.method+" "+pair.path])
	}
	// Probe the whole shared Gin wildcard tree before mutating the engine.
	if err := nativeAccountForumReplyPreflight(engine, install); err != nil {
		return err
	}
	for _, route := range install {
		engine.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	installed := make(map[string]gin.RouteInfo)
	for _, route := range engine.Routes() {
		installed[route.Method+" "+route.Path] = route
	}
	for _, pair := range pairs {
		if !nativeAccountForumReplySameHandler(installed[pair.method+" "+pair.path], actual[pair.method+" "+pair.path]) {
			return errors.New("native reply complete actual handler batch was not installed")
		}
	}
	r.service.ProfileReady = true
	r.service.RoutesInstalled = true
	r.engine = engine
	return nil
}

func nativeAccountForumReplies(public httpapp.NativeForumPublicService, pool repository.NativeAdminDirectPool, gate auth.NativeMemberPasswordGate, now func() time.Time) (*httpapp.NativeForumReplyService, *nativeAccountForumReplyRegistrar, error) {
	if public.Sessions == nil || public.Visits == nil || public.Pages.Application == nil || public.Authority == nil || now == nil {
		return nil, nil, auth.ErrNativeForumReply
	}
	schema, err := repository.CaptureNativeForumReplySchema(context.Background(), pool)
	if err != nil {
		return nil, nil, err
	}
	service := &httpapp.NativeForumReplyService{Public: public, Storage: repository.NativeForumReplyRepository{Pool: pool, Schema: schema},
		Content: httpapp.NativeForumReplyContentProducer{}, Cache: httpapp.NewNativeForumReplyCache(public.Pages.Application), PasswordGate: gate,
		Now: func() (time.Time, error) { return now().In(legacy.Shanghai()), nil },
		Random: func() (*legacy.FrameworkRandom, error) {
			return legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
		},
		Presentation: httpapp.NativeForumReplyOriginalPresentation{Matching: public.Pages.Matching}}
	front, err := frontend.NewBookRepliesFrontend(service)
	if err != nil {
		return nil, nil, err
	}
	return service, &nativeAccountForumReplyRegistrar{service: service, frontend: front}, nil
}
