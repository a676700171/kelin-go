package render

import (
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func TestAdminUserAddDraftOriginalFieldsSafeAndPasswordNeverReflected(t *testing.T) {
	body := AdminUserAdd(AdminUserAddPage{SourceSiteID: 7, TargetSiteID: 8, Super: true, R: "12345", Fields: map[string]string{"tousername": "<script>", "topassword": "secret", "tonickname": "&lt;literal&gt;"}})
	for _, want := range []string{`action="/Admin/admin_wapreg.html"`, `name="action" value="goadd"`, `name="tositeid" value="8"`, `name="tomobile" value="13"`, `name="tousername" value="&lt;script&gt;"`, `name="tonickname" value="&amp;lt;literal&amp;gt;"`, `type="password" name="topassword"`, `<strong>1234</strong>`} {
		if !strings.Contains(body, want) {
			t.Fatal("missing", want)
		}
	}
	if strings.Contains(body, "secret") || strings.Contains(body, `<script>`) {
		t.Fatal("unsafe reflection")
	}
	body = AdminUserAdd(AdminUserAddPage{SourceSiteID: 7, TargetSiteID: 8, ImageCaptcha: true, R: "12345"})
	if strings.Contains(body, `name="tositeid"`) || !strings.Contains(body, `/admin/captcha.gif?r=12345`) {
		t.Fatal("non-super target or image captcha changed")
	}
}

func TestAdminUserAddDraftConfirmedCreationAndUnknownWriteDoNotOfferRetry(t *testing.T) {
	body := AdminUserAdd(AdminUserAddPage{Info: "OK", Created: &repository.AdminManagedUser{UserID: 72, SiteID: 7, Values: map[string]string{"username": "member"}}})
	if strings.Contains(body, `<form`) || !strings.Contains(body, `UserModify.html?UserID=72`) {
		t.Fatal("created member did not render confirmed identity")
	}
	body = AdminUserAdd(AdminUserAddPage{WriteAttempted: true, Fields: map[string]string{"tousername": "a&b"}})
	if strings.Contains(body, `<form`) || !strings.Contains(body, `TextBox2=a%26b`) {
		t.Fatal("unknown write offered blind resubmission")
	}
}

func TestAdminUserAddDraftSiteEntryExposesRealOrdinaryLinkNotFakeSiteCreation(t *testing.T) {
	body := AdminUserAddSiteEntry(7, "a&b")
	if !strings.Contains(body, `admin_wapreg.html?sid=a%26b&amp;siteid=7`) || !strings.Contains(body, "尚未开放提交") || strings.Contains(body, `<form`) {
		t.Fatal("site registration falsely claimed complete")
	}
}
