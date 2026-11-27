package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPMyFileRenderSteps struct {
	WAPBookLockRenderSteps
	Touch            bool
	LatestLayoutOnly bool
	HeadImage        func(legacy.Text, legacy.Text) (legacy.Text, error)
	IndexOf          auth.WAPCultureIndexOf
	UserText         func(any, string) (legacy.Text, error)
	UserNumber       func(any, string) (int64, error)
	UserDate         func(any, string) (legacy.CLRDateTimeValue, error)
	UserDecimal      func(any, string) (legacy.Decimal, error)
	Int64Text        func(int64) (legacy.Text, error)
	DecimalText      func(legacy.Decimal, legacy.Text) (legacy.Text, error)
	URLEncode        func(legacy.Text) (legacy.Text, error)
	IsClassAdmin     func(legacy.Text, legacy.Text) (bool, error)
	IDName           func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	IDEndTime        func(int64, int64, legacy.CLRDateTimeValue, legacy.Text) (legacy.Text, error)
	OLTimePic        func(legacy.Text, legacy.Text, int64) (legacy.Text, error)
	SiteMoneyName    func(legacy.Text, legacy.Text) (legacy.Text, error)
	Level, Handle    func(legacy.Text, int64, int64, legacy.Text) (legacy.Text, error)
	MyID, Medal      func(legacy.Text, legacy.Text) (legacy.Text, error)
}

