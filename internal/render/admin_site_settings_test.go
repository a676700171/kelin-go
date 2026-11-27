package render

import (
	"strconv"
	"strings"
	"testing"
)

func TestAdminSiteSettingsEscapesForms(t *testing.T) {
	malicious := `"><script>alert(1)</script>&`
	body := AdminSiteSettings(AdminSiteSettingsPage{Title: malicious, Action: "/admin/siteinfo.html", Token: malicious, Error: malicious, Fields: []AdminSiteSettingsField{{Name: "sitename", Label: malicious, Value: malicious}, {Name: "charfilter", Value: malicious, Multiline: true}, {Name: "MailServerPassWord", Value: malicious, Password: true}}})
	if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") || !strings.Contains(body, `type="password"`) || !strings.Contains(body, `accept-charset="utf-8"`) {
		t.Fatal("unescaped form data or password/form attribute missing")
	}
}

func TestAdminSiteSettingsUsesNativeHTMLRoutes(t *testing.T) {
	body := AdminSiteSettings(AdminSiteSettingsPage{Action: "/admin/siteinfo.html"})
	for _, attribute := range []string{`action="/admin/siteinfo.html"`, `href="/admin/siteinfo.html"`, `href="/admin/sitedefaults.html"`, `href="/admin/sitebasetree.html"`} {
		if !strings.Contains(body, attribute) {
			t.Fatal("missing native route", attribute)
		}
	}
	if strings.Contains(body, ".aspx") {
		t.Fatal("site settings still emits ASPX navigation")
	}
}

func TestAdminSiteSettingsHasAllDefaultSlots(t *testing.T) {
	var params [33]string
	for i := range params {
		params[i] = "value-" + strconv.Itoa(i)
	}
	fields := AdminSiteDefaultFields(params)
	if len(fields) != 33 {
		t.Fatal("slot count")
	}
	for i, field := range fields {
		if field.Name != "par"+strconv.Itoa(i) || field.Value != params[i] || field.Label == "" {
			t.Fatalf("slot %d changed", i)
		}
	}
}

func TestAdminSiteSettingsDecodesStoredEntitiesWithoutMarkup(t *testing.T) {
	body := AdminSiteSettings(AdminSiteSettingsPage{Fields: []AdminSiteSettingsField{{Name: "sitename", Value: "&lt;b&gt;&amp;"}, {Name: "par10", Value: "&lt;/textarea&gt;&lt;script&gt;", Multiline: true}}})
	if !strings.Contains(body, `value="&lt;b&gt;&amp;"`) || strings.Contains(body, `value="&amp;lt;`) || strings.Contains(body, "<script>") {
		t.Fatal("stored ToHtm values changed on form reread or became markup")
	}
}

func TestAdminSiteSettingsAvailableNavigationKeeps33AndLegacyMode(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		var params [33]string
		for i := range params {
			params[i] = "stored-" + strconv.Itoa(i)
		}
		p := AdminSiteSettingsPage{AvailableOnly: true, Title: "33 defaults", SiteID: "1000", Action: "/admin/sitedefaults.html", Token: "csrf-token", Revision: "revision-token", Fields: AdminSiteDefaultFields(params), ReadOnly: readOnly}
		body := AdminSiteSettings(p)
		index, basicPending := false, false
		for _, n := range nativeDefaultsRendererNodes(t, body) {
			if n.Data == "a" {
				href := nativeDefaultsRendererAttr(n, "href")
				if href == "/admin/index.html" {
					index = nativeDefaultsRendererAttr(n, "target") == "_top"
				} else if href != "/admin/sitedefaults.html" {
					t.Fatal("33 native defaults retained dead href", href)
				}
			}
			if n.Data == "span" && nativeDefaultsRendererAttr(n, "data-pending") == "1" {
				basicPending = nativeDefaultsRendererAttr(n, "aria-disabled") == "true" && !nativeDefaultsRendererHasAttr(n, "href")
			}
			if n.Data == "form" && nativeDefaultsRendererAttr(n, "action") != p.Action {
				t.Fatal("navigation mode changed 33 save action")
			}
		}
		controls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, body))
		if !index || !basicPending || len(controls) != 36 || len(controls["par64"]) != 0 || nativeDefaultsRendererAttr(controls["csrf"][0], "value") != p.Token || nativeDefaultsRendererAttr(controls["revision"][0], "value") != p.Revision {
			t.Fatal("33 native navigation/complete protocol/CSRF/revision changed")
		}
		for i := range params {
			if len(controls["par"+strconv.Itoa(i)]) != 1 {
				t.Fatal("33 parameter disappeared")
			}
		}
		p.AvailableOnly = false
		old := AdminSiteSettings(p)
		if !strings.Contains(old, `href="/admin/siteinfo.html"`) || !strings.Contains(old, `href="/admin/sitebasetree.html"`) {
			t.Fatal("legacy 33 navigation changed")
		}
	}
}
