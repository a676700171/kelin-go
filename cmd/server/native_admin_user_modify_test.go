package main

import (
	"testing"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func TestNativeAccountAdminUserModifyFactoryDoesNotInventPopupRoutes(t *testing.T) {
	if _, err := nativeAccountAdminUserModifyRoutes(&httpapp.NativeAdminReads{}, repository.NativeAdminDirectPool{}, repository.NativeAdminUserBulkLockSchema{}, nil); err == nil {
		t.Fatal("missing original popup registrars enabled user editor")
	}
}
