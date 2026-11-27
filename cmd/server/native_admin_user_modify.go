package main

import (
	"context"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// The caller must supply the actual original popup registrars. No default
// pathname or absent auxiliary implementation can publish the editor route.
func nativeAccountAdminUserModifyRoutes(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema, auxiliary httpapp.NativeAdminUserModifyAuxiliaryNavigation) (*httpapp.NativeAdminUserModifyService, error) {
	if reads == nil || auxiliary == nil {
		return nil, repository.ErrNativeAdminUserModify
	}
	cardDDL, err := repository.CaptureNativeAdminUserModifyCardDDL(context.Background(), pool)
	if err != nil {
		return nil, err
	}
	store, err := repository.NewNativeAdminUserModifyRepository(pool, schema, cardDDL)
	if err != nil {
		return nil, err
	}
	return httpapp.NewNativeAdminUserModifyService(reads, store, auxiliary)
}
