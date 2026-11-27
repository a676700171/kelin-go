package render

import (
	"net/url"
	"strings"
	"testing"

	htmltoken "golang.org/x/net/html"
)

func nativeAdminShellTestRoot(t *testing.T, body string) *htmltoken.Node {
	t.Helper()
	root, err := htmltoken.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return root
}
func nativeAdminShellTestAttr(n *htmltoken.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}
func nativeAdminShellTestWalk(n *htmltoken.Node, visit func(*htmltoken.Node)) {
	visit(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		nativeAdminShellTestWalk(child, visit)
	}
}
func nativeAdminShellTestText(n *htmltoken.Node) string {
	var text strings.Builder
	nativeAdminShellTestWalk(n, func(child *htmltoken.Node) {
		if child.Type == htmltoken.TextNode {
			text.WriteString(child.Data)
		}
	})
	return text.String()
}
func nativeAdminShellRequire(t *testing.T, body string, fragments ...string) {
	t.Helper()
	for _, wanted := range fragments {
		if !strings.Contains(body, wanted) {
			t.Fatal("missing original native shell fragment", wanted)
		}
	}
}
func nativeAdminShellReject(t *testing.T, body string, fragments ...string) {
	t.Helper()
	for _, forbidden := range fragments {
		if strings.Contains(body, forbidden) {
			t.Fatal("unexpected shell fragment", forbidden)
		}
	}
}
func TestNativeAdminIndexPreservesOriginalFrameIDsAndDisplayHelpers(t *testing.T) {
	body := NativeAdminIndexForDestination("</title><img src=x onerror=alert(1)>", "/admin/sitedefaults.html", "/admin/sitedefaults.html")
	nativeAdminShellRequire(t, body, `rows="70,*"`, `cols="145,10,*"`, `id="top" name="top"`, `id="main" name="main"`, `src="/admin/top.html"`, `src="/admin/left.html"`, `src="/admin/mid.html"`, "function ToReload()", "function getURL()", "function getURLName()", "function ToAddURL(name,url)", nativeAdminCompactCSS)
	nativeAdminShellReject(t, body, ".aspx", "runat=", "gb2312", "<img src=x", "fetch(", "XMLHttpRequest")
	frames, scripts := map[string]string{}, 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "frame" {
			frames[nativeAdminShellTestAttr(n, "name")] = nativeAdminShellTestAttr(n, "src")
		}
		if n.Data == "script" {
			scripts++
			if nativeAdminShellTestAttr(n, "id") != "native-admin-frame-display-script" {
				t.Fatal("title became executable markup")
			}
		}
	})
	if len(frames) != 4 || frames["main"] != "/admin/sitedefaults.html" || scripts != 1 {
		t.Fatal("original frame contract changed", frames, scripts)
	}
	for _, bad := range []string{"", "javascript:alert(1)", "//outside.example/x.html", "/admin/default.aspx", "/admin/../default.html", "/admin/x.html#fragment"} {
		nativeAdminShellRequire(t, NativeAdminIndexForDestination("title", bad), `src="/admin/welcome.html"`)
	}
}
func TestNativeAdminIndexExistingAvailableDestinationsStayNative(t *testing.T) {
	for _, role := range []string{"00", "01", "02", "03", "04", ""} {
		body := NativeAdminIndexForDefaults("title", role)
		want := "/admin/welcome.html"
		if role == "00" || role == "01" {
			want = "/admin/sitedefaults.html"
		}
		nativeAdminShellRequire(t, body, `src="`+want+`" id="main"`)
	}
}
func TestNativeAdminOriginalMenuExactGroupsEntriesIconsAndNoShortcuts(t *testing.T) {
	groups := nativeAdminMenuGroups("72", "1000", "secret-sid")
	if len(groups) != 5 {
		t.Fatal("original group count changed")
	}
	want := map[string]int{"systemadmin": 12, "useradmin": 4, "siteadmin": 10, "sysadmin": 12, "sysadmins": 24}
	for _, group := range groups {
		if len(group.Items) != want[group.ID] {
			t.Fatal("latest original entry count changed", group.ID, len(group.Items))
		}
		if group.Open != (group.ID == "useradmin" || group.ID == "siteadmin") {
			t.Fatal("original initial expansion changed", group.ID)
		}
		for _, item := range group.Items {
			if !strings.HasPrefix(item.Image, "/NetImages/left/") {
				t.Fatal("original per-entry icon missing", item.Label)
			}
		}
	}
	body := NativeAdminLeftAvailableForRole("72", "1000", "secret-sid", "official.example", "00", []string{"/admin/usermanage.html", "/admin/sitebasetree.html"})
	nativeAdminShellRequire(t, body, "个人收藏内容", "定义后台菜单", "1.排版方式一", "页面综合排版", "2.排版方式二", "页面模板管理", "微信公共帐号", "接入营销平台", "生成安卓APP", "生成苹果APP", "注册软件", "本后台界面设置", "网站模板管理", "系统CSS样式", "插件模块管理", `src="/NetImages/left_title5.gif"`, `src="/NetImages/left_bg_04.gif"`, `src="/NetImages/help.gif"`)
	nativeAdminShellReject(t, body, "shortcuts", "常用管理", "网站默认设置", "新增会员", "自有授权", "WEB界面设置", "（待接线）", "secret-sid", ".aspx", "document.all", "<h1", "<ul")
	nativeAdminShellRequire(t, body, nativeAdminOriginalShellCSS, `id="button" width="90%"`, "margin:5px 2px 2px")
	links, pending, icons := 0, 0, 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "a" {
			links++
			u, err := url.Parse(nativeAdminShellTestAttr(n, "href"))
			if err != nil {
				t.Fatal(err)
			}
			if u.Path != "/admin/usermanage.html" && u.Path != "/admin/sitebasetree.html" {
				t.Fatal("unknown route remained actionable", u.Path)
			}
			if nativeAdminShellTestAttr(n, "target") != "main" {
				t.Fatal("original main target lost")
			}
		}
		if nativeAdminShellTestAttr(n, "data-pending") == "1" {
			pending++
			if n.Data != "span" || nativeAdminShellTestAttr(n, "aria-disabled") != "true" || nativeAdminShellTestAttr(n, "href") != "" {
				t.Fatal("incomplete item pretended to be operational")
			}
		}
		if n.Data == "img" && nativeAdminShellTestAttr(n, "class") == "menu-icon" {
			icons++
		}
	})
	if links != 4 || icons != 62 || pending != 59 {
		t.Fatal("original complete menu or availability boundary changed", links, icons, pending)
	}
}
func TestNativeAdminOriginalMenuRoleAndAvailabilityAreSeparate(t *testing.T) {
	paths := []string{"/admin/usermanage.html", "/admin/sitebasetree.html"}
	before := append([]string(nil), paths...)
	for _, role := range []string{"01", "02", "03", "04", "", `00"><img src=x>`} {
		body := NativeAdminLeftAvailableForRole("72", "1000", "secret-sid", "", role, paths)
		nativeAdminShellReject(t, body, "超级管理员区", `id="sysadmins"`, "secret-sid", "<img src=x")
		nativeAdminShellRequire(t, body, "系统管理", "用户管理", "网站管理", "系统资源")
	}
	if strings.Join(paths, ",") != strings.Join(before, ",") {
		t.Fatal("renderer mutated registrar paths")
	}
	for _, bad := range []string{"", "javascript:alert(1)", "https://outside.example/admin/usermanage.html", "//outside.example/admin/usermanage.html", "/admin/usermanage.aspx", "/admin/usermanage.html?x=1", "/admin/usermanage.html#", "/admin/../admin/usermanage.html", "/admin/%75sermanage.html", `/admin\usermanage.html`, "/admin/usermanage.html\n"} {
		body := NativeAdminLeftAvailable("72", "1000", "secret-sid", "", []string{bad})
		nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
			if n.Type == htmltoken.ElementNode && n.Data == "a" {
				t.Fatal("noncanonical registrar path created link", bad)
			}
		})
	}
}
func TestNativeAdminTopRestoresOriginalImagesCommandsAndEscapedIdentity(t *testing.T) {
	p := AdminTopPage{LoginUserName: "<script>user</script>", LoginUserID: `"><img src=x onerror=alert(1)>`, IDName: "<owner>", IsCheck: "<status>", MessageTitle: "<svg onload=x>", SiteVIP: "present", Logo: "javascript:alert(1)"}
	body := NativeAdminTopAvailable(p)
	nativeAdminShellRequire(t, body, "/NetImages/top_01.jpg", "/NetImages/top_02.jpg", "/NetImages/top_03.jpg", "/NetImages/top_04.jpg", "/NetImages/top_06.jpg", "/NetImages/kuaijie.gif", "/NetImages/zhishi.gif", "/NetImages/me.gif", "/NetImages/logout.gif", "/NetImages/vip.gif", "预览手机", "预览电脑", "更新缓存", "首选QQ浏览器极速模式", "&lt;script&gt;user&lt;/script&gt;", "&lt;status&gt;", `href="/admin/logout.html" target="_top"`, "overflow-x:auto", nativeAdminCompactCSS)
	nativeAdminShellReject(t, body, "WAPQ 网站管理系统", "官方站点", "（待接线）", "切换网站", "native-admin-top-available", "max-height:36px", "<svg ", "<img src=x", `src="javascript:`, ".aspx", "fetch(", "XMLHttpRequest")
	links := 0
	nativeAdminShellTestWalk(nativeAdminShellTestRoot(t, body), func(n *htmltoken.Node) {
		if n.Type != htmltoken.ElementNode {
			return
		}
		if n.Data == "a" {
			links++
			if nativeAdminShellTestAttr(n, "href") != "/admin/logout.html" {
				t.Fatal("unknown top route became active")
			}
		}
		for _, a := range n.Attr {
			if strings.HasPrefix(a.Key, "on") {
				t.Fatal("display state created inline handler")
			}
		}
	})
	if links != 1 {
		t.Fatal("working native logout disappeared", links)
	}
}
func TestNativeAdminTopNavigationMustBeExplicitLocalHTMLAndAssignedHidesTools(t *testing.T) {
	p := AdminTopPage{LoginUserName: "owner", Logo: "/NetImages/logo.gif"}
	options := NativeAdminTopNavigation{MobilePreviewURL: "/wapindex-1000-0.html?sid=-2", DesktopPreviewURL: "/wapindex-1000-0.html?sid=-3", CacheURL: "/admin/applicationadmin.html", QuickLinksURL: "/admin/linkquick.html", CertificateURL: "/admin/updatezs.html", AuthorizationURL: "/admin/loginwap.html?siteid=1000", AvailablePaths: []string{"/wapindex-1000-0.html", "/admin/applicationadmin.html", "/admin/linkquick.html", "/admin/updatezs.html", "/admin/loginwap.html"}}
	body := NativeAdminTopWithNavigation(p, options)
	for _, target := range []string{options.MobilePreviewURL, options.DesktopPreviewURL, options.CacheURL, options.QuickLinksURL, options.CertificateURL} {
		nativeAdminShellRequire(t, body, `href="`+target+`"`)
	}
	nativeAdminShellRequire(t, body, `href="`+options.AuthorizationURL+`#check"`, `window.open(this.href,"viewSite","height=600,width=530`)
	nativeAdminShellRequire(t, body, `id="native-admin-quick-trigger"`, "关闭", "添加")
	options.Assigned = true
	assigned := NativeAdminTopWithNavigation(p, options)
	nativeAdminShellReject(t, assigned, "/NetImages/kuaijie.gif", "/NetImages/zhishi.gif", `id="Div1"`)
	unsafe := NativeAdminTopWithNavigation(p, NativeAdminTopNavigation{MobilePreviewURL: "https://outside.example/x.html", DesktopPreviewURL: "javascript:alert(1)", CacheURL: "/admin/x.aspx", QuickLinksURL: "//outside.example/x.html", CertificateURL: "/x.html#anchor", AuthorizationURL: "/admin/../x.html"})
	nativeAdminShellReject(t, unsafe, "outside.example", "javascript:", "/admin/x.aspx", `href="/x.html`)
	unregistered := NativeAdminTopWithNavigation(p, NativeAdminTopNavigation{MobilePreviewURL: "/wapindex-1000-0.html", CacheURL: "/admin/applicationadmin.html"})
	nativeAdminShellReject(t, unregistered, `href="/wapindex-1000-0.html"`, `href="/admin/applicationadmin.html"`)
}
func TestNativeAdminWelcomeDoesNotReplaceOriginalBodyWithMigrationDashboard(t *testing.T) {
	body := NativeAdminWelcome("</title><svg>", "new role migration paragraph")
	nativeAdminShellRequire(t, body, "点击子节点,管理相应的内容", "/NetImages/tree/plus.gif", "/NetImages/tree/minus.gif", nativeAdminCompactCSS)
	nativeAdminShellRequire(t, body, nativeAdminOriginalShellCSS)
	nativeAdminShellReject(t, body, "功能接线状态", "未接入", "new role migration paragraph", "<h1", "<svg>", "保存成功", "登录成功")
}
func TestNativeAdminMidUsesDOMAndOriginalCollapseWidths(t *testing.T) {
	body := NativeAdminMid()
	nativeAdminShellRequire(t, body, `frameset[name="forum"]`, `"0,10,*"`, `"145,10,*"`, "/NetImages/jiao-3.gif", "/NetImages/jiao-4.gif", nativeAdminCompactCSS)
	nativeAdminShellReject(t, body, ".aspx", "document.all", "LR.src", "parent.parent.forum")
}
func TestNativeAdminLogoURLRejectsExecutableDisplaySources(t *testing.T) {
	for _, value := range []string{"javascript:alert(1)", "data:image/svg+xml,x", "//outside.test/a.png", "https://name:pw@outside.test/a.png", "relative.png", `/x\y.png`, "/x\n.png"} {
		if nativeAdminLogoURL(value) != "" {
			t.Fatal("invalid logo accepted", value)
		}
	}
	for _, value := range []string{"/NetImages/logo.gif", "http://site.test/UploadFiles/logo.png", "https://site.test/logo.png"} {
		if nativeAdminLogoURL(value) != value {
			t.Fatal("ordinary logo rejected", value)
		}
	}
}
