package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func installNativeAdminScopedForumPage(global *httpapp.NativeAdminGlobalForumPageService, reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema) error {
	service, err := httpapp.NewNativeAdminScopedForumPageService(reads, pool, schema)
	if err != nil {
		return err
	}
	return global.InstallNativeAdminScopedForumPage(service)
}
