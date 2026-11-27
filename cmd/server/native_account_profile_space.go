package main

import (
	"context"
	"maps"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// This replaces, never accompanies, the old profile factory. UserInfo is a
// real registrar even while an honestly unbound preview/form keeps its
// completed lifecycle PENDING. Actual VisitExecutor ownership is required.
func nativeAccountProfileRoutesWithSpace(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, gate auth.NativeMemberPasswordGate, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema, viewSchema repository.NativeMemberProfileViewSchema, visits *httpapp.NativeMemberVisitExecutor, routes map[string]bool, guestbook httpapp.NativeMemberUserInfoGuestbookProvider, now func() time.Time) ([]httpapp.NativeRouteRegistrar, error) {
	if sessions == nil || now == nil || visits == nil {
		return nil, httpapp.ErrNativeMemberProfilePage
	}
	displayStore, err := repository.NewNativeMemberProfileViewRepository(pool, viewSchema)
	if err != nil {
		return nil, err
	}
	displayService := httpapp.NativeMemberProfileViewService{Pages: pages, Sessions: sessions, Storage: displayStore, Now: now, UserInfoAvailable: true}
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
	spaceStore, err := repository.NewNativeMemberUserInfoRepository(pool)
	if err != nil {
		return nil, err
	}
	bound := maps.Clone(routes)
	if bound == nil {
		bound = map[string]bool{}
	}
	// These paths are produced by the actual registrars in this composition.
	bound[frontend.HomepagePath], bound[frontend.MyFilePath], bound[frontend.GeneralLoginPath] = true, true, true
	bound[frontend.MemberProfileViewPath], bound[frontend.MemberUserInfoPath] = true, true
	for _, path := range []string{frontend.MemberProfileDetailsPath, "/bbs/modifynick.html", "/bbs/modifyuserfriends.html", "/bbs/modifypw.html", "/bbs/modifyhead.html", "/bbs/modifyremark.html", "/bbs/modifycard.html"} {
		bound[path] = true
	}
	device, err := nativeAccountMemberUADeviceDirectoryRoutes(pages, sessions, viewSchema, visits, pool, bound, now, service)
	if err != nil {
		return nil, err
	}
	presenter := httpapp.NativeMemberUserInfoRemainingPresenter{NativeMemberUserInfoPresenter: httpapp.NativeMemberUserInfoPresenter{Routes: bound, Matching: pages.Matching, Guestbook: guestbook}}
	spaceService := httpapp.NativeMemberUserInfoService{Base: displayService, Store: spaceStore, Visits: visits, Presentation: presenter, RewardEmptyBackURLSupported: true}
	space, err := frontend.NewMemberUserInfoFrontend(spaceService)
	if err != nil {
		return nil, err
	}
	return []httpapp.NativeRouteRegistrar{device.Directory, device.Editors, display, space, device.Pages}, nil
}
