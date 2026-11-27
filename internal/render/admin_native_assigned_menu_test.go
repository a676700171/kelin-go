package render

import (
	"strings"
	"testing"
)

func TestNativeAdminAssignedMenuEscapesLabelsAndKeepsDisabledItems(t *testing.T) {
	body := NativeAdminAssignedLeft([]NativeAdminAssignedMenuGroup{{Label: `<script>group</script>`, Items: []NativeAdminAssignedMenuItem{
		{Label: `<img onerror=alert(1)>`, URL: "/admin/usermanage.html?x=1&y=2", Image: "javascript:alert(1)"},
		{Label: "not migrated", Pending: true},
	}}}, "")
	if strings.Contains(body, "<script>group") || strings.Contains(body, "<img onerror") || strings.Contains(body, "javascript:") || strings.Contains(body, `href=""`) || strings.Contains(body, `<nav aria-label="常用管理"`) {
		t.Fatal("configuration became executable markup or default navigation")
	}
	for _, expected := range []string{`/admin/usermanage.html?x=1&amp;y=2`, `&lt;script&gt;group&lt;/script&gt;`, `aria-disabled="true"`, "not migrated", nativeAdminCompactCSS} {
		if !strings.Contains(body, expected) {
			t.Fatal("assigned menu lost a required display", expected)
		}
	}
	if empty := NativeAdminAssignedLeft(nil, ""); strings.Contains(empty, "系统管理") || strings.Contains(empty, `<nav aria-label="常用管理"`) {
		t.Fatal("empty assigned menu silently enabled the full menu")
	}
}
