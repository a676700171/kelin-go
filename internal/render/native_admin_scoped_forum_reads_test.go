package render

import (
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func nativeScopedForumRenderFixture() AdminForumPage {
	return AdminForumPage{SiteID: "1000", Token: "controlled-review-token", CanAudit: true, Filter: repository.AdminForumFilter{Status: "pending", Page: 1, PageSize: 20}, List: repository.AdminForumList{Page: 1, PageSize: 20, Pages: 1, Total: 1, Posts: []repository.AdminForumPost{{ID: 71, SiteID: 1000, ClassID: 9, Title: "<stored>&title", Check: 1}}}}
}

func TestNativeAdminScopedForumRendererDoesNotChangeExistingReadonlyEntry(t *testing.T) {
	body := NativeAdminForumRead(nativeScopedForumRenderFixture())
	if strings.Contains(body, "controlled-review-token") || strings.Contains(body, `method="post"`) || strings.Contains(body, `name="csrf"`) || strings.Contains(body, "nativeAdminScopedForumSubmit('check')") {
		t.Fatal("existing read API gained a write capability")
	}
}

func TestNativeAdminScopedForumRendererProvidesRealSelectedReviewForm(t *testing.T) {
	body := NativeAdminScopedForumRead(nativeScopedForumRenderFixture())
	for _, required := range []string{`id="native-scoped-forum-review" method="post" action="/admin/forum.html"`, `name="csrf" value="controlled-review-token"`, `name="CommandType"`, `name="hidHangBiaoShis"`, "nativeAdminScopedForumSubmit('check')", "nativeAdminScopedForumSubmit('uncheck')", `name="chkSelect" value="71"`, "&lt;stored&gt;&amp;title"} {
		if !strings.Contains(body, required) {
			t.Fatal("missing scoped ABI or escaped data", required)
		}
	}
}

func TestNativeAdminScopedForumRendererNeedsBothAuthorityAndToken(t *testing.T) {
	for _, change := range []int{0, 1} {
		page := nativeScopedForumRenderFixture()
		if change == 0 {
			page.CanAudit = false
		} else {
			page.Token = ""
		}
		page.Message = "<denied>"
		body := NativeAdminScopedForumRead(page)
		if strings.Contains(body, `method="post"`) || strings.Contains(body, "nativeAdminScopedForumSubmit('check')") || !strings.Contains(body, "&lt;denied&gt;") {
			t.Fatal("readonly role gained a form or unsafe feedback")
		}
	}
}
