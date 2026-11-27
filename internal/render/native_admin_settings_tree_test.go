package render

import (
	"html"
	"strings"
	"testing"
)

func TestNativeAdminSettingsDesktopOriginalInventory(t *testing.T) {
	want := []string{
		"1.\u7f51\u7ad9\u7f13\u5b58\u7ba1\u7406", "2.\u7f51\u7ad9\u9ed8\u8ba4\u914d\u7f6e", "3.\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e", "4.\u6d4f\u89c8\u5185\u5bb9\u8bbe\u7f6e",
		"5.\u7f51\u7ad9\u6ce8\u518c\u5f00\u5173\u8bbe\u7f6e", "6.\u5f00\u901a\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e", "7.\u6ce8\u518c\u9080\u8bf7\u7801\u7ba1\u7406", "8.\u7f51\u7ad9\u57df\u540d\u7ed1\u5b9a\u8bbe\u7f6e",
		"9.\u89d2\u8272\u6743\u9650\u8bbf\u95ee\u8bbe\u7f6e", "10.\u66f4\u65b0\u4f1a\u5458\u8eab\u4efd\u8fc7\u671f", "11.\u4f1a\u5458UBB\u8fc7\u6ee4\u8bbe\u7f6e", "12.\u9632\u76d7\u94fe\u63a5\u53c2\u6570\u8bbe\u7f6e",
		"13.\u7f51\u7ad9\u8d44\u6e90\u5171\u4eab\u8bbe\u7f6e", "*14.\u5e01\u79cd\u7ecf\u9a8c\u89c4\u5219\u8bbe\u7f6e", "*15.\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u8bbe\u7f6e", "*16.\u5728\u7ebf\u65f6\u95f4\u56fe\u7247\u8bbe\u7f6e",
		"*17.\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "*18.\u624b\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "*19.\u8bbe\u7f6e\u4f1a\u5458\u8eab\u4efd\u5c5e\u6027",
		"20.CSS\u6837\u5f0f\u7ba1\u7406(\u6392\u7248\u65b9\u5f0f\u4e00\u7528)", "21.\u7f51\u7ad9\u7f13\u5b58\u7ba1\u7406", "22.\u57df\u540d\u751f\u6210\u4e8c\u7ef4\u7801", "23.\u751f\u6210\u82f9\u679c\u5b89\u5353APP",
		"24.\u5f00\u901a\u7b2c\u4e09\u65b9QQ\u5e10\u53f7\u767b\u5f55", "25.\u5185\u5bb9\u5b57\u7b26\u66ff\u6362\u8bbe\u7f6e", "26.\u6765\u6e90+IP+UA\u5173\u952e\u5b57\u8df3\u8f6c\u5730\u5740", "27.\u5f00\u901a\u90ae\u4ef6\u53d1\u9001\u6d4b\u8bd5\u529f\u80fd",
	}
	menu := NativeAdminSettingsDesktopMenu()
	if len(menu) != len(want) {
		t.Fatalf("desktop inventory: got %d, want %d", len(menu), len(want))
	}
	output := NativeAdminSettingsTree(NativeAdminSettingsScope{})
	last := -1
	for i, label := range want {
		if menu[i].Label != label {
			t.Fatalf("desktop item %d: got %q, want %q", i, menu[i].Label, label)
		}
		at := strings.Index(output, html.EscapeString(label))
		if at <= last {
			t.Fatalf("desktop order differs at item %d", i)
		}
		last = at
	}
	if strings.Count(output, `data-settings-key="cache"`) != 2 ||
		strings.Count(output, `aria-disabled="true"`) != 27 {
		t.Fatal("duplicate cache or pending controls were dropped")
	}
}

