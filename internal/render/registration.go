package render

import (
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

type RegistrationPage struct {
	Ver, Lang, Info, Error                 string
	HTTPStart, SiteID, ClassID, SID, R, TJ string
	Username, Nickname, Password           string
	Mobile, Sex, Email, Code, RegCode      string
	IsClose, Remark, MinimumLength         string
	SMSOrder, SMSAllReg, SMSAllRegID       string
	SMSOrderID, RegCodeUserID, UserID      int64
	RecentNames                            []string
	LicenseVisible                         bool
	CheckIPTime, CheckCodeInfo, SiteName   string
	EmailInfo                              string
	EmailAttempted                         bool
	Touch                                  bool
}

func Registration(p RegistrationPage) string {
	var b strings.Builder
	wml := p.Ver == "1"
	registrationTop(&b, p, wml)
	if wml {
		b.WriteString("<p>")
		b.WriteString(p.Error)
		registrationStatusWML(&b, p)
		registrationContentWML(&b, p)
		if p.Remark != "" {
			b.WriteString(p.Remark + "<br/>")
		}
		registrationLinks(&b, p)
		b.WriteString("</p>")
	} else {
		registrationTouchOpen(&b, p)
		b.WriteString(`<div class="` + registrationTouchTitleClass(p) + `">` + getLang("注册普通会员|注册普通会员|Reg", p.Lang) + `</div>`)
		b.WriteString(p.Error)
		registrationStatusHTML(&b, p)
		registrationContentHTML(&b, p)
		if p.Remark != "" {
			b.WriteString(`<div class="tip">` + p.Remark + `</div>`)
		}
		registrationTouchHTMLLinks(&b, p)
		registrationTouchClose(&b, p)
		registrationTouchScript(&b, p)
	}
	registrationDown(&b, wml)
	return b.String()
}

func registrationTop(b *strings.Builder, p RegistrationPage, wml bool) {
	title := getLang("注册普通会员|注册普通会员|Reg", p.Lang)
	if wml {
		b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?><!DOCTYPE wml PUBLIC \"-//WAPFORUM//DTD WML 1.1//EN\" \"http://www.wapforum.org/DTD/wml_1.1.xml\">\n<wml>\n<head>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n</head><card id=\"main\" title=\"" + title + "\">\n")
		return
	}
	b.WriteString("<html>\n<head>\n<meta http-equiv=\"Content-Type\" content=\"text/html;charset:utf-8\" />\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n<meta http-equiv=\"Pragma\" content=\"no-cache\"/>\n<meta http-equiv=\"Expires\" content=\"0\"/>\n<meta name=\"viewport\" content=\"width=device-width; initial-scale=1.0; minimum-scale=1.0; maximum-scale=2.0\">\n\n<title>" + title + "</title>\n")
	registrationTouchAssets(b, p)
	b.WriteString("</head><body>\n")
}

func registrationDown(b *strings.Builder, wml bool) {
	if wml {
		b.WriteString("\n</card>\n</wml>")
		return
	}
	b.WriteString("\n</body>\n</html>")
}

func registrationStatusWML(b *strings.Builder, p RegistrationPage) {
	switch p.Info {
	case "OK":
		registrationSuccess(b, p)
	case "WAITING":
		b.WriteString("<b>请再过" + p.CheckIPTime + "秒后操作！</b><br/>")
	case "REGCODEERR":
		registrationCodeError(b, p)
	case "NULL":
		b.WriteString("<b>" + getLang("所有项不能为空！|所有项不能为空！|not null!", p.Lang) + "</b><br/>")
	case "CHECKERR":
		b.WriteString("<b>" + getLang("校验码错误！(如果一直这样请联系管理员启用文本数字)|校验码错误！|checkcode error!", p.Lang) + "</b><br/>")
	case "NOTENORNUM":
		b.WriteString("<b>" + getLang("用户名只能是英文或数字！|用户名只能是英文或数字！|username need en or num!", p.Lang) + "</b><br/>")
	case "MAXLEN":
		b.WriteString("<b>" + getLang("用户名长度要大于"+p.MinimumLength+"位！|用户名长度要大于"+p.MinimumLength+"位！|username to more than "+p.MinimumLength+" words!", p.Lang) + "</b><br/>")
	case "HASEXISTUSERNAME":
		b.WriteString("<b>" + getLang("用户名已存在！|用户名已存在！|username exist!", p.Lang) + "</b><br/>")
	case "HASEXISTNICKNAME":
		b.WriteString("<b>" + getLang("昵称已存在！|昵称已存在2字！|nickname exist!", p.Lang) + "</b><br/>")
	}
}

