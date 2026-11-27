package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeAccountAdminForumWebFeatureGate(settings *legacy.AppSettings, pool repository.NativeAdminDirectPool) (httpapp.NativeAdminForumWebContentFeatureGate, error) {
	return httpapp.NewNativeAdminForumWebContentFeatureGate(settings, repository.NativeAdminForumWebFeatureDomainRepository{Pool: pool})
}
