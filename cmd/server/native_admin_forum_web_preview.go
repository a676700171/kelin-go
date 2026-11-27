package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// The display presenter is supplied by the frontend owner. This constructor
// wires only the dedicated WEB repository, never public BookView or LegacyFlow.
func nativeAccountAdminForumWebPreview(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, present httpapp.NativeAdminForumWebPreviewPresenter) (*httpapp.NativeAdminForumWebPreviewService, error) {
	if reads == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.Timeout <= 0 || present == nil {
		return nil, repository.ErrNativeAdminForumWebPreview
	}
	return httpapp.NewNativeAdminForumWebPreviewService(reads, repository.NativeAdminForumWebPreviewRepository{Pool: pool}, present)
}
