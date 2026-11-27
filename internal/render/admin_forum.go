package render

import (
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

type AdminForumPage struct {
	SiteID, Token, Message, Error string
	Filter                        repository.AdminForumFilter
	List                          repository.AdminForumList
	Classes                       []repository.AdminForumClass
	CanAudit                      bool
}

func adminForumPageURL(p AdminForumPage, page int) string {
	q := url.Values{"page": {strconv.Itoa(page)}, "pagesize": {strconv.Itoa(p.List.PageSize)}, "q": {p.Filter.Keyword}, "status": {p.Filter.Status}}
	if p.Filter.ClassID > 0 {
		q.Set("classid", strconv.FormatInt(p.Filter.ClassID, 10))
	}
	return "/admin/forum.html?" + q.Encode()
}

func adminForumStoredText(value string) string {
	// Decode one stored ToHtm layer, then escape for this text-only context.
	return html.EscapeString(html.UnescapeString(value))
}

func AdminForum(p AdminForumPage) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>论坛管理</title><link rel="stylesheet" href="/NetCSS/style.css">` + nativeAdminStyles + `</head><body><main class="admin-forum"><h1>论坛管理</h1><p>网站 ID：` + e(p.SiteID) + `</p><nav><a href="/admin/index.html">管理首页</a> | <a href="/bbs/systemindex.html" data-pending="1">论坛资源管理（待接线）</a></nav>`)
	if p.Message != "" {
		b.WriteString(`<p role="status">` + e(p.Message) + `</p>`)
	}
	if p.Error != "" {
		b.WriteString(`<p role="alert">` + e(p.Error) + `</p>`)
	}
	b.WriteString(`<form method="get" action="/admin/forum.html"><label>标题 <input name="q" value="` + e(p.Filter.Keyword) + `" maxlength="200"></label> <label>栏目 <select name="classid"><option value="0">所有有权管理的论坛</option>`)
	for _, c := range p.Classes {
		selected := ""
		if c.ID == p.Filter.ClassID {
			selected = ` selected`
		}
		b.WriteString(`<option value="` + strconv.FormatInt(c.ID, 10) + `"` + selected + `>` + adminForumStoredText(c.Name) + `</option>`)
	}
	b.WriteString(`</select></label> <label>状态 <select name="status">`)
	for _, s := range [][2]string{{"active", "未删除"}, {"published", "已通过"}, {"pending", "待审核"}, {"locked", "已锁定"}, {"top", "置顶"}, {"good", "精华"}, {"deleted", "已删除"}} {
		selected := ""
		if p.Filter.Status == s[0] || p.Filter.Status == "" && s[0] == "active" {
			selected = ` selected`
		}
		b.WriteString(`<option value="` + s[0] + `"` + selected + `>` + s[1] + `</option>`)
	}
	b.WriteString(`</select></label> <label>每页 <input type="number" name="pagesize" min="1" max="100" value="` + strconv.Itoa(p.List.PageSize) + `"></label> <button type="submit">搜索</button></form>`)
	b.WriteString(`<p>共 ` + strconv.FormatInt(p.List.Total, 10) + ` 条，第 ` + strconv.Itoa(p.List.Page) + ` / ` + strconv.Itoa(p.List.Pages) + ` 页。</p><table class="tableBorder"><thead><tr><th>ID / 标题</th><th>栏目 / 作者</th><th>回复 / 点击</th><th>状态 / 时间</th><th>管理操作</th></tr></thead><tbody>`)
	for _, post := range p.List.Posts {
		id := strconv.FormatInt(post.ID, 10)
		view := fmt.Sprintf("/bbs/book_view.html?siteid=%s&classid=%d&id=%d", p.SiteID, post.ClassID, post.ID)
		b.WriteString(`<tr><td>` + id + ` <a href="` + e(view) + `">` + adminForumStoredText(post.Title) + `</a></td><td>` + adminForumStoredText(post.ClassName) + `<br>` + adminForumStoredText(post.Author) + ` (ID ` + e(post.AuthorID) + `)</td><td>` + strconv.FormatInt(post.Replies, 10) + ` / ` + strconv.FormatInt(post.Clicks, 10) + `</td><td>`)
		status := "已通过"
		if post.Check == 1 {
			status = "待审核"
		}
		if post.Check == 2 {
			status = "已删除"
		}
		if post.Lock == 1 {
			status += " / 锁定"
		}
		if post.Top != 0 {
			status += " / 置顶"
		}
		if post.Good != 0 {
			status += " / 精华"
		}
		b.WriteString(e(status) + `<br>` + e(post.Date))
		if post.WhyLock != "" {
			// Only raw original history separators are structural; an encoded
			// user-supplied <br/> remains visible text after the single decode.
			history := strings.ReplaceAll(post.WhyLock, "<br/>", "\n")
			b.WriteString(`<details><summary>锁帖记录</summary><pre>` + adminForumStoredText(history) + `</pre></details>`)
		}
		b.WriteString(`</td><td>`)
		b.WriteString(`<a href="/bbs/adduser.html?bookid=` + id + `">编辑帖子</a> `)
		if post.Check != 2 {
			b.WriteString(`<form method="post" action="` + e(adminForumPageURL(p, p.List.Page)) + `" accept-charset="utf-8"><input type="hidden" name="csrf" value="` + e(p.Token) + `"><input type="hidden" name="id" value="` + id + `">`)
			button := func(action, label string) {
				b.WriteString(`<button type="submit" name="action" value="` + action + `">` + label + `</button> `)
			}
			if post.Top == 0 {
				button("top", "置顶")
			} else {
				button("untop", "取消置顶")
			}
			if post.Good == 0 {
				button("good", "精华")
			} else {
				button("ungood", "取消精华")
			}
			if p.CanAudit {
				if post.Check == 1 {
					button("approve", "通过审核")
				} else {
					button("pending", "设为待审核")
				}
			}
			b.WriteString(`<label>理由 <input name="reason" maxlength="1000" aria-label="操作理由"></label> `)
			if post.Lock == 1 {
				button("unlock", "解锁")
			} else {
				button("lock", "锁帖")
			}
			if post.Check == 0 && post.Lock == 0 {
				b.WriteString(`<label>删帖扣分 <select name="sub"><option value="0">不扣分</option><option value="1">原发帖奖励</option><option value="2">双倍奖励</option></select></label> `)
				button("softdelete", "移入删除状态")
			}
			b.WriteString(`</form>`)
		} else {
			b.WriteString(`原删帖状态；此页不提供恢复或彻底删除。`)
		}
		b.WriteString(`</td></tr>`)
	}
	if len(p.List.Posts) == 0 {
		b.WriteString(`<tr><td colspan="5">没有符合条件的帖子。</td></tr>`)
	}
	b.WriteString(`</tbody></table><nav aria-label="分页">`)
	if p.List.Page > 1 {
		b.WriteString(`<a href="` + e(adminForumPageURL(p, p.List.Page-1)) + `">上一页</a> `)
	}
	if p.List.Page < p.List.Pages {
		b.WriteString(`<a href="` + e(adminForumPageURL(p, p.List.Page+1)) + `">下一页</a>`)
	}
	b.WriteString(`</nav><p>“移入删除状态”按原单帖删帖规则扣分、通知作者、记日志；不会清理回复或附件。锁定、待审核帖需先解锁、审核。彻底删除、移动、推送和批量操作尚未接入此页。</p></main></body></html>`)
	return b.String()
}
