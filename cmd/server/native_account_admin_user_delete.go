package main

import (
	"context"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func nativeAccountInstallAdminUserDeletes(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool) error {
	schema, err := repository.CaptureNativeAdminUserDeleteSchema(context.Background(), pool)
	if err != nil {
		return err
	}
	service, err := httpapp.NewNativeAdminUserDeleteService(reads, pool, schema)
	if err != nil {
		return err
	}
	return reads.InstallNativeAdminUserDeletes(service)
}
