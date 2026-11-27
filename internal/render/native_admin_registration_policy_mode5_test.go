package render

import (
	"strings"
	"testing"
)

func TestNativeAdminRegistrationPolicyMode5RetainsAllSaveGates(t *testing.T) {
	for _, kind := range []string{"ready", "readonly", "password", "pending", "token", "revision", "unloaded"} {
		t.Run(kind, func(t *testing.T) {
			page := AdminNativeRegistrationPolicyPage{SiteID: "7", IsClose: 5, Loaded: true, Token: "token", Revision: "revision"}
			switch kind {
			case "readonly":
				page.ReadOnly = true
			case "password":
				page.PasswordRequired = true
			case "pending":
				page.Pending = "controlled pending"
			case "token":
				page.Token = ""
			case "revision":
				page.Revision = ""
			case "unloaded":
				page.Loaded = false
			}
			body := NativeAdminRegistrationPolicy(page)
			if strings.Contains(body, `name="action" value="edit"`) != (kind == "ready") {
				t.Fatal("mode5 relaxed loaded/password/token/revision gate", kind)
			}
			if kind == "ready" && (!strings.Contains(body, "5_只开手动注册+邮件验证") || strings.Count(body, " selected") != 1) {
				t.Fatal("mode5 did not retain original selected sentinel")
			}
		})
	}
}
