package render

import (
	"html"
	"net/url"
	"path"
	"strings"
)

// Registered is supplied only after native GET registration and permission checks.
// This is a presentation capability, not an authorization grant.
type NativeAdminSettingsCapability struct {
	URL           string
	Registered    bool
	LayoutOwner   *NativeAdminSettingsLayoutOwner
	IdentityOwner *NativeAdminSettingsIdentityOwner
}

type NativeAdminSettingsScope struct {
	Links map[string]NativeAdminSettingsCapability
}

type NativeAdminSettingsMenuItem struct {
	Key            string
	Label          string
	OriginalTarget string
}

var nativeAdminSettingsDesktopItems = []NativeAdminSettingsMenuItem{
	{"cache", "1.\u7f51\u7ad9\u7f13\u5b58\u7ba1\u7406", "<admin>/applicationadmin.aspx"},
	{"defaults", "2.\u7f51\u7ad9\u9ed8\u8ba4\u914d\u7f6e", "<admin>/sitesetdefault.aspx"},
	{"siteinfo", "3.\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e", "<admin>/basesitemodifywmlInfo.aspx"},
	{"browse", "4.\u6d4f\u89c8\u5185\u5bb9\u8bbe\u7f6e", "/bbs/toDefine.aspx"},
	{"registration", "5.\u7f51\u7ad9\u6ce8\u518c\u5f00\u5173\u8bbe\u7f6e", "/bbs/ModifySMS_close.aspx"},
	{"sms", "6.\u5f00\u901a\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e", "/bbs/ModifySMS.aspx"},
	{"invitation", "7.\u6ce8\u518c\u9080\u8bf7\u7801\u7ba1\u7406", "/bbs/UserRegCode.aspx"},
	{"domain", "8.\u7f51\u7ad9\u57df\u540d\u7ed1\u5b9a\u8bbe\u7f6e", "/bbs/ModifyDomain.aspx"},
	{"rights", "9.\u89d2\u8272\u6743\u9650\u8bbf\u95ee\u8bbe\u7f6e", "/bbs/ModifyRight.aspx"},
	{"identity_expiry", "10.\u66f4\u65b0\u4f1a\u5458\u8eab\u4efd\u8fc7\u671f", "/bbs/ModifyAllSid.aspx"},
	{"ubb_filter", "11.\u4f1a\u5458UBB\u8fc7\u6ee4\u8bbe\u7f6e", "/bbs/ModifyAllUBB.aspx"},
	{"download_link", "12.\u9632\u76d7\u94fe\u63a5\u53c2\u6570\u8bbe\u7f6e", "/bbs/ModifyDownLink.aspx"},
	{"sharing", "13.\u7f51\u7ad9\u8d44\u6e90\u5171\u4eab\u8bbe\u7f6e", "<admin>/siteshare.aspx"},
	{"money_rules", "*14.\u5e01\u79cd\u7ecf\u9a8c\u89c4\u5219\u8bbe\u7f6e", "/bbs/toMoneylvl.aspx"},
	{"level_titles", "*15.\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u8bbe\u7f6e", "/bbs/toLvlMedal.aspx"},
	{"online_images", "*16.\u5728\u7ebf\u65f6\u95f4\u56fe\u7247\u8bbe\u7f6e", "/bbs/toLvlFace.aspx"},
	{"auto_medals", "*17.\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "/bbs/toLVLXingZhang.aspx"},
	{"manual_medals", "*18.\u624b\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "/bbs/toMedal.aspx"},
	{"identities", "*19.\u8bbe\u7f6e\u4f1a\u5458\u8eab\u4efd\u5c5e\u6027", "/bbs/smalltypelist.aspx"},
	{"desktop_css", "20.CSS\u6837\u5f0f\u7ba1\u7406(\u6392\u7248\u65b9\u5f0f\u4e00\u7528)", "/WapStyle/Style_List.aspx"},
	{"cache", "21.\u7f51\u7ad9\u7f13\u5b58\u7ba1\u7406", "<admin>/applicationadmin.aspx"},
	{"qr", "22.\u57df\u540d\u751f\u6210\u4e8c\u7ef4\u7801", "<admin>/modifyQR.aspx"},
	{"desktop_app", "23.\u751f\u6210\u82f9\u679c\u5b89\u5353APP", "<admin>/MakeApp.aspx"},
	{"qq", "24.\u5f00\u901a\u7b2c\u4e09\u65b9QQ\u5e10\u53f7\u767b\u5f55", "/OAuth/QQ/OAuth_help.htm"},
	{"replace", "25.\u5185\u5bb9\u5b57\u7b26\u66ff\u6362\u8bbe\u7f6e", "<admin>/charReplace/list.aspx"},
	{"redirect", "26.\u6765\u6e90+IP+UA\u5173\u952e\u5b57\u8df3\u8f6c\u5730\u5740", "<admin>/charRedirect/list.aspx"},
	{"email", "27.\u5f00\u901a\u90ae\u4ef6\u53d1\u9001\u6d4b\u8bd5\u529f\u80fd", "<admin>/testEmail.aspx"},
}

var nativeAdminSettingsMobileItems = []NativeAdminSettingsMenuItem{
	{"web_login", "00.\u70b9\u51fb\u767b\u5f55WEB\u540e\u53f0", "<admin>/login.aspx"},
	{"cache", "01.\u7f51\u7ad9\u7f13\u5b58\u7ba1\u7406", "<admin>/applicationadmin.aspx"},
	{"webconfig", "02.\u7cfb\u7edf\u5168\u5c40\u914d\u7f6e", "<admin>/webconfig.aspx"},
	{"defaults", "03.\u7f51\u7ad9\u9ed8\u8ba4\u914d\u7f6e", "<admin>/sitesetdefault.aspx"},
	{"siteinfo", "04.\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e", "<admin>/basesitemodifywmlInfo.aspx"},
	{"mobile_users", "05.\u6ce8\u518c\u4f1a\u5458\u7ba1\u7406", "/search/book_list.aspx"},
	{"mobile_css", "*06.CSS\u6837\u5f0f\u7ba1\u7406(\u5c5e\u6392\u7248\u65b9\u5f0f\u4e00)", "/wapstyle/style_list01.aspx"},
	{"layout_one", "*07.\u6392\u7248\u65b9\u5f0f\u4e00:\u9875\u9762\u7efc\u5408\u6392\u7248", "<admin>/wapindexeditwap.aspx"},
	{"web_login", "*07.\u6392\u7248\u65b9\u5f0f\u4e8c:\u9875\u9762\u6a21\u677f\u7ba1\u7406\u8bf7\u767b\u5f55\u7535\u8111\u7248\u540e\u53f0", "<admin>/login.aspx"},
	{"content", "*08.\u6dfb\u52a0\u5220\u9664\u5185\u5bb9", "<admin>/admin_waplist.aspx"},
	{"traffic", "09.\u7f51\u7ad9\u6d41\u91cf\u7edf\u8ba1", "/visiteCount/visitedCount.aspx"},
	{"cleanup", "10.\u6e05\u7406\u6570\u636e\u65e5\u5fd7", "<admin>/backupsqlwml.aspx"},
	{"qr", "11.\u751f\u6210\u4e8c\u7ef4\u7801", "<admin>/ModifyQR.aspx"},
	{"mobile_app", "\u751f\u6210APP", "<admin>/app.aspx"},
	{"invitation", "12.\u6ce8\u518c\u9080\u8bf7\u7801\u7ba1\u7406", "/bbs/UserRegCode.aspx"},
	{"registration", "13.\u7f51\u7ad9\u6ce8\u518c\u5f00\u5173\u8bbe\u7f6e", "/bbs/ModifySMS_close.aspx"},
	{"sms", "14.\u5f00\u901a\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e", "/bbs/ModifySMS.aspx"},
	{"qq", "\u5f00\u901a\u7b2c\u4e09\u65b9QQ\u5e10\u53f7\u767b\u5f55", "/OAuth/QQ/OAuth_help.htm"},
	{"email", "\u5f00\u901a\u90ae\u4ef6\u53d1\u9001\u529f\u80fd", "<admin>/testEmail.aspx"},
	{"domain", "15.\u7f51\u7ad9\u57df\u540d\u7ed1\u5b9a\u8bbe\u7f6e", "/bbs/ModifyDomain.aspx"},
	{"rights", "16.\u89d2\u8272\u6743\u9650\u8bbf\u95ee\u8bbe\u7f6e", "/bbs/ModifyRight.aspx"},
	{"identity_expiry", "17.\u66f4\u65b0\u4f1a\u5458\u8eab\u4efd\u8fc7\u671f", "/bbs/ModifyAllSid.aspx"},
	{"ubb_filter", "18.\u4f1a\u5458UBB\u8fc7\u6ee4\u8bbe\u7f6e", "/bbs/ModifyAllUBB.aspx"},
	{"download_link", "19.\u9632\u76d7\u94fe\u63a5\u53c2\u6570\u8bbe\u7f6e", "/bbs/ModifyDownLink.aspx"},
	{"sharing", "20.\u7f51\u7ad9\u8d44\u6e90\u5171\u4eab\u8bbe\u7f6e", "<admin>/siteshare.aspx"},
	{"replace", "\u5185\u5bb9\u5b57\u7b26\u66ff\u6362\u8bbe\u7f6e", "<admin>/charReplace/list.aspx"},
	{"redirect", "\u6765\u6e90+IP+UA\u5173\u952e\u5b57\u8df3\u8f6c\u5730\u5740", "<admin>/charRedirect/list.aspx"},
	{"money_rules", "21.\u5e01\u79cd\u7ecf\u9a8c\u89c4\u5219\u8bbe\u7f6e", "/bbs/toMoneylvl.aspx"},
	{"level_titles", "22.\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u8bbe\u7f6e", "/bbs/toLvlMedal.aspx"},
	{"online_images", "23.\u5728\u7ebf\u65f6\u95f4\u56fe\u7247\u8bbe\u7f6e", "/bbs/toLvlFace.aspx"},
	{"auto_medals", "24.\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "/bbs/toLvlXingZhang.aspx"},
	{"manual_medals", "25.\u624b\u52a8\u5956\u52b1\u52cb\u7ae0\u8bbe\u7f6e", "/bbs/toMedal.aspx"},
	{"identities", "26.\u8bbe\u7f6e\u4f1a\u5458\u8eab\u4efd\u5c5e\u6027", "/bbs/smalltypelist.aspx"},
	{"rename_user", "27.\u66f4\u6539\u4f1a\u5458\u7528\u6237\u540d", "/bbs/modifyusername.aspx"},
	{"reset_vip", "28.\u8fc7\u671fVIP\u4f1a\u5458\u91cd\u7f6e", "/bbs/resetvip.aspx"},
	{"site_topup", "29.\u5145\u503c\u6211\u7684\u7f51\u7ad9", "/chinabank/cardindex_chinaBank_WAP.aspx"},
	{"member_topup", "30.\u672c\u7ad9\u4f1a\u5458\u5145\u503c\u8bbe\u7f6e", "/chinabank_wap/cardindex_chinaBank_WAP.aspx"},
	{"manual_deposit", "31.\u672c\u7ad9\u4f1a\u5458\u624b\u5de5\u5165\u6b3e", "/chinabank_wap/RMBAdd.aspx"},
	{"member_topup_log", "32.\u672c\u7ad9\u4f1a\u5458\u5145\u503c\u65e5\u5fd7", "/chinabank_wap/banklist.aspx"},
	{"currency_log", "33.\u865a\u62df\u8d27\u5e01\u64cd\u4f5c\u65e5\u5fd7", "/bbs/banklist.aspx"},
	{"ubb_catalog", "32.UBB\u5927\u5168", "<admin>/ubb2.aspx"},
	{"resources", "33.\u7f51\u7ad9\u8d44\u6e90\u94fe\u63a5", "<admin>/ubb3.aspx"},
	{"user_manual", "34.\u7528\u6237\u624b\u518c", "<admin>/ubb4.aspx"},
	{"technician_manual", "35.\u6280\u672f\u5458\u624b\u518c", "<admin>/ubb5.aspx"},
	{"knowledge", "36.WAP\u5efa\u7ad9\u77e5\u8bc6\u5e93", "http://bbs.kelink.com"},
	{"ubb_manual", "37.\u4e07\u80fdUBB\u4f7f\u7528\u624b\u518c(WEB\u7248)", "/UBB_API/index.htm"},
}

// Copies keep route wiring from mutating the original page inventory.
func NativeAdminSettingsDesktopMenu() []NativeAdminSettingsMenuItem {
	return append([]NativeAdminSettingsMenuItem(nil), nativeAdminSettingsDesktopItems...)
}

func NativeAdminSettingsMobileMenu() []NativeAdminSettingsMenuItem {
	return append([]NativeAdminSettingsMenuItem(nil), nativeAdminSettingsMobileItems...)
}

func nativeAdminSettingsURL(c NativeAdminSettingsCapability) (string, bool) {
	if !c.Registered || c.URL == "" || strings.TrimSpace(c.URL) != c.URL ||
		strings.ContainsAny(c.URL, "\\\r\n\t") {
		return "", false
	}
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil ||
		u.Opaque != "" || u.Fragment != "" || u.RawPath != "" ||
		!strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") ||
		path.Clean(u.Path) != u.Path || strings.ContainsAny(u.Path, "%\\") {
		return "", false
	}
	if u.Path != "/" && !strings.HasSuffix(strings.ToLower(u.Path), ".html") {
		return "", false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", false
	}
	for key, values := range query {
		if strings.EqualFold(key, "sid") {
			return "", false
		}
		for _, value := range values {
			if strings.Contains(strings.ToLower(value), ".aspx") || strings.ContainsAny(value, "\r\n") {
				return "", false
			}
		}
	}
	return u.String(), true
}

func nativeAdminSettingsLink(scope NativeAdminSettingsScope, item NativeAdminSettingsMenuItem, target string) string {
	label := html.EscapeString(item.Label)
	key := html.EscapeString(item.Key)
	if href, ok := nativeAdminSettingsItemURL(scope.Links[item.Key], item.Key); ok {
		frame := ""
		if target != "" {
			frame = ` target="` + html.EscapeString(target) + `"`
		}
		return `<a class="node" data-settings-key="` + key + `" href="` + html.EscapeString(href) + `"` + frame + `>` + label + `</a>`
	}
	return `<span class="node native-settings-disabled" data-settings-key="` + key +
		`" role="link" aria-disabled="true" title="` + "\u529f\u80fd\u5c1a\u672a\u63a5\u5165" + `">` + label + `</span>`
}

const nativeAdminSettingsDesktopCSS = `<style>
.native-settings-table-wrap{max-width:100%;overflow-x:auto}
.native-settings-table{min-width:480px}
.native-settings-tree-cell{width:180px;height:520px;word-wrap:break-word;vertical-align:top}
.native-settings-disabled{color:#666;cursor:not-allowed}
.native-settings-tree .dtree{white-space:nowrap}
</style>`

const nativeAdminSettingsSelectionScript = `<script>
(function(){
  var tree=document.querySelector('.native-settings-tree .dtree');
  if(!tree)return;
  tree.addEventListener('click',function(event){
    var item=event.target.closest('a[data-settings-key]');
    if(!item||!tree.contains(item))return;
    tree.querySelectorAll('a.nodeSel').forEach(function(link){link.classList.remove('nodeSel');});
    item.classList.add('nodeSel');
  });
})();
</script>`

// The original desktop tree really has an iframe; its initial page is tip.htm,
// not siteinfo. An unbound tip capability uses the same static help via srcdoc.
func NativeAdminSettingsTree(scope NativeAdminSettingsScope) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html xmlns="http://www.w3.org/1999/xhtml"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>`)
	b.WriteString("\u6dfb\u52a0\u5220\u9664\u5185\u5bb9")
	b.WriteString(`</title><link href="` + nativeAdminOriginalShellCSS + `" rel="stylesheet" type="text/css"><link href="/NetCSS/teamdtree.css" rel="stylesheet" type="text/css">`)
	b.WriteString(nativeAdminSettingsDesktopCSS)
	b.WriteString(`</head><body class="native-settings-tree"><form id="form1"><table width="100%" border="0" align="center" cellpadding="0" cellspacing="0"><tr><td colspan="4"><table width="100%" border="0" cellpadding="0" cellspacing="0"><tr><td width="12"><img src="/NetImages/main_title_01.gif" width="12" height="24" alt=""></td><td width="100%" background="/NetImages/main_title_02.gif"><table width="100%" border="0" align="center" cellpadding="0" cellspacing="0"><tr><td width="2%"><div align="center"><img src="/NetImages/i08.gif" width="16" height="16" alt=""></div></td><td width="98%" height="24" valign="middle">`)
	b.WriteString("\u7f51\u7ad9\u7ba1\u7406 &gt;&gt; \u7f51\u7ad9\u57fa\u672c\u4fe1\u606f\u7ba1\u7406")
	b.WriteString(`</td></tr></table></td><td width="13"><img src="/NetImages/main_title_03.gif" width="13" height="24" alt=""></td></tr></table></td></tr><tr><td width="100%" colspan="4"><table width="100%" border="0" cellpadding="0" cellspacing="0" class="TABLE6"><tr><td><div class="txt4"><div class="native-settings-table-wrap"><table id="Table1" class="native-settings-table" width="100%"><tr><td class="native-settings-tree-cell" valign="top" align="left"><table class="adminTable" cellspacing="0" cellpadding="3" width="100%"><tbody><tr><td class="adminSeparator"></td></tr><tr><td class="column" align="center">`)
	b.WriteString("\u8bf7\u9009\u62e9")
	b.WriteString(`</td></tr><tr><td class="f"><div class="dtree"><div class="dTreeNode"><img src="/NetImages/tree/base.gif" alt="">`)
	b.WriteString("\u7f51\u7ad9\u8bbe\u7f6e")
	b.WriteString(`</div><div class="clip" style="display:block">`)
	for i, item := range nativeAdminSettingsDesktopItems {
		join := "join.gif"
		if i == len(nativeAdminSettingsDesktopItems)-1 {
			join = "joinbottom.gif"
		}
		b.WriteString(`<div class="dTreeNode"><img src="/NetImages/tree/` + join + `" alt=""><img src="/NetImages/tree/page.gif" alt="">`)
		b.WriteString(nativeAdminSettingsLink(scope, item, "native-admin-settings"))
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div></div><br><font color="red"><b>`)
	b.WriteString("\u6ce8\u610f\uff1a\u4ee5\u4e0a\u90e8\u5206\u914d\u7f6e\u4fe1\u606f\u9700\u8981\u91cd\u65b0\u767b\u5f55\u624d\u4f1a\u91cd\u6548\uff01")
	b.WriteString(`</b></font></td></tr></tbody></table></td><td colspan="4" valign="top" align="left" height="630px"><iframe `)
	if href, ok := nativeAdminSettingsURL(scope.Links["tip"]); ok {
		b.WriteString(`src="` + html.EscapeString(href) + `"`)
	} else {
		b.WriteString(`srcdoc="` + html.EscapeString(NativeAdminSettingsTip()) + `"`)
	}
	b.WriteString(` id="iframe" name="native-admin-settings" width="100%" height="2000" frameborder="0" scrolling="yes" title="`)
	b.WriteString("\u7f51\u7ad9\u8bbe\u7f6e\u5185\u5bb9")
	b.WriteString(`"></iframe></td></tr></table></div></div></td></tr></table></td></tr><tr align="center"><td style="height:14px">&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;</td></tr><tr><td class="bg"></td></tr></table></form>`)
	b.WriteString(nativeAdminSettingsSelectionScript)
	b.WriteString(`</body></html>`)
	return b.String()
}

func NativeAdminSettingsTip() string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>` + "\u70b9\u51fb\u5b50\u8282\u70b9" +
		`</title><meta http-equiv="Content-Language" content="zh-cn"><link href="/NetCSS/style.css" rel="stylesheet" type="text/css"></head><body><p>` + "\u3000" + `</p><p><font color="red"><b>` +
		"\u70b9\u51fb\u5b50\u8282\u70b9,\u7ba1\u7406\u76f8\u5e94\u7684\u5185\u5bb9\uff01\u70b9\u51fb\u3010" + `<img src="/NetImages/tree/plus.gif" align="absbottom" border="0" alt="">` +
		"\u3011\u5c55\u5f00\uff0c\u70b9\u51fb\u3010" + `<img src="/NetImages/tree/minus.gif" align="absbottom" border="0" alt="">` +
		"\u3011\u9690\u85cf\u3002" + `</b></font></p></body></html>`
}

func NativeAdminSettingsMobileTitle() string {
	return "\u624b\u673a\u7ba1\u7406\u540e\u53f0"
}

// Body only: the caller must supply the verified native showTop/showDown shell.
// The original BaseSiteModifyWML is a mobile menu, not the desktop tree.
func NativeAdminSettingsMobileBody(scope NativeAdminSettingsScope) string {
	var b strings.Builder
	b.WriteString(`<div class="subtitle">` + "\u7535\u8111\u7248\u7ba1\u7406\u540e\u53f0" + `</div><div class="content">`)
	b.WriteString(nativeAdminSettingsLink(scope, nativeAdminSettingsMobileItems[0], ""))
	b.WriteString(`<br>` + "\u7535\u8111\u6d4f\u89c8\u5668\u6781\u901f\u6a21\u5f0f\u767b\u5f55WEB\u7ba1\u7406\u540e\u53f0\u66f4\u76f4\u89c2\uff0c\u529f\u80fd\u66f4\u5f3a\u5927\uff01\u5982Chrome\u6d4f\u89c8\u5668\u6216\u624b\u673a\u7248UC\u6d4f\u89c8\u5668\uff01" + `</div><div class="subtitle">` + "\u624b\u673a\u7248\u7ba1\u7406\u540e\u53f0" + `</div><div class="content">`)
	for i, item := range nativeAdminSettingsMobileItems[1:] {
		index := i + 1
		switch index {
		case 6, 9, 40:
			b.WriteString(`<hr>`)
		case 12, 27, 35:
			b.WriteString("----------" + `<br>`)
		}
		switch index {
		case 17, 18, 25, 26:
			b.WriteString("*")
		}
		b.WriteString(nativeAdminSettingsLink(scope, item, ""))
		switch index {
		case 12:
			b.WriteString("|")
		case 38, 39:
			b.WriteString("*" + `<br>`)
		default:
			b.WriteString(`<br>`)
		}
		if index == 8 {
			b.WriteString(`<b>` + "\u4e24\u8005\u533a\u522b\uff1a" + `</b><br><b>` + "\u6392\u7248\u65b9\u5f0f\u4e00\uff1a" + `</b>` +
				"\u5c06\u4e00\u4e2a\u9875\u9762\u5206\u6210\u3010\u5168\u9876\u3011\u3010\u9876\u3011\u3010\u63d2\u3011\u3010\u63d2\u3011...\u3010\u5e95\u3011\u3010\u5168\u5e95\u3011,\u4e0d\u652f\u6301HTML/JS/CSS\u6e90\u7801\u76f4\u63a5\u5f55\u5165\uff0c\u9700\u8981\u7528UBB\u8c03\u7528\u3010WML/HTML5\u6e90\u7801\u3011\u6a21\u5757\u7684\u6e90\u7801\u5f55\u5165\u3002" +
				`<br><b>` + "\u6392\u7248\u65b9\u5f0f\u4e8c\uff1a" + `</b>` +
				"\u5c06\u4e00\u4e2a\u9875\u9762\u5206\u6210\u3010\u5168\u9876\u3011\u3010\u4e2d\u95f4\u3011\u3010\u5168\u5e95\u3011\uff0c\u53ef\u4ee5\u76f4\u63a5\u5f55\u5165HTML/JS/CSS\u6e90\u7801\uff0c\u4f18\u5148\u7ea7\u6700\u9ad8\u3002\u5982\u679c\u540c\u65f6\u4e8c\u4e2a\u5730\u65b9\u6392\u7248\u5c06\u4f18\u5148\u663e\u793a\u6392\u7248\u65b9\u5f0f\u4e8c\u5185\u5bb9\u3002")
		}
	}
	b.WriteString(`</div><div class="tip">` + "\u63d0\u793a\uff1a\u7535\u8111\u7248\u540e\u53f0\u53ef\u4ee5\u7528\u624b\u673aUC\u6d4f\u89c8\u5668\u8fdb\u5165\u3002" + `</div><div class="btBox"><div class="bt2">`)
	b.WriteString(nativeAdminSettingsLink(scope, NativeAdminSettingsMenuItem{Key: "myfile", Label: "\u8fd4\u56de\u4e0a\u7ea7"}, ""))
	b.WriteString(" ")
	b.WriteString(nativeAdminSettingsLink(scope, NativeAdminSettingsMenuItem{Key: "home", Label: "\u8fd4\u56de\u9996\u9875"}, ""))
	b.WriteString(`</div></div>`)
	return b.String()
}
