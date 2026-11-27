package repository

import "kelin-go/internal/auth"

// Reuse the current shared native Domain owner rather than a second Users
// reader. This is pointer/binding admission only; it performs no database read.
func NativeAdminOwnerRenameDomainBinding(owner *NativeAdminDirectDomainOwner, application *auth.WAPApplicationState, pool NativeAdminDirectPool) bool {
	if owner == nil || !owner.BoundTo(application) {
		return false
	}
	store := owner.Store()
	return store != nil && store.pool == pool
}
