package main

import (
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// Both services use the already admitted account pool and current UserDDL.
// Construct both before installing expiry so a dependency failure cannot leave
// a partly installed read service behind.
func nativeAccountAdminPolicyAndExpiry(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema) (*repository.NativeAdminDirectRegistrationPolicyRepository, error) {
	policy, err := repository.NewNativeAdminDirectRegistrationPolicyRepository(pool)
	if err != nil {
		return nil, err
	}
	expiry, err := httpapp.NewNativeAdminUserAccessExpiryService(reads, pool, schema)
	if err != nil {
		return nil, err
	}
	if err := reads.InstallNativeAdminUserAccessExpiry(expiry); err != nil {
		return nil, err
	}
	return policy, nil
}
