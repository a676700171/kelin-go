package render

import (
	"html"
	"strings"

	"kelin-go/internal/branding"
)

type AdminTopPage struct {
	Logo, LoginUserName, SiteVIP, IDName, IsCheck string
	LoginUserID, LinkURL, MessageTitle            string
	SiteID, SID                                   string
	OfficialDomain                                string
}

func AdminTop(p AdminTopPage) string {
	template := strings.ReplaceAll(adminTopTemplate, "\n", "\r\n")
	return strings.NewReplacer(
		"{{LOGO}}", p.Logo,
		"{{LOGIN_USER_NAME}}", p.LoginUserName,
		"{{SITE_VIP}}", p.SiteVIP,
		"{{ID_NAME}}", p.IDName,
		"{{IS_CHECK}}", p.IsCheck,
		"{{LOGIN_USER_ID}}", p.LoginUserID,
		"{{LINK_URL}}", p.LinkURL,
		"{{MESSAGE_TITLE}}", p.MessageTitle,
		"{{SITE_ID}}", p.SiteID,
		"{{SID}}", p.SID,
	).Replace(template)
}

func AdminTopEnhanced(p AdminTopPage) string {
	body := AdminTop(p)
	domain := html.EscapeString(branding.Domain(p.OfficialDomain))
	url := html.EscapeString(branding.URL(p.OfficialDomain))
	body = strings.Replace(body, `<a href="javascript:openView();">`, `<a href="/Admin/LicenseManage.aspx" target="main">`, 1)
	// The longer self-license status must fit in the fixed-height desktop header.
	body = strings.Replace(body, `<td height="30" width="50%" align="left">`, `<td height="30" width="85%" align="left">`, 1)
	body = strings.Replace(body, `<td height="30" width="50%" align="left">`, `<td height="30" width="15%" align="left">`, 1)
	body = strings.Replace(body, `<img src="/NetImages/top_02.jpg">`, `<span style="color:#164977;font-size:18px;font-weight:bold">WAPQ 网站管理系统</span>`, 1)
	body = strings.Replace(body, `<a href="updateZS.aspx" target="_blank"><img border="0" src="/NetImages/zhishi.gif" ></a>`, `<a href="`+url+`" target="_blank" rel="noopener">官方站点：`+domain+`</a>`, 1)
	if p.Logo == "" {
		body = strings.Replace(body, `<img src="" width="120" height="50">`, `<a href="`+url+`" target="_blank" rel="noopener" style="display:block;width:120px;height:50px;line-height:50px;text-align:center;color:#164977;font-size:18px;font-weight:bold">`+domain+`</a>`, 1)
	}
	return body
}

const adminTopTemplate = `

<html>
<head>
    <title>top</title>
    <meta http-equiv="Content-Type" content="text/html; charset=gb2312"/>
    <style type="text/css" id="internalStyle">
DIV {
	FONT-SIZE: 12px; COLOR: #333333
}
TD {
	FONT-SIZE: 12px; COLOR: #333333; FONT-FAMILY: "宋体"
}
A:link {
	COLOR: #3366cc; FONT-FAMILY: "宋体"; TEXT-DECORATION: none
}
A:visited {
	COLOR: #3366cc; TEXT-DECORATION: none
}
A:active {
	COLOR: #6699ff; TEXT-DECORATION: none
}
A:hover {
	COLOR: #ff4400; TEXT-DECORATION: none
}
</style>
</head>
<body bgcolor="#FFFFFF" leftmargin="0" topmargin="0" marginwidth="0" marginheight="0">
    <div style="position: absolute; top: 5; left: 15; width: 130px; height: 52px;">
        <img src="{{LOGO}}" width="120" height="50">
    </div>
    <table width="100%" border="0" cellspacing="0" cellpadding="0">
        <tr>
            <td>
                <table width="100%" border="0" cellspacing="0" cellpadding="0">
                    <tr>
                        <td width="1%" rowspan="2">
                            <img src="/NetImages/top_01.jpg" width="180" height="72"></td>
                        <td width="98%" background="/NetImages/top_03.jpg">
                            <table border="0" width="100%" cellspacing="0" cellpadding="0">
                                <tr>
                                    <td width="50%">
                                        <img src="/NetImages/top_02.jpg"></td>
                                    <td width="50%" align ="right">
                                    <p align="right">
                                       <a href="updateZS.aspx" target="_blank"><img border="0" src="/NetImages/zhishi.gif" ></a>
                                        </p>
                                    </td>
                                </tr>
                            </table>
                           
                        </td>
                        <td width="12" rowspan="2">
                            <img src="/NetImages/top_04.jpg" width="11" height="72"></td>
                    </tr>
                    <tr>
                        <td background="/NetImages/top_06.jpg">
                            <table width="96%" border="0" cellpadding="0" cellspacing="0">
                                <tr align="center">
                                    <td width="0%" height="30">
                                        <img src="/NetImages/top_06.jpg" width="6" height="33"></td>
                                    <td height="30" width="50%" align="left">
                                        <img border="0" src="/NetImages/me.gif" align="absbottom">
                                        <b>您好, {{LOGIN_USER_NAME}}(<font color=red>{{SITE_VIP}}{{ID_NAME}} <a href="javascript:openView();">{{IS_CHECK}}</a></font>) ID：{{LOGIN_USER_ID}}</b> &nbsp;&nbsp;<img border="0" src="/NetImages/logout.gif" align="absbottom">
                                        <a href="#" onclick="Logout()">注销</a>
                                        {{LINK_URL}}
                                    </td>
                                    <td height="30" width="50%" align="left">
                                        <marquee align="middle" scrolldelay="120"><a href="#" onclick="openwin()">{{MESSAGE_TITLE}}&nbsp;&nbsp;</a></marquee>
                                    </td>
                                </tr>
                            </table>
                        </td>
                    </tr>
                </table>
            </td>
        </tr>
    </table>

    <script>
function openView() {
    window.open("/admin/loginwap.aspx?siteid={{SITE_ID}}&sid={{SID}}#check", "viewSite", "height=600, width=530, toolbar= no, menubar=no, scrollbars=yes, resizable=yes, location=yes, status=yes")
}
function openwin() {
parent.main.location="../sysmessage/systemlist.aspx";
}
function Logout() {
parent.location="logout.aspx";
}
    </script>

</body>
</html>
`
