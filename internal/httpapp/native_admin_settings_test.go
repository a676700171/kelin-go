package httpapp

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestNativeAdminSettingsNavigationUsesFreshIdentityAndRegisteredTargets(t *testing.T) {
	s, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
	nativeAdminSiteTestLogin(t, router, session)
	response, err := s.settingsTree(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, "/admin/sitebasetree.html?siteid=999&sid=untrusted", session.ID(), nil))
	if err != nil || response.Status != http.StatusOK || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("native settings tree did not render", response.Status, err)
	}
	body := string(response.Body)
	if strings.Count(body, `data-settings-key=`) != 27 || !strings.Contains(body, `href="/admin/sitedefaults.html"`) || !strings.Contains(body, `src="/admin/settingstip.html"`) || strings.Contains(body, "untrusted") || strings.Contains(body, ".aspx") {
		t.Fatal("tree lost original inventory or inferred request capabilities")
	}
	if len(defaults.trace) != 0 || len(accounts.reads) == 0 {
		t.Fatal("navigation read private settings or skipped fresh identity")
	}
	response, err = s.settingsTip(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, "/admin/settingstip.html", session.ID(), nil))
	if err != nil || response.Status != http.StatusOK || !strings.Contains(string(response.Body), "/NetImages/tree/plus.gif") {
		t.Fatal("original initial help did not render", err)
	}
}

func TestNativeAdminSettingsRejectsAnonymousMutationAndRoleDrift(t *testing.T) {
	for _, scenario := range []string{"anonymous", "post", "stale role", "forum role"} {
		t.Run(scenario, func(t *testing.T) {
			s, router, accounts, defaults, session := nativeAdminSiteTestFixture(t)
			method, want := http.MethodGet, http.StatusFound
			if scenario == "forum role" {
				accounts.account.Profile.ManagerLevel = "04"
				accounts.expectedSIDRole = "04"
			}
			if scenario != "anonymous" && scenario != "post" {
				nativeAdminSiteTestLogin(t, router, session)
			}
			switch scenario {
			case "post":
				method, want = http.MethodPost, http.StatusMethodNotAllowed
			case "stale role":
				accounts.account.Profile.ManagerLevel = "04"
			case "forum role":
				want = http.StatusForbidden
			}
			response, err := s.settingsTree(context.Background(), nativeAdminSiteTestRequest(method, "/admin/sitebasetree.html", session.ID(), nil))
			if err != nil || response.Status != want || strings.Contains(string(response.Body), "data-settings-key") || len(defaults.trace) != 0 {
				t.Fatal("settings navigation bypassed identity/method/role barrier", response.Status, want, err)
			}
		})
	}
}
