package main

import (
	"context"
	"net/url"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func TestNativeAccountProfileTargets(t *testing.T) {
	request := httpapp.NativeMyFileTargetRequest{Key: "profile", SiteID: 1000, UserID: 1000,
		Parameters: url.Values{"siteid": {"1000"}}}
	active := nativeAccountMyFileTargets{ForumEnabled: true, ProfileEnabled: true}
	target, err := active.ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || target.URL != frontend.MemberProfileDirectoryPath+"?siteid=1000" || target.PendingReason != "" {
		t.Fatalf("real profile target: %+v %v", target, err)
	}
	if request.Parameters.Get("siteid") != "1000" {
		t.Fatal("caller parameters changed")
	}
	disabled, err := (nativeAccountMyFileTargets{ForumEnabled: true}).ResolveNativeMyFileTarget(context.Background(), request)
	if err != nil || disabled.URL != "" || disabled.PendingReason == "" {
		t.Fatal("unbound profile falsely activated")
	}
	for name, params := range map[string]url.Values{
		"missing": {}, "foreign": {"siteid": {"1001"}}, "invalid": {"siteid": {"x"}},
		"duplicate": {"siteid": {"1000", "1000"}}, "extra": {"siteid": {"1000"}, "userid": {"1001"}},
	} {
		t.Run(name, func(t *testing.T) {
			probe := request
			probe.Parameters = params
			if _, err := active.ResolveNativeMyFileTarget(context.Background(), probe); err == nil {
				t.Fatal("invalid profile context accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := active.ResolveNativeMyFileTarget(ctx, request); err == nil {
		t.Fatal("cancelled context accepted")
	}
}

func TestNativeAccountProfileRoutesRejectMissingDependencies(t *testing.T) {
	registrars, err := nativeAccountProfileRoutes(httpapp.NativeMemberPages{}, nil, auth.NativeMemberPasswordGate{},
		repository.NativeAdminDirectPool{}, repository.NativeAdminUserBulkLockSchema{}, nil)
	if err == nil || len(registrars) != 0 {
		t.Fatal("missing real dependencies produced profile registrars")
	}
}
