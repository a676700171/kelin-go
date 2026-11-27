package render

import (
	"net/url"
	"testing"
)

func TestNativeAdminSettingsIdentityOwnerMustValidateBeforeGeneric(t *testing.T) {
	for _, scenario := range []string{"desktop", "missing SID", "foreign site without SID", "wrong key without SID", "wrong path without SID", "mobile"} {
		t.Run(scenario, func(t *testing.T) {
			capability := nativeSettingsIdentityRenderFixture()
			u, err := url.Parse(capability.URL)
			if err != nil {
				t.Fatal(err)
			}
			query := u.Query()
			key := "identities"
			if scenario != "desktop" {
				query.Del("sid")
			}
			switch scenario {
			case "foreign site without SID":
				query.Set("siteid", "8")
			case "wrong key without SID":
				key = "domain"
			case "wrong path without SID":
				u.Path = "/admin/domain.html"
			case "mobile":
				query.Del("classid")
				capability.IdentityOwner = nil
			}
			u.RawQuery = query.Encode()
			capability.URL = u.String()
			value, ready := nativeAdminSettingsItemURL(capability, key)
			want := scenario == "desktop" || scenario == "mobile"
			if ready != want || ready && value != capability.URL {
				t.Fatal("typed identity owner was skipped before generic URL admission", scenario, ready)
			}
			_, generic := nativeAdminSettingsURL(capability)
			if generic != (scenario != "desktop") {
				t.Fatal("generic URL behavior changed instead of owner dispatch", scenario, generic)
			}
		})
	}
}
