package main

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func nativeAccountProfileRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, gate auth.NativeMemberPasswordGate, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema, now func() time.Time) ([]httpapp.NativeRouteRegistrar, error) {
	if sessions == nil || now == nil {
		return nil, httpapp.ErrNativeMemberProfilePage
	}
	store, err := repository.NewNativeMemberProfileRepository(pool, schema)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), pool.Timeout)
	defer cancel()
	auxiliarySchema, err := repository.CaptureNativeMemberProfileAuxiliarySchema(ctx, store)
	if err != nil {
		return nil, err
	}
	auxiliary, err := repository.NewNativeMemberProfileAuxiliaryRepository(store, auxiliarySchema)
	if err != nil {
		return nil, err
	}
	service := httpapp.NativeMemberProfileService{Pages: pages, Store: store, Auxiliary: auxiliary,
		Sessions: sessions, Gate: gate, HTTPStart: "/", Now: now}
	directory, err := frontend.NewMemberProfileFrontend(service)
	if err != nil {
		return nil, err
	}
	editors, err := frontend.NewMemberProfileEditorsFrontend(service)
	if err != nil {
		return nil, err
	}
	return []httpapp.NativeRouteRegistrar{directory, editors}, nil
}

func nativeAccountProfileTarget(request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	values := request.Parameters["siteid"]
	if len(request.Parameters) != 1 || len(values) != 1 {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	siteID, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || siteID != request.SiteID {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	query := url.Values{"siteid": {values[0]}}
	return httpapp.NativeMyFileResolvedTarget{URL: frontend.MemberProfileDirectoryPath + "?" + query.Encode()}, nil
}
