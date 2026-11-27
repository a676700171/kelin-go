package render

import (
	"fmt"
	"strings"
	"testing"
)

func TestNativeAdminRegistrationPolicyDynamicFormAndAllOriginalModes(t *testing.T) {
	labels := []string{"0_只开手动注册", "1_只开短信注册", "2_关闭所有注册", "3_显示短信注册和手动注册", "4_只开手动注册+邀请码验证", "5_只开手动注册+邮件验证"}
	for mode, label := range labels {
		t.Run(fmt.Sprintf("mode%d", mode), func(t *testing.T) {
			body := NativeAdminRegistrationPolicy(AdminNativeRegistrationPolicyPage{SiteID: "7", Token: "policy-token", Revision: "policy-revision", IsClose: int64(mode), Remark: "stored details", Loaded: true})
			for _, want := range []string{`data-kelin-unified="1"`, `charset="utf-8"`, `method="post"`, `action="/admin/sms_close.html"`, `accept-charset="utf-8"`, `name="csrf" value="policy-token"`, `name="revision" value="policy-revision"`, `name="action" value="edit"`, `id="isclose" name="isclose"`, `name="remark"`, "stored details", label, `data-siteid="7"`, "/admin/sitebasetree.html", "20261115-compact-go-v3"} {
				if !strings.Contains(body, want) {
					t.Errorf("mode %d missing %q", mode, want)
				}
			}
			if strings.Count(body, " selected") != 1 || !strings.Contains(body, fmt.Sprintf(`<option value="%d" selected>`, mode)) {
				t.Fatal("selected mode did not match dynamic stored state")
			}
			for _, forbidden := range []string{".aspx", `name="checkcode"`, `name="myorder"`, `name="myorderid"`, `name="firstname"`, `name="siteid"`, `name="userid"`, "保存成功"} {
				if strings.Contains(body, forbidden) {
					t.Errorf("forbidden legacy/secret/identity/fixed-success output %q", forbidden)
				}
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyEscapesStoredAndRequestText(t *testing.T) {
	bad := `"><script>alert(1)</script></textarea><input name="checkcode">`
	for _, field := range []string{"site", "token", "revision", "remark", "message", "error", "pending"} {
		t.Run(field, func(t *testing.T) {
			p := AdminNativeRegistrationPolicyPage{SiteID: "7", Token: "token", Revision: "revision", Loaded: true}
			switch field {
			case "site":
				p.SiteID = bad
			case "token":
				p.Token = bad
			case "revision":
				p.Revision = bad
			case "remark":
				p.Remark = bad
			case "message":
				p.Message = bad
			case "error":
				p.Error = bad
			case "pending":
				p.Pending = bad
			}
			body := NativeAdminRegistrationPolicy(p)
			if strings.Contains(body, "<script>") || strings.Contains(body, bad) || strings.Contains(body, `<input name="checkcode">`) || !strings.Contains(body, "&lt;script&gt;") {
				t.Fatal("untrusted value became HTML")
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyPendingReadonlyAndMissingTokenNeverSubmit(t *testing.T) {
	for _, tc := range []struct {
		name string
		page AdminNativeRegistrationPolicyPage
		want string
	}{
		{"not loaded", AdminNativeRegistrationPolicyPage{Token: "token"}, "尚未读取注册配置"},
		{"pending", AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", Pending: "repository unavailable"}, "repository unavailable"},
		{"read only", AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", ReadOnly: true, Remark: "stored read-only"}, "当前配置只读"},
		{"missing token", AdminNativeRegistrationPolicyPage{Loaded: true}, "未取得有效表单令牌"},
		{"missing revision", AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token"}, "未取得配置版本"},
		{"negative mode", AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", IsClose: -1}, "未识别的注册模式（-1）"},
		{"unknown mode", AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", IsClose: 6}, "未识别的注册模式（6）"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := NativeAdminRegistrationPolicy(tc.page)
			if !strings.Contains(body, tc.want) || strings.Contains(body, "<form") || strings.Contains(body, "<button") || strings.Contains(body, " selected") {
				t.Fatal("missing pending/read-only state or invented write form")
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyResultComesOnlyFromConfirmedControllerState(t *testing.T) {
	const confirmed = "controlled confirmed result"
	p := AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", Message: confirmed}
	body := NativeAdminRegistrationPolicy(p)
	if !strings.Contains(body, confirmed) {
		t.Fatal("controller-confirmed result omitted")
	}
	for _, tc := range []struct {
		loaded           bool
		pending, failure string
	}{{false, "", ""}, {true, "pending", ""}, {true, "", "failed"}} {
		p.Loaded, p.Pending, p.Error = tc.loaded, tc.pending, tc.failure
		body := NativeAdminRegistrationPolicy(p)
		if strings.Contains(body, confirmed) {
			t.Fatal("stale result remained on unread/pending/error state")
		}
	}
	if strings.Contains(body, "保存本页设置不代表") || strings.Contains(body, "短信接收与回调处理") {
		t.Fatal("migration notes changed the original page layout")
	}
}

func TestNativeAdminRegistrationPolicyKeepsRemarkContentAndCompactCSS(t *testing.T) {
	body := NativeAdminRegistrationPolicy(AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", Revision: "revision", Remark: "line one\nline two & <tag>"})
	if !strings.Contains(body, "line one\nline two &amp; &lt;tag&gt;") || !strings.Contains(body, `type="text" id="remark" name="remark"`) || strings.Contains(body, "<textarea") || strings.Contains(body, "maxlength=") || !strings.Contains(body, "max-width:100%") {
		t.Fatal("remark was truncated/rewritten or compact responsive controls missing")
	}
}

func TestNativeAdminRegistrationPolicyPasswordChallengeDoesNotExposeSettings(t *testing.T) {
	body := NativeAdminRegistrationPolicy(AdminNativeRegistrationPolicyPage{SiteID: "7", Token: "token", PasswordRequired: true})
	for _, want := range []string{`name="action" value="authorize"`, `name="needpassword" type="password"`, `name="csrf" value="token"`, `action="/admin/sms_close.html"`} {
		if !strings.Contains(body, want) {
			t.Fatal("missing password confirmation", want)
		}
	}
	for _, forbidden := range []string{`name="isclose"`, `name="remark"`, `name="revision"`, ".aspx"} {
		if strings.Contains(body, forbidden) {
			t.Fatal("unauthorized settings form", forbidden)
		}
	}
}
