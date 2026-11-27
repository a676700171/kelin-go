package main

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

// Create the shared owner before member services copy their page dependencies.
func nativeAccountAdminDomain(pool repository.NativeAdminDirectPool, application *auth.WAPApplicationState) (*repository.NativeAdminDirectDomainOwner, error) {
	store, err := repository.NewNativeAdminDirectDomainRepository(pool)
	if err != nil {
		return nil, err
	}
	return repository.NewNativeAdminDirectDomainOwner(store, application)
}
