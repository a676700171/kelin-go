package main

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
)

func TestNativeMessageMainClockRejectsMissingOrOutOfCLRRange(t *testing.T) {
	for _, now := range []func() time.Time{nil, func() time.Time { return time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) }} {
		if _, err := nativeAccountMessageClock(now)(); err == nil {
			t.Fatal("unconfigured or out-of-source-range clock admitted")
		}
	}
	input := time.Date(2026, 11, 18, 1, 2, 3, 0, time.UTC)
	got, err := nativeAccountMessageClock(func() time.Time { return input })()
	if err != nil || !got.Equal(input) || got.Location() != legacy.Shanghai() {
		t.Fatalf("actual instant/culture changed: %v %v", got, err)
	}
}

func TestNativeMessageMainProfileURLRequiresExactRegisteredPairAndPositiveTarget(t *testing.T) {
	engine := gin.New()
	back := frontend.MemberMessageDetailPath + "?siteid=1000&id=3"
	if _, err := nativeAccountMessageProfileURL(engine, "1000", "1001", back); err == nil {
		t.Fatal("URL builder became proof of an absent target")
	}
	engine.GET(frontend.MemberUserInfoPath, func(*gin.Context) {})
	if _, err := nativeAccountMessageProfileURL(engine, "1000", "1001", back); err == nil {
		t.Fatal("partial target pair admitted")
	}
	engine.POST(frontend.MemberUserInfoPath, func(*gin.Context) {})
	value, err := nativeAccountMessageProfileURL(engine, "1000", "1001", back)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(value)
	if err != nil || u.Path != frontend.MemberUserInfoPath || u.Query().Get("touserid") != "1001" || u.Query().Get("backurl") != back {
		t.Fatalf("actual native destination/context lost: %s %v", value, err)
	}
	for _, actor := range []string{"0", "+1001", "-1"} {
		if _, err := nativeAccountMessageProfileURL(engine, "1000", actor, back); err == nil {
			t.Fatal("unimplemented guest0 or noncanonical target admitted", actor)
		}
	}
	if _, err := nativeAccountMessageProfileURL(engine, "1000", "1001", frontend.MemberMessageDetailPath+"?siteid=2000&id=3"); err == nil {
		t.Fatal("foreign-site return admitted")
	}
}

func TestNativeMessageMainMailTargetRequiresSameEngineInstalledMessagePair(t *testing.T) {
	registrar := &nativeAccountMemberMessageRegistrar{}
	targets := nativeAccountMemberMessageTargets{Messages: registrar}
	request := httpapp.NativeMyFileTargetRequest{SiteID: 1000, UserID: 1001, ClassID: "0", Key: "mail", Parameters: url.Values{"siteid": {"1000"}, "classid": {"0"}, "types": {"0"}}}
	missing, err := targets.ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || missing.URL != "" || missing.PendingReason == "" {
		t.Fatalf("absent route became active: %+v %v", missing, err)
	}
	registrar.engine = gin.New()
	registrar.engine.Handle(http.MethodGet, frontend.MemberMessageListPath, func(*gin.Context) {})
	registrar.engine.Handle(http.MethodPost, frontend.MemberMessageListPath, func(*gin.Context) {})
	value, err := targets.ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || value.PendingReason != "" || value.URL != frontend.MemberMessageListPath+"?"+request.Parameters.Encode() {
		t.Fatalf("original mail link changed: %+v %v", value, err)
	}
	request.Parameters.Set("content", "must-not-enter-navigation")
	if _, err := targets.ResolveNativeMyFileTarget(context.Background(), request); err == nil {
		t.Fatal("visible private field admitted in a navigation target")
	}
}
