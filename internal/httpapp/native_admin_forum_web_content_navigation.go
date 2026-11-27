package httpapp

import "net/url"

// Inputs owns cleaning; navigation preserves only its request-alias echo.
func nativeAdminForumWebContentReturnURL(global bool, controls NativeAdminForumWebContentControls) (string, error) {
	if !nativeAdminForumWebContentDisplayText(controls.RequestClassID) ||
		!nativeAdminForumWebContentDisplayText(controls.RequestSiteID) ||
		!global && controls.RequestSiteID != "" {
		return "", ErrNativeAdminForumWebContentDisplay
	}
	path := NativeAdminScopedForumWebContentPath
	if global {
		path = NativeAdminGlobalForumWebContentPath
	}
	query := url.Values{}
	if controls.RequestClassID != "" {
		query.Set("classid", controls.RequestClassID)
	}
	if global && controls.RequestSiteID != "" {
		query.Set("tositeid", controls.RequestSiteID)
	}
	if len(query) != 0 {
		path += "?" + query.Encode()
	}
	return path, nil
}
