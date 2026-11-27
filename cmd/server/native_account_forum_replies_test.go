package main

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

func replyFinalRegistrarFixture(t *testing.T) (*nativeAccountForumReplyRegistrar, *gin.Engine) {
	t.Helper()
	service := &httpapp.NativeForumReplyService{}
	front, err := frontend.NewBookRepliesFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.GET(frontend.BookViewPath, func(*gin.Context) {})
	engine.GET(frontend.BookListPath, func(*gin.Context) {})
	return &nativeAccountForumReplyRegistrar{service: service, frontend: front}, engine
}

func TestNativeForumRepliesFinalRegistrarRequiresActualSameEngineProfilePair(t *testing.T) {
	r, engine := replyFinalRegistrarFixture(t)
	before := len(engine.Routes())
	if err := r.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before || r.service.ProfileReady || r.service.RoutesInstalled {
		t.Fatal("admitted uninstalled profile owner")
	}
	engine.GET(frontend.MemberUserInfoPath, func(*gin.Context) {})
	if err := r.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("admitted incomplete profile pair")
	}
	engine.POST(frontend.MemberUserInfoPath, func(*gin.Context) {})
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if !r.service.ProfileReady || !r.service.RoutesInstalled || r.engine != engine || !nativeAccountForumReplyHasRoute(engine, http.MethodPost, frontend.BookRepliesPath) {
		t.Fatal("did not bind the exact native pair")
	}
	if err := r.RegisterNativeRoutes(engine); err == nil {
		t.Fatal("accepted replay registration")
	}
}

func TestNativeForumRepliesFinalRegistrarCollisionNeverMarksReadiness(t *testing.T) {
	r, engine := replyFinalRegistrarFixture(t)
	engine.GET(frontend.MemberUserInfoPath, func(*gin.Context) {})
	engine.POST(frontend.MemberUserInfoPath, func(*gin.Context) {})
	engine.POST(frontend.BookRepliesPath, func(*gin.Context) {})
	before := len(engine.Routes())
	if err := r.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != before || r.service.RoutesInstalled || r.service.ProfileReady {
		t.Fatal("collision widened or installed readiness")
	}
}
