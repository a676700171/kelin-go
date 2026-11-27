package main

import (
	"context"
	"os"

	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func installNativeAdminGlobalForumDelete(global *httpapp.NativeAdminGlobalForumPageService, reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, userDDL string, siteRoot *os.Root, settings *legacy.AppSettings, matching auth.WAPCultureSteps) error {
	// The exact physical site owner is required for original attachment cleanup.
	// No immutable public-asset root or empty filesystem callback is substituted.
	if siteRoot == nil {
		return nil
	}
	files, err := httpapp.NewNativeAdminForumDeleteFileOwner(siteRoot, settings, matching)
	if err != nil {
		return err
	}
	schema, err := repository.CaptureNativeAdminForumDeleteSchema(context.Background(), pool, userDDL)
	if err != nil {
		return err
	}
	bind, err := global.DeleteBinderFactory()
	if err != nil {
		return err
	}
	service, err := httpapp.NewNativeAdminForumDeleteService(reads, pool, schema, files, bind)
	if err != nil {
		return err
	}
	return global.InstallNativeAdminForumDelete(service)
}
