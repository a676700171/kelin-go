package render

import (
	"html"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

// Promotion target: internal/render/admin_forum_edit.go.
type AdminForumEditPage struct {
	SiteID, BookID, Token, Message, Error string
	Classes                               []repository.AdminForumClass
	Model                                 *auth.WAPBBSModel
	RawForm                               map[string]string
}

func AdminForumEdit(p AdminForumEditPage) string {
	e := html.EscapeString
	var b strings.Builder
	q := url.Values{"bookid": {p.BookID}}
	action := "/bbs/adduser.html?" + q.Encode()
	b.WriteString(`<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>编辑论坛帖子</title><link rel="stylesheet" href="/NetCSS/style.css">` + nativeAdminStyles + `</head><body><main class="admin-forum-edit"><h1>编辑论坛帖子</h1><p>网站 ID：` + e(p.SiteID) + `，帖子 ID：` + e(p.BookID) + `</p><nav><a href="/admin/index.html">管理首页</a> | <a href="/admin/forum.html">返回论坛管理</a></nav>`)
	if p.Message != "" {
		b.WriteString(`<p role="status">` + e(p.Message) + `</p>`)
	}
	if p.Error != "" {
		b.WriteString(`<p role="alert">` + e(p.Error) + `</p>`)
	}
	if p.Model == nil {
		b.WriteString(`</main></body></html>`)
		return b.String()
	}
	values := map[string]string{
		"tb_title":     html.UnescapeString(p.Model.BookTitle.String()),
		"tb_author":    html.UnescapeString(p.Model.BookAuthor.String()),
		"tb_source":    strconv.FormatInt(p.Model.ReShow, 10),
		"tb_sendmoney": strconv.FormatInt(p.Model.SendMoney, 10),
		"ddl_type":     strconv.FormatInt(p.Model.BookClassID, 10),
		"ddl_subtype":  strconv.FormatInt(p.Model.SmallType, 10),
		"FreeTextBox1": html.UnescapeString(p.Model.BookContent.Replace("[br]", "\r\n").String()),
	}
	if p.RawForm != nil {
		for name, value := range p.RawForm {
			values[name] = value
		}
	}
	b.WriteString(`<form method="post" accept-charset="utf-8" action="` + e(action) + `"><input type="hidden" name="csrf" value="` + e(p.Token) + `"><input type="hidden" name="action" value="save"><table class="tableBorder"><tbody>`)
	for _, field := range [][2]string{{"tb_title", "标题"}, {"tb_author", "作者显示名称（留空取当前管理员昵称）"}, {"tb_source", "回复显示参数 reShow"}, {"tb_sendmoney", "悬赏参数 sendMoney"}} {
		b.WriteString(`<tr><th><label for="` + field[0] + `">` + field[1] + `</label></th><td><input id="` + field[0] + `" name="` + field[0] + `" value="` + e(values[field[0]]) + `" size="60"></td></tr>`)
	}
	b.WriteString(`<tr><th><label for="ddl_type">论坛栏目</label></th><td><select id="ddl_type" name="ddl_type">`)
	for _, c := range p.Classes {
		value := strconv.FormatInt(c.ID, 10)
		selected := ""
		if values["ddl_type"] == value {
			selected = ` selected`
		}
		b.WriteString(`<option value="` + value + `"` + selected + `>` + adminForumStoredText(c.Name) + `</option>`)
	}
	b.WriteString(`</select></td></tr><tr><th><label for="ddl_subtype">小分类 ID</label></th><td><input id="ddl_subtype" name="ddl_subtype" value="` + e(values["ddl_subtype"]) + `"><small>留空保留原值；不新增小分类业务。</small></td></tr><tr><th><label for="FreeTextBox1">正文</label></th><td><textarea id="FreeTextBox1" name="FreeTextBox1" rows="18" cols="90">` + e(values["FreeTextBox1"]) + `</textarea></td></tr></tbody></table><input type="hidden" name="ddl_systype" value=""><p><button type="submit">保存并重新读取</button> <a href="` + e(action) + `">放弃修改并重新读取</a></p><p>按原桌面编辑路径保存，并更新发帖时间和最后回复时间；不触发移动端发帖/置顶奖励。本批只编辑已有帖子，加入资源库及新建帖子尚未接入。</p></form></main></body></html>`)
	return b.String()
}
