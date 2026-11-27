package main

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func TestNativeHorseAbsentGamesDoesNotInstallOrChangeOldComposition(t *testing.T) {
	owner, err := nativeAccountHorseRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, nil, auth.NativeMemberPasswordGate{}, time.Now, nil)
	if err != nil || owner != nil {
		t.Fatalf("absent games became a new owner: %v", err)
	}
}

func TestNativeHorseIncompleteGamesCannotCaptureOwner(t *testing.T) {
	for _, games := range []*nativeAccountGamesDirectoryRegistrar{
		{},
		{service: &httpapp.NativeGamesDirectoryService{}},
		{service: &httpapp.NativeGamesDirectoryService{Presentation: &httpapp.NativeGamesPagePresentation{}}},
	} {
		owner, err := nativeAccountHorseRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, nil, auth.NativeMemberPasswordGate{}, time.Now, games)
		if err == nil || owner != nil || games.horse != nil {
			t.Fatal("incomplete real dependencies published or captured Horse")
		}
	}
}

func TestNativeHorseNineRoutesAloneCannotPromoteDirectory(t *testing.T) {
	engine := gin.New()
	handler := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	games := &nativeAccountGamesDirectoryRegistrar{engine: engine}
	owner := &nativeAccountHorseRegistrar{
		service: &httpapp.NativeHorseService{Bindings: httpapp.NativeWaBaoBindings{Engine: engine}},
		games:   games, engine: engine, handlers: map[string]uintptr{},
	}
	games.horse = owner
	for _, kind := range []string{"index", "doit", "history", "book_list", "info", "classconfigall"} {
		path := "/games/horse/" + kind + ".html"
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if !nativeAccountHorseMethod(method, path) {
				continue
			}
			engine.Handle(method, path, handler)
			owner.handlers[method+" "+path] = reflect.ValueOf(handler).Pointer()
		}
		if owner.installedControl(http.MethodGet, path) || games.InstalledGamesControl(path) {
			t.Fatal("route inventory replaced real same-engine ownership")
		}
	}
	if len(owner.handlers) != 9 || owner.active() {
		t.Fatal("nine routes promoted an uninstalled dependency graph")
	}
}
