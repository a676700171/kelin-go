package main

import (
	"context"
	"os"

	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAccountAdminForumWebDeleteDependencies struct {
	Pool          repository.NativeAdminDirectPool
	ReviewUserDDL string
	Schema        repository.NativeAdminForumDeleteSchema
	Files         *httpapp.NativeAdminForumDeleteFileOwner
}

// Production uses the real main siteRoot and culture owner and captures full
// live schema on the same bound pool. A missing root is an error, not Del503.
func nativeAccountAdminForumWebDeleteDependenciesFromOwner(ctx context.Context, pool repository.NativeAdminDirectPool, userDDL string, siteRoot *os.Root, settings *legacy.AppSettings, matching auth.WAPCultureSteps) (*nativeAccountAdminForumWebDeleteDependencies, error) {
	if ctx == nil || siteRoot == nil || settings == nil || userDDL == "" {
		return nil, auth.ErrNativeAdminForumWebDelete
	}
	files, err := httpapp.NewNativeAdminForumDeleteFileOwner(siteRoot, settings, matching)
	if err != nil {
		return nil, err
	}
	schema, err := repository.CaptureNativeAdminForumDeleteSchema(ctx, pool, userDDL)
	if err != nil {
		return nil, err
	}
	return &nativeAccountAdminForumWebDeleteDependencies{Pool: pool, ReviewUserDDL: userDDL, Schema: schema, Files: files}, nil
}

func nativeAccountAdminForumWebDeleteAdapter(pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema, dependencies *nativeAccountAdminForumWebDeleteDependencies) (*httpapp.NativeAdminForumWebDeleteAdapter, error) {
	if dependencies == nil || dependencies.Pool != pool || dependencies.ReviewUserDDL != schema.UserDDL {
		return nil, auth.ErrNativeAdminForumWebDelete
	}
	files, err := httpapp.NewNativeAdminForumWebDeleteFileOwner(dependencies.Files)
	if err != nil {
		return nil, err
	}
	repo, err := repository.NewNativeAdminForumWebDeleteRepository(pool, dependencies.Schema, files)
	if err != nil {
		return nil, err
	}
	return httpapp.NewNativeAdminForumWebDeleteAdapter(repo, pool)
}
