package main

import (
	"context"
	"net/url"
	"reflect"
	"testing"

	"kelin-go/internal/httpapp"
)

func TestNativeAccountRelationsTargetsPreserveOriginalKindsAndQuery(t *testing.T) {
	targets := nativeAccountMemberRelationsTargets{Upstream: nativeAccountMyFileTargets{ForumEnabled: true, ProfileEnabled: true}}
	for _, item := range []struct{ key, kind, path string }{
		{"friends", "0", "/bbs/friendlist.html"},
		{"pursuing", "2", "/bbs/friendlist.html"},
		{"pursuers", "4", "/bbs/friendlist.html"},
		{"blacklist", "1", "/bbs/friendlist.html"},
		{"favorites", "", "/bbs/myfav.html"},
	} {
		t.Run(item.key, func(t *testing.T) {
			query := url.Values{"siteid": {"1000"}, "backurl": {"/myfile.html?siteid=1000"}}
			if item.kind != "" {
				query.Set("friendtype", item.kind)
			}
			before := url.Values{}
			for key, values := range query {
				before[key] = append([]string(nil), values...)
			}
			request := httpapp.NativeMyFileTargetRequest{SiteID: 1000, UserID: 1000, Key: item.key, Parameters: query}
			result, err := targets.ResolveNativeMyFileTarget(context.Background(), request)
			if err != nil || result.URL != item.path+"?"+query.Encode() || result.PendingReason != "" || !reflect.DeepEqual(query, before) {
				t.Fatalf("original relation link changed: %+v %v", result, err)
			}
			request.Parameters = url.Values{"siteid": {"1001"}, "friendtype": {item.kind}}
			if _, err := targets.ResolveNativeMyFileTarget(context.Background(), request); err == nil {
				t.Fatal("foreign site was accepted")
			}
		})
	}
}

func TestNativeAccountRelationsTargetsKeepProfileAndForumUpstream(t *testing.T) {
	targets := nativeAccountMemberRelationsTargets{Upstream: nativeAccountMyFileTargets{ForumEnabled: true, ProfileEnabled: true}}
	for _, request := range []httpapp.NativeMyFileTargetRequest{
		{SiteID: 1000, UserID: 1000, Key: "profile", Parameters: url.Values{"siteid": {"1000"}}},
		{SiteID: 1000, UserID: 1000, UserIDText: "1000", Key: "posts", Parameters: url.Values{"siteid": {"1000"}, "action": {"search"}, "type": {"pub"}, "key": {"1000"}}},
	} {
		want, err := targets.Upstream.ResolveNativeMyFileTarget(context.Background(), request)
		got, actualErr := targets.ResolveNativeMyFileTarget(context.Background(), request)
		if err != nil || actualErr != nil || !reflect.DeepEqual(got, want) || got.URL == "" {
			t.Fatalf("upstream changed: %+v %+v %v %v", got, want, err, actualErr)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := targets.ResolveNativeMyFileTarget(ctx, httpapp.NativeMyFileTargetRequest{SiteID: 1000, UserID: 1000, Key: "favorites"}); err == nil {
		t.Fatal("cancelled context accepted")
	}
}
