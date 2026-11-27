package render

import (
	_ "embed"
	"html"
	"strings"

	"kelin-go/internal/branding"
)

//go:embed assets/admin_left.html
var adminLeftTemplate string

//go:embed assets/admin_left_native.html
var adminLeftNativeTemplate string

func AdminLeft(userID, siteID, sid string) string {
	return strings.NewReplacer("{{USER_ID}}", userID, "{{SITE_ID}}", siteID, "{{SID}}", sid).Replace(adminLeftTemplate)
}

func AdminLeftEnhanced(userID, siteID, sid string, officialDomain ...string) string {
	body := strings.NewReplacer("{{USER_ID}}", userID, "{{SITE_ID}}", siteID, "{{SID}}", sid).Replace(adminLeftNativeTemplate)
	// document.all is not callable in modern browsers. Keep the recovered
	// original template unchanged and adapt only the active desktop menu.
	for _, id := range []string{"systemadmin", "useradmin", "siteadmin", "sysadmin", "sysadmins"} {
		body = strings.ReplaceAll(body, `document.all("`+id+`")`, `document.getElementById("`+id+`")`)
	}
	body = strings.ReplaceAll(body, "== 'block'", "== 'table-row'")
	body = strings.ReplaceAll(body, "= 'block'", "= 'table-row'")
	body = strings.Replace(body, `<body background="/NetImages/bground.gif">`, `<body background="/NetImages/bground.gif"><nav aria-label="常用管理"><p><a href="/admin/sitebasetree.html" target="main">网站设置</a> | <a href="/admin/forum.html" target="main">论坛管理</a> | <a href="/admin/usermanage.html" target="main">用户管理</a></p></nav>`, 1)
	domain := ""
	if len(officialDomain) != 0 {
		domain = officialDomain[0]
	}
	body = strings.Replace(body, "Kelink.com WAP自助建站系统", html.EscapeString(branding.Domain(domain))+" 网站管理系统", 1)
	body = strings.Replace(body, "kelink,kelink.com,chinastrong", html.EscapeString(branding.Domain(domain)), 1)
	return adminCompatible(strings.Replace(body, `target="main">注册软件</a>`, `target="main">自有授权（手机版）</a><br>&nbsp;&nbsp;<img src="/NetImages/left/mnuTestMod.gif" border="0"><a href="/Admin/LicenseManage.aspx" target="main">网站授权码管理</a>`, 1))
}
