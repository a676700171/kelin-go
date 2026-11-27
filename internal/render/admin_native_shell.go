package render

import (
	"html/template"
	"net/url"
	"path"
	"strings"

	"kelin-go/internal/branding"
)

const nativeAdminOriginalShellCSS = "/Template/unified/kelin-admin-original-shell.css"

const nativeAdminCompactCSS = "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3"

const nativeAdminStyles = `<link rel="stylesheet" href="` + nativeAdminCompactCSS + `">`

type nativeAdminLoginPage struct {
	Message                          string
	AvailableOnly                    bool
	CSS, OfficialURL, OfficialDomain string
}

type nativeAdminIndexPage struct {
	CSS, Title, MainFrame string
}

type NativeAdminTopNavigation struct {
	MobilePreviewURL, DesktopPreviewURL, CacheURL   string
	QuickLinksURL, CertificateURL, AuthorizationURL string
	Assigned                                        bool
	AvailablePaths                                  []string
}

type nativeAdminTopPage struct {
	AvailableOnly                      bool
	CSS, Logo                          string
	LoginUserName, LoginUserID, IDName string
	IsCheck, MessageTitle              string
	VIP                                bool
	NativeAdminTopNavigation
}

type nativeAdminMenuItem struct {
	Label, URL, Target string
	Image, SecondLine  string
	Pending, Accent    bool
}

type nativeAdminMenuGroup struct {
	ID, Label string
	Open      bool
	Items     []nativeAdminMenuItem
}

type nativeAdminLeftPage struct {
	CSS, OfficialDomain string
	Groups              []nativeAdminMenuGroup
	Assigned            bool
	AvailableOnly       bool
	Shortcuts           []nativeAdminMenuItem
}

type nativeAdminWelcomePage struct {
	CSS, Title, Message string
}

// Native renderers own their URLs and markup; recovered renderers stay intact.
func NativeAdminLogin(domain string) string {
	return nativeAdminLogin(domain, "", false)
}

func NativeAdminLoginWithMessage(domain, message string) string {
	return nativeAdminLogin(domain, message, true)
}

func nativeAdminLogin(domain, message string, availableOnly bool) string {
	return NativeAdminOriginalLogin(NativeAdminOriginalLoginPage{Message: message})
}

func NativeAdminIndex(title, managerLevel string) string {
	mainFrame := "/admin/sessiontimeout.html?type=01"
	switch managerLevel {
	case "00", "01":
		mainFrame = "/visitecount/counttree.html"
	case "03":
		mainFrame = "/admin/contenttreesel.html"
	case "04":
		mainFrame = "/admin/forum.html"
	}
	return executeNativeAdminShell("index", nativeAdminIndexPage{CSS: nativeAdminCompactCSS, Title: title, MainFrame: mainFrame})
}

// Only this P3 entry uses routes registered by the native admin controller.
// Historical callers keep their original role destinations above.
func NativeAdminIndexForDefaults(title, managerLevel string) string {
	mainFrame := "/admin/welcome.html"
	if managerLevel == "00" || managerLevel == "01" {
		mainFrame = "/admin/sitedefaults.html"
	}
	return executeNativeAdminShell("index", nativeAdminIndexPage{CSS: nativeAdminCompactCSS, Title: title, MainFrame: mainFrame})
}

// Resolve the original role/session landing page only against registered routes.
func NativeAdminIndexForDestination(title, destination string, availablePaths ...string) string {
	destination = nativeAdminRegisteredTarget(destination, availablePaths)
	if destination == "" {
		destination = "/admin/welcome.html"
	}
	return executeNativeAdminShell("index", nativeAdminIndexPage{CSS: nativeAdminCompactCSS, Title: title, MainFrame: destination})
}

func NativeAdminWelcome(title, message string) string {
	return executeNativeAdminShell("welcome", nativeAdminWelcomePage{CSS: nativeAdminCompactCSS, Title: title, Message: message})
}

func NativeAdminTop(p AdminTopPage) string {
	return nativeAdminTop(p, false)
}

func NativeAdminTopAvailable(p AdminTopPage) string {
	return nativeAdminTop(p, true)
}

