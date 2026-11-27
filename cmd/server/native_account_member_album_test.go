package main

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

func TestNativeAccountAlbumAndSpaceTargetsRequireActualRoutePairs(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	album := &nativeAccountMemberAlbumRegistrar{engine: engine}
	messages := &nativeAccountMemberMessageRegistrar{engine: engine}
	source := nativeAccountMemberAlbumTargets{Album: &album, Profile: messages}
	for _, row := range []struct{ key, path string }{{"album", frontend.MemberAlbumOverviewPath}, {"space", frontend.MemberUserInfoPath}, {"guestbook", httpapp.NativeMemberGuestbookPath}} {
		request := httpapp.NativeMyFileTargetRequest{Key: row.key, SiteID: 1000, UserID: 7, Parameters: url.Values{"siteid": {"1000"}, "touserid": {"7"}}}
		result, err := source.ResolveNativeMyFileTarget(context.Background(), request)
		if err != nil || result.URL != "" || result.PendingReason == "" {
			t.Fatalf("unmounted %s: %#v %v", row.key, result, err)
		}
		engine.Handle(http.MethodGet, row.path, func(c *gin.Context) { c.Status(http.StatusOK) })
		result, err = source.ResolveNativeMyFileTarget(context.Background(), request)
		if err != nil || result.URL != "" {
			t.Fatalf("GET-only %s: %#v %v", row.key, result, err)
		}
		engine.Handle(http.MethodPost, row.path, func(c *gin.Context) { c.Status(http.StatusOK) })
		result, err = source.ResolveNativeMyFileTarget(context.Background(), request)
		if err != nil || result.URL == "" || result.PendingReason != "" {
			t.Fatalf("mounted %s: %#v %v", row.key, result, err)
		}
		parsed, err := url.Parse(result.URL)
		if err != nil || parsed.Path != row.path || parsed.Query().Get("touserid") != "7" || parsed.Query().Get("siteid") != "1000" {
			t.Fatalf("wrong target: %s %v", result.URL, err)
		}
	}
}

func TestNativeAccountAlbumProfileAndUpgradeUseNativeRoutes(t *testing.T) {
	back := frontend.MemberAlbumListPath + "?siteid=1000"
	target, err := nativeAccountAlbumProfileURL("1000", "7", back)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(target)
	if parsed.Path != frontend.MemberUserInfoPath || parsed.Query().Get("backurl") != back {
		t.Fatal(target)
	}
	if _, err := nativeAccountAlbumProfileURL("1000", "7", "https://outside.invalid/"); err == nil {
		t.Fatal("external back accepted")
	}
	target, err = nativeAccountAlbumUpgradeURL(frontend.PageContext{SiteID: "1000", ClassID: "0"}, frontend.MemberAlbumUploadPath)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ = url.Parse(target)
	if parsed.Path != frontend.MemberAlbumUploadPath || parsed.Query().Get("ver") != "2" {
		t.Fatal(target)
	}
	if _, err := nativeAccountAlbumUpgradeURL(frontend.PageContext{SiteID: "1000"}, frontend.MemberAlbumDetailPath); err == nil {
		t.Fatal("wrong upgrade target accepted")
	}
}
