package httpapp

import (
	"strings"
	"testing"
)

func TestNativeAdminForumWebFeatureTimeoutPluginTypeExact(t *testing.T) {
	for _, source := range []string{"admin", "Admin", "ADMIN", "hjw", "HJW", "HjW"} {
		present, err := NewNativeAdminForumWebFeatureTimeoutDisplayPresenter(source)
		if err != nil {
			t.Fatal(err)
		}
		body, err := present(NativeAdminForumWebFeatureTimeoutPresentation{Type: -1, OriginalPath: NativeAdminGlobalForumWebContentPath})
		message := "\u62b1\u6b49\uff0c\u6682\u65f6\u4e0d\u80fd\u4f7f\u7528\u6b64\u529f\u80fd\uff0c\u539f\u56e0\u8fd8\u6ca1\u6709\u5b89\u88c5\u548c\u5f00\u542f\u6b64\u63d2\u4ef6\u3002"
		if err != nil || strings.Count(body, message) != 1 || strings.Contains(body, "aikelink.com") || strings.Contains(body, "kelink.com") {
			t.Fatal("type=-1 became another prompt", err)
		}
	}
}

func TestNativeAdminForumWebFeatureTimeoutRegistrationSourceSpecific(t *testing.T) {
	for _, tc := range []struct {
		source      string
		link, other string
	}{
		{"admin", "aikelink.com", `href="http://kelink.com"`},
		{"Admin", "aikelink.com", `href="http://kelink.com"`},
		{"hjw", "kelink.com", "aikelink.com"},
		{"HJW", "kelink.com", "aikelink.com"},
	} {
		present, err := NewNativeAdminForumWebFeatureTimeoutDisplayPresenter(tc.source)
		if err != nil {
			t.Fatal(err)
		}
		body, err := present(NativeAdminForumWebFeatureTimeoutPresentation{Type: -2, OriginalPath: NativeAdminScopedForumWebContentPath})
		message := "\u8bf7\u8054\u7cfb\u67ef\u6797\u5b98\u65b9\u7f51\u8d2d\u4e70\u6b63\u7248\u8f6f\u4ef6\uff1a"
		if err != nil || !strings.Contains(body, message+`<a href="http://`+tc.link+`">`+tc.link+`</a>`) || strings.Contains(body, tc.other) {
			t.Fatal("type=-2 selected wrong original vendor source", err)
		}
	}
}

func TestNativeAdminForumWebFeatureTimeoutOriginalStandaloneStructure(t *testing.T) {
	present, err := NewNativeAdminForumWebFeatureTimeoutDisplayPresenter("admin")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []int{-1, -2} {
		body, err := present(NativeAdminForumWebFeatureTimeoutPresentation{Type: kind, OriginalPath: NativeAdminGlobalForumWebContentPath})
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{`charset=utf-8`, `body{boder:0px}`, "<title>\u63d0\u793a</title>", `<div class="HtmlCode">`, "<p><img src=\"/NetImages/error.png\" alt=\"\u51fa\u9519\u5566\" align=\"center\"/>", "\u3010<a href=\"javascript:window.history.back();\">\u8fd4\u56de</a>\u3011"} {
			if !strings.Contains(body, token) {
				t.Fatal("original timeout structure missing", token)
			}
		}
		for _, absent := range []string{"/NetImages/session.gif", "KL_Cookies_Login", "sessiontimeout.html", NativeAdminGlobalForumWebContentPath, "http-equiv=\"refresh\"", "<form"} {
			if strings.Contains(body, absent) {
				t.Fatal("generic timeout/redirect/request reflection added", absent)
			}
		}
	}
}

func TestNativeAdminForumWebFeatureTimeoutNoDefaultOrForeignInput(t *testing.T) {
	for _, source := range []string{"", " admin", "admin ", "admin/", "admin\\", "adm\u0131n", "unknown"} {
		if present, err := NewNativeAdminForumWebFeatureTimeoutDisplayPresenter(source); err == nil || present != nil {
			t.Fatal("source selection defaulted/trimmed")
		}
	}
	present, err := NewNativeAdminForumWebFeatureTimeoutDisplayPresenter("hjw")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []int{0, 1, -3} {
		if body, err := present(NativeAdminForumWebFeatureTimeoutPresentation{Type: kind, OriginalPath: NativeAdminGlobalForumWebContentPath}); err == nil || body != "" {
			t.Fatal("non-feature type fell back")
		}
	}
	for _, path := range []string{"", "/admin/sessiontimeout.html", NativeAdminGlobalForumWebContentPath + "?type=-1", "/bbs/userlist.aspx", "/unrelated.html"} {
		if body, err := present(NativeAdminForumWebFeatureTimeoutPresentation{Type: -1, OriginalPath: path}); err == nil || body != "" {
			t.Fatal("foreign original path accepted")
		}
	}
}
