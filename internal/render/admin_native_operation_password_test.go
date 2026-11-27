package render

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestNativeAdminOperationPasswordFormAndNoPasswordEcho(t *testing.T) {
	p := AdminNativeOperationPasswordPage{Title: "Default settings", SiteID: "7", Action: "/admin/sitedefaults.html", Token: `token'"<unsafe>`, Error: "wrong <password>"}
	body := NativeAdminOperationPassword(p)
	controls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, body))
	if len(controls) != 3 || len(controls["needpassword"]) != 1 || nativeDefaultsRendererAttr(controls["needpassword"][0], "type") != "password" || nativeDefaultsRendererHasAttr(controls["needpassword"][0], "value") {
		t.Fatal("password form has extra configuration or echoed password")
	}
	if nativeDefaultsRendererAttr(controls["action"][0], "value") != "authorize" || nativeDefaultsRendererAttr(controls["csrf"][0], "value") != p.Token || strings.Contains(body, "wrong <password>") {
		t.Fatal("password/CSRF contract or escaping failed")
	}
	for _, node := range nativeDefaultsRendererNodes(t, body) {
		if node.Type == html.ElementNode && node.Data == "form" && (nativeDefaultsRendererAttr(node, "action") != p.Action || nativeDefaultsRendererAttr(node, "method") != "post") {
			t.Fatal("password form does not use direct native POST")
		}
	}
	if !strings.Contains(body, "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3") || strings.Contains(body, ".aspx") {
		t.Fatal("password page lost compact native layout")
	}
}

func TestNativeAdminOperationPasswordNoFormForMissingOrUnsafeDependency(t *testing.T) {
	for _, p := range []AdminNativeOperationPasswordPage{
		{Action: "/admin/sitedefaults.html"},
		{Action: "/admin/sitedefaults.html", Token: "token", Pending: "not connected"},
		{Action: "https://fixture.test/admin/sitedefaults.html", Token: "token"},
		{Action: "/admin/../sitedefaults.html", Token: "token"},
		{Action: "/admin/sitedefaults.aspx", Token: "token"},
		{Action: "/admin/sitedefaults.html?redirect=other", Token: "token"},
		{Action: "/admin/site\ndefaults.html", Token: "token"},
	} {
		if strings.Contains(NativeAdminOperationPassword(p), "<form") {
			t.Fatal("missing token/pending/unsafe action still emitted form")
		}
	}
}

func TestNativeAdminOperationPasswordAvailableNavigationKeepsNativeAuthorization(t *testing.T) {
	for _, pending := range []string{"", "authorization unavailable"} {
		p := AdminNativeOperationPasswordPage{AvailableOnly: true, Title: "defaults", SiteID: "1000", Action: "/admin/sitedefaults.html", Token: "csrf-token", Pending: pending}
		body := NativeAdminOperationPassword(p)
		index := false
		for _, n := range nativeDefaultsRendererNodes(t, body) {
			if n.Type != html.ElementNode {
				continue
			}
			if n.Data == "a" {
				if nativeDefaultsRendererAttr(n, "href") != "/admin/index.html" || nativeDefaultsRendererAttr(n, "target") != "_top" {
					t.Fatal("password page retained dead navigation")
				}
				index = true
			}
			if n.Data == "form" && nativeDefaultsRendererAttr(n, "action") != p.Action {
				t.Fatal("available mode changed authorization POST")
			}
		}
		if !index || strings.Contains(body, `href="/admin/sitebasetree.html"`) {
			t.Fatal("password page did not return to the registered native index")
		}
		controls := nativeDefaultsRendererControls(nativeDefaultsRendererNodes(t, body))
		if pending == "" {
			if len(controls) != 3 || nativeDefaultsRendererAttr(controls["action"][0], "value") != "authorize" || nativeDefaultsRendererAttr(controls["csrf"][0], "value") != p.Token || nativeDefaultsRendererHasAttr(controls["needpassword"][0], "value") {
				t.Fatal("available mode altered password/CSRF/no-echo contract")
			}
		} else if len(controls) != 0 {
			t.Fatal("pending authorization created a form")
		}
		p.AvailableOnly = false
		if !strings.Contains(NativeAdminOperationPassword(p), `href="/admin/sitebasetree.html"`) {
			t.Fatal("legacy password navigation changed")
		}
	}
}
