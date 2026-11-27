package httpapp

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeAdminReadsForumSearchUsesNativeAdminFilter(t *testing.T) {
	const deployedPatterns = "select|unicode|ascii|exec|insert|delete|master|truncate|declare|drop|create|eval|xp_|sp_|command|update"
	for _, test := range []struct {
		name, patterns, query, storage string
	}{
		{"deployed-chinese", deployedPatterns, "\u6545\u969c", "\u6545\u969c"},
		{"deployed-empty-result", deployedPatterns, "kelinadminnomatch55e7e51701764ef6bc3333301a74c323", "kelinadminnomatch55e7e51701764ef6bc3333301a74c323"},
		{"case-insensitive", deployedPatterns, "SeLeCt \u6545\u969c", "* \u6545\u969c"},
		{"sql-like-wildcards", deployedPatterns, "%_\u6545\u969c", "%_\u6545\u969c"},
		{"admin-escaping", deployedPatterns, "'<\"$&\r\n", "\u2018&lt;\u201c$$&amp;[br]"},
		{"regex-not-wap-sanitized", "\u6545\u969c|(?<=a)b|(?<x>c)\\k<x>", "\u6545\u969c ab cc", "* a* *"},
		{"invalid-regex-is-skipped", "[|select", "select ab", "* ab"},
		{"empty-pattern-is-preserved", "select|", "ab", "*a*b*"},
	} {
		t.Run(test.name, func(t *testing.T) {
			controller, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
			values := map[string]string{"KL_In": test.patterns}
			for _, key := range []string{"KL_CHECKCODE", "KL_WAPAdmin_NeedPassWord", "KL_Filter_All"} {
				value, err := controller.dependencies.Settings.GetAppString(legacy.TextFromString(key))
				if err != nil {
					t.Fatal(err)
				}
				values[key] = value.String()
			}
			controller.dependencies.Settings = adminAuthenticationTestSettings(t, values)
			query := url.Values{"q": {test.query}, "pagesize": {"2"}, "page": {"2"}, "classid": {"2"}}
			response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/forum.html?"+query.Encode(), session, true))
			if response.Code != http.StatusOK || !reflect.DeepEqual(data.events, []string{"classes", "posts"}) {
				t.Fatal("native search did not reach the authorized list", response.Code, data.events)
			}
			if data.filter.Keyword != test.query || data.filter.StorageKeyword == nil || *data.filter.StorageKeyword != test.storage ||
				data.filter.Page != 2 || data.filter.PageSize != 2 || data.filter.ClassID != 2 {
				t.Fatal("search text, normalization or pagination changed", data.filter)
			}
			if len(response.Result().Cookies()) != 0 {
				t.Fatal("search GET renewed management authorization")
			}
		})
	}
}
