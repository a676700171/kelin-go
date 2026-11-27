package render

import (
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func TestNativeAdminUserMobileTableMinWidthIsScopedToScrollRegion(t *testing.T) {
	const tableRule = ".native-user-read .native-user-read-table{min-width:1080px;max-width:none}"
	if strings.Count(nativeAdminUserReadStyles, tableRule) != 1 {
		t.Fatal("the original 15-column grid lacks its scoped readable minimum width")
	}
	for _, want := range []string{
		".native-user-read-table-wrap{display:block;width:100%;max-width:100%;min-width:0;overflow-x:auto",
		".native-user-read-table{width:100%;font-size:9pt}",
		".native-user-read input[type=text],.native-user-read select{box-sizing:border-box;max-width:100%;height:32px",
	} {
		if !strings.Contains(nativeAdminUserReadStyles, want) {
			t.Fatal("existing table scroll region or compact controls changed", want)
		}
	}
	for _, forbidden := range []string{
		".native-user-read table{min-width:",
		".native-user-read{min-width:1080px",
		"body.native-user-read-page{min-width:1080px",
		"white-space:nowrap",
		"overflow-x:hidden",
		"display:none",
	} {
		// The pre-existing query labels keep their intentional nowrap.
		styles := strings.ReplaceAll(nativeAdminUserReadStyles, ".native-user-read-query-row label{display:inline-block;white-space:nowrap;margin-right:3px}", "")
		if strings.Contains(styles, forbidden) {
			t.Fatal("grid fix widened the whole page or hid/nowraped original content", forbidden)
		}
	}
}

func TestNativeAdminUserMobileTableKeepsOriginalColumnsFormAndActions(t *testing.T) {
	body := NativeAdminUserReadWithScope(AdminUserManagePage{
		Token: "mobile-grid-test-token", Users: []repository.AdminManagedUser{nativeAdminUserReadTestRow()},
		Total: 1, Page: 1, PageSize: 15, Fields: map[string]string{"TextBox8": "123&QQ"},
	}, NativeAdminUserReadScope{ActorRole: "00", SiteID: 7})
	if len(nativeAdminUserReadTestNodes(t, body, "th")) != 15 {
		t.Fatal("original 15 columns were hidden, removed or moved into a card layout")
	}
	forms := nativeAdminUserReadTestNodes(t, body, "form")
	if len(forms) != 1 || nativeAdminUserReadTestAttr(forms[0], "id") != "form1" ||
		nativeAdminUserReadTestAttr(forms[0], "action") != nativeAdminUserReadPath ||
		nativeAdminUserReadTestAttr(forms[0], "method") != "get" {
		t.Fatal("original single form or safe GET default changed")
	}
	grid := nativeAdminUserReadTestByID(t, body, "DataGrid1")
	if grid.Parent == nil || nativeAdminUserReadTestAttr(grid.Parent, "class") != "native-user-read-table-wrap" ||
		nativeAdminUserReadTestAttr(grid.Parent, "tabindex") != "0" ||
		nativeAdminUserReadTestAttr(grid.Parent, "role") != "region" {
		t.Fatal("grid escaped its keyboard-accessible horizontal scroll wrapper")
	}
	names := map[string]int{}
	for _, input := range nativeAdminUserReadTestNodes(t, body, "input") {
		name := nativeAdminUserReadTestAttr(input, "name")
		names[name]++
		if name == "TextBox8" && nativeAdminUserReadTestAttr(input, "value") != "123&QQ" {
			t.Fatal("original QQ filter changed")
		}
	}
	for _, name := range []string{"TextBox8", "csrf", "CommandType", "hidHangBiaoShis", "tb_page", "tb_pagecount", "chkSelect"} {
		if names[name] != 1 {
			t.Fatal("original query/selection/token field was removed or duplicated", name)
		}
	}
	for _, id := range []string{"Button3", "Button13"} {
		if found, disabled := nativeAdminUserOriginalDisabled(body, id); !found || disabled {
			t.Fatal("real supplied lock/unlock token lost its original button", id)
		}
	}
	if strings.Count(body, nativeAdminUserReadSelectionScript) != 1 {
		t.Fatal("original read/write/selection JavaScript interface changed")
	}
}