func registrationStatusHTML(b *strings.Builder, p RegistrationPage) {
	if p.Info == "" || p.Info == "CLOSE" {
		return
	}
	b.WriteString(`<div class="tip">`)
	switch p.Info {
	case "OK":
		registrationSuccess(b, p)
	case "WAITING":
		b.WriteString("<b>请再过" + p.CheckIPTime + "秒后操作！</b>")
	case "REGCODEERR":
		registrationCodeError(b, p)
	case "NULL":
		b.WriteString("<b>" + getLang("所有项不能为空！|所有项不能为空！|not null!", p.Lang) + "</b>")
	case "CHECKERR":
		b.WriteString("<b>" + getLang("校验码错误！(如果一直这样请联系管理员启用文本数字)|校验码错误！|checkcode error!", p.Lang) + "</b>")
	case "NOTENORNUM":
		b.WriteString("<b>" + getLang("用户名只能是英文或数字！|用户名只能是英文或数字！|username need en or num!", p.Lang) + "</b>")
	case "MAXLEN":
		b.WriteString("<b>" + getLang("用户名长度要大于"+p.MinimumLength+"位！|用户名长度要大于"+p.MinimumLength+"位！|username to more than "+p.MinimumLength+" words!", p.Lang) + "</b>")
	case "HASEXISTUSERNAME":
		b.WriteString("<b>" + getLang("用户名已存在！|用户名已存在！|username exist!", p.Lang) + "</b>")
	case "HASEXISTNICKNAME":
		b.WriteString("<b>" + getLang("昵称已存在！|昵称已存在2字！|nickname exist!", p.Lang) + "</b>")
	}
	b.WriteString(`</div>`)
}

func registrationSuccess(b *strings.Builder, p RegistrationPage) {
	title := "恭喜您注册会员成功！"
	content := "我的用户名：" + p.Username + "<br/>我的会员ID：" + strconv.FormatInt(p.UserID, 10) + "<br/>我的密码：" + p.Password + "<br/>请保管好以上帐号信息！<br/>" + p.SiteName + "欢迎您 " + p.HTTPStart + "<br/>"
	b.WriteString("<b>" + title + "</b><br/><b>" + content + "</b><br/>")
	if p.EmailAttempted {
		b.WriteString("系统已将以上信息发到电子邮箱" + p.Email + "：" + p.EmailInfo + "<br/>")
	}
	b.WriteString(`<a href="` + p.HTTPStart + `waplogin.aspx?siteid=` + p.SiteID + `&amp;classid=` + p.ClassID + `&amp;sid=` + p.SID + `">` + getLang("马上登录|马上登录|Please Login", p.Lang) + `</a><br/>`)
}

func registrationCodeError(b *strings.Builder, p RegistrationPage) {
	b.WriteString("<b>邀请码无效！</b><br/>")
	if p.RegCodeUserID > 0 {
		id := strconv.FormatInt(p.RegCodeUserID, 10)
		b.WriteString(`<b>已被会员：<a href="` + p.HTTPStart + `bbs/userinfo.aspx?siteid=` + p.SiteID + `&amp;touserid=` + id + `&amp;sid=` + p.SID + `">` + id + `</a>使用！</b><br/>`)
	} else if p.RegCodeUserID == -1 {
		b.WriteString("<b>此邀请码不存！</b><br/>")
	}
}

func registrationContentWML(b *strings.Builder, p RegistrationPage) {
	if p.IsClose == "2" {
		b.WriteString("<b>" + getLang("网站暂时关闭注册！|网站暂时关闭注册！|Close reg!", p.Lang) + "</b><br/>")
		return
	}
	if p.Info == "OK" {
		return
	}
	if (p.IsClose == "0" || p.IsClose == "3" || p.IsClose == "4") && p.SMSAllReg == "" {
		registrationManualWML(b, p)
	}
	if p.IsClose == "1" || p.IsClose == "3" || p.SMSAllReg != "" {
		registrationSMS(b, p)
	}
}