func TestNativeAdminSettingsDesktopOriginalStructure(t *testing.T) {
	output := NativeAdminSettingsTree(NativeAdminSettingsScope{})
	for _, marker := range []string{
		"<title>\u6dfb\u52a0\u5220\u9664\u5185\u5bb9</title>", "\u7f51\u7ad9\u7ba1\u7406 &gt;&gt; \u7f51\u7ad9\u57fa\u672c\u4fe1\u606f\u7ba1\u7406", "\u8bf7\u9009\u62e9",
		`class="TABLE6"`, `class="txt4"`, `id="Table1"`, `class="adminTable"`,
		`class="adminSeparator"`, `class="column" align="center"`,
		".native-settings-tree-cell{width:180px;height:520px", `height="630px"`,
		`id="iframe" name="native-admin-settings" width="100%" height="2000" frameborder="0" scrolling="yes"`,
		nativeAdminOriginalShellCSS, "/NetCSS/teamdtree.css", "/NetImages/main_title_01.gif",
		"/NetImages/main_title_02.gif", "/NetImages/main_title_03.gif", "/NetImages/i08.gif",
		"/NetImages/tree/base.gif", "/NetImages/tree/page.gif", "/NetImages/tree/joinbottom.gif",
		"\u6ce8\u610f\uff1a\u4ee5\u4e0a\u90e8\u5206\u914d\u7f6e\u4fe1\u606f\u9700\u8981\u91cd\u65b0\u767b\u5f55\u624d\u4f1a\u91cd\u6548\uff01",
	} {
		if !strings.Contains(output, marker) {
			t.Fatalf("original desktop structure missing %q", marker)
		}
	}
	if strings.Count(output, "/NetImages/tree/join.gif") != 26 {
		t.Fatal("original flat tree connector count differs")
	}
	for _, forbidden := range []string{".aspx", "javascript:gourl", "/admin/siteinfo.html", "display:flex", "tree.js", "\u5f85\u63a5\u7ebf"} {
		if strings.Contains(output, forbidden) {
			t.Fatalf("desktop invented, old, or placeholder structure: %q", forbidden)
		}
	}
}

func TestNativeAdminSettingsInitialTipAndFrameCapability(t *testing.T) {
	tip := NativeAdminSettingsTip()
	for _, marker := range []string{
		"<title>\u70b9\u51fb\u5b50\u8282\u70b9</title>", "<p>\u3000</p>", "\u70b9\u51fb\u5b50\u8282\u70b9,\u7ba1\u7406\u76f8\u5e94\u7684\u5185\u5bb9\uff01\u70b9\u51fb\u3010",
		"/NetImages/tree/plus.gif", "/NetImages/tree/minus.gif", `align="absbottom" border="0"`,
	} {
		if !strings.Contains(tip, marker) {
			t.Fatalf("original tip missing %q", marker)
		}
	}
	empty := NativeAdminSettingsTree(NativeAdminSettingsScope{})
	if !strings.Contains(empty, `srcdoc="`+html.EscapeString(tip)+`"`) {
		t.Fatal("unbound tip must preserve static original help without a 404 URL")
	}
	scope := NativeAdminSettingsScope{Links: map[string]NativeAdminSettingsCapability{
		"tip":      {URL: "/admin/settings-tip.html", Registered: true},
		"defaults": {URL: "/admin/defaults.html?siteid=1000", Registered: true},
	}}
	output := NativeAdminSettingsTree(scope)
	if !strings.Contains(output, `<iframe src="/admin/settings-tip.html"`) ||
		!strings.Contains(output, `href="/admin/defaults.html?siteid=1000" target="native-admin-settings"`) ||
		strings.Contains(output, `srcdoc="`) {
		t.Fatal("trusted native GET targets did not replace only their own capabilities")
	}
}

