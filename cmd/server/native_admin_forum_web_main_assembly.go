package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Main owns these actual display producers. A function ignoring timeout Type
// is not a qualified substitute for the original Type -1/-2 transfer page.
type nativeAccountAdminForumWebPresenters struct {
	Content httpapp.NativeAdminForumWebContentPresenter
	Timeout httpapp.NativeAdminForumWebFeatureTimeoutPresenter
	Delete  *nativeAccountAdminForumWebDeleteDependencies
}

func (p nativeAccountAdminForumWebPresenters) validate() error {
	if p.Content == nil {
		return httpapp.ErrNativeAdminForumWebContent
	}
	if p.Timeout == nil {
		return httpapp.ErrNativeAdminForumWebFeatureTimeout
	}
	return nil
}

// Return only the feature-aware registrar. Registering the raw content service
// too would duplicate both routes and bypass original typed Transfer behavior.
func nativeAccountAdminForumWebRoutes(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema, settings *legacy.AppSettings, presenters nativeAccountAdminForumWebPresenters) (*httpapp.NativeAdminForumWebContentFeatureRoutes, error) {
	if err := presenters.validate(); err != nil {
		return nil, err
	}
	if reads == nil || settings == nil {
		return nil, httpapp.ErrNativeAdminForumWebContent
	}
	commands, err := repository.NewNativeAdminForumWebScopedCommandRepository(pool, schema)
	if err != nil {
		return nil, err
	}
	deleteAdapter, err := nativeAccountAdminForumWebDeleteAdapter(pool, schema, presenters.Delete)
	if err != nil {
		return nil, err
	}
	feature, err := nativeAccountAdminForumWebFeatureGate(settings, pool)
	if err != nil {
		return nil, err
	}
	// The existing builder captures KL_OpenCache from this same immutable
	// settings owner and installs genuine global00/scoped01 review on this pool.
	content, err := nativeAccountAdminForumWebContentRoutes(reads, pool, schema, settings, presenters.Content, feature)
	if err != nil {
		return nil, err
	}
	if err := content.InstallNativeScoped00Review(); err != nil {
		return nil, err
	}
	adapter, err := httpapp.NewNativeAdminForumWebScopedCommandAdapter(commands, pool)
	if err != nil {
		return nil, err
	}
	if err := content.InstallNativeScopedCommands(adapter); err != nil {
		return nil, err
	}
	if err := content.InstallNativeDelete(deleteAdapter); err != nil {
		return nil, err
	}
	return httpapp.NewNativeAdminForumWebContentFeatureRoutes(content, presenters.Timeout)
}
