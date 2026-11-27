package render

import (
	"html"
	"strings"
)

type AdminWebSettingsPage struct {
	Token, Title, SiteImage, SiteBanner, Email, Tel, Copyright, SiteID string
	Message, Error                                                     string
	// Only persisted BasePage.ToHtm fields are decoded; rejected POST is raw.
	Stored bool
}

func AdminWebSettings(p AdminWebSettingsPage) string {
	e := html.EscapeString
	stored := func(v string) string {
		if p.Stored {
			v = html.UnescapeString(v)
		}
		return e(v)
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>WEB 界面设置</title><link rel="stylesheet" href="/NetCSS/style.css">` + nativeAdminStyles + `</head><body><main><h1>WEB 界面设置</h1><p>编辑固定 DomainName ID 1，只有超级管理员可保存。</p>`)
	if p.Message != "" {
		b.WriteString(`<p role="status">` + e(p.Message) + `</p>`)
	}
	if p.Error != "" {
		b.WriteString(`<p role="alert">` + e(p.Error) + `</p>`)
	}
	b.WriteString(`<form method="post" action="/admin/modifyadminsite.html" accept-charset="utf-8"><input type="hidden" name="csrf" value="` + e(p.Token) + `"><input type="hidden" name="action" value="gomod"><table class="tableBorder"><tbody>`)
	text := func(name, label, value string) {
		b.WriteString(`<tr><th scope="row"><label for="` + name + `">` + e(label) + `</label></th><td><input id="` + name + `" name="` + name + `" value="` + value + `" size="60"></td></tr>`)
	}
	text("tb_title", "系统网站标题", e(p.Title))
	for _, image := range []struct{ id, label, path string }{
		{"imgPhoto", "网站 LOGO（原建议 175×85）", p.SiteImage},
		{"imgPhoto2", "网站横幅（原建议 500×80）", p.SiteBanner},
	} {
		b.WriteString(`<tr><th scope="row">` + e(image.label) + `</th><td><p>` + e(image.path) + `</p>`)
		if src := adminWebSettingsImageURL(image.path); src != "" {
			b.WriteString(`<img id="` + image.id + `" src="` + e(src) + `" alt="` + e(image.label) + `">`)
		}
		b.WriteString(`<p>当前图片路径只读；本页未接入受控上传，不支持上传、替换或删除图片。保存文字设置不改变图片。</p></td></tr>`)
	}
	text("tb_email", "系统邮箱", stored(p.Email))
	text("tb_tel", "联系电话", stored(p.Tel))
	b.WriteString(`<tr><th scope="row"><label for="tb_copyrigth">网站底部信息</label></th><td><textarea id="tb_copyrigth" name="tb_copyrigth" rows="6" cols="60">` + stored(p.Copyright) + `</textarea></td></tr>`)
	text("tb_siteid", "WEB 首页手机模拟器显示网站 ID", e(p.SiteID))
	b.WriteString(`</tbody></table><p>原站点 ID 规则：精确字符串 0、无效或溢出值回退为 1000；其他合法 Int64 保持原值。</p><p><button type="submit" name="bt_ok" value="save">保存文字设置</button> <a href="/admin/modifyadminsite.html">重新读取</a></p></form></main></body></html>`)
	return b.String()
}

// Only same-origin upload paths are previewed; arbitrary stored URLs remain text.
func adminWebSettingsImageURL(value string) string {
	if !strings.HasPrefix(value, "/UploadFiles/") || strings.ContainsAny(value, "\\?#\r\n\x00") {
		return ""
	}
	for _, part := range strings.Split(value, "/") {
		if part == "." || part == ".." || strings.Contains(part, "%") {
			return ""
		}
	}
	return value
}
