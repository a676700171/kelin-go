package render

import (
	"strings"
	"testing"
)

func TestAdminLeftEnhancedNativeDailyMenu(t *testing.T) {
	body := AdminLeftEnhanced("72", "1000", "session")
	for _, want := range []string{
		`href="UserModify.html?update=myinfo&UserID=72"`,
		`href="UserManage.html"`,
		`href="UserManage.html?DropDownList1=1"`,
		`href="UserManage.html?DropDownList2=00_01"`,
		`href="SiteBaseTree.html"`,
		`href="modifyAdminSite.html"`,
		`href="/admin/forum.html"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("native menu missing %s", want)
		}
	}
	for _, old := range []string{`href="UserModify.aspx`, `href="UserManage.aspx`, `href="SiteBaseTree.aspx"`, `href="modifyAdminSite.aspx"`} {
		if strings.Contains(body, old) {
			t.Errorf("migrated menu still emits %s", old)
		}
	}
}
