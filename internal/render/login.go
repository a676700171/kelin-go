// Package render preserves legacy response text without template auto-escaping.
package render

import (
	"strings"

	"kelin-go/internal/legacy"
)

// LoginPage contains already-prepared page fields, not raw HTTP parameters.
// INFO is an internal result; a request must never be allowed to set it.
type LoginPage struct {
	Ver        string `json:"ver"`
	Lang       string `json:"lang"`
	Info       string `json:"info"`
	PD         bool   `json:"pd"`
	HTTPStart  string `json:"http_start"`
	SiteID     string `json:"siteid"`
	ClassID    string `json:"classid"`
	SID        string `json:"sid"`
	BackURL    string `json:"backurl"`
	LoginName  string `json:"logname"`
	Password   string `json:"logpass"`
	LoginLimit string `json:"login_limit"`
}

func getLang(title, lang string) string {
	parts := strings.Split(title, "|")
	n, err := legacy.ParseInt64(lang)
	if err == nil && n >= 0 && n <= 2147483647 && n < int64(len(parts)) {
		return parts[n]
	}
	if len(parts) > 2 {
		return parts[2]
	}
	return parts[0]
}

// BlankSiteLogin reproduces WapLogin.aspx with empty site CSS/top/footer,
// no custom ShowWEB_view template and GetVS disabled (showlink=0, guest).
// This is a deliberately bounded rendering profile, not a full PageWap port.
func BlankSiteLogin(p LoginPage) string {
	var b strings.Builder
	b.WriteString(blankSiteTop(p))
	wml := p.Ver == "1"
	if wml {
		b.WriteString("<p>")
	} else {
		b.WriteString(`<div class="title">` + getLang("登录网站|登录网站|Login", p.Lang) + "</div>")
	}
	if message := p.message(); message != "" {
		if !wml {
			b.WriteString(`<div class="tip">`)
		}
		b.WriteString("<b>" + message + "</b>")
		if wml {
			b.WriteString("<br/>")
		} else {
			b.WriteString("</div>")
		}
	}
	if p.Info == "OK" {
		if !wml {
			b.WriteString(`<div class="content">`)
		}
		b.WriteString(`<a href="` + p.HTTPStart + p.BackURL + "&amp;sid=" + p.SID + `">等不及了，马上进入`)
		if wml {
			b.WriteString("</a><br/>")
		} else {
			b.WriteString("!</a></div>")
		}
	} else {
		p.form(&b, wml)
		p.links(&b, wml)
	}
	if wml {
		b.WriteString("</p>\n</card>\n</wml>")
	} else {
		// The extra closing div on the OK branch is present in the original.
		b.WriteString("</div>\n</body>\n</html>")
	}
	return b.String()
}

func (p LoginPage) message() string {
	var s string
	switch p.Info {
	case "OK":
		s = "登录成功！|登录成功！！|Login Sucess!"
	case "IDNULL":
		s = "*用户ID/用户名/手机号码不能为空！|*用户ID/用户名/手机号码不能为空！|username not null!"
	case "PASSNULL":
		s = "*密码不能为空！|*密码不能为空！|password not null!"
	case "NOTEXIST":
		s = "*用户ID/用户名/手机号码不存！|*用户ID/用户名/手机号码不存！|username not exist "
	case "PASSERR":
		s = "*密码错误！|*密码错误！|Password error!"
	case "USERLOCK":
		s = "*用户被锁定！|*用户被锁定！|user locked!"
	case "MAXLOGIN":
		s = "*登录失败次数超过" + p.LoginLimit + "次了，请明天再来!"
	}
	return getLang(s, p.Lang)
}