func registrationContentHTML(b *strings.Builder, p RegistrationPage) {
	if p.IsClose == "2" {
		b.WriteString(`<div class="tip"><b>` + getLang("网站暂时关闭注册！|网站暂时关闭注册！|Close reg!", p.Lang) + `</b></div>`)
		return
	}
	if p.Info == "OK" {
		return
	}
	if !p.Touch {
		b.WriteString(`<div class="content">`)
	}
	if (p.IsClose == "0" || p.IsClose == "3" || p.IsClose == "4") && p.SMSAllReg == "" {
		registrationManualHTML(b, p)
	}
	if p.IsClose == "1" || p.IsClose == "3" || p.SMSAllReg != "" {
		if p.Touch {
			b.WriteString(`<div class="content">`)
		}
		registrationSMS(b, p)
		if p.Touch {
			b.WriteString(`</div>`)
		}
	}
	if !p.Touch {
		b.WriteString(`</div>`)
	}
}

func registrationManualWML(b *strings.Builder, p RegistrationPage) {
	suffix := p.R
	registrationFields(b, p, suffix, true)
	b.WriteString(`<anchor><go href="` + p.HTTPStart + `wapreg.aspx" method="post" accept-charset="utf-8">`)
	fields := [][2]string{{"action", "goadd"}, {"classid", p.ClassID}, {"siteid", p.SiteID}, {"codechecks", p.R},
		{"tousername", "$(tousername" + suffix + ")"}, {"tonickname", "$(tonickname" + suffix + ")"},
		{"topassword", "$(topassword" + suffix + ")"}, {"toemail", "$(toemail" + suffix + ")"},
		{"tosex", "$(tosex" + suffix + ")"}, {"tomobile", "13"}, {"codecheck", "$(codecheck" + suffix + ")"}}
	for _, field := range fields {
		b.WriteString(`<postfield name="` + field[0] + `" value="` + field[1] + `"/>`)
	}
	if p.IsClose == "4" {
		b.WriteString(`<postfield name="regcode" value="$(regcode` + suffix + `)"/>`)
	}
	b.WriteString(`<postfield name="sid" value="` + p.SID + `"/></go>` + getLang("提 交 注 册|提 交 注 册|reg submit", p.Lang) + `</anchor><br/>`)
}

func registrationManualHTML(b *strings.Builder, p RegistrationPage) {
	b.WriteString(`<form name="f" action="` + p.HTTPStart + `wapreg.aspx" method="post">`)
	if p.Touch {
		b.WriteString(`<div class="content">`)
	}
	registrationFields(b, p, "", false)
	for _, field := range [][2]string{{"action", "goadd"}, {"classid", p.ClassID}, {"siteid", p.SiteID}, {"codechecks", p.R}, {"tomobile", "13"}, {"sid", p.SID}} {
		b.WriteString(`<input type="hidden" name="` + field[0] + `" value="` + field[1] + `"/>`)
	}
	b.WriteString(`<input type="submit"` + registrationTouchSubmitAttrs(p) + ` name="g" value="` + getLang("提 交 注 册|提 交 注 册|reg submit", p.Lang) + `"/><br/>`)
	if p.Touch {
		b.WriteString(`</div>`)
	}
	b.WriteString(`</form>`)
}

func registrationFields(b *strings.Builder, p RegistrationPage, suffix string, wml bool) {
	for _, field := range []struct{ label, name, value string }{
		{getLang("用户名或手机号码|用户名或手机号码|username or mobile", p.Lang), "tousername", p.Username},
		{getLang("昵称|昵称|nickname", p.Lang), "tonickname", p.Nickname},
		{getLang("密码|密码|password", p.Lang), "topassword", p.Password},
		{getLang("邮箱(很重要取回密码)|邮箱(很重要取回密码)|email", p.Lang), "toemail", p.Email},
	} {
		b.WriteString(field.label + `*:<br/><input type="text"` + registrationTouchFieldAttrs(p, wml) + ` name="` + field.name + suffix + `" value="` + field.value + `"/><br/>`)
	}
	b.WriteString(getLang("性别|性别|sex ", p.Lang) + `*:<select` + registrationTouchFieldAttrs(p, wml) + ` name="tosex` + suffix + `"`)
	if wml {
		b.WriteString(` value="` + p.Sex + `"`)
	}
	b.WriteString(`><option value="0">女</option><option value="1">男</option></select><br/>`)
	if p.IsClose == "4" {
		b.WriteString(getLang("邀请码|邀请码|邀请码", p.Lang) + `*:<input type="text"` + registrationTouchFieldAttrs(p, wml) + ` name="regcode` + suffix + `" value="` + p.RegCode + `" size="8"/><br/>`)
	}
	checkInfo := p.CheckCodeInfo
	if checkInfo == "" && len(p.R) >= 4 {
		checkInfo = p.R[:4]
	}
	b.WriteString(getLang("验证码|验证码|code check", p.Lang) + `*:<input type="text"` + registrationTouchFieldAttrs(p, wml) + ` name="codecheck` + suffix + `" value="` + p.Code + `" size="4"/> ` + checkInfo + `<br/>`)
	if p.TJ != "" {
		b.WriteString("推荐人:" + p.TJ + "<br/>")
	}
	b.WriteString(`<a href="` + p.HTTPStart + `wapreg.aspx?siteid=` + p.SiteID + `&amp;classid=` + p.ClassID + `&amp;lice=view&amp;sid=` + p.SID + `">` + getLang("[√我同意本站协议]|[√我同意本站协议]|[√ ok]", p.Lang) + `</a><br/>`)
	if p.LicenseVisible {
		b.WriteString("欢迎您加入本站点参加交流和讨论，为维护网上公共秩序和社会稳定，请您自觉遵守以下条款：<br/>")
		b.WriteString("一、 不得利用本站危害国家安全、泄露国家秘密，不得侵犯国家社会集体的和公民的合法权益，不得利用本站制作、复制和传播非法信息！<br/>")
		b.WriteString("二、互相尊重，对自己的言论和行为负责。<br/>")
		b.WriteString("三、您必需同意不发表带有辱骂,淫秽,粗俗,诽谤,带有仇恨性,恐吓的,不健康的或是任何违反法律的内容！<br/>")
	}
}

