package main

import "kelin-go/internal/httpapp"

// Both links are advertised only by the real registrars in this composition.
// actorID is the logged-in actor, never the selected row being edited.
type nativeAccountAdminUserModifyAuxiliary struct {
	Rename   *nativeAccountAdminOwnerRenameRoutes
	Identity *httpapp.NativeIdentityDefinitionsModule
}

func (a nativeAccountAdminUserModifyAuxiliary) NativeAdminUserModifyAuxiliaryURLs(siteID, actorID int64) (string, string, bool) {
	if siteID <= 0 || actorID <= 0 || a.Rename == nil || a.Identity == nil {
		return "", "", false
	}
	rename, renameReady := a.Rename.NativeAdminOwnerRenameURL(siteID, actorID)
	identity, identityReady := a.Identity.NativeAdminUserModifyIdentityManagementURL(siteID)
	if !renameReady || !identityReady {
		return "", "", false
	}
	return rename, identity, true
}

var _ httpapp.NativeAdminUserModifyAuxiliaryNavigation = nativeAccountAdminUserModifyAuxiliary{}
