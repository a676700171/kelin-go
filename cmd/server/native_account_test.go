package main

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/httpapp"
)

func TestNativeAccountMyFileTargets(t *testing.T) {
	request := httpapp.NativeMyFileTargetRequest{Key: "posts", SiteID: 1000, UserID: 88, UserIDText: "88",
		Parameters: url.Values{"siteid": {"1000"}, "classid": {"0"}, "action": {"search"}, "type": {"pub"}, "key": {"88"}}}
	target, err := (nativeAccountMyFileTargets{ForumEnabled: true}).ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || !strings.HasPrefix(target.URL, "/bbs/book_list.html?") || target.PendingReason != "" {
		t.Fatalf("native posts route: %+v %v", target, err)
	}
	if request.Parameters.Get("siteid") != "1000" {
		t.Fatal("source query was mutated")
	}
	request.Parameters.Set("key", "89")
	if _, err := (nativeAccountMyFileTargets{ForumEnabled: true}).ResolveNativeMyFileTarget(context.Background(), request); err == nil {
		t.Fatal("different member author query was activated")
	}
	request.Key = "admin-site"
	target, err = (nativeAccountMyFileTargets{ForumEnabled: true}).ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || target.URL != "" || target.PendingReason == "" {
		t.Fatal("unbound admin route was activated or removed")
	}
}

func TestNativeAccountModesAreExclusive(t *testing.T) {
	if err := runWithModes("", true, "", "", true, true); err == nil {
		t.Fatal("conflicting native modes accepted")
	}
}
