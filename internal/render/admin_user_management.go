package render

import (
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

type AdminUserManagePage struct {
	Token                 string
	Users                 []repository.AdminManagedUser
	Identities            []repository.AdminUserIdentity
	Fields                map[string]string
	Total, Page, PageSize int
	Message               string
	ReadFailed            bool
}

type AdminUserModifyPage struct {
	Token        string
	User         repository.AdminManagedUser
	Card, Fields map[string]string
	Identities   []repository.AdminUserIdentity
	Message      string
}

func adminUserPageStart(title string) string {
	return `<!doctype html><html data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + html.EscapeString(title) + `</title><link href="/NetCSS/style.css" rel="stylesheet" type="text/css">` + nativeAdminStyles + `</head><body><h2>` + html.EscapeString(title) + `</h2>`
}

func adminUserInput(name, value string) string {
	return `<input type="text" id="` + name + `" name="` + name + `" value="` + html.EscapeString(value) + `">`
}

func adminUserStoredToHtmColumn(column string) bool {
	switch column {
	case "nickname", "shenggao", "tizhong", "xingzuo", "aihao", "zhiye", "city", "mobile", "email", "remark", "MailServerUserName":
		return true
	}
	return false
}

func cloneAdminUserQuery(value url.Values) url.Values {
	copy := url.Values{}
	for key, items := range value {
		copy[key] = append([]string{}, items...)
	}
	return copy
}

func adminUserSelect(name, value string, options [][2]string) string {
	var b strings.Builder
	b.WriteString(`<select name="` + name + `" id="` + name + `">`)
	for _, item := range options {
		selected := ""
		if item[0] == value {
			selected = ` selected`
		}
		b.WriteString(`<option value="` + html.EscapeString(item[0]) + `"` + selected + `>` + html.EscapeString(item[1]) + `</option>`)
	}
	b.WriteString(`</select>`)
	return b.String()
}

func AdminUserManage(p AdminUserManagePage) string {
	if p.PageSize < 1 {
		p.PageSize = 15
	}
	if p.Page < 1 {
		p.Page = 1
	}
	var b strings.Builder
	b.WriteString(adminUserPageStart("用户资料管理"))
	if p.Message != "" {
		b.WriteString(`<p role="status">` + html.EscapeString(p.Message) + `</p>`)
	}
	b.WriteString(`<p><a href="/Admin/admin_wapregsite.html">新增会员</a></p>`)
	b.WriteString(`<form method="get" action="/Admin/UserManage.html"><fieldset><legend>查询用户</legend>`)
	b.WriteString(adminUserSelect("DropDownList2", p.Fields["DropDownList2"], [][2]string{{"", "所有管理权限"}, {"00", "超级管理员"}, {"00_01", "所有站长"}, {"01", "本站站长"}, {"03", "本站总编辑"}, {"04", "本站总版主"}, {"classadmin", "本站栏目管理员/版主"}, {"02", "本站用户"}}))
	b.WriteString(adminUserSelect("DropDownList1", p.Fields["DropDownList1"], [][2]string{{"", "所有状态"}, {"0", "正常"}, {"1", "锁定 / 待审核"}}))
	identities := [][2]string{{"", "所有身份级别"}}
	for _, v := range p.Identities {
		identities = append(identities, [2]string{strconv.FormatInt(v.ID, 10), fmt.Sprintf("%d_%s", v.ID, v.Name)})
	}
	identities = append(identities, [2]string{"0", "0_普通会员"})
	b.WriteString(adminUserSelect("DropDownList3", p.Fields["DropDownList3"], identities))
	for _, entry := range [][2]string{{"TextBox1", "用户ID"}, {"TextBox2", "用户名"}, {"TextBox3", "昵称"}, {"TextBox8", "QQ"}, {"TextBox5", "邮箱"}, {"TextBox7", "手机号码"}, {"TextBox4", "已过期天数"}, {"TextBox6", "离到期天数"}} {
		v := p.Fields[entry[0]]
		if entry[0] == "TextBox2" || entry[0] == "TextBox3" || entry[0] == "TextBox5" || entry[0] == "TextBox7" || entry[0] == "TextBox8" {
			v = html.UnescapeString(v)
		}
		b.WriteString(`<label>` + entry[1] + `：` + adminUserInput(entry[0], v) + `</label> `)
	}
	b.WriteString(`<button type="submit" name="bt_DoSearch" value="查询">查询</button> <a href="/Admin/UserManage.html?DropDownList1=1">审核用户</a></fieldset>`)
	b.WriteString(`<p>转到：` + adminUserInput("tb_page", strconv.Itoa(p.Page)) + ` 每页：` + adminUserInput("tb_pagecount", strconv.Itoa(p.PageSize)) + `<button type="submit" name="bt_go" value="Go">Go</button></p></form>`)
	if p.ReadFailed {
		b.WriteString(`<p role="alert">刷新用户列表失败；未确认页面全部状态，请重新查询。未展示可继续提交的用户列表。</p></body></html>`)
		return b.String()
	}
	query := url.Values{}
	for key, value := range p.Fields {
		if value != "" {
			if key == "TextBox2" || key == "TextBox3" || key == "TextBox5" || key == "TextBox7" || key == "TextBox8" {
				value = html.UnescapeString(value)
			}
			query.Set(key, value)
		}
	}
	query.Set("tb_pagecount", strconv.Itoa(p.PageSize))
	query.Set("tb_page", strconv.Itoa(p.Page))
	b.WriteString(`<form method="post" action="/Admin/UserManage.html?` + html.EscapeString(query.Encode()) + `"><input type="hidden" name="csrf" value="` + html.EscapeString(p.Token) + `"><p><button name="CommandType" value="Lock" type="submit">锁定所选用户</button> <button name="CommandType" value="UnLock" type="submit">解锁所选用户</button></p><p>按表单提交顺序逐项处理，遇到错误停止；此前已写入的变更不回滚。未找到或不在当前网站的用户不会被改为锁定成功。</p>`)
	b.WriteString(`<table width="100%" border="1" cellspacing="0"><thead><tr>`)
	b.WriteString(`<th class="column">选择</th>`)
	for _, entry := range [][2]string{{"userid", "会员ID"}, {"siteid", "网站ID"}, {"username", "用户名"}, {"nickname", "昵称"}, {"managerlvl", "管理权限"}, {"SessionTimeout", "访问级别"}, {"LockUser", "状态"}, {"RMB", "RMB"}, {"money", "虚拟币"}, {"expr", "经验"}, {"mobile", "手机"}, {"LastLoginTime", "登录时间"}, {"LoginTimes", "在线(秒)"}} {
		q := cloneAdminUserQuery(query)
		q.Set("__EVENTTARGET", "DataGrid1")
		q.Set("__EVENTARGUMENT", "Sort$"+entry[0])
		q.Set("tb_page", "1")
		b.WriteString(`<th class="column"><a href="/Admin/UserManage.html?` + html.EscapeString(q.Encode()) + `">` + entry[1] + `</a></th>`)
	}
	b.WriteString(`<th class="column">操作</th></tr></thead><tbody>`)
	for _, user := range p.Users {
		b.WriteString(`<tr>`)
		id := strconv.FormatInt(user.UserID, 10)
		b.WriteString(`<td><input type="checkbox" name="hidHangBiaoShis" value="` + id + `" aria-label="选择用户 ` + id + `"></td>`)
		for _, key := range []string{"userid", "siteid", "username", "nickname", "managerlvl", "SessionTimeout", "LockUser", "RMB", "money", "expr", "mobile", "LastLoginTime", "LoginTimes"} {
			value := user.Values[key]
			if adminUserStoredToHtmColumn(key) {
				value = html.UnescapeString(value)
			}
			if key == "managerlvl" {
				switch value {
				case "00":
					value = "超级管理员"
				case "01":
					value = "站长"
				case "02":
					value = "普通"
				case "03":
					value = "总编辑"
				case "04":
					value = "总版主"
				}
			}
			if key == "LockUser" {
				if value == "1" {
					value = "锁定 / 待审核"
				} else {
					value = "正常"
				}
			}
			b.WriteString(`<td>` + html.EscapeString(value) + `</td>`)
		}
		b.WriteString(`<td><a href="/Admin/UserModify.html?UserID=` + id + `">修改用户</a></td></tr>`)
	}
	if len(p.Users) == 0 {
		b.WriteString(`<tr><td colspan="15">没有符合条件的用户。</td></tr>`)
	}
	b.WriteString(`</tbody></table></form><p>待办：资金增减与日志、过期 VIP 降级、推荐统计尚未在本管理页实现；不提供假完成入口。</p>`)
	last := (p.Total-1)/p.PageSize + 1
	if last < 1 {
		last = 1
	}
	fmt.Fprintf(&b, `<p>共 %d 条，第 %d / %d 页。 `, p.Total, p.Page, last)
	if p.Page > 1 {
		q := cloneAdminUserQuery(query)
		q.Set("tb_page", strconv.Itoa(p.Page-1))
		b.WriteString(`<a href="/Admin/UserManage.html?` + html.EscapeString(q.Encode()) + `">上一页</a> `)
	}
	if p.Page < last {
		q := cloneAdminUserQuery(query)
		q.Set("tb_page", strconv.Itoa(p.Page+1))
		b.WriteString(`<a href="/Admin/UserManage.html?` + html.EscapeString(q.Encode()) + `">下一页</a>`)
	}
	b.WriteString(`</p></body></html>`)
	return b.String()
}

func AdminUserModify(p AdminUserModifyPage) string {
	var b strings.Builder
	b.WriteString(adminUserPageStart("修改用户资料"))
	if p.Message != "" {
		b.WriteString(`<p role="status">` + html.EscapeString(p.Message) + `</p>`)
	}
	id := strconv.FormatInt(p.User.UserID, 10)
	b.WriteString(`<form method="post" action="/Admin/UserModify.html?UserID=` + id + `">`)
	b.WriteString(`<input type="hidden" name="csrf" value="` + html.EscapeString(p.Token) + `">`)
	b.WriteString(`<table width="100%" border="1" cellspacing="0">`)
	value := func(form, col string) string {
		if v, ok := p.Fields[form]; ok {
			return v
		}
		v := p.User.Values[col]
		if adminUserStoredToHtmColumn(col) {
			v = html.UnescapeString(v)
		}
		return v
	}
	row := func(label, control string) {
		b.WriteString(`<tr><th class="column">` + label + `</th><td>` + control + `</td></tr>`)
	}
	row("会员ID", html.EscapeString(id))
	row("用户名", html.EscapeString(p.User.Values["username"]))
	row("昵称", adminUserInput("tb_nickname", value("tb_nickname", "nickname")))
	row("密码", `<input type="password" name="tb_password" id="tb_password" autocomplete="new-password"> 留空保持原密码`)
	row("确认密码", `<input type="password" name="tb_repw" id="tb_repw" autocomplete="new-password">`)
	row("管理权限", adminUserSelect("ddl_right", value("ddl_right", "managerlvl"), [][2]string{{"00", "00_超级管理员"}, {"01", "01_站长"}, {"03", "03_总编辑"}, {"04", "04_总版主"}, {"02", "02_普通"}}))
	identities := [][2]string{}
	for _, v := range p.Identities {
		identities = append(identities, [2]string{strconv.FormatInt(v.ID, 10), fmt.Sprintf("%d_%s", v.ID, v.Name)})
	}
	identities = append(identities, [2]string{"0", "0_普通会员"})
	row("身份级别", adminUserSelect("ddl_subtype", value("ddl_subtype", "SessionTimeout"), identities))
	row("有效期", html.EscapeString(p.User.Values["endTime"]))
	if p.User.UserID != p.User.SiteID {
		row("更改日期", `<input type="date" name="tb_changDate" id="tb_changDate" value="`+html.EscapeString(p.Fields["tb_changDate"])+`">（yyyy-MM-dd，留空保持有效期）`)
	} else {
		row("更改日期", `站长本人有效期不能在此修改。`)
	}
	row("RMB", html.EscapeString(p.User.Values["RMB"])+`（会员充值设置中入/扣款）`)
	row("虚拟币（只读）", html.EscapeString(p.User.Values["money"])+`（资料保存不修改余额；资金增减与日志待独立实现）`)
	for _, entry := range [][3]string{{"tb_expr", "expr", "经验"}, {"tb_mybankmoney", "myBankMoney", "银行存款"}, {"tb_moneyname", "moneyname", "奖罚勋章"}, {"tb_age", "age", "年龄"}, {"tb_shenggao", "shenggao", "身高"}, {"tb_tizhong", "tizhong", "体重"}, {"tb_xingzuo", "xingzuo", "星座"}, {"tb_city", "city", "城市"}, {"tb_remark", "remark", "备注"}, {"tb_MailServerUserName", "MailServerUserName", "邮件显示名"}, {"tb_logintimes", "LoginTimes", "在线累计(秒)"}} {
		row(entry[2], adminUserInput(entry[0], value(entry[0], entry[1])))
	}
	row("性别", adminUserSelect("ddl_sex", value("ddl_sex", "sex"), [][2]string{{"1", "男"}, {"0", "女"}}))
	row("婚否", adminUserSelect("ddl_fenfuo", value("ddl_fenfuo", "fenfuo"), [][2]string{{"已婚", "已婚"}, {"未婚", "未婚"}, {" ", " "}}))
	parts := strings.Split(html.UnescapeString(p.User.Values["aihao"]), "_")
	interest, qq := parts[0], ""
	if len(parts) > 1 {
		qq = parts[1]
	}
	if v, ok := p.Fields["tb_aihao"]; ok {
		interest = v
	}
	if v, ok := p.Fields["tb_qq"]; ok {
		qq = v
	}
	row("爱好", adminUserInput("tb_aihao", interest))
	row("QQ", adminUserInput("tb_qq", qq))
	for _, entry := range [][3]string{{"tb_ltd", "ltd", "公司/单位"}, {"tb_realname", "realname", "真实姓名"}, {"tb_zhiye", "zhiye", "职业"}, {"tb_tel", "tel", "电话"}, {"tb_mobile", "mobile", "手机"}, {"tb_email", "email", "Email"}, {"tb_website", "website", "网站"}, {"tb_address", "address", "地址"}, {"tb_postcode", "post", "邮编"}, {"tb_sale", "sale", "个人说明"}, {"tb_id", "nameID", "身份证"}, {"tb_bank", "bank", "开户银行"}, {"tb_account", "cardnum", "银行账号"}} {
		v, ok := p.Card[entry[1]]
		if !ok {
			v = p.User.Values[entry[1]]
			if adminUserStoredToHtmColumn(entry[1]) {
				v = html.UnescapeString(v)
			}
		}
		if posted, ok := p.Fields[entry[0]]; ok {
			v = posted
		}
		if entry[0] == "tb_sale" {
			row(entry[2], `<textarea name="tb_sale" id="tb_sale" rows="4" cols="60">`+html.EscapeString(v)+`</textarea>`)
		} else {
			row(entry[2], adminUserInput(entry[0], v))
		}
	}
	row("状态", adminUserSelect("ddl_LockUser", value("ddl_LockUser", "LockUser"), [][2]string{{"0", "正常"}, {"1", "锁定"}}))
	b.WriteString(`</table><p><button type="submit" name="bt_ok" value="保存">保存</button> <a href="/Admin/UserManage.html">返回用户管理</a></p></form></body></html>`)
	return b.String()
}
