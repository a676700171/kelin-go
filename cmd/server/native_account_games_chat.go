package main

import (
	"errors"
	"net/http"
	"reflect"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAccountGamesChatRegistrar struct {
	service   *httpapp.NativeGamesChatService
	games     *nativeAccountGamesDirectoryRegistrar
	engine    *gin.Engine
	get, post uintptr
}

var _ httpapp.NativeRouteRegistrar = (*nativeAccountGamesChatRegistrar)(nil)

func nativeAccountGamesChatRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, users repository.Users, visits *httpapp.NativeMemberVisitExecutor, now func() time.Time, games *nativeAccountGamesDirectoryRegistrar) (*nativeAccountGamesChatRegistrar, error) {
	if games == nil {
		return nil, nil
	}
	if games.service == nil || games.service.Presentation == nil || games.service.ModuleTargets == nil || pages.Settings == nil || sessions == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 || users.DB != pool.ReadDB || users.Timeout != pool.Timeout || visits == nil || now == nil {
		return nil, errors.New("games chat requires the shared real member/store/formatting dependencies")
	}
	instance, err := pages.Settings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	service := &httpapp.NativeGamesChatService{Requests: httpapp.NativeWaBaoMemberSource{Members: pages, Sessions: sessions}, Store: repository.NativeWaBaoPresentationRepository{Pool: pool}, Users: users, Visits: visits, WholeBody: games.service.Presentation, ModuleTargets: games.service.ModuleTargets, InstanceName: instance, Now: now}
	return &nativeAccountGamesChatRegistrar{service: service, games: games}, nil
}

func (r *nativeAccountGamesChatRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.service == nil || r.games == nil || engine == nil || engine.BasePath() != "/" || r.engine != nil || !r.games.active() || r.games.engine != engine {
		return errors.New("games chat must install after the actual shared games batch on the same engine")
	}
	for _, route := range engine.Routes() {
		if route.Path == "/games/chat/book_re.html" {
			return errors.New("games chat Conversation already has a route owner")
		}
	}
	r.service.Bindings = httpapp.NativeWaBaoBindings{Engine: engine}
	service, err := httpapp.NewNativeGamesChatService(*r.service)
	if err != nil {
		return err
	}
	front, err := frontend.NewGamesChatConversationFrontend(service)
	if err != nil {
		return err
	}
	if err = front.RegisterNativeConversationRoutes(engine); err != nil {
		return err
	}
	r.service, r.engine = service, engine
	for _, route := range engine.Routes() {
		if route.Path != "/games/chat/book_re.html" || route.HandlerFunc == nil {
			continue
		}
		if route.Method == http.MethodGet {
			r.get = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
		if route.Method == http.MethodPost {
			r.post = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
	}
	if !r.active() {
		return errors.New("games chat actual Conversation handler pair was not installed")
	}
	return nil
}

func (r *nativeAccountGamesChatRegistrar) active() bool {
	if r == nil || r.service == nil || r.engine == nil || r.service.Bindings.Engine != r.engine || r.get == 0 || r.post == 0 || r.games == nil || !r.games.active() || r.games.engine != r.engine || r.service.WholeBody != r.games.service.Presentation {
		return false
	}
	get, post := false, false
	for _, route := range r.engine.Routes() {
		if route.Path != "/games/chat/book_re.html" || route.HandlerFunc == nil {
			continue
		}
		pointer := reflect.ValueOf(route.HandlerFunc).Pointer()
		if route.Method == http.MethodGet {
			get = pointer == r.get
		}
		if route.Method == http.MethodPost {
			post = pointer == r.post
		}
	}
	return get && post
}
