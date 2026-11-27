package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// Parent supplies the admitted complete user DDL and genuine global WEB bind
// producer. This helper does not guess a schema, install a placeholder binder,
// construct LegacyFlow, or change the existing HTML routes.
func installNativeAdminForumReview(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema, bind httpapp.NativeAdminForumReviewBinderFactory) error {
	service, err := httpapp.NewNativeAdminForumReviewService(reads, pool, schema, bind)
	if err != nil { return err }
	return reads.InstallNativeAdminForumReview(service)
}
