package main

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// Reuse the process's member pages, pool, cookie gate and real whole-body
// formatter. No copied site tree, extra cache, CLR owner or ASPX route exists.
func nativeAccountAdminLayoutClassProvider(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, gate auth.NativeMemberPasswordGate,
	presentation *httpapp.NativeGamesPagePresentation, modules httpapp.NativeHomepageModuleTargetSource) (*httpapp.NativeAdminLayoutClassProvider, error) {
	service, err := httpapp.NewNativeAdminWAPClassService(pages, sessions, repository.NativeAdminClassRepository{Pool: pool}, gate)
	if err != nil {
		return nil, err
	}
	return httpapp.NewNativeAdminLayoutClassProvider(service, presentation, modules)
}
