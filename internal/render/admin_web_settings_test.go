package render

import (
	"strings"
	"testing"
)

func TestAdminWebSettingsUsesNativeHTMLRoutes(t *testing.T) {
	body := AdminWebSettings(AdminWebSettingsPage{})
	if !strings.Contains(body, `action="/admin/modifyadminsite.html"`) || !strings.Contains(body, `href="/admin/modifyadminsite.html"`) || strings.Contains(body, ".aspx") {
		t.Fatal("WEB settings must emit direct HTML actions and navigation")
	}
}

func TestAdminWebSettingsRenderStoredEntitiesAndRawTitle(t *testing.T) {
	body := AdminWebSettings(AdminWebSettingsPage{Title: "<script>alert(1)</script>&lt;literal&gt;", Email: "&lt;email&gt;", Tel: "&amp;phone", Copyright: "&lt;/textarea&gt;&lt;script&gt;x&lt;/script&gt;", SiteImage: "/UploadFiles/a/logo.jpg", SiteBanner: "javascript:alert(1)", Stored: true})
	if strings.Contains(body, "<script>") || strings.Contains(body, "</textarea><script>") || strings.Contains(body, `src="javascript:`) {
		t.Fatal("stored markup or URL executed")
	}
	if strings.Contains(body, "&amp;lt;email") || !strings.Contains(body, "&amp;lt;literal&amp;gt;") || !strings.Contains(body, `src="/UploadFiles/a/logo.jpg"`) {
		t.Fatal("wrong raw title / stored ToHtm handling")
	}
	if strings.Contains(body, `type="file"`) || strings.Contains(body, `name="tb_sitelogo"`) || strings.Contains(body, `name="tb_sitebar"`) || !strings.Contains(body, "不支持上传、替换或删除图片") {
		t.Fatal("unsupported upload was offered as usable")
	}
}

func TestAdminWebSettingsRenderRejectedPostIsNotDecoded(t *testing.T) {
	body := AdminWebSettings(AdminWebSettingsPage{Email: "&lt;literal&gt;", Copyright: "</textarea><script>x</script>", Stored: false, Error: "<failed>"})
	if !strings.Contains(body, "&amp;lt;literal&amp;gt;") || strings.Contains(body, "</textarea><script>") || strings.Contains(body, "<failed>") {
		t.Fatal("raw rejected POST was decoded or unsafe")
	}
}

func TestAdminWebSettingsPreviewOnlySameOriginControlledPath(t *testing.T) {
	for _, path := range []string{"https://remote.test/logo.jpg", "//remote.test/logo.jpg", "javascript:alert(1)", "/UploadFiles/../secret", "/UploadFiles/%2e%2e/secret", "/UploadFiles/a\\b.jpg", "/UploadFiles/a.jpg?x=1"} {
		if adminWebSettingsImageURL(path) != "" {
			t.Fatalf("uncontrolled preview %q accepted", path)
		}
	}
	if adminWebSettingsImageURL("/UploadFiles/20261115/logo.jpg") != "/UploadFiles/20261115/logo.jpg" {
		t.Fatal("controlled preview disappeared")
	}
}
