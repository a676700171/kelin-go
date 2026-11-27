package render

import (
	"net/url"
	"strconv"
	"strings"
)

// Supplied only by the same-engine layout registrar after admitted Session
// identity. This witnesses presentation scope, not page authorization.
type NativeAdminSettingsLayoutOwner struct {
	SiteID string
	SID    string
}

func nativeAdminSettingsItemURL(capability NativeAdminSettingsCapability, key string) (string, bool) {
	// Preserve the original raw URL rejection before parsing or query cleanup.
	if !capability.Registered || capability.URL == "" || strings.TrimSpace(capability.URL) != capability.URL || strings.ContainsAny(capability.URL, "\\\r\n\t") {
		return "", false
	}
	if capability.IdentityOwner != nil {
		return nativeAdminSettingsIdentityURL(capability, key)
	}
	if value, ok := nativeAdminSettingsURL(capability); ok {
		return value, true
	}
	owner := capability.LayoutOwner
	if key != "layout_one" || owner == nil || owner.SID == "" || strings.ContainsAny(owner.SID, "\x00\r\n\t\\") || strings.Contains(strings.ToLower(owner.SID), ".aspx") {
		return "", false
	}
	site, err := strconv.ParseInt(owner.SiteID, 10, 64)
	if err != nil || site <= 0 || strconv.FormatInt(site, 10) != owner.SiteID {
		return "", false
	}
	u, err := url.Parse(capability.URL)
	if err != nil || u.Path != "/admin/wapindexeditwap.html" {
		return "", false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 3 || len(query["siteid"]) != 1 || len(query["classid"]) != 1 || len(query["sid"]) != 1 ||
		query.Get("siteid") != owner.SiteID || query.Get("classid") != "0" || query.Get("sid") != owner.SID {
		return "", false
	}
	// The generic URL gate is unchanged. Only remove the witnessed SID for
	// validation, then retain the original URL for this one proven owner.
	query.Del("sid")
	u.RawQuery = query.Encode()
	withoutSID := capability
	withoutSID.URL, withoutSID.LayoutOwner = u.String(), nil
	if _, ok := nativeAdminSettingsURL(withoutSID); !ok {
		return "", false
	}
	u, err = url.Parse(capability.URL)
	if err != nil {
		return "", false
	}
	return u.String(), true
}
