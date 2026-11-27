package main

import (
	"maps"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// Compose the profile-space factory with the native guestbook renderer; this
// replaces, rather than accompanies, the old profile factory. The profile
// space owns the actual device-directory/editor route replacement.
func nativeAccountProfileRoutesWithGuestbook(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, gate auth.NativeMemberPasswordGate, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema, viewSchema repository.NativeMemberProfileViewSchema, visits *httpapp.NativeMemberVisitExecutor, routes map[string]bool, renderer httpapp.NativeMemberGuestbookRenderer, now func() time.Time) ([]httpapp.NativeRouteRegistrar, error) {
	displayStore, err := repository.NewNativeMemberProfileViewRepository(pool, viewSchema)
	if err != nil {
		return nil, err
	}
	store, err := repository.NewNativeMemberGuestbookRepository(pool)
	if err != nil {
		return nil, err
	}
	bound := maps.Clone(routes)
	if bound == nil {
		bound = map[string]bool{}
	}
	bound[httpapp.NativeMemberGuestbookPath] = true
	bound[frontend.MemberUserInfoPath] = true
	bound[frontend.MemberProfileViewPath] = true
	base := httpapp.NativeMemberProfileViewService{Pages: pages, Sessions: sessions, Storage: displayStore, Now: now, UserInfoAvailable: true}
	service, err := httpapp.NewNativeMemberGuestbookService(base, store, visits, bound)
	if err != nil {
		return nil, err
	}
	guestbook, err := httpapp.NewNativeMemberGuestbookRegistrar(service, renderer)
	if err != nil {
		return nil, err
	}
	registrars, err := nativeAccountProfileRoutesWithSpace(pages, sessions, gate, pool, schema, viewSchema, visits, bound, guestbook, now)
	if err != nil {
		return nil, err
	}
	return append(registrars, guestbook), nil
}