func (p LoginPage) form(b *strings.Builder, wml bool) {
	if !wml {
		b.WriteString(`<form name="f" action="` + p.HTTPStart + `waplogin.aspx" method="post">`)
	}
	for _, field := range []struct{ label, kind, name, value string }{
		{"用户ID/用户名/手机号码|用户ID/用户名/手机号码|userid/username/mobile", "text", "logname", p.LoginName},
		{"密码|密码|password", "password", "logpass", p.Password},
	} {
		if !wml {
			b.WriteString(`<div class="line1">`)
		}
		b.WriteString(getLang(field.label, p.Lang) + "*:<br/>")
		if !wml {
			b.WriteString(`</div><div class="line2">`)
		}
		b.WriteString(`<input type="` + field.kind + `" name="` + field.name + `" value="` + field.value + `"/><br/>`)
		if !wml {
			b.WriteString("</div>")
		}
	}
	if wml {
		b.WriteString(`<select name="savesid" value="0">`)
	} else {
		b.WriteString(`<div class="line1"><select name="savesid">`)
	}
	const automatic = `<option value="0">[1]下次自动登录(移动网络)</option>`
	const session = `<option value="1">[2]安全登录(WLan;网线上网)</option>`
	if p.Ver == "3" || p.Ver == "4" {
		b.WriteString(session + automatic)
	} else {
		b.WriteString(automatic + session)
	}
	b.WriteString("</select><br/>")
	if wml {
		b.WriteString(`<anchor><go href="` + p.HTTPStart + `waplogin.aspx" method="post" accept-charset="utf-8">`)
		b.WriteString(`<postfield name="action" value="login"/>`)
		b.WriteString(`<postfield name="logname" value="$(logname)"/>`)
		b.WriteString(`<postfield name="logpass" value="$(logpass)"/>`)
		b.WriteString(`<postfield name="savesid" value="$(savesid)"/>`)
	} else {
		b.WriteString(`</div><div class="line2"><input type="hidden" name="action" value="login"/>`)
	}
	for _, field := range [][2]string{{"classid", p.ClassID}, {"siteid", p.SiteID}, {"sid", p.SID}, {"backurl", p.BackURL}} {
		if wml {
			b.WriteString(`<postfield name="`)
		} else {
			b.WriteString(`<input type="hidden" name="`)
		}
		b.WriteString(field[0] + `" value="` + field[1] + `"/>`)
	}
	if wml {
		b.WriteString("</go>" + getLang("登 录|登 录|Login", p.Lang) + "</anchor><br/>")
	} else {
		b.WriteString(`<input type="submit" name="g" value="` + getLang("登 录|登 录|Login", p.Lang) + `"/><br/></div></form>`)
	}
}

func (p LoginPage) links(b *strings.Builder, wml bool) {
	if !wml {
		b.WriteString(`<div class="mylink">`)
	}
	b.WriteString(`<a href="` + p.HTTPStart + "wapreg.aspx?siteid=" + p.SiteID + "&amp;classid=" + p.ClassID + "&amp;sid=" + p.SID + `">免费注册会员</a><br/>`)
	b.WriteString(`<a href="` + p.HTTPStart + "wapgetpw.aspx?siteid=" + p.SiteID + "&amp;sid=" + p.SID + `">取回忘记密码</a><br/>`)
	if !p.PD {
		b.WriteString(`<a href="` + p.HTTPStart + "WapRegSite.aspx?siteid=" + p.SiteID + "&amp;sid=" + p.SID + `">申请自助建站</a><br/>`)
	}
	b.WriteString(`<a href="` + p.HTTPStart + "wapindex.aspx?siteid=" + p.SiteID + "&amp;sid=" + p.SID + `">返回上级页面</a><br/>`)
	b.WriteString(`说明:如果第一次登录本网站，请选择"免费注册会员"，登录方式[1]后你的信息放在URL地址中的sid=xxxxx，登录后请加入书签，下次从书签中访问可自动登录。不要将带有sid的地址告诉他人！电脑版登录请选择安全登录,sid不会显示！`)
}

func blankSiteTop(p LoginPage) string {
	var b strings.Builder
	title := getLang("登录网站|登錄網站|LogIn", p.Lang)
	redirect := p.BackURL
	// Original showTop only recognizes the literal http:// prefix, not https://.
	if !strings.HasPrefix(redirect, "http://") {
		redirect = p.HTTPStart + p.BackURL + "&amp;sid=" + p.SID
	}
	if p.Ver == "1" {
		b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?><!DOCTYPE wml PUBLIC \"-//WAPFORUM//DTD WML 1.1//EN\" \"http://www.wapforum.org/DTD/wml_1.1.xml\">\n<wml>\n<head>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n")
		b.WriteString(`</head><card id="main"`)
		if p.Info == "OK" {
			b.WriteString(` ontimer="` + redirect + `"`)
		}
		b.WriteString(` title="` + title + `">`)
		if p.Info == "OK" {
			b.WriteString(`<timer value="20" />`)
		}
		b.WriteString("\n")
		return b.String()
	}
	if p.Ver == "2" {
		b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?><!DOCTYPE html PUBLIC \"-//WAPFORUM//DTD XHTML Mobile 1.0//EN\" \"http://www.wapforum.org/DTD/xhtml-mobile10.dtd\">\n<html xmlns=\"http://www.w3.org/1999/xhtml\">\n<head>\n<meta http-equiv=\"Content-Type\" content=\"application/xhtml+xml; charset=utf-8\"/>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n")
	} else {
		b.WriteString("<html>\n<head>\n<meta http-equiv=\"Content-Type\" content=\"text/html;charset:utf-8\" />\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n<meta http-equiv=\"Pragma\" content=\"no-cache\"/>\n<meta http-equiv=\"Expires\" content=\"0\"/>\n")
	}
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width; initial-scale=1.0; minimum-scale=1.0; maximum-scale=2.0\">\n")
	if p.Info == "OK" {
		b.WriteString(`<meta http-equiv="refresh" content="2;url=` + redirect + "\" />\n")
	}
	b.WriteString("\n<title>" + title + "</title>\n")
	if p.Ver == "2" {
		b.WriteString("</head>\n<body>\n")
	} else {
		b.WriteString("</head><body>\n")
	}
	return b.String()
}
