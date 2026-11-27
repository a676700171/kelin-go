package main

import (
	"context"
	"time"

	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// Preserve the existing constructor ABI. Its bounded direct-pool startup
// metadata preflight completes before either renderer or registrar is built.
func nativeAccountSignin(pages httpapp.NativeMemberPages, pool repository.NativeAdminDirectPool, sessions *httpapp.ASPNETSessionStore, now func() time.Time) (*frontend.SigninFrontend, error) {
	storage := repository.NativeSigninRepository{Pool: pool, Schema: repository.NativeMemberRelationsWitnessSchema()}
	if err := storage.ValidateStartup(context.Background()); err != nil {
		return nil, err
	}
	service := httpapp.NativeSigninService{Pages: pages, Sessions: sessions, Storage: storage, Now: now}
	return frontend.NewSigninFrontend(service)
}
