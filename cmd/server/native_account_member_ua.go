package main

import (
	"errors"
	"maps"
	"time"

	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

var errNativeAccountMemberUA = errors.New("native UA construction requires the actual account source and route owners")

// Construction performs no reads/captures/commands. Pages already carries the
// parent's real common prelude and nonce; Visits is the parent's existing
// lifecycle owner, not a new UA Visit write or test-only replacement.
func nativeAccountMemberUAService(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, viewSchema repository.NativeMemberProfileViewSchema, visits *httpapp.NativeMemberVisitExecutor, pool repository.NativeAdminDirectPool, routes map[string]bool, now func() time.Time) (httpapp.NativeMemberUAService, error) {
	if sessions == nil || visits == nil || now == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 {
		return httpapp.NativeMemberUAService{}, errNativeAccountMemberUA
	}
	path, err := frontend.MemberProfileEditorPath(frontend.MemberEditorDevice)
	if err != nil || path != httpapp.NativeMemberUAListPath || frontend.MemberMobileUAViewPath != httpapp.NativeMemberUAViewPath || frontend.MemberMobileUAAddPath != httpapp.NativeMemberUAAddPath {
		return httpapp.NativeMemberUAService{}, errNativeAccountMemberUA
	}
	display, err := repository.NewNativeMemberProfileViewRepository(pool, viewSchema)
	if err != nil {
		return httpapp.NativeMemberUAService{}, err
	}
	store, err := repository.NewNativeMemberUARepository(pool)
	if err != nil {
		return httpapp.NativeMemberUAService{}, err
	}
	bound := maps.Clone(routes)
	if bound == nil {
		bound = map[string]bool{}
	}
	// The returned real frontend registrar owns precisely these two pages.
	// Existing directory/list/correction capabilities are never inferred here.
	bound[httpapp.NativeMemberUAViewPath], bound[httpapp.NativeMemberUAAddPath] = true, true
	source := httpapp.NativeMemberProfileViewService{Pages: pages, Sessions: sessions, Storage: display, Now: now, UserInfoAvailable: bound[frontend.MemberUserInfoPath]}
	return httpapp.NativeMemberUAService{Base: source, Store: store, Routes: bound}, nil
}

// Additive detail/add registrar. This does not fix or replace the old device
// list's PENDING source and does not add its inactive directory capability.
func nativeAccountMemberUARoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, viewSchema repository.NativeMemberProfileViewSchema, visits *httpapp.NativeMemberVisitExecutor, pool repository.NativeAdminDirectPool, routes map[string]bool, now func() time.Time) (httpapp.NativeRouteRegistrar, error) {
	service, err := nativeAccountMemberUAService(pages, sessions, viewSchema, visits, pool, routes, now)
	if err != nil {
		return nil, err
	}
	adapter := httpapp.NewNativeMemberUAFrontendAdapter(service)
	return frontend.NewMemberMobileUAFrontend(adapter)
}

type nativeAccountMemberUADeviceRouteSet struct {
	Pages, Directory, Editors httpapp.NativeRouteRegistrar
	DevicePath                string
}

// Optional, explicit replacement seam. Directory and Editors must REPLACE
// their old two registrars; never append them beside those old owners. This
// keeps every non-device operation in the supplied real profile source.
func nativeAccountMemberUADeviceDirectoryRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, viewSchema repository.NativeMemberProfileViewSchema, visits *httpapp.NativeMemberVisitExecutor, pool repository.NativeAdminDirectPool, routes map[string]bool, now func() time.Time, profile httpapp.NativeMemberProfileService) (nativeAccountMemberUADeviceRouteSet, error) {
	if sessions == nil || profile.Sessions != sessions || profile.Store == nil || profile.Now == nil || profile.Pages.Application == nil || profile.Pages.Application != pages.Application {
		return nativeAccountMemberUADeviceRouteSet{}, errNativeAccountMemberUA
	}
	devicePath, err := frontend.MemberProfileEditorPath(frontend.MemberEditorDevice)
	if err != nil || devicePath != httpapp.NativeMemberUAListPath {
		return nativeAccountMemberUADeviceRouteSet{}, errNativeAccountMemberUA
	}
	bound := maps.Clone(routes)
	if bound == nil {
		bound = map[string]bool{}
	}
	// These paths have actual owners in the replacement registrar set below.
	bound[devicePath], bound[frontend.MemberProfileDirectoryPath], bound[frontend.MemberProfileDetailsPath] = true, true, true
	service, err := nativeAccountMemberUAService(pages, sessions, viewSchema, visits, pool, bound, now)
	if err != nil {
		return nativeAccountMemberUADeviceRouteSet{}, err
	}
	twoPages, err := frontend.NewMemberMobileUAFrontend(httpapp.NewNativeMemberUAFrontendAdapter(service))
	if err != nil {
		return nativeAccountMemberUADeviceRouteSet{}, err
	}
	editors, err := frontend.NewMemberProfileEditorsFrontend(httpapp.NativeMemberUADeviceAdapter{Service: service, Upstream: profile})
	if err != nil {
		return nativeAccountMemberUADeviceRouteSet{}, err
	}
	directory, err := frontend.NewMemberProfileFrontend(httpapp.NativeMemberUAProfileDirectoryAdapter{Source: profile, DeviceRoutes: maps.Clone(service.Routes)})
	if err != nil {
		return nativeAccountMemberUADeviceRouteSet{}, err
	}
	return nativeAccountMemberUADeviceRouteSet{Pages: twoPages, Directory: directory, Editors: editors, DevicePath: devicePath}, nil
}
