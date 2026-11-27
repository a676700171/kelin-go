package main

import (
	"testing"

	"kelin-go/internal/httpapp"
)

func TestNativeAccountAdminUserModifyAuxiliaryRequiresBothRealModules(t *testing.T) {
	for _, auxiliary := range []nativeAccountAdminUserModifyAuxiliary{
		{},
		{Rename: &nativeAccountAdminOwnerRenameRoutes{}},
		{Identity: &httpapp.NativeIdentityDefinitionsModule{}},
		{Rename: &nativeAccountAdminOwnerRenameRoutes{}, Identity: &httpapp.NativeIdentityDefinitionsModule{}},
	} {
		if rename, identity, ready := auxiliary.NativeAdminUserModifyAuxiliaryURLs(1000, 1000); ready || rename != "" || identity != "" {
			t.Fatal("unregistered or missing route module advertised links", rename, identity, ready)
		}
	}
}

func TestNativeAccountAdminUserModifyAuxiliaryRejectsInvalidActorAndSite(t *testing.T) {
	auxiliary := nativeAccountAdminUserModifyAuxiliary{Rename: &nativeAccountAdminOwnerRenameRoutes{settingsReady: true}, Identity: &httpapp.NativeIdentityDefinitionsModule{}}
	for _, ids := range [][2]int64{{0, 1000}, {1000, 0}, {-1, 1000}, {1000, -1}} {
		if rename, identity, ready := auxiliary.NativeAdminUserModifyAuxiliaryURLs(ids[0], ids[1]); ready || rename != "" || identity != "" {
			t.Fatal("invalid site/actor advertised links", ids, rename, identity, ready)
		}
	}
}
