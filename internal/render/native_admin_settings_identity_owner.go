package render

import (
	"net/url"
	"strconv"
	"strings"
)

// The backend supplies this only after the same-engine identity module is ready.
// It preserves the original desktop menu SID without weakening generic URLs.
type NativeAdminSettingsIdentityOwner struct {
	SiteID string
	SID    string
}

func nativeAdminSettingsIdentityURL(capability NativeAdminSettingsCapability, key string) (string, bool) {
	owner := capability.IdentityOwner
	if key != "identities" || owner == nil || !capability.Registered || owner.SID == "" ||
		strings.ContainsAny(owner.SID, "\x00\r\n\t\\") || strings.Contains(strings.ToLower(owner.SID), ".aspx") {
		return "", false
	}
	siteID, err := strconv.ParseInt(owner.SiteID, 10, 64)
	if err != nil || siteID <= 0 || strconv.FormatInt(siteID, 10) != owner.SiteID {
		return "", false
	}
	u, err := url.Parse(capability.URL)
	if err != nil || u.Path != "/bbs/smalltypelist.html" {
		return "", false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 4 || len(query["siteid"]) != 1 || len(query["classid"]) != 1 || len(query["systype"]) != 1 || len(query["sid"]) != 1 ||
		query.Get("siteid") != owner.SiteID || query.Get("classid") != "0" || query.Get("systype") != "card" || query.Get("sid") != owner.SID {
		return "", false
	}
	query.Del("sid")
	withoutSID := capability
	u.RawQuery = query.Encode()
	withoutSID.URL, withoutSID.IdentityOwner = u.String(), nil
	if _, ok := nativeAdminSettingsURL(withoutSID); !ok {
		return "", false
	}
	original, err := url.Parse(capability.URL)
	if err != nil {
		return "", false
	}
	return original.String(), true
}