func nativeAdminTop(p AdminTopPage, availableOnly bool) string {
	return NativeAdminTopWithNavigation(p, NativeAdminTopNavigation{})
}

// The registrar supplies only destinations whose native handlers are available.
func NativeAdminTopWithNavigation(p AdminTopPage, navigation NativeAdminTopNavigation) string {
	navigation.MobilePreviewURL = nativeAdminRegisteredTarget(navigation.MobilePreviewURL, navigation.AvailablePaths)
	navigation.DesktopPreviewURL = nativeAdminRegisteredTarget(navigation.DesktopPreviewURL, navigation.AvailablePaths)
	navigation.CacheURL = nativeAdminRegisteredTarget(navigation.CacheURL, navigation.AvailablePaths)
	navigation.QuickLinksURL = nativeAdminRegisteredTarget(navigation.QuickLinksURL, navigation.AvailablePaths)
	navigation.CertificateURL = nativeAdminRegisteredTarget(navigation.CertificateURL, navigation.AvailablePaths)
	navigation.AuthorizationURL = nativeAdminRegisteredTarget(navigation.AuthorizationURL, navigation.AvailablePaths)
	return executeNativeAdminShell("top", nativeAdminTopPage{
		CSS: nativeAdminCompactCSS, Logo: nativeAdminLogoURL(p.Logo),
		LoginUserName: p.LoginUserName, LoginUserID: p.LoginUserID, IDName: p.IDName,
		IsCheck: p.IsCheck, MessageTitle: p.MessageTitle, VIP: p.SiteVIP != "",
		NativeAdminTopNavigation: navigation,
	})
}

func NativeAdminMid() string {
	return executeNativeAdminShell("mid", struct{ CSS string }{nativeAdminCompactCSS})
}

func NativeAdminLeft(userID, siteID, sid, domain string) string {
	return NativeAdminLeftAvailable(userID, siteID, sid, domain, nil)
}

// Available paths come from the registrar, not request/session/database data.
// This filters navigation only; the controller still owns authorization.
func NativeAdminLeftAvailable(userID, siteID, sid, domain string, paths []string) string {
	return NativeAdminLeftAvailableForRole(userID, siteID, sid, domain, "00", paths)
}

// Preserve the original super-admin visibility; the controller supplies the role.
func NativeAdminLeftAvailableForRole(userID, siteID, sid, domain, managerLevel string, paths []string) string {
	available := make(map[string]bool, len(paths))
	for _, value := range paths {
		if parsed := nativeAdminMenuPath(value, false); parsed != "" {
			available[parsed] = true
		}
	}
	groups := nativeAdminMenuGroups(userID, siteID, sid)
	visible := make([]nativeAdminMenuGroup, 0, len(groups))
	for _, group := range groups {
		if group.ID == "sysadmins" && managerLevel != "00" {
			continue
		}
		for i := range group.Items {
			group.Items[i] = nativeAdminAvailableMenuItem(group.Items[i], available)
		}
		visible = append(visible, group)
	}
	return executeNativeAdminShell("left", nativeAdminLeftPage{
		CSS: nativeAdminCompactCSS, OfficialDomain: branding.Domain(domain), Groups: visible, AvailableOnly: true,
	})
}

