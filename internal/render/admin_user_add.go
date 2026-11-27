package render

import (
	"html"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

type AdminUserAddPage struct {
	Token                      string
	SourceSiteID, TargetSiteID int64
	Super, ImageCaptcha        bool
	WriteAttempted             bool
	SID, R, Info, Message      string
	EmailInfo                  string
	Fields                     map[string]string
	Created                    *repository.AdminManagedUser
}

func AdminUserAdd(p AdminUserAddPage) string {
	var b strings.Builder
	b.WriteString(adminUserPageStart("新增普通会员"))
	if p.Super {
		q := url.Values{"siteid": {strconv.FormatInt(p.SourceSiteID, 10)}, "sid": {p.SID}}
		b.WriteString(`<p><a href="/Admin/admin_wapregsite.html?` + html.EscapeString(q.Encode()) + `">注册站长</a> | 注册普通会员</p>`)
	}
	if p.Message != "" {
		b.WriteString(`<p role="status">` + html.EscapeString(p.Message) + `</p>`)
	}
	if p.Created != nil {
		id := strconv.FormatInt(p.Created.UserID, 10)
		b.WriteString(`<p>已从数据库确认会员ID：` + id + `，网站ID：` + strconv.FormatInt(p.Created.SiteID, 10) + `，用户名：` + html.EscapeString(p.Created.Values["username"]) + `。</p>`)
		b.WriteString(`<p><a href="/Admin/UserModify.html?UserID=` + id + `">查看 / 修改新会员</a></p>`)
	}
	if p.EmailInfo != "" {
		b.WriteString(`<p>` + html.EscapeString(p.EmailInfo) + `</p>`)
	}
	if p.WriteAttempted && p.Created == nil {
		q := url.Values{"TextBox2": {p.Fields["tousername"]}}
		b.WriteString(`<p><a href="/Admin/UserManage.html?` + html.EscapeString(q.Encode()) + `">先查询该用户名</a></p>`)
	}
	if p.Info != "OK" && p.Created == nil && !p.WriteAttempted {
		b.WriteString(`<form method="post" action="/Admin/admin_wapreg.html">`)
		for key, value := range map[string]string{"csrf": p.Token, "action": "goadd", "siteid": strconv.FormatInt(p.SourceSiteID, 10), "sid": p.SID, "codechecks": p.R, "tomobile": "13"} {
			b.WriteString(`<input type="hidden" name="` + key + `" value="` + html.EscapeString(value) + `">`)
		}
		if p.Super {
			b.WriteString(`<p>网站ID：` + adminUserInput("tositeid", strconv.FormatInt(p.TargetSiteID, 10)) + `</p>`)
		} else {
			b.WriteString(`<p>网站ID：` + strconv.FormatInt(p.SourceSiteID, 10) + `（仅本站）</p>`)
		}
		for _, entry := range [][2]string{{"tousername", "用户名"}, {"tonickname", "昵称"}, {"toemail", "Email"}} {
			b.WriteString(`<p>` + entry[1] + `：` + adminUserInput(entry[0], p.Fields[entry[0]]) + `</p>`)
		}
		b.WriteString(`<p>密码：<input type="password" name="topassword" autocomplete="new-password"></p>`)
		b.WriteString(`<p>性别：` + adminUserSelect("tosex", p.Fields["tosex"], [][2]string{{"0", "女"}, {"1", "男"}}) + `</p>`)
		b.WriteString(`<p>验证码：` + adminUserInput("codecheck", ""))
		if p.ImageCaptcha {
			b.WriteString(` <img src="/admin/captcha.gif?r=` + url.QueryEscape(p.R) + `" alt="验证码">`)
		} else if len(p.R) >= 4 {
			b.WriteString(` <strong>` + html.EscapeString(p.R[:4]) + `</strong>`)
		}
		b.WriteString(`</p><button type="submit">新增会员</button></form>`)
	}
	b.WriteString(`<p><a href="/Admin/UserManage.html">返回用户管理</a></p></body></html>`)
	return b.String()
}

func AdminUserAddSiteEntry(site int64, sid string) string {
	q := url.Values{"siteid": {strconv.FormatInt(site, 10)}, "sid": {sid}}
	return adminUserPageStart("注册站长 / 普通会员") + `<p>注册站长需要完整的网站初始化，尚未开放提交。</p><p><a href="/Admin/admin_wapreg.html?` + html.EscapeString(q.Encode()) + `">新增普通会员</a></p><p><a href="/Admin/UserManage.html">返回用户管理</a></p></body></html>`
}
