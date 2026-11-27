package main

import (
	"context"
	"errors"
	"fmt"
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

type nativeAccountWaBaoPresentationFactory func(httpapp.NativeMemberPages, *httpapp.NativeMemberVisitExecutor, repository.NativeAdminDirectPool, func() time.Time) (httpapp.NativeWaBaoPresentationSource, error)

func nativeAccountWaBaoMemberPresentation(pages httpapp.NativeMemberPages, visits *httpapp.NativeMemberVisitExecutor, pool repository.NativeAdminDirectPool, now func() time.Time) (httpapp.NativeWaBaoPresentationSource, error) {
	if now == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	return httpapp.NewNativeWaBaoMemberPresentation(pages, visits, repository.NativeWaBaoPresentationRepository{Pool: pool})
}

type nativeAccountWaBaoDependencies struct {
	Requests      httpapp.NativeWaBaoRequestSource
	Management    httpapp.NativeWaBaoManagerSource
	Presentation  httpapp.NativeWaBaoPresentationSource
	WholeBody     *httpapp.NativeGamesPagePresentation
	ModuleTargets httpapp.NativeHomepageModuleTargetSource
	Business      auth.NativeWaBaoBusiness
}

type nativeAccountWaBaoRegistrar struct {
	dependencies nativeAccountWaBaoDependencies
	engine       *gin.Engine
	handlers     map[string]uintptr
	service      *httpapp.NativeWaBaoService
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountWaBaoRegistrar)(nil)

func nativeAccountWaBaoMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

// Missing optional presentation does not publish game routes. A supplied factory
// must return the real shared services; no production fallback is constructed.
func nativeAccountWaBaoRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, gate auth.NativeMemberPasswordGate, visits *httpapp.NativeMemberVisitExecutor, now func() time.Time, factory nativeAccountWaBaoPresentationFactory) (*nativeAccountWaBaoRegistrar, error) {
	if factory == nil {
		return nil, nil
	}
	if pages.Application == nil || sessions == nil || visits == nil || now == nil || gate.Now == nil ||
		pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 || pool.Binding.ServerUUID == "" || pool.Binding.Schema == "" || pool.Binding.Actor == "" {
		return nil, errors.New("native waBao requires the real shared member pages, password gate, Visit and bound pools")
	}
	presentation, err := factory(pages, visits, pool, now)
	if err != nil {
		return nil, err
	}
	if nativeAccountWaBaoMissing(presentation) {
		return nil, auth.ErrNativeWaBaoDependency
	}
	ads, ok := presentation.(httpapp.NativeWaBaoIndexAdSource)
	if !ok || nativeAccountWaBaoMissing(ads) {
		return nil, auth.ErrNativeWaBaoDependency
	}
	store := repository.NativeWaBaoRepository{DB: pool.CommandDB}
	return &nativeAccountWaBaoRegistrar{dependencies: nativeAccountWaBaoDependencies{
		Requests: httpapp.NativeWaBaoMemberSource{Members: pages, Sessions: sessions, IndexAds: ads,
			Actions: repository.NativeForumDetailActionRepository{DB: pool.ReadDB, Timeout: pool.Timeout, Binding: pool.Binding}},
		Management: httpapp.NativeWaBaoMemberManager{Gate: gate}, Presentation: presentation,
		Business: auth.NativeWaBaoBusiness{Store: store, Effects: repository.NativeWaBaoSQLEffects{Repository: store}, TickCount: legacy.EnvironmentTickCount},
	}}, nil
}

func nativeAccountWaBaoRouteKeys() map[string]bool {
	keys := make(map[string]bool, 13)
	for _, page := range []frontend.WaBaoPage{frontend.WaBaoIndex, frontend.WaBaoDoit, frontend.WaBaoInfo,
		frontend.WaBaoHistory, frontend.WaBaoBets, frontend.WaBaoWinners, frontend.WaBaoRedeem,
		frontend.WaBaoRank, frontend.WaBaoRanking, frontend.WaBaoRebate} {
		path := "/games/waBao/" + string(page) + ".html"
		keys[http.MethodGet+" "+path] = true
		if page == frontend.WaBaoDoit || page == frontend.WaBaoRebate || page == frontend.WaBaoRanking {
			keys[http.MethodPost+" "+path] = true
		}
	}
	return keys
}

func nativeAccountWaBaoPathOwned(path string) bool {
	return nativeAccountWaBaoRouteKeys()[http.MethodGet+" "+path]
}

