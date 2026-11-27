package main

import (
	"testing"

	"kelin-go/internal/repository"
)

func TestNativeAccountUserDeleteInstallerCannotSkipMissingReadPool(t *testing.T) {
	if err := nativeAccountInstallAdminUserDeletes(nil, repository.NativeAdminDirectPool{}); err == nil {
		t.Fatal("missing actual startup metadata or reads became deletion capability")
	}
}
