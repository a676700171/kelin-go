package main

import (
	"context"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// Parent integration chooses this instead of nativeAccountProfileRoutes only
// after supplying the complete witnessed UA DDL. No parallel route is mounted.
func nativeAccountProfileRoutesWithView(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, gate auth.NativeMemberPasswordGate, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema, viewSchema repository.NativeMemberProfileViewSchema, now func() time.Time) ([]httpapp.NativeRouteRegistrar, error) {
	if sessions == nil || now == nil {
		return nil, httpapp.ErrNativeMemberProfilePage
	}
	displayStore, err := repository.NewNativeMemberProfileViewRepository(pool, viewSchema)
	if err != nil {
		return nil, err
	}
	displayService := httpapp.NativeMemberProfileViewService{Pages: pages, Sessions: sessions, Storage: displayStore, Now: now}
	display, err := frontend.NewMemberProfileViewFrontend(displayService)
	if err != nil {
		return nil, err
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
	service := httpapp.NativeMemberProfileService{Pages: pages, Store: store, Auxiliary: auxiliary, Sessions: sessions, Gate: gate, HTTPStart: "/", Now: now, ProfileViewAvailable: true}
	directory, err := frontend.NewMemberProfileFrontend(service)
	if err != nil {
		return nil, err
	}
	editors, err := frontend.NewMemberProfileEditorsFrontend(service)
	if err != nil {
		return nil, err
	}
	return []httpapp.NativeRouteRegistrar{directory, editors, display}, nil
}