func TestNativeAdminSettingsMobileOriginalInventoryAndOrder(t *testing.T) {
	want := []string{
		"00.\u70b9\u51fb\u767b\u5f55WEB\u540e\u53f0", "01.\u7f51\u7ad9\u7f13\u5b58\u7ba1\u7406", "02.\u7cfb\u7edf\u5168\u5c40\u914d\u7f6e", "03.\u7f51\u7ad9\u9ed8\u8ba4\u914d\u7f6e",
		"04.\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e", "05.\u6ce8\u518c\u4f1a\u5458\u7ba1\u7406", "*06.CSS\u6837\u5f0f\u7ba1\u7406(\u5c5e\u6392\u7248\u65b9\u5f0f\u4e00)",
		"*07.\u6392\u7248\u65b9\u5f0f\u4e00:\u9875\u9762\u7efc\u5408\u6392\u7248", "*07.\u6392\u7248\u65b9\u5f0f\u4e8c:\u9875\u9762\u6a21\u677f\u7ba1\u7406\u8bf7\u767b\u5f55\u7535\u8111\u7248\u540e\u53f0",
		"*08.\u6dfb\u52a0\u5220\u9664\u5185\u5bb9", "09.\u7f51\u7ad9\u6d41\u91cf\u7edf\u8ba1", "10.\u6e05\u7406\u6570\u636e\u65e5\u5fd7", "11.\u751f\u6210\u4e8c\u7ef4\u7801", "\u751f\u6210APP",
		"12.\u6ce8\u518c\u9080\u8bf7\u7801\u7ba1\u7406", "13.\u7f51\u7ad9\u6ce8\u518c\u5f00\u5173\u8bbe\u7f6e", "14.\u5f00\u901a\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e", "\u5f00\u901a\u7b2c\u4e09\u65b9QQ\u5e10\u53f7\u767b\u5f55",
		"\u5f00\u901a\u90ae\u4ef6\u53d1\u9001\u529f\u80fd", "15.\u7f51\u7ad9\u57df\u540d\u7ed1\u5b9a\u8bbe\u7f6e", "16.\u89d2\u8272\u6743\u9650\u8bbf\u95ee\u8bbe\u7f6e", "17.\u66f4\u65b0\u4f1a\u5458\u8eab\u4efd\u8fc7\u671f",
		"18.\u4f1a\u5458UBB\u8fc7\u6ee4\u8bbe\u7f6e", "19.\u9632\u76d7\u94fe\u63a5\u53c2\u6570\u8bbe\u7f6e", "20.\u7f51\u7ad9\u8d44\u6e90\u5171\u4eab\u8bbe\u7f6e", "\u5185\u5bb9\u5b57\u7b26\u66ff\u6362\u8bbe\u7f6e",
		"\u6765\u6e90+IP+UA\u5173\u952e\u5b57\u8df3\u8f6c\u5730\u5740", "21.\u5e01\u79cd\u7ecf\u9a8c\u89c4\u5219\u8bbe\u7f6e", "22.\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u8bbe\u7f6e", "23.\u5728\u7ebf\u65f6\u95f4\u56fe\u7247\u8bbe\u7f6e",
		"24.\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "25.\u624b\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "26.\u8bbe\u7f6e\u4f1a\u5458\u8eab\u4efd\u5c5e\u6027", "27.\u66f4\u6539\u4f1a\u5458\u7528\u6237\u540d",
		"28.\u8fc7\u671fVIP\u4f1a\u5458\u91cd\u7f6e", "29.\u5145\u503c\u6211\u7684\u7f51\u7ad9", "30.\u672c\u7ad9\u4f1a\u5458\u5145\u503c\u8bbe\u7f6e", "31.\u672c\u7ad9\u4f1a\u5458\u624b\u5de5\u5165\u6b3e",
		"32.\u672c\u7ad9\u4f1a\u5458\u5145\u503c\u65e5\u5fd7", "33.\u865a\u62df\u8d27\u5e01\u64cd\u4f5c\u65e5\u5fd7", "32.UBB\u5927\u5168", "33.\u7f51\u7ad9\u8d44\u6e90\u94fe\u63a5",
		"34.\u7528\u6237\u624b\u518c", "35.\u6280\u672f\u5458\u624b\u518c", "36.WAP\u5efa\u7ad9\u77e5\u8bc6\u5e93", "37.\u4e07\u80fdUBB\u4f7f\u7528\u624b\u518c(WEB\u7248)",
	}
	menu := NativeAdminSettingsMobileMenu()
	if len(menu) != 46 || len(menu) != len(want) {
		t.Fatalf("mobile link inventory: got %d, want 46", len(menu))
	}
	output := NativeAdminSettingsMobileBody(NativeAdminSettingsScope{})
	last := -1
	for i, label := range want {
		if menu[i].Label != label {
			t.Fatalf("mobile item %d: got %q, want %q", i, menu[i].Label, label)
		}
		at := strings.Index(output, html.EscapeString(label))
		if at <= last {
			t.Fatalf("mobile order differs at item %d", i)
		}
		last = at
	}
	if strings.Count(output, `data-settings-key="web_login"`) != 2 ||
		strings.Count(output, `aria-disabled="true"`) != 48 ||
		strings.Contains(output, "<iframe") || strings.Contains(output, ".aspx") {
		t.Fatal("mobile duplicates, return links, or independent non-iframe body differ")
	}
	if menu[44].OriginalTarget != "http://bbs.kelink.com" {
		t.Fatal("must not mix the older Admin knowledge-base hostname")
	}
}

