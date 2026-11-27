package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// The composition owner supplies the dedicated latest-original page presenter.
// No generic forum/public BookView fallback is constructed for these routes.
func nativeAccountAdminForumRepliesRoutes(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema, present httpapp.NativeAdminForumRepliesPresenter) (*httpapp.NativeAdminForumRepliesPageService, error) {
	return httpapp.NewNativeAdminForumRepliesPageService(reads, pool, schema.UserDDL, present)
}
