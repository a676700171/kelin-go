package render

import (
	"strings"
	"testing"
)

func TestAdminLeftEnhancedUsesModernDOMAndDailyShortcuts(t *testing.T) {
	body := AdminLeftEnhanced("1000", "1000", "sid")
	if strings.Contains(body, "document.all(") || !strings.Contains(body, `document.getElementById("siteadmin")`) {
		t.Fatal("active menu still uses IE-only DOM")
	}
	for _, link := range []string{"/admin/sitebasetree.html", "/admin/forum.html", "/admin/usermanage.html"} {
		if !strings.Contains(body, link) {
			t.Fatal("missing daily shortcut", link)
		}
	}
	if !strings.Contains(AdminLeft("1000", "1000", "sid"), "document.all(") {
		t.Fatal("recovered original menu unexpectedly changed")
	}
}

func TestAdminSiteTreeEscapesContext(t *testing.T) {
	body := AdminSiteBaseTree(`1000"><script>`, `sid&"`)
	if strings.Contains(body, `<script>`) || strings.Contains(body, `sid&"`) || !strings.Contains(body, "sid%26%22") {
		t.Fatal("unescaped context in settings navigation")
	}
}

func TestAdminSiteTreeUsesNativeSettingsRoutes(t *testing.T) {
	body := AdminSiteBaseTree("1000", "sid")
	for _, wanted := range []string{`href="/admin/siteinfo.html?`, `href="/admin/sitedefaults.html?`, `href="/admin/domain.html?`, `href="/admin/sms_close.html?`, `src="/admin/siteinfo.html"`} {
		if !strings.Contains(body, wanted) {
			t.Fatal("missing native setting route", wanted)
		}
	}
	if strings.Contains(body, "/admin/siteinfo.aspx") || strings.Contains(body, "/admin/sitedefaults.aspx") {
		t.Fatal("ported settings are linked by obsolete ASPX routes")
	}
}
