package render

import (
	"net/url"
	"strings"
	"testing"
)

func nativeSettingsIdentityRenderFixture() NativeAdminSettingsCapability {
	query := url.Values{"siteid": {"7"}, "classid": {"0"}, "systype": {"card"}, "sid": {"actual+sid&value"}}
	return NativeAdminSettingsCapability{URL: "/bbs/smalltypelist.html?" + query.Encode(), Registered: true,
		IdentityOwner: &NativeAdminSettingsIdentityOwner{SiteID: "7", SID: "actual+sid&value"}}
}

func TestNativeAdminSettingsIdentityOwnerPreservesExactScopeAndGenericSIDGate(t *testing.T) {
	for _, scenario := range []string{"ready", "no owner", "wrong key", "wrong path", "wrong site", "wrong class", "wrong systype", "extra credential", "duplicate SID", "absolute", "noncanonical owner site", "different SID", "unregistered", "control SID", "encoded path"} {
		t.Run(scenario, func(t *testing.T) {
			capability := nativeSettingsIdentityRenderFixture()
			key := "identities"
			u, err := url.Parse(capability.URL)
			if err != nil {
				t.Fatal(err)
			}
			query := u.Query()
			switch scenario {
			case "no owner":
				capability.IdentityOwner = nil
			case "wrong key":
				key = "layout_one"
			case "wrong path":
				u.Path = "/bbs/other.html"
			case "wrong site":
				query.Set("siteid", "8")
			case "wrong class":
				query.Set("classid", "7")
			case "wrong systype":
				query.Set("systype", "other")
			case "extra credential":
				query.Set("needpassword", "not-allowed")
			case "duplicate SID":
				query.Add("sid", "second")
			case "absolute":
				u.Scheme, u.Host = "https", "other.invalid"
			case "noncanonical owner site":
				capability.IdentityOwner.SiteID = "007"
			case "different SID":
				capability.IdentityOwner.SID = "another"
			case "unregistered":
				capability.Registered = false
			case "control SID":
				capability.IdentityOwner.SID = "actual\r\nsid"
			case "encoded path":
				u.RawPath = "/bbs/%73malltypelist.html"
			}
			u.RawQuery = query.Encode()
			capability.URL = u.String()
			value, ready := nativeAdminSettingsItemURL(capability, key)
			if ready != (scenario == "ready") || ready && value != capability.URL {
				t.Fatal("identity-only gate accepted unproven URL/scope", scenario, ready)
			}
			if _, generic := nativeAdminSettingsURL(capability); generic {
				t.Fatal("generic SID rejection was weakened")
			}
		})
	}
}

func TestNativeAdminSettingsIdentityMenuKeepsDesktopAndMobilePositions(t *testing.T) {
	capability := nativeSettingsIdentityRenderFixture()
	desktop := NativeAdminSettingsTree(NativeAdminSettingsScope{Links: map[string]NativeAdminSettingsCapability{"identities": capability}})
	if strings.Count(desktop, `data-settings-key="identities"`) != 1 || !strings.Contains(desktop, `data-settings-key="identities" href="/bbs/smalltypelist.html?`) ||
		strings.Index(desktop, `data-settings-key="manual_medals"`) >= strings.Index(desktop, `data-settings-key="identities"`) || strings.Index(desktop, `data-settings-key="identities"`) >= strings.Index(desktop, `data-settings-key="desktop_css"`) {
		t.Fatal("desktop identity entry changed original count/position or lost typed SID link")
	}
	u, err := url.Parse(capability.URL)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	query.Del("sid")
	query.Del("classid")
	u.RawQuery = query.Encode()
	capability.URL, capability.IdentityOwner = u.String(), nil
	mobile := NativeAdminSettingsMobileBody(NativeAdminSettingsScope{Links: map[string]NativeAdminSettingsCapability{"identities": capability}})
	if strings.Count(mobile, `data-settings-key="identities"`) != 1 || !strings.Contains(mobile, `data-settings-key="identities" href="/bbs/smalltypelist.html?siteid=7&amp;systype=card"`) ||
		strings.Index(mobile, `data-settings-key="manual_medals"`) >= strings.Index(mobile, `data-settings-key="identities"`) || strings.Index(mobile, `data-settings-key="identities"`) >= strings.Index(mobile, `data-settings-key="rename_user"`) {
		t.Fatal("mobile identity entry changed original query/count/position")
	}
}
