package render

import (
	"strings"
	"testing"
)

func TestRunningAdminBranding(t *testing.T) {
	for name, body := range map[string]string{
		"login": AdminLoginBranded(""),
		"top":   AdminTopEnhanced(AdminTopPage{}),
		"left":  AdminLeftEnhanced("1000", "1000", "sid"),
	} {
		if strings.Contains(strings.ToLower(body), "kelink.com") || !strings.Contains(body, "site.example.invalid") || strings.Contains(body, "注册软件") {
			t.Fatalf("%s retains vendor branding", name)
		}
	}
	if body := AdminLoginBranded("official.example"); !strings.Contains(body, `href="https://official.example"`) || strings.Contains(body, "site.example.invalid") {
		t.Fatal("official domain configuration ignored")
	}
}