func registrationSMS(b *strings.Builder, p RegistrationPage) {
	phones := []string{"13556000271", "13725199063", "13119529349"}
	if n, _ := strconv.ParseInt(p.R, 10, 64); n%2 == 0 {
		phones[0], phones[2] = phones[2], phones[0]
	}
	order, orderID := p.SMSOrder, strconv.FormatInt(p.SMSOrderID, 10)
	if p.SMSAllReg != "" {
		configured := strings.Split(p.SMSAllReg, "|")
		switch len(configured) {
		case 1:
			phones[0], phones[1], phones[2] = configured[0], configured[0], configured[0]
		case 2:
			phones[0], phones[1], phones[2] = configured[0], configured[1], configured[0]
		case 3:
			copy(phones, configured)
		}
		order, orderID = p.SiteID, p.SMSAllRegID
	}
	if p.TJ != "" {
		order += "#" + p.TJ + "#"
	}
	b.WriteString(`<b>发短信免费注册、取回密码：</b><br/>编辑短信 <b>` + order + `</b> 发送至以下任意一个通道:<br/>`)
	for i, phone := range phones {
		b.WriteString(`<b>通道` + []string{"一", "二", "三"}[i] + `:</b><a href="sms:` + phone + `?body=` + order + `">` + phone + `</a><br/>`)
	}
	if p.SMSAllReg == "" {
		b.WriteString(`实时状态:<img src="http://sms.kelink.com/smsstate/img.asp?id=` + orderID + `" alt="` + phones[0] + `"/><br/>`)
	}
	b.WriteString("<b>用户名:</b>为你的手机号码，境外号码用后11位<br/><b>密码:</b>为手机号码后四位。<br/>")
	b.WriteString("短信内容写错将无法注册成功或更新密码，如果受移动短信中心延迟发送，请耐心等待，或<b>向不同通道号码发信息</b>。<br/>")
	b.WriteString("系统不会回复你任何信息，注册不收取任何费用！请放心！<br/>")
	b.WriteString(`<a href="` + p.HTTPStart + `wapreg.aspx?siteid=` + p.SiteID + `&amp;go=` + p.R + `&amp;sid=` + p.SID + `">刷新</a>-<a href="http://sms.kelink.com/showError.asp?id=` + orderID + `">查看错误</a><br/><b>本站最新注册前8位：</b><br/>`)
	for _, name := range p.RecentNames {
		units := legacy.TextFromString(name)
		if len(units) > 7 {
			name = units[:6].String() + "*****"
		} else {
			name += "****"
		}
		b.WriteString(name + "<br/>")
	}
}

func registrationLinks(b *strings.Builder, p RegistrationPage) {
	b.WriteString(`<a href="` + p.HTTPStart + `waplogin.aspx?siteid=` + p.SiteID + `&amp;classid=` + p.ClassID + `&amp;sid=` + p.SID + `">` + getLang("返回登录|返回登录|Please Login", p.Lang) + `</a>-`)
	b.WriteString(`<a href="` + p.HTTPStart + `wapindex.aspx?siteid=` + p.SiteID + `&amp;classid=` + p.ClassID + `&amp;sid=` + p.SID + `">` + getLang("返回首页|返回首页|back home", p.Lang) + `</a>`)
}
