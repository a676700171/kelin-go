package render

import (
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type MobileAddClassPage struct {
	Ver, Lang, Info, Error, HTTPStart, SiteID, ClassID, SID, R string
	ParentName, ClassName, TypeID, IsModel, AdminUsername      string
	Rank, NeedMoney, SubMoney, AllowUser, Password             string
	RowRemark, IsHidden                                        string
	Templates                                                  []repository.ClassTemplate
}

// MobileAddClassBody preserves the original inline ASPX bytes. The caller
// supplies the separately verified showTop/showDown/GetVS; this is not yet
// a complete PageWap lifecycle or an HTTP authorization entry point.
func MobileAddClassBody(p MobileAddClassPage, vs string) string {
	var b strings.Builder
	wml := p.Ver == "1"
	if wml {
		b.WriteString(`<p align="left">`)
	} else {
		b.WriteString(`<div class="title">` + getLang("新增栏目|新增栏目|add class", p.Lang) + `</div>`)
	}
	message := ""
	if p.Info == "NULL" {
		message = "*号项不能为空！"
	} else if p.Info == "OK" {
		message = "新增成功！"
	}
	if message != "" {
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
	if p.Info != "OK" {
		p.form(&b, wml)
	}
	if wml {
		b.WriteString("<br/>")
	} else {
		b.WriteString(`<div class="mylink">`)
	}
	b.WriteString(`<a href="` + p.HTTPStart + "admin/wapindexeditwap.aspx?siteid=" + p.SiteID + "&amp;classid=" + p.ClassID + "&amp;sid=" + p.SID + `">返回上级</a>`)
	b.WriteString(vs)
	if wml {
		b.WriteString("</p>")
	} else {
		b.WriteString("</div>")
	}
	b.WriteString(p.Error)
	return b.String()
}

func (p MobileAddClassPage) form(b *strings.Builder, wml bool) {
	suffix := ""
	if wml {
		suffix = p.R
	} else {
		b.WriteString(`<div class="content"><form name="f" action="` + p.HTTPStart + `admin/addclasswap.aspx" method="post" accept-charset="utf-8">`)
	}
	input := func(label, name, value, size string) {
		b.WriteString(label + `<input type="text" name="` + name + suffix + `" value="` + value + `"`)
		if size != "" {
			b.WriteString(` size="` + size + `"`)
		}
		b.WriteString("/><br/>")
	}
	input("*栏目名称:<br/>", "classname", p.ClassName, "")
	b.WriteString(`*指向模块:<br/><select name="typeid` + suffix + `"`)
	if wml {
		b.WriteString(` value="` + p.TypeID + `"`)
	}
	b.WriteString(">")
	for _, item := range p.Templates {
		b.WriteString(`<option value="` + strconv.FormatInt(item.ID, 10) + `">` + item.Name.String + "</option>")
	}
	b.WriteString("</select><br/>上级栏目:<b>" + p.ParentName + "</b><br/>")
	input("*行数:", "ismodel", p.IsModel, "5")
	b.WriteString("(如文章列表中显示多少行)  <br/>")
	input("管理员(版主):<br/>", "adminusername", p.AdminUsername, "")
	b.WriteString("(填用户ID,有多个用 | 区分) <br/>")
	input("栏目排序号:", "rank", p.Rank, "5")
	b.WriteString("(您可以改成从1开始或不填)  <br/>")
	input("允许币数:", "needMoney", p.NeedMoney, "5")
	input("消费币数:", "subMoney", p.SubMoney, "5")
	input("允许会员身份级别:<br/>", "allowUser", p.AllowUser, "")
	back := legacy.URLEncode(legacy.TextFromString("admin/addclasswap.aspx?siteid=" + p.SiteID + "&amp;classid=" + p.ClassID))
	b.WriteString(`(填<a href="` + p.HTTPStart + "bbs/smalltypelist.aspx?siteid=" + p.SiteID + "&amp;sid=" + p.SID + "&amp;backurl=" + back + `">会员身份ID</a>，多个用|区分)<br/>`)
	input("需要密码:<br/>", "password", p.Password, "")
	for _, field := range []struct{ label, name, value string }{
		{"是否换行:<br/>", "siterowremark", p.RowRemark},
		{"*是否隐藏栏目:<br/>", "ishidden", p.IsHidden},
	} {
		b.WriteString(field.label + `<select name="` + field.name + suffix + `"`)
		if wml {
			b.WriteString(` value="` + field.value + `"`)
		}
		b.WriteString(">")
		if field.name == "siterowremark" {
			b.WriteString(`<option value="">否</option><option value="[br]">是</option>`)
		} else {
			b.WriteString(`<option value="0">否</option><option value="1">是</option>`)
		}
		b.WriteString("</select><br/>")
	}
	if wml {
		b.WriteString(`<anchor><go href="` + p.HTTPStart + `admin/addclasswap.aspx" method="post" accept-charset="utf-8">`)
		for _, field := range []struct{ name, value string }{{"action", "gomod"}, {"classid", p.ClassID}, {"siteid", p.SiteID}} {
			b.WriteString(`<postfield name="` + field.name + `" value="` + field.value + `"/>`)
		}
		for _, name := range []string{"classname", "typeid", "ismodel", "adminusername", "rank", "needMoney", "subMoney", "allowUser", "password", "siterowremark", "ishidden"} {
			b.WriteString(`<postfield name="` + name + `" value="$(` + name + p.R + `)"/>`)
		}
		b.WriteString(`<postfield name="sid" value="` + p.SID + `"/></go>` + getLang("提 交|提 交|submit", p.Lang) + "</anchor><br/>")
	} else {
		for _, field := range []struct{ name, value string }{{"action", "gomod"}, {"classid", p.ClassID}, {"siteid", p.SiteID}, {"sid", p.SID}} {
			b.WriteString(`<input type="hidden" name="` + field.name + `" value="` + field.value + `"/>`)
		}
		b.WriteString(`<input type="submit" name="f" value="` + getLang("提 交|提 交|submit", p.Lang) + `"/></form></div>`)
	}
}
