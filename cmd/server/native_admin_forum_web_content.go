package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// The main owner supplies the actual native WEB license policy and frontend
// presenter. Neither may be manufactured by the old generic forum handler.
func nativeAccountAdminForumWebContentRoutes(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema, settings *legacy.AppSettings, presenter httpapp.NativeAdminForumWebContentPresenter, feature httpapp.NativeAdminForumWebContentFeatureGate) (*httpapp.NativeAdminForumWebContentService, error) {
	if feature == nil {
		return nil, httpapp.ErrNativeAdminForumWebContentFeature
	}
	cache, err := httpapp.NewNativeAdminForumWebContentCacheSource(settings)
	if err != nil {
		return nil, err
	}
	service, err := httpapp.NewNativeAdminForumWebContentService(reads, repository.NativeAdminForumWebContentRepository{Pool: pool}, presenter, feature)
	if err != nil {
		return nil, err
	}
	if err := service.InstallNativeCacheSource(cache); err != nil {
		return nil, err
	}
	if err := service.InstallNativeReview(pool, schema); err != nil {
		return nil, err
	}
	return service, nil
}
