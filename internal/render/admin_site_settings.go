package render

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

type AdminSiteSettingsField struct {
	Name, Label, Value, Hint string
	Multiline                bool
	Password                 bool
}

type AdminSiteSettingsPage struct {
	AvailableOnly                                bool
	Title, Action, Token, SiteID, Message, Error string
	Revision                                     string
	Fields                                       []AdminSiteSettingsField
	ReadOnly                                     bool
}

func AdminSiteSettings(p AdminSiteSettingsPage) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>` + e(p.Title) + `</title><link rel="stylesheet" href="/NetCSS/style.css">` + nativeAdminStyles + `</head><body><main class="admin-site-settings">`)
	b.WriteString(`<h1>` + e(p.Title) + `</h1><p>网站 ID：` + e(p.SiteID) + `</p><nav>`)
	if p.AvailableOnly {
		b.WriteString(`<span data-pending="1" aria-disabled="true">基本信息（待接线）</span> | <a href="/admin/sitedefaults.html">默认参数</a> | <a href="/admin/index.html" target="_top">返回网站设置</a>`)
	} else {
		b.WriteString(`<a href="/admin/siteinfo.html">基本信息</a> | <a href="/admin/sitedefaults.html">默认参数</a> | <a href="/admin/sitebasetree.html">返回网站设置</a>`)
	}
	b.WriteString(`</nav>`)
	if p.Message != "" {
		b.WriteString(`<p role="status">` + e(p.Message) + `</p>`)
	}
	if p.Error != "" {
		b.WriteString(`<p role="alert">` + e(p.Error) + `</p>`)
	}
	b.WriteString(`<form method="post" accept-charset="utf-8" action="` + e(p.Action) + `"><input type="hidden" name="csrf" value="` + e(p.Token) + `"><input type="hidden" name="action" value="gomod">`)
	if p.Revision != "" {
		b.WriteString(`<input type="hidden" name="revision" value="` + e(p.Revision) + `">`)
	}
	b.WriteString(`<fieldset`)
	if p.ReadOnly {
		b.WriteString(` disabled aria-label="只读设置"`)
	}
	b.WriteString(` style="border:0;margin:0;padding:0;min-width:0"><table class="tableBorder"><tbody>`)
	for _, f := range p.Fields {
		id := "setting-" + f.Name
		// Original form attributes decode stored ToHtm entities in the browser.
		// Decode once, then escape safely so a reread/save does not double them.
		value := e(html.UnescapeString(f.Value))
		b.WriteString(`<tr><th scope="row"><label for="` + e(id) + `">` + e(f.Label) + `</label></th><td>`)
		switch {
		case f.Multiline:
			b.WriteString(`<textarea id="` + e(id) + `" name="` + e(f.Name) + `" rows="3" cols="64">` + value + `</textarea>`)
		default:
			kind := "text"
			if f.Password {
				kind = "password"
			}
			b.WriteString(`<input type="` + kind + `" id="` + e(id) + `" name="` + e(f.Name) + `" value="` + value + `" size="48"`)
			if f.Password {
				b.WriteString(` autocomplete="new-password"`)
			}
			b.WriteString(`>`)
		}
		if f.Hint != "" {
			b.WriteString(`<small>` + e(f.Hint) + `</small>`)
		}
		b.WriteString(`</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	if !p.ReadOnly {
		b.WriteString(`<p><button type="submit">保存</button></p>`)
	}
	b.WriteString(`</fieldset><p><a href="` + e(p.Action) + `">重新读取</a></p></form></main></body></html>`)
	return b.String()
}

func AdminSiteDefaultFields(params [33]string) []AdminSiteSettingsField {
	labels := [33]string{
		"访问进入版本", "默认语言", "默认屏宽（像素）", "会员转虚拟币功能", "上传图片加水印", "一元人民币对应虚拟币", "底部皮肤语言导航", "仅手机访问", "缩放图宽", "缩放图高", "网站全局顶部", "网站全局底部", "图片水印地址", "网址水印大小", "新会员发帖等待分钟", "新会员回帖等待分钟", "水印字体颜色", "链接地址模式", "允许版主发签到帖", "论坛公告权限", "电脑版首页跳转地址", "平板首页跳转地址", "最大虚拟币值", "下载文件加入域名", "下载文件名编码", "论坛更多属性权限", "普通会员删除主题/回帖", "会员等级计算方式", "主题推送下载权限", "默认个性签名", "网站内容审核", "首次操作密码验证", "短信发送校验码",
	}
	hints := map[int]string{
		0: "0 自动识别；1 WAP1.0；2 WAP2.0；3 电脑版", 1: "0 简体中文；1 繁体中文；2 English", 2: "0 自动", 3: "0 禁用会员；2 禁用会员和站长；3 启用所有", 4: "0 禁用；1 启用", 5: "0 关闭转换；最大 10000", 6: "0 不显示；1 所有；2 皮肤；3 语言；4 数字皮肤", 7: "0 关闭；1 UA；2 IP；3 UA+IP", 8: "自动限制到 50–500", 9: "0 默认；最大 500", 13: "字体大小", 16: "颜色值，不含 #", 17: "0 绝对地址；1 相对地址", 18: "0 关闭；1 开启", 19: "0 开启；1 关闭", 22: "非数字恢复为 1000", 23: "0 关闭；1 开启", 24: "0 自动；1 关闭；2 开启", 25: "0 开启；1 关闭", 26: "0 开启；1 关闭", 27: "0 经验升级；1 虚拟币升级", 28: "0 开启；1 关闭", 29: "最多 50 个 UTF-16 单位", 30: "0 不需要；1 需要（全局强制审核时不可关闭）", 31: "0 关闭；1 开启",
	}
	fields := make([]AdminSiteSettingsField, len(params))
	for i, value := range params {
		fields[i] = AdminSiteSettingsField{Name: "par" + strconv.Itoa(i), Label: fmt.Sprintf("[%d] %s", i, labels[i]), Value: value, Hint: hints[i], Multiline: i == 10 || i == 11 || i == 29}
	}
	return fields
}