func TestNativeAdminSettingsMobileOriginalSectionsAndPunctuation(t *testing.T) {
	output := NativeAdminSettingsMobileBody(NativeAdminSettingsScope{})
	for _, marker := range []string{
		"\u7535\u8111\u7248\u7ba1\u7406\u540e\u53f0", "\u624b\u673a\u7248\u7ba1\u7406\u540e\u53f0",
		"\u7535\u8111\u6d4f\u89c8\u5668\u6781\u901f\u6a21\u5f0f\u767b\u5f55WEB\u7ba1\u7406\u540e\u53f0\u66f4\u76f4\u89c2\uff0c\u529f\u80fd\u66f4\u5f3a\u5927\uff01\u5982Chrome\u6d4f\u89c8\u5668\u6216\u624b\u673a\u7248UC\u6d4f\u89c8\u5668\uff01",
		"<b>\u4e24\u8005\u533a\u522b\uff1a</b><br><b>\u6392\u7248\u65b9\u5f0f\u4e00\uff1a</b>",
		"\u5c06\u4e00\u4e2a\u9875\u9762\u5206\u6210\u3010\u5168\u9876\u3011\u3010\u9876\u3011\u3010\u63d2\u3011\u3010\u63d2\u3011...\u3010\u5e95\u3011\u3010\u5168\u5e95\u3011,\u4e0d\u652f\u6301HTML/JS/CSS\u6e90\u7801\u76f4\u63a5\u5f55\u5165\uff0c\u9700\u8981\u7528UBB\u8c03\u7528\u3010WML/HTML5\u6e90\u7801\u3011\u6a21\u5757\u7684\u6e90\u7801\u5f55\u5165\u3002",
		"<br><b>\u6392\u7248\u65b9\u5f0f\u4e8c\uff1a</b>\u5c06\u4e00\u4e2a\u9875\u9762\u5206\u6210\u3010\u5168\u9876\u3011\u3010\u4e2d\u95f4\u3011\u3010\u5168\u5e95\u3011\uff0c\u53ef\u4ee5\u76f4\u63a5\u5f55\u5165HTML/JS/CSS\u6e90\u7801\uff0c\u4f18\u5148\u7ea7\u6700\u9ad8\u3002\u5982\u679c\u540c\u65f6\u4e8c\u4e2a\u5730\u65b9\u6392\u7248\u5c06\u4f18\u5148\u663e\u793a\u6392\u7248\u65b9\u5f0f\u4e8c\u5185\u5bb9\u3002",
		"11.\u751f\u6210\u4e8c\u7ef4\u7801</span>|<span", "*<span class=", "32.\u672c\u7ad9\u4f1a\u5458\u5145\u503c\u65e5\u5fd7</span>*<br>",
		"33.\u865a\u62df\u8d27\u5e01\u64cd\u4f5c\u65e5\u5fd7</span>*<br>", "\u63d0\u793a\uff1a\u7535\u8111\u7248\u540e\u53f0\u53ef\u4ee5\u7528\u624b\u673aUC\u6d4f\u89c8\u5668\u8fdb\u5165\u3002",
		`<div class="btBox"><div class="bt2">`, "\u8fd4\u56de\u4e0a\u7ea7</span> <span", "\u8fd4\u56de\u9996\u9875",
	} {
		if !strings.Contains(output, marker) {
			t.Fatalf("mobile original sections or punctuation missing %q", marker)
		}
	}
	if strings.Count(output, "<hr>") != 3 || strings.Count(output, "----------<br>") != 3 ||
		NativeAdminSettingsMobileTitle() != "\u624b\u673a\u7ba1\u7406\u540e\u53f0" {
		t.Fatal("mobile separator count or original showTop title differs")
	}
}