func RenderWAPMyFile(s *auth.WAPMyFileState, p WAPMyFileRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPMyFilePending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	touch := p.Touch && !eq(s.Ver, "1")
	renderedTouchBody := false
	indexText := func(source, pattern legacy.Text) int {
		if source == nil {
			personalRenderNull()
		}
		if pattern == nil {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentNullException"}})
		}
		r.need(p.IndexOf != nil)
		return personalRenderMust(p.IndexOf(source, pattern))
	}
	index := func(source legacy.Text, pattern string) int { return indexText(source, t(pattern)) }
	text := func(model any, property string) legacy.Text {
		read := p.UserText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		return personalRenderMust(read(model, property))
	}
	number := func(model any, property string) int64 {
		read := p.UserNumber
		if read == nil {
			read = auth.WAPUserModelAccessors().UserNumber
		}
		return personalRenderMust(read(model, property))
	}
	ut := func(property string) legacy.Text { return text(s.User, property) }
	st := func(property string) legacy.Text { return text(s.Site, property) }
	un := func(property string) int64 { return number(s.User, property) }
	intText := func(v int64) legacy.Text {
		read := p.Int64Text
		if read == nil {
			read = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(read(v))
	}
	unum := func(property string) legacy.Text { return intText(un(property)) }
	ol := func(http, levels legacy.Text, times int64) legacy.Text {
		if p.OLTimePic != nil {
			return personalRenderMust(p.OLTimePic(http, levels, times))
		}
		return personalRenderMust(auth.GetWAPProfileOLTimePic(http, levels, times, auth.WAPProfileOnlineSteps{}))
	}
	money := func(name, lang legacy.Text) legacy.Text {
		if p.SiteMoneyName != nil {
			return personalRenderMust(p.SiteMoneyName(name, lang))
		}
		return personalRenderMust(auth.WAPSiteMoneyName(name, lang))
	}
	rank := func(level legacy.Text, expr, money int64, typ legacy.Text, handle bool) legacy.Text {
		read := p.Level
		if handle {
			read = p.Handle
		}
		if read != nil {
			return personalRenderMust(read(level, expr, money, typ))
		}
		if handle {
			return personalRenderMust(auth.GetWAPProfileHandle(level, expr, money, typ))
		}
		return personalRenderMust(auth.GetWAPProfileLevel(level, expr, money, typ))
	}
	myID := func(id, lang legacy.Text) legacy.Text {
		if p.MyID != nil {
			return personalRenderMust(p.MyID(id, lang))
		}
		return personalRenderMust(auth.GetWAPMyID(id, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: p.IndexOf}))
	}
	medal := func(names, http legacy.Text) legacy.Text {
		if p.Medal != nil {
			return personalRenderMust(p.Medal(names, http))
		}
		return personalRenderMust(auth.GetWAPProfileMedal(names, http, auth.WAPProfileMedalSteps{IndexOf: p.IndexOf}))
	}
	endTime := func(site, user int64) legacy.Text {
		r.need(p.UserDate != nil)
		end := personalRenderMust(p.UserDate(s.User, "endTime"))
		lang := s.Lang
		r.need(p.IDEndTime != nil)
		return personalRenderMust(p.IDEndTime(site, user, end, lang))
	}
	role := func(site, user, level, lang legacy.Text) legacy.Text {
		r.need(p.IDName != nil)
		return personalRenderMust(p.IDName(site, user, level, lang))
	}
	rmb := func() legacy.Text {
		var value legacy.Decimal
		if p.UserDecimal != nil {
			value = personalRenderMust(p.UserDecimal(s.User, "RMB"))
		} else {
			model, ok := s.User.(*auth.WAPUserModel)
			if !ok || model == nil {
				personalRenderNull()
			}
			value = model.RMB
		}
		r.need(p.DecimalText != nil)
		return personalRenderMust(p.DecimalText(value, t("f2")))
	}
	encode := func(value legacy.Text) legacy.Text {
		if p.URLEncode != nil {
			return personalRenderMust(p.URLEncode(value))
		}
		return t(legacy.URLEncode(value))
	}
	welcome, line1, line2, title, mylink, div, line := "<div class=\"welcome\">", "<div class=\"content\">", "<div class=\"content\">", "<div class=\"title\">", "<div class=\"mylink\">", "</div>", ""
	if eq(s.Ver, "1") {
		welcome, line1, line2, title, mylink, div, line = "", "", "", "", "", "<br/>", "----------<br/>"
	}
	r.need(p.WEB != nil)
	web := personalRenderMust(p.WEB(t("-1")))
	r.top("\u6211\u7684\u5730\u76d8|\u6211\u7684\u5730\u76e4|my zone")
	if eq(s.Ver, "1") {
		r.literal("<p>")
	}
	if index(s.StrHTML, "[myfile]") > -1 || index(web, "[view]") > -1 {
		body := legacy.Text{}
		if touch {
			renderedTouchBody = true
			r.need(p.HeadImage != nil)
			body = wapMyFileTouchBody(s, wapMyFileTouchData{
				Nickname: ut("nickname"), Username: ut("username"), Remark: ut("remark"),
				Avatar: personalRenderMust(p.HeadImage(s.HTTPStart, ut("headimg"))), Sex: un("sex"),
				ID: unum("userid"), Online: ol(s.HTTPStart, st("lvlTimeImg"), un("LoginTimes")),
				MoneyName: money(st("sitemoneyname"), s.Lang), Money: unum("money"), Bank: unum("myBankMoney"),
				Experience: unum("expr"), Level: rank(st("lvlNumer"), un("expr"), un("money"), s.Type, false),
				Handle:   rank(st("lvlNumer"), un("expr"), un("money"), s.Type, true),
				Identity: myID(ut("idname"), s.Lang), EndTime: endTime(un("siteid"), un("userid")),
				Role:  role(s.SiteID, s.UserID, ut("managerlvl"), s.Lang),
				Medal: medal(ut("moneyname"), s.HTTPStart), RMB: rmb(),
			})
		} else {
			put := func(v ...legacy.Text) { body = append(body, cat(v...)...) }
			put(t(welcome+"\u6b22\u8fce\u60a8\uff1a"), ut("nickname"), t(div))
			put(t(line1+"<a href=\""), s.HTTPStart, t("bbs/messagelist.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;types=0&amp;sid="), s.SID, t("\">\u4fe1\u7bb1</a>:("), s.MessageCount, t("/"), s.MessageAll, t(") <a href=\""), s.HTTPStart, t("bbs/FriendList.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;friendtype=0&amp;sid="), s.SID, t("\">\u597d\u53cb</a>("), s.GoodFriend, t(")"+div))
			put(t(line2+"\u6211\u7684ID: "), unum("userid"), ol(s.HTTPStart, st("lvlTimeImg"), un("LoginTimes")), t(div))
			put(t(line1+"\u7528\u6237\u540d: "), ut("username"), t(" <a href=\""), s.HTTPStart, t("waplogout.html?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u9000\u51fa</a>"+div))
			put(t(line2+"\u6211\u7684"), money(st("sitemoneyname"), s.Lang), t(":"), unum("money"), t(" <a href=\""), s.HTTPStart, t("bbs/banklist.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;key="), s.UserID, t("&amp;sid="), s.SID, t("\">\u660e\u7ec6</a>"+div))
			put(t(line1+"\u94f6\u884c\u5b58\u6b3e:"), unum("myBankMoney"), t(" <a href=\""), s.HTTPStart, t("bbs/tomybankmoney.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u7ba1\u7406</a>"+div))
			put(t(line2+"\u6211\u7684\u7ecf\u9a8c:"), unum("expr"), t(div))
			put(t(line1+"\u6211\u7684\u7b49\u7ea7:"), rank(st("lvlNumer"), un("expr"), un("money"), s.Type, false), t(div))
			put(t(line2+"\u6211\u7684\u5934\u8854:"), rank(st("lvlNumer"), un("expr"), un("money"), s.Type, true), t(div))
			put(t(line1+"\u6211\u7684\u8eab\u4efd:"), myID(ut("idname"), s.Lang), t("<br/><a href=\""), s.HTTPStart, t("bbs/toGroupInfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">"), endTime(un("siteid"), un("userid")), t("</a>"+div))
			put(t(line1+"\u7ba1\u7406\u6743\u9650:"), role(s.SiteID, s.UserID, ut("managerlvl"), s.Lang), t(div))
			put(t(line2+"\u6211\u7684\u52cb\u7ae0:"), medal(ut("moneyname"), s.HTTPStart), t(div))
			put(t(line2+"<a href=\""), s.HTTPStart, t("xinzhang/book_list.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8d2d\u4e70\u52cb\u7ae0</a>/<a href=\""), s.HTTPStart, t("xinzhang/book_view_my.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u7ba1\u7406\u52cb\u7ae0</a>"+div))
			put(t(line))
			put(t(line2+"\u6211\u7684RMB:\uffe5"), rmb(), t("<br/><a href=\""), s.HTTPStart, t("chinabank_wap/selbank_wap.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u5728\u7ebf\u5145\u503c</a>/<a href=\""), s.HTTPStart, t("chinabank_wap/banklist.aspx?siteid="), s.SiteID, t("&amp;tositeid="), s.SiteID, t("&amp;touserid="), s.UserID, t("&amp;sid="), s.SID, t("\">\u660e\u7ec6</a>"+div))
			put(t(line2+"<a href=\""), s.HTTPStart, t("chinabank_wap/RMBtoMoney.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u8d2d\u4e70"), st("sitemoneyname"), t("</a>/<a href=\""), s.HTTPStart, t("bbs/banklist.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;key="), s.UserID, t("&amp;sid="), s.SID, t("\">\u660e\u7ec6</a>/<a href=\""), s.HTTPStart, t("bbs/tomoney.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u8f6c\u5e10</a>"+div))
			put(t(line1+"<a href=\""), s.HTTPStart, t("bbs/tomoneyinfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">"), st("sitemoneyname"), t("\u83b7\u53d6\u6d88\u8d39\u89c4\u5219</a><br/><a href=\""), s.HTTPStart, t("bbs/tolvlinfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219</a><br/><a href=\""), s.HTTPStart, t("bbs/toGroupInfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b\u89c4\u5219</a>"+div))
			put(t(title + "\u6211\u7684\u8bbe\u7f6e" + div))
			put(t(line1+"<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.UserID, t("&amp;sid="), s.SID, t("\">\u6211\u7684\u7a7a\u95f4</a> <a href=\""), s.HTTPStart, t("bbs/modifyuserinfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u4fee\u6539\u8d44\u6599</a>"+div))
			put(t(line2+"<a href=\""), s.HTTPStart, t("bbs/myfav.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u6211\u7684\u6536\u85cf</a> <a href=\""), s.HTTPStart, t("album/myalbum.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.UserID, t("&amp;sid="), s.SID, t("\">\u6211\u7684\u76f8\u518c</a>"+div))
			put(t(line1+"<a href=\""), s.HTTPStart, t("rizhi/myrizhi.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.UserID, t("&amp;sid="), s.SID, t("\">\u5fae\u535a\u65e5\u5fd7</a> <a href=\""), s.HTTPStart, t("bbs/userguessbook.aspx?action=search&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.UserID, t("&amp;sid="), s.SID, t("\">\u7559\u8a00\u7ba1\u7406</a>"+div))
			put(t(line2+"<a href=\""), s.HTTPStart, t("bbs/toDefine.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u6d4f\u89c8\u5b9a\u5236</a> <a href=\""), s.HTTPStart, t("bbs/shareSite.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u63a8\u8350\u5956\u52b1</a>"+div))
			put(t(line))
			put(t(title + "\u6211\u7684\u76f8\u5173\u4fe1\u606f" + div))
			put(t(line2+"<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=search&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;key="), s.UserID, t("&amp;type=pub&amp;sid="), s.SID, t("\">\u6211\u7684\u5e16\u5b50</a> <a href=\""), s.HTTPStart, t("bbs/book_re_my.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.UserID, t("&amp;&amp;sid="), s.SID, t("\">\u6211\u7684\u56de\u590d\u5e16</a>"+div))
			put(t(line1+"<a href=\""), s.HTTPStart, t("bbs/FriendList.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;friendtype=2&amp;sid="), s.SID, t("\">\u6211\u7684\u8ffd\u6c42</a> <a href=\""), s.HTTPStart, t("bbs/FriendList.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;friendtype=4&amp;sid="), s.SID, t("\">\u8ffd\u6c42\u6211\u7684\u4eba</a>"+div))
			put(t(line2+"<a href=\""), s.HTTPStart, t("yuehui/book_list.aspx?key="), s.UserID, t("&amp;type=touserid&amp;action=search&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u6211\u7684\u7ea6\u4f1a</a> <a href=\""), s.HTTPStart, t("bbs/FriendList.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;friendtype=1&amp;sid="), s.SID, t("\">\u6211\u7684\u9ed1\u540d\u5355</a>"+div))
			put(t(line1+"<a href=\""), s.HTTPStart, t("clan/main.asp?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u6211\u7684\u5bb6\u65cf</a> <a href=\""), s.HTTPStart, t("fun/marry.asp?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u5a5a\u59fb\u5bb6\u6c7d\u8f66</a>"+div))
		}
		s.StrHTML = personalRenderReplace(s.StrHTML, "[myfile]", body)
		web = personalRenderReplace(web, "[view]", body)
	}
	if !eq(web, "") {
		r.clear()
		r.write(func() legacy.Text { return r.convert(web) })
		ended = true
		return true, r.end()
	}
	if s.StrHTML == nil {
		personalRenderNull()
	}
	if eq(s.StrHTML.Trim(), "") {
		r.literal("<b>\u8bf7\u5728WEB/WAP\u540e\u53f0---\u9875\u9762\u7efc\u5408\u6392\u7248---\u7f16\u8f91\u6211\u7684\u5730\u76d8---[\u9876] \u5f55\u5165[myfile]\u6216\u81ea\u5df1\u6392\u7248</b><br/>")
	} else {
		r.write(func() legacy.Text { return r.convert(s.StrHTML) })
	}
	if eq(s.Ver, "1") {
		r.literal(line)
	}
	if touch {
		if !renderedTouchBody {
			r.write(func() legacy.Text { return WAPTouchAssets() })
		}
		r.literal(`<div class="myfile kl-modern-myfile">`)
		title, line1, div = `<div class="list">`, `<div class="list">`, "</div>"
	}
	r.need(p.IsClassAdmin != nil)
	classAdmin := personalRenderMust(p.IsClassAdmin(s.SiteID, s.UserID))
	if indexText(t("|00|01|03|"), ut("managerlvl")) > 0 || classAdmin {
		r.write(func() legacy.Text {
			if touch {
				return cat(t(`<div class="list"><a href="`), s.HTTPStart, t("admin/loginwap.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t(`"><i><img alt="" src="/Template/default/img/admin.png"></i><span>`), t("\u7f51\u7ad9\u7ba1\u7406\u540e\u53f0"), t(`</span></a></div>`))
			}
			return cat(t(title+"\u7f51\u7ad9\u7ba1\u7406\u540e\u53f0<a href=\""), s.HTTPStart, t("admin/loginwap.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">&gt;&gt;</a>"+div))
		})
	}
	admin := func(path, label string) {
		r.write(func() legacy.Text {
			if touch {
				return cat(t(`<div class="list"><a href="`), s.HTTPStart, t("admin/"+path+".aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t(`"><i><img alt="" src="/Template/default/img/admin.png"></i><span>`+label+`</span></a></div>`))
			}
			return cat(t(line1+"[<a href=\""), s.HTTPStart, t("admin/"+path+".aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">"+label+"</a>]"+div))
		})
	}
	if eq(ut("managerlvl"), "00") || eq(ut("managerlvl"), "01") {
		admin("basesitemodifywml", "\u7ad9\u957f\u7ba1\u7406\u540e\u53f0")
	}
	if eq(ut("managerlvl"), "00") {
		admin("basesitemodifywml00", "\u8d85\u7ea7\u7ba1\u7406\u5458\u540e\u53f0")
	}
	if eq(ut("managerlvl"), "03") {
		admin("admin_waplist", "\u603b\u7f16\u8f91\u7ba1\u7406\u540e\u53f0")
	}
	if classAdmin {
		admin("admin_waplist", "\u680f\u76ee\u7ba1\u7406\u5458\u540e\u53f0")
	}
	if touch {
		r.write(func() legacy.Text { return wapMyFileTouchFooter(s, encode) })
		r.literal("</div>")
		r.write(func() legacy.Text {
			r.need(p.Down != nil)
			return personalRenderMust(p.Down(s.WML))
		})
		r.literal("\r\n")
		return false, nil
	}
	r.literal(line)
	r.literal(title + "\u6211\u7684\u754c\u9762\u8bbe\u7f6e" + div)
	style := func(path, label string, first bool) {
		r.write(func() legacy.Text {
			prefix, tail := "<a href=\"", "]"+div
			if first {
				prefix, tail = mylink+"[<a href=\"", "-"
			}
			return cat(t(prefix), s.HTTPStart, t("wapstyle/"+path+".html?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("&amp;backurl="), encode(cat(t("myfile.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID)), t("\">"+label+"</a>"+tail))
		})
	}
	if p.LatestLayoutOnly && !eq(s.Ver, "1") {
		// Retired choices are independent of the optional newer visual shell.
		style("lang", "\u9009\u62e9\u8bed\u8a00", true)
	} else {
		style("skin", "\u9009\u62e9\u76ae\u80a4", true)
		style("lang", "\u9009\u62e9\u8bed\u8a00", false)
		style("mobileua", "\u9009\u62e9\u673a\u578b", true)
	}
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("waplogout.html?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u5b89\u5168\u9000\u51fa</a>]"+div))
	})
	r.write(func() legacy.Text {
		return cat(t(mylink+"[<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a>-"))
	})
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>]"+div))
	})
	if eq(s.Ver, "1") {
		r.literal("</p>")
	}
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n")
	return false, nil
}
