package main

import (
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

type nativeAccountHorseRegistrar struct {
	service  *httpapp.NativeHorseService
	games    *nativeAccountGamesDirectoryRegistrar
	engine   *gin.Engine
	handlers map[string]uintptr
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountHorseRegistrar)(nil)

func nativeAccountHorseRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, visits *httpapp.NativeMemberVisitExecutor, gate auth.NativeMemberPasswordGate, now func() time.Time, games *nativeAccountGamesDirectoryRegistrar) (*nativeAccountHorseRegistrar, error) {
	if games == nil {
		return nil, nil
	}
	if games.service == nil || games.service.Presentation == nil || games.service.ModuleTargets == nil || games.resources == nil || sessions == nil || visits == nil || now == nil {
		return nil, auth.ErrNativeHorseDependency
	}
	repo := repository.NativeHorseRepository{Pool: pool}
	service := &httpapp.NativeHorseService{Requests: httpapp.NativeWaBaoMemberSource{Members: pages, Sessions: sessions}, Repository: repo, PresentationStore: repository.NativeWaBaoPresentationRepository{Pool: pool}, Business: auth.NativeHorseBusiness{Store: repo, Effects: repo, Now: now, Tick: legacy.EnvironmentTickCount}, Management: httpapp.NativeWaBaoMemberManager{Gate: gate}, Visits: visits, WholeBody: games.service.Presentation, ModuleTargets: games.service.ModuleTargets, Resources: games.resources}
	owner := &nativeAccountHorseRegistrar{service: service, games: games}
	games.horse = owner
	return owner, nil
}
func (r *nativeAccountHorseRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.service == nil || r.games == nil || engine == nil || engine.BasePath() != "/" || r.engine != nil || !r.games.active() || r.games.engine != engine {
		return auth.ErrNativeHorseDependency
	}
	r.service.Bindings = httpapp.NativeWaBaoBindings{Engine: engine}
	service, err := httpapp.NewNativeHorseService(*r.service)
	if err != nil {
		return err
	}
	front, err := frontend.NewHorseFrontend(service)
	if err != nil {
		return err
	}
	scratch := gin.New()
	for _, route := range engine.Routes() {
		if nativeAccountHorseMethod(route.Method, route.Path) {
			return errors.New("Horse route already owned")
		}
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	if err = front.RegisterNativeRoutes(scratch); err != nil {
		return err
	}
	batch := []gin.RouteInfo{}
	for _, route := range scratch.Routes() {
		if nativeAccountHorseMethod(route.Method, route.Path) {
			if route.HandlerFunc == nil {
				return auth.ErrNativeHorseDependency
			}
			batch = append(batch, route)
		}
	}
	if len(batch) != 9 {
		return auth.ErrNativeHorseDependency
	}
	for _, route := range batch {
		engine.Handle(route.Method, route.Path, service.HorseRequestLeaseMiddleware(), route.HandlerFunc)
	}
	r.service, r.engine, r.handlers = service, engine, map[string]uintptr{}
	for _, route := range engine.Routes() {
		if route.HandlerFunc != nil && nativeAccountHorseMethod(route.Method, route.Path) {
			r.handlers[route.Method+" "+route.Path] = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
	}
	if !r.active() {
		return errors.New("Horse exact six GET / three POST handler batch was not installed")
	}
	return nil
}
func nativeAccountHorseMethod(method, path string) bool {
	for _, kind := range []frontend.HorsePageKind{frontend.HorseIndex, frontend.HorseDoit, frontend.HorseHistory, frontend.HorseBets, frontend.HorseInfo, frontend.HorseConfig} {
		if path != "/games/horse/"+string(kind)+".html" {
			continue
		}
		return method == http.MethodGet || method == http.MethodPost && (kind == frontend.HorseIndex || kind == frontend.HorseDoit || kind == frontend.HorseConfig)
	}
	return false
}
func (r *nativeAccountHorseRegistrar) active() bool {
	if r == nil || r.service == nil || r.engine == nil || len(r.handlers) != 9 || r.games == nil || !r.games.active() || r.games.engine != r.engine || r.service.Bindings.Engine != r.engine {
		return false
	}
	found := 0
	for _, route := range r.engine.Routes() {
		if !nativeAccountHorseMethod(route.Method, route.Path) {
			continue
		}
		if route.HandlerFunc == nil || r.handlers[route.Method+" "+route.Path] != reflect.ValueOf(route.HandlerFunc).Pointer() {
			return false
		}
		found++
	}
	return found == 9
}
func (r *nativeAccountHorseRegistrar) installedControl(method, path string) bool {
	return r != nil && r.active() && nativeAccountHorseMethod(method, path)
}