func TestNativeAdminSettingsCapabilityBoundary(t *testing.T) {
	valid := []string{
		"/admin/defaults.html", "/admin/defaults.html?siteid=1000",
		"/myfile.html?siteid=1000&userid=1", "/", "/?siteid=1000",
		"/bbs/smalltypelist.html?siteid=1000&systype=card",
		"/search/book_list.html?classid=0&siteid=1000&backurl=%2Fadmin%2Fsettings-mobile.html%3Fsiteid%3D1000",
	}
	for _, input := range valid {
		if _, ok := nativeAdminSettingsURL(NativeAdminSettingsCapability{URL: input, Registered: true}); !ok {
			t.Fatalf("registered native target rejected: %q", input)
		}
	}
	invalid := []string{
		"", " /admin/defaults.html", "admin/defaults.html", "//example.invalid/page.html",
		"https://example.invalid/page.html", "javascript:alert(1)", "/admin/defaults.aspx",
		"/admin/defaults.htm", "/admin/../defaults.html", "/admin//defaults.html",
		"/admin/%2E%2E/defaults.html", "/%2Fexample.invalid/page.html", "/admin/\\defaults.html",
		"/admin/defaults.html#fragment", "/admin/defaults.html?SID=secret",
		"/admin/defaults.html?backurl=%2Fadmin%2Fdefaults.aspx", "/admin/defaults.html?q=%0A",
		"/admin/defaults.html?bad=%xx", "/admin/defaults.html\n",
	}
	for _, input := range invalid {
		if _, ok := nativeAdminSettingsURL(NativeAdminSettingsCapability{URL: input, Registered: true}); ok {
			t.Fatalf("unsafe or old target accepted: %q", input)
		}
	}
	scope := NativeAdminSettingsScope{Links: map[string]NativeAdminSettingsCapability{
		"defaults": {URL: "/admin/defaults.html"},
		"siteinfo": {URL: "/admin/siteinfo.aspx", Registered: true},
	}}
	output := NativeAdminSettingsTree(scope)
	if strings.Contains(output, `href="/admin/defaults.html"`) ||
		strings.Contains(output, `href="/admin/siteinfo.aspx"`) {
		t.Fatal("missing registration or old ASPX capability became navigable")
	}
}

func TestNativeAdminSettingsLinkEscapingAndNativeReturns(t *testing.T) {
	scope := NativeAdminSettingsScope{Links: map[string]NativeAdminSettingsCapability{
		"myfile": {URL: "/myfile.html?siteid=1000&userid=1", Registered: true},
		"home":   {URL: "/?siteid=1000", Registered: true},
		"custom": {URL: "/admin/example.html?q=%22%3E%3Cscript%3E&siteid=1000", Registered: true},
	}}
	body := NativeAdminSettingsMobileBody(scope)
	if !strings.Contains(body, `href="/myfile.html?siteid=1000&amp;userid=1"`) ||
		!strings.Contains(body, `href="/?siteid=1000"`) || strings.Contains(body, `target="`) {
		t.Fatal("original mobile parent/home native targets differ")
	}
	custom := nativeAdminSettingsLink(scope, NativeAdminSettingsMenuItem{
		Key: "custom", Label: `<script>alert("x")</script>`,
	}, `frame"x`)
	if strings.Contains(custom, "<script>") || !strings.Contains(custom, "&lt;script&gt;") ||
		!strings.Contains(custom, `target="frame&#34;x"`) || !strings.Contains(custom, "&amp;siteid=1000") {
		t.Fatal("presentation link text, query, or frame name was not escaped")
	}
}

func TestNativeAdminSettingsInventoriesCannotBeMutatedByCallers(t *testing.T) {
	desktop := NativeAdminSettingsDesktopMenu()
	mobile := NativeAdminSettingsMobileMenu()
	desktop[0].Label = "changed"
	mobile[0].Key = "changed"
	if NativeAdminSettingsDesktopMenu()[0].Label == "changed" ||
		NativeAdminSettingsMobileMenu()[0].Key == "changed" {
		t.Fatal("exported inventories alias original menu data")
	}
}