type nativeAccountWaBaoRequests struct {
	Owner  *nativeAccountWaBaoRegistrar
	Source httpapp.NativeWaBaoRequestSource
}

func (s nativeAccountWaBaoRequests) PrepareWaBaoRequest(ctx context.Context, request *http.Request) (httpapp.NativeWaBaoRequest, error) {
	if !s.Owner.active() || nativeAccountWaBaoMissing(s.Source) {
		return httpapp.NativeWaBaoRequest{}, auth.ErrNativeWaBaoDependency
	}
	return s.Source.PrepareWaBaoRequest(ctx, request)
}

func nativeAccountWaBaoPreflight(engine *gin.Engine, front *frontend.WaBaoFrontend) (routes []gin.RouteInfo, err error) {
	if engine == nil || engine.BasePath() != "/" || front == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	defer func() {
		if cause := recover(); cause != nil {
			routes = nil
			err = fmt.Errorf("native waBao route preflight failed: %v", cause)
		}
	}()
	candidate := gin.New()
	if err = front.RegisterNativeRoutes(candidate); err != nil {
		return nil, err
	}
	routes = candidate.Routes()
	expected := nativeAccountWaBaoRouteKeys()
	if len(routes) != len(expected) {
		return nil, errors.New("native waBao must install exactly ten GET and three POST routes")
	}
	scratch := gin.New()
	for _, route := range engine.Routes() {
		if nativeAccountWaBaoPathOwned(route.Path) {
			return nil, errors.New("native waBao path already has a route owner")
		}
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	for _, route := range routes {
		key := route.Method + " " + route.Path
		if !expected[key] || route.HandlerFunc == nil {
			return nil, errors.New("native waBao registrar supplied an unexpected handler")
		}
		delete(expected, key)
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	if len(expected) != 0 {
		return nil, auth.ErrNativeWaBaoDependency
	}
	return routes, nil
}

func (r *nativeAccountWaBaoRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.engine != nil || r.service != nil || len(r.handlers) != 0 {
		return errors.New("native waBao registrar is nil or already installed")
	}
	if engine == nil || engine.BasePath() != "/" {
		return auth.ErrNativeWaBaoDependency
	}
	d := r.dependencies
	if d.WholeBody == nil || nativeAccountWaBaoMissing(d.ModuleTargets) {
		return auth.ErrNativeWaBaoDependency
	}
	service, err := httpapp.NewNativeWaBaoService(httpapp.NativeWaBaoService{
		Requests: nativeAccountWaBaoRequests{Owner: r, Source: d.Requests}, Management: d.Management,
		Presentation: d.Presentation, WholeBody: d.WholeBody, ModuleTargets: d.ModuleTargets, Business: d.Business, Bindings: httpapp.NativeWaBaoBindings{Engine: engine},
	})
	if err != nil || nativeAccountWaBaoMissing(d.Requests) {
		if err == nil {
			err = auth.ErrNativeWaBaoDependency
		}
		return err
	}
	front, err := frontend.NewWaBaoFrontend(service)
	if err != nil {
		return err
	}
	routes, err := nativeAccountWaBaoPreflight(engine, front)
	if err != nil {
		return err
	}
	handlers := make(map[string]uintptr, len(routes))
	for _, route := range routes {
		engine.Handle(route.Method, route.Path, route.HandlerFunc)
		handlers[route.Method+" "+route.Path] = reflect.ValueOf(route.HandlerFunc).Pointer()
	}
	r.engine, r.handlers, r.service = engine, handlers, service
	if !r.active() {
		return errors.New("native waBao actual route batch was not installed")
	}
	return nil
}

func (r *nativeAccountWaBaoRegistrar) active() bool {
	if r == nil || r.engine == nil || r.service == nil || r.service.Bindings.Engine != r.engine || len(r.handlers) != 13 {
		return false
	}
	expected := nativeAccountWaBaoRouteKeys()
	for _, route := range r.engine.Routes() {
		if !nativeAccountWaBaoPathOwned(route.Path) {
			continue
		}
		key := route.Method + " " + route.Path
		if !expected[key] || route.HandlerFunc == nil || reflect.ValueOf(route.HandlerFunc).Pointer() != r.handlers[key] {
			return false
		}
		delete(expected, key)
	}
	return len(expected) == 0
}

// Only this composition's installed real frontend/service owns these targets.
func (r *nativeAccountWaBaoRegistrar) installedControl(method, path string) bool {
	return r.active() && r.handlers[method+" "+path] != 0
}
