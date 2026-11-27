package main

import (
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func TestNativeIdentityFactoryPreservesExistingNoStorageConstructor(t *testing.T) {
	module, err := nativeAccountIdentityDefinitionsModule(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, auth.NativeMemberPasswordGate{}, nil, nil, nil, httpapp.NativeIdentityDefinitionsNavigation{})
	if err != nil || module != nil {
		t.Fatal("no-storage site constructor was replaced by fake upload capability or startup error", module, err)
	}
}