func nativeAdminMenuPath(value string, query bool) string {
	if value == "" || strings.ContainsAny(value, "\\\r\n\x00") {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || strings.Contains(u.Path, "%") || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || path.Clean(u.Path) != u.Path || !strings.HasSuffix(u.Path, ".html") {
		return ""
	}
	if !query && (u.RawQuery != "" || u.ForceQuery || value != u.Path) {
		return ""
	}
	return u.Path
}

func nativeAdminRegisteredTarget(value string, availablePaths []string) string {
	target := nativeAdminMenuPath(value, true)
	if target == "" {
		return ""
	}
	for _, registered := range availablePaths {
		if nativeAdminMenuPath(registered, false) == target {
			return value
		}
	}
	return ""
}

func nativeAdminAvailableMenuItem(item nativeAdminMenuItem, available map[string]bool) nativeAdminMenuItem {
	parsed := nativeAdminMenuPath(item.URL, true)
	if item.Pending || parsed == "" || !available[parsed] {
		item.Pending = true
		item.URL = ""
	}
	return item
}

func nativeAdminMenuGroups(userID, siteID, sid string) []nativeAdminMenuGroup {
	myInfo := "/admin/usermodify.html?" + url.Values{"update": {"myinfo"}, "UserID": {userID}}.Encode()
	license := "/admin/modifydomainreg.html?" + url.Values{"siteid": {siteID}, "sid": {sid}}.Encode()
	item := func(label, target, image string) nativeAdminMenuItem {
		return nativeAdminMenuItem{Label: label, URL: target, Target: "main", Image: "/NetImages/left/" + image}
	}
	layout := func(label, second, target string, accent bool) nativeAdminMenuItem {
		entry := item(label, target, "viewmag.gif")
		entry.SecondLine, entry.Accent = second, accent
		return entry
	}
	return []nativeAdminMenuGroup{
		{ID: "systemadmin", Label: "系统管理", Items: []nativeAdminMenuItem{
			item("服务器信息", "/admin/sysadmin_view.html", "firefox.gif"),
			item("访问量统计", "/visitecount/counttree.html", "count.gif"),
			item("网站排行", "/visitecount/userlist.html?go=1", "mnuPda.gif"),
			item("上传文件管理", "/admin/systemindexfiles.html", "new.gif"),
			item("空间使用统计", "/admin/sitespacetree.html", "cd.gif"),
			item("栏目名称内容", "/class/admin_userlist.html", "available.gif"),
			item("栏目排版内容", "/class/admin_infolist.html", "available.gif"),
			item("站内短信内容", "/search/admin_userlist.html", "available.gif"),
			item("个人空间留言", "/bbs/zoneguessbook.html", "available.gif"),
			item("个人收藏内容", "/bbs/admin_favlist.html", "available.gif"),
			item("个人操作日志", "/bbs/zoneoperation.html", "available.gif"),
			item("公告查看", "/sysmessage/systemlist.html", "mnuUser.gif"),
		}},
		{ID: "useradmin", Label: "用户管理", Open: true, Items: []nativeAdminMenuItem{
			item("修改我的资料", myInfo, "user.gif"),
			item("用户资料管理", "/admin/usermanage.html", "userUser.gif"),
			item("用户角色管理", "/admin/rolemanagesel.html", "userUser.gif"),
			item("定义后台菜单", "/admin/menu_list.html", "userUser.gif"),
		}},
		{ID: "siteadmin", Label: "网站管理", Open: true, Items: []nativeAdminMenuItem{
			item("充值我的网站", "/chinabank/cardindex_chinabank.html", "globe2.gif"),
			item("会员充值设置", "/chinabank_wap/cardindex_chinabank.html", "globe2.gif"),
			item("短信发送会员", "/sms/systemlist.html", "globe2.gif"),
			item("基本信息设置", "/admin/sitebasetree.html", "userManS.gif"),
			item("添加删除栏目", "/admin/classtree.html", "mnuLogoRes.gif"),
			item("添加删除内容", "/admin/contenttreesel.html", "mnuTestMod.gif"),
			layout("1.排版方式一", "页面综合排版", "/admin/sitepreview.html", true),
			layout("2.排版方式二", "页面模板管理", "/admin/pagemodel/systemindex01.html", true),
			layout("微信公共帐号", "接入营销平台", "/weixin/contenttree.html", false),
			layout("生成安卓APP", "生成苹果APP", "/admin/app.html?siteid=1000", false),
		}},
		{ID: "sysadmin", Label: "系统资源", Items: []nativeAdminMenuItem{
			item("模板建站向导", "/models/systemindex.html", "mnuPda.gif"),
			item("插件功能模块", "/admin/systemindex.html", "mnuConfig.gif"),
			item("CSS样式资源", "/wapstyle/style_list00.html", "mnuConfig.gif"),
			item("手机机型资源", "/wapstyle/mobileua_list00.html", "mnuConfig.gif"),
			item("广告资源", "/admin/updatead.html", "userBookS.gif"),
			item("采集资源", "/caiji/systemindex.html", "userBookS.gif"),
			item("文章资源", "/article/systemindex.html", "userBookS.gif"),
			item("论坛资源", "/bbs/systemindex.html", "mnuPassWord.gif"),
			item("图片资源", "/picture/systemindex.html", "mnuWapSite.gif"),
			item("铃声资源", "/ring/systemindex.html", "mnuDownMusic.gif"),
			item("视频资源", "/video/systemindex.html", "windowsmediaplayer.gif"),
			item("下载资源", "/download/systemindex.html", "mnuPicMod.gif"),
		}},
		{ID: "sysadmins", Label: "超级管理员区", Items: []nativeAdminMenuItem{
			item("系统升级", "/admin/updatesys.html", "userStatSS.gif"),
			item("注册软件", license, "mnuTestMod.gif"),
			item("数据库维护", "/admin/backupsql.html", "userGBMod.gif"),
			item("系统全局设置", "/admin/sitebasetree00.html", "mnuHelpCenter.gif"),
			item("本后台界面设置", "/admin/modifyadminsite.html", "userStatS.gif"),
			item("空间使用统计", "/admin/sitespacetree.html", "cd.gif"),
			item("公告管理", "/sysmessage/systemlist.html", "mnuUser.gif"),
			item("站长充值设置", "/chinabank/cardindex_chinabank00.html", "globe2.gif"),
			item("审核用户", "/admin/usermanage.html?DropDownList1=1", "available.gif"),
			item("配置网站", "/admin/admin_usermanage.html", "available.gif"),
			item("清理网站", "/admin/usermanage.html?DropDownList2=00_01", "available.gif"),
			item("网站模板管理", "/models/systemmodel.html", "available.gif"),
			item("页面模板管理", "/admin/pagemodel/systemindex00.html", "available.gif"),
			item("系统CSS样式", "/wapstyle/style_list00.html", "available.gif"),
			item("插件模块管理", "/admin/systemindex.html", "mnuConfig.gif"),
			item("上传文件内容", "/admin/systemindexfiles.html", "available.gif"),
			item("栏目名称内容", "/class/admin_userlist.html", "available.gif"),
			item("栏目排版内容", "/class/admin_infolist.html", "available.gif"),
			item("站内短信内容", "/search/admin_userlist.html", "available.gif"),
			item("个人空间留言", "/bbs/zoneguessbook.html", "available.gif"),
			item("个人收藏内容", "/bbs/admin_favlist.html", "available.gif"),
			item("个人操作日志", "/bbs/zoneoperation.html", "available.gif"),
			item("短信发送会员", "/sms/systemlist00.html", "available.gif"),
			item("插件内容审核", "/admin/contenttree00.html", "available.gif"),
		}},
	}
}

func NativeAdminCountTree() string {
	items := []nativeAdminMenuItem{
		{Label: "统计概况", URL: "/visitecount/index.html", Pending: true},
		{Label: "详细统计", URL: "/visitecount/fydetal.html", Pending: true},
		{Label: "年统计", URL: "/visitecount/fymonth.html", Pending: true},
		{Label: "月统计", URL: "/visitecount/fyday.html", Pending: true},
		{Label: "周统计", URL: "/visitecount/fyweek.html", Pending: true},
		{Label: "日统计", URL: "/visitecount/fyhour.html", Pending: true},
		{Label: "终端统计", URL: "/visitecount/fysystem.html", Pending: true},
		{Label: "当前在线", URL: "/visitecount/fydetal.html", Pending: true},
		{Label: "栏目统计", URL: "/admin/classtree.html", Pending: true},
		{Label: "总系统统计", URL: "/visitecount/systemindex.html", Pending: true},
		{Label: "总详细统计", URL: "/visitecount/fydetal.html?alls=yes", Pending: true},
	}
	return executeNativeAdminShell("count-tree", struct {
		CSS   string
		Items []nativeAdminMenuItem
	}{nativeAdminCompactCSS, items})
}

func nativeAdminLogoURL(value string) string {
	if value == "" || strings.ContainsAny(value, "\\\r\n\x00") {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Opaque != "" {
		return ""
	}
	if u.Scheme == "" {
		if u.Host != "" || !strings.HasPrefix(u.Path, "/") {
			return ""
		}
		return value
	}
	if (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && u.Host != "" {
		return value
	}
	return ""
}

func executeNativeAdminShell(name string, page any) string {
	var out strings.Builder
	if err := nativeAdminShellTemplates.ExecuteTemplate(&out, name, page); err != nil {
		panic("native admin shell template execution failed")
	}
	return out.String()
}

var nativeAdminShellTemplates = template.Must(template.New("native-admin-shell").Parse(`
{{define "index"}}<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01 Frameset//EN" "http://www.w3.org/TR/html4/frameset.dtd">
<html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><title>{{.Title}}</title><link rel="stylesheet" id="kelin-unified-style" href="{{.CSS}}">
<script id="native-admin-frame-display-script">
function ToReload(){document.getElementById("top").src="/admin/top.html?r=123";}
function getURL(){var frame=document.getElementById("main");return frame.contentDocument.location.href;}
function getURLName(){var frame=document.getElementById("main");return frame.contentDocument.title;}
function ToAddURL(name,url){var frame=document.getElementById("top");return typeof frame.contentWindow.ToAddURL==="function"?frame.contentWindow.ToAddURL(name,url):false;}
</script></head>
<frameset rows="70,*" cols="*" frameborder="NO" border="0" framespacing="0"><frame src="/admin/top.html" id="top" name="top" scrolling="NO" noresize title="管理信息">
<frameset cols="145,10,*" framespacing="0" frameborder="no" border="0" name="forum"><frame src="/admin/left.html" name="left" scrolling="auto" noresize title="管理菜单"><frame src="/admin/mid.html" name="mid" scrolling="NO" noresize title="折叠菜单"><frame src="{{.MainFrame}}" id="main" name="main" frameborder="no" scrolling="yes" title="管理内容"></frameset></frameset>
<noframes><body><p>请使用支持框架的浏览器，或<a href="{{.MainFrame}}">直接打开管理内容</a>。</p></body></noframes></html>{{end}}

{{define "top"}}<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>top</title><link rel="stylesheet" href="` + nativeAdminOriginalShellCSS + `"><link rel="stylesheet" id="kelin-unified-style" href="{{.CSS}}">
<style id="native-admin-original-top-style">html,body{margin:0;padding:0}.native-admin-top{position:relative;background:#fff;color:#333;font:12px "SimSun",serif;overflow-x:auto}.native-admin-top .top-table{width:100%;min-width:840px;border-collapse:collapse}.native-admin-top td{padding:0;font-size:12px}.native-admin-top a{color:#36c;text-decoration:none}.native-admin-top a:hover{color:#f40}.native-admin-top .logo{position:absolute;top:5px;left:15px;width:130px;height:52px}.native-admin-top .logo img{width:120px;height:50px}.native-admin-top .find-list{display:inline-flex;width:280px;white-space:nowrap;vertical-align:middle}.native-admin-top .top-actions{white-space:nowrap;min-width:520px}.native-admin-top .top-actions marquee{display:inline-block;width:calc(100% - 280px);vertical-align:middle}.native-admin-top .find-list a,.native-admin-top .find-list>span{display:inline-block;padding:2px 5px;margin:0 10px 1px 0;text-align:center;background:#ebeef1;border:1px solid #dedfdf;color:green;line-height:19px;font-size:13px}.native-admin-top .find-list a:hover{background:green;color:#fff}.native-admin-top .quick-panel{padding:0 30px;display:none;height:30px;background:#fff;line-height:28px;text-align:center;position:absolute;top:0;right:250px;z-index:999;white-space:nowrap}.native-admin-top .quick-panel button{border:0;background:transparent;color:red;height:auto!important;padding:0!important;line-height:28px!important;border-radius:0!important}.native-admin-top .identity{white-space:nowrap}.native-admin-top .status{color:red}.native-admin-top [aria-disabled="true"]{cursor:not-allowed}.native-admin-top img{border:0;vertical-align:bottom;max-width:none}</style></head>
<body class="native-admin-top native-admin-top-original"><div class="logo">{{if .Logo}}<img src="{{.Logo}}" width="120" height="50" alt="网站标志">{{end}}</div>
<table class="top-table" border="0" cellspacing="0" cellpadding="0"><tbody><tr><td width="180" rowspan="2"><img src="/NetImages/top_01.jpg" width="180" height="72" alt=""></td><td background="/NetImages/top_03.jpg">
<table width="100%" border="0" cellspacing="0" cellpadding="0"><tbody><tr><td width="50%"><img src="/NetImages/top_02.jpg" alt=""></td><td align="right" width="30%">{{if not .Assigned}}{{if .QuickLinksURL}}<a href="{{.QuickLinksURL}}" target="main" id="native-admin-quick-trigger"><img src="/NetImages/kuaijie.gif" alt="快捷键"></a>{{else}}<span aria-disabled="true" data-pending="1"><img src="/NetImages/kuaijie.gif" alt="快捷键"></span>{{end}}{{end}}</td><td width="10%" align="right">{{if not .Assigned}}{{if .CertificateURL}}<a href="{{.CertificateURL}}" target="_blank" rel="noopener"><img src="/NetImages/zhishi.gif" alt="证书"></a>{{else}}<span aria-disabled="true" data-pending="1"><img src="/NetImages/zhishi.gif" alt="证书"></span>{{end}}{{end}}</td></tr></tbody></table>
{{if not .Assigned}}<div class="quick-panel" id="Div1">[<button type="button" id="native-admin-quick-close">关闭</button>.<span aria-disabled="true" data-pending="1">添加</span>]</div>{{end}}
</td><td width="12" rowspan="2"><img src="/NetImages/top_04.jpg" width="11" height="72" alt=""></td></tr><tr><td background="/NetImages/top_06.jpg">
<table width="96%" border="0" cellspacing="0" cellpadding="0"><tbody><tr align="center"><td height="30"><img src="/NetImages/top_06.jpg" width="6" height="33" alt=""></td><td height="30" width="50%" align="left" class="identity"><img src="/NetImages/me.gif" alt=""><b>您好, {{.LoginUserName}}(<span class="status">{{if .VIP}}<img src="/NetImages/vip.gif" alt="VIP">{{end}}{{.IDName}}{{if .AuthorizationURL}}<a id="native-admin-authorization-view" href="{{.AuthorizationURL}}#check" target="_blank" rel="noopener">{{.IsCheck}}</a>{{else}}<span aria-disabled="true" data-pending="1">{{.IsCheck}}</span>{{end}}</span>) ID：{{.LoginUserID}}</b>&nbsp;<img src="/NetImages/logout.gif" alt=""> <a class="logout" href="/admin/logout.html" target="_top">注销</a></td><td height="30" width="50%" align="center" class="top-actions"><div class="find-list">{{if .MobilePreviewURL}}<a href="{{.MobilePreviewURL}}" target="_blank" rel="noopener">预览手机</a>{{else}}<span aria-disabled="true" data-pending="1">预览手机</span>{{end}}{{if .DesktopPreviewURL}}<a href="{{.DesktopPreviewURL}}" target="_blank" rel="noopener">预览电脑</a>{{else}}<span aria-disabled="true" data-pending="1">预览电脑</span>{{end}}{{if .CacheURL}}<a href="{{.CacheURL}}" target="_blank" rel="noopener" title="更新服务器缓存">更新缓存</a>{{else}}<span aria-disabled="true" data-pending="1" title="更新服务器缓存">更新缓存</span>{{end}}</div><marquee align="middle" scrolldelay="120">提示：首选QQ浏览器极速模式，支持flash或谷歌浏览器。{{.MessageTitle}} </marquee></td></tr></tbody></table>
</td></tr></tbody></table>
<script id="native-admin-top-display-script">(function(){"use strict";var trigger=document.getElementById("native-admin-quick-trigger"),panel=document.getElementById("Div1"),close=document.getElementById("native-admin-quick-close");if(trigger&&panel){trigger.addEventListener("pointerenter",function(){panel.style.display="block";});}if(close&&panel){close.addEventListener("click",function(){panel.style.display="none";});}var authorization=document.getElementById("native-admin-authorization-view");if(authorization){authorization.addEventListener("click",function(event){event.preventDefault();window.open(this.href,"viewSite","height=600,width=530,toolbar=no,menubar=no,scrollbars=yes,resizable=yes,location=yes,status=yes");});}}());</script></body></html>{{end}}

{{define "mid"}}<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><title>折叠菜单</title><link rel="stylesheet" id="kelin-unified-style" href="{{.CSS}}"><style>html,body{margin:0;padding:0;height:100%;overflow:hidden}#native-admin-collapse{display:block;margin:0!important;padding:0!important;width:10px!important;height:100vh!important;border:0;border-radius:0!important;background:url('/NetImages/mid_bg.gif');cursor:pointer;min-width:0}#native-admin-collapse img{width:10px;max-width:none}</style></head><body>
<button type="button" id="native-admin-collapse" aria-label="折叠或展开管理菜单" aria-expanded="true"><img id="native-admin-arrow" src="/NetImages/jiao-3.gif" alt=""></button>
<script>document.getElementById("native-admin-collapse").addEventListener("click",function(){var frame=window.parent.document.querySelector('frameset[name="forum"]');if(!frame){return;}var collapsed=frame.getAttribute("cols")==="0,10,*";frame.setAttribute("cols",collapsed?"145,10,*":"0,10,*");document.getElementById("native-admin-arrow").src=collapsed?"/NetImages/jiao-3.gif":"/NetImages/jiao-4.gif";this.setAttribute("aria-expanded",collapsed?"true":"false");});</script></body></html>{{end}}

{{define "left"}}<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Kelink.com WAP自助建站系统</title><link rel="stylesheet" href="` + nativeAdminOriginalShellCSS + `"><link rel="stylesheet" id="kelin-unified-style" href="{{.CSS}}">
<style id="native-admin-original-left-style">html,body{margin:0;padding:0}.native-admin-left{margin:5px 2px 2px;background:url('/NetImages/bground.gif');font:12px "SimSun",serif}.native-admin-left table{border-spacing:0}.native-admin-left #button{width:90%;margin:auto}.native-admin-left .menu-children table{width:100%}.native-admin-left td{font-size:12px;padding:0}.native-admin-left .menu-body{background:url('/NetImages/left_bg_02.gif') repeat-y}.native-admin-left .MenuItem{padding:3px 0;line-height:18px}.native-admin-left .MenuItem:hover{background:#ddf7ff;color:red}.native-admin-left .selected,.native-admin-left .selected:hover{background:#60bfff;color:#fff}.native-admin-left img{border:0;vertical-align:middle;max-width:none}.native-admin-left .menu-icon{width:16px;height:16px}.native-admin-left .group-button{display:block;width:100%!important;border:0;text-align:left;font:bold 12px verdana!important;background:transparent;padding:3px 0!important;height:auto!important;line-height:18px!important;border-radius:0!important;margin:0}.native-admin-left .menu-children td{padding-left:5px}.native-admin-left .second-line{display:block;padding-left:25px}.native-admin-left .accent{color:red}.native-admin-left [aria-disabled="true"]{cursor:not-allowed;color:inherit}.native-admin-left .help-row{height:24px}</style></head><body class="native-admin-left native-admin-left-original"><table id="native-admin-original-menu"><tbody><tr><td class="citext" align="center"><img src="/NetImages/left_title5.gif" alt=""></td></tr><tr><td class="menu-body"><table id="button" width="90%" align="center" cellspacing="0" cellpadding="0" border="0"><tbody>
{{range .Groups}}<tr><td class="MenuItem"><button type="button" class="group-button" data-group="{{.ID}}" aria-controls="{{.ID}}" aria-expanded="{{if .Open}}true{{else}}false{{end}}"><img src="/NetImages/dl.gif" width="12" height="12" alt="">&nbsp;<b>{{.Label}}</b></button></td></tr>
<tr id="{{.ID}}" class="menu-children" style="display:{{if .Open}}table-row{{else}}none{{end}}"><td><table><tbody>{{range .Items}}<tr><td class="MenuItem">&nbsp;&nbsp;{{if .Image}}<img class="menu-icon" src="{{.Image}}" width="16" height="16" alt="">{{end}}{{if and .URL (not .Pending)}}<a href="{{.URL}}" target="{{.Target}}"{{if eq .Target "_blank"}} rel="noopener"{{end}}><span{{if .Accent}} class="accent"{{end}}>{{.Label}}</span>{{if .SecondLine}}<span class="second-line">{{.SecondLine}}</span>{{end}}</a>{{else}}<span aria-disabled="true" data-pending="1"><span{{if .Accent}} class="accent"{{end}}>{{.Label}}</span>{{if .SecondLine}}<span class="second-line">{{.SecondLine}}</span>{{end}}</span>{{end}}</td></tr>{{end}}</tbody></table></td></tr>{{end}}
<tr><td class="help-row"><span aria-disabled="true" data-pending="1"><img src="/NetImages/help.gif" alt="使用帮助"></span></td></tr></tbody></table></td></tr><tr><td><img src="/NetImages/left_bg_04.gif" alt=""></td></tr></tbody></table>
<script id="native-admin-left-display-script">document.querySelectorAll("button[data-group]").forEach(function(button){button.addEventListener("click",function(){var row=document.getElementById(this.getAttribute("data-group"));var show=row.style.display!=="table-row";row.style.display=show?"table-row":"none";this.setAttribute("aria-expanded",show?"true":"false");});});document.querySelectorAll(".native-admin-left .MenuItem a").forEach(function(link){link.addEventListener("click",function(){var previous=document.querySelector(".native-admin-left .selected");if(previous){previous.classList.remove("selected");}this.closest("td").classList.add("selected");});});</script></body></html>{{end}}

{{define "count-tree"}}<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>流量统计</title><link rel="stylesheet" href="/NetCSS/style.css"><link rel="stylesheet" id="kelin-unified-style" href="{{.CSS}}"><style>html,body{height:100%;margin:0}.native-admin-stats{display:flex;height:calc(100vh - 56px)}.native-admin-stats nav{flex:0 0 180px;overflow:auto}.native-admin-stats ul{list-style:none;padding:6px}.native-admin-stats li{margin:0 0 8px}.native-admin-stats iframe{flex:1;min-width:0;border:0;width:100%;height:100%}.native-stats-mobile{display:none}@media(max-width:700px){.native-stats-mobile{display:block}.native-admin-stats nav{display:none}.native-admin-stats{height:calc(100vh - 90px)}}</style></head><body><header>系统管理 &gt;&gt; 流量统计<p>统计详情原生入口待接线，不表示数据读取已完成。</p></header>
<select class="native-stats-mobile" id="native-stats-select" aria-label="流量统计页面">{{range .Items}}<option value="{{.URL}}">{{.Label}}（待接线）</option>{{end}}</select><main class="native-admin-stats"><nav aria-label="流量统计"><ul>{{range .Items}}<li><a href="{{.URL}}" target="statistics" data-pending="1">{{.Label}}（待接线）</a></li>{{end}}</ul></nav><iframe src="/visitecount/index.html" id="iframe" name="statistics" title="流量统计内容"></iframe></main>
<script>document.getElementById("native-stats-select").addEventListener("change",function(){document.getElementById("iframe").src=this.value;});</script></body></html>{{end}}

{{define "welcome"}}<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title><link rel="stylesheet" href="` + nativeAdminOriginalShellCSS + `"><link rel="stylesheet" id="kelin-unified-style" href="{{.CSS}}"></head><body><p>&nbsp;</p><p style="color:red"><b>点击子节点,管理相应的内容！点击【<img src="/NetImages/tree/plus.gif" alt="展开">】展开，点击【<img src="/NetImages/tree/minus.gif" alt="隐藏">】隐藏。</b></p></body></html>{{end}}

`))
