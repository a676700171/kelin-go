package render

import (
	"strings"
	"testing"
)

func TestNativeAdminDomainDynamicFormAndOriginalBlankUnbind(t *testing.T) {
	body := NativeAdminDomain(AdminNativeDomainPage{SiteID: "7", Domain: "site.test", RealPath: "http://site.test/?siteid=7", ServerIP: "192.0.2.17", Token: "csrf-token", Loaded: true, ShowForm: true, Enabled: true})
	for _, want := range []string{`charset="utf-8"`, `data-kelin-unified="1"`, `action="/admin/domain.html"`, `method="post"`, `name="csrf" value="csrf-token"`, `name="action" value="gomod"`, `name="domain" value="site.test"`, "http://site.test/?siteid=7", "192.0.2.17", "我的域名：", "/admin/sitebasetree.html", "20261115-compact-go-v3"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, ".aspx") || strings.Contains(body, "required") {
		t.Fatal("old route or forbidden empty-domain restriction")
	}
}

func TestNativeAdminDomainEscapesAllUntrustedText(t *testing.T) {
	bad := `"><script>alert(1)</script>`
	body := NativeAdminDomain(AdminNativeDomainPage{SiteID: bad, Domain: bad, RealPath: bad, ServerIP: bad, Token: bad, Message: bad, Error: bad, Loaded: true, ShowForm: true})
	if strings.Contains(body, "<script>") || strings.Contains(body, bad) || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("untrusted stored/form/message content became markup")
	}
}

func TestNativeAdminDomainPendingAndVersionPresentation(t *testing.T) {
	for _, p := range []AdminNativeDomainPage{
		{Error: "dependency unavailable"},
		{Loaded: true, ShowForm: false, Domain: "existing.test", Version: "0"},
	} {
		body := NativeAdminDomain(p)
		if strings.Contains(body, "<form") || strings.Contains(body, "保存成功") {
			t.Fatal("pending/read-only presentation invented an operation")
		}
	}
	body := NativeAdminDomain(AdminNativeDomainPage{Loaded: true, ShowForm: true})
	if !strings.Contains(body, `name="domain" value=""`) || !strings.Contains(body, `data-binding-enabled="false"`) || strings.Contains(body, "未绑定") || strings.Contains(body, "管理员未开放") {
		t.Fatal("blank producer state was replaced by invented original-page text")
	}
}
