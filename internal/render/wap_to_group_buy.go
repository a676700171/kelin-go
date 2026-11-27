package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPToGroupBuyRenderSteps struct {
	WAPToGroupInfoRenderSteps
	UserDecimal func(any, string) (legacy.Decimal, error)
	Fixed2      func(legacy.Decimal) (legacy.Text, error)
}

func RenderWAPToGroupBuy(s *auth.WAPToGroupBuyState, p WAPToGroupBuyRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPToGroupBuyPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	x := legacy.TextFromString
	html := legacy.Text{}
	add := func(values ...legacy.Text) { html = append(html, bookReplyRenderConcat(values...)...) }
	literal := func(value string) { add(x(value)) }
	rmb := func() legacy.Text {
		r.need(p.UserDecimal != nil)
		value := personalRenderMust(p.UserDecimal(s.User, "RMB"))
		format := p.Fixed2
		if format == nil {
			format = legacy.FormatCLRDecimalFixed2ZhCN
		}
		return personalRenderMust(format(value))
	}
	myID := func() legacy.Text {
		read := p.UserText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		value := personalRenderMust(read(s.User, "idname"))
		r.need(p.MyID != nil)
		return personalRenderMust(p.MyID(value, s.Lang))
	}
	endTime := func() legacy.Text {
		read := p.UserNumber
		if read == nil {
			read = auth.WAPUserModelAccessors().UserNumber
		}
		site := personalRenderMust(read(s.User, "siteid"))
		user := personalRenderMust(read(s.User, "userid"))
		r.need(p.UserDate != nil)
		end := personalRenderMust(p.UserDate(s.User, "endTime"))
		r.need(p.IDEndTime != nil)
		return personalRenderMust(p.IDEndTime(site, user, end, s.Lang))
	}
	name := func() legacy.Text {
		var value legacy.Text
		if p.SmallText != nil {
			value = personalRenderMust(p.SmallText(s.Identity, "subclassName"))
		} else {
			if s.Identity == nil {
				personalRenderNull()
			}
			value = s.Identity.SubclassName
		}
		r.need(p.ShowImg != nil)
		return personalRenderMust(p.ShowImg(value))
	}
	rank := func() legacy.Text {
		var value int64
		if p.SmallNumber != nil {
			value = personalRenderMust(p.SmallNumber(s.Identity, "rank"))
		} else {
			if s.Identity == nil {
				personalRenderNull()
			}
			value = s.Identity.Rank
		}
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(format(value))
	}
	status := func(wml bool) {
		switch {
		case personalRenderEqual(s.INFO, "OK"):
			literal("<b>")
			title := "\u8d2d\u4e70\u6210\u529f\uff01|\u8d2d\u4e70\u6210\u529f\uff01|Successfully"
			if !wml {
				title += " Update"
			}
			add(r.lang(x(title)))
			literal("</b><br/>")
		case personalRenderEqual(s.INFO, "CLOSE"):
			literal("<b>\u7ad9\u957f\u5173\u95ed\u8d2d\u4e70\u6b64\u8eab\u4efd\u7ea7\u522b\u529f\u80fd\uff01\u8bf7\u5c1d\u8bd5\u8d2d\u4e70\u5176\u5b83\u8eab\u4efd\u7ea7\u522b\uff01</b><br/>")
		case personalRenderEqual(s.INFO, "MASTERNO"):
			literal("<b>\u60a8\u662f\u6b63\u7ad9\u957f\uff0c\u4e0d\u80fd\u5728\u6b64\u8d2d\u4e70\uff0c\u8bf7\u7528\u5c0f\u53f7\u6d4b\u8bd5\u3002\u6b63\u7ad9\u957f\u53ef\u5728\u4fee\u6539\u7528\u6237\u8d44\u6599\u5904\u76f4\u63a5\u8bbe\u7f6e\uff0c\u4e0d\u7ba1\u8bbe\u7f6e\u4f55\u8eab\u4efd\uff0c\u6b63\u7ad9\u957f\u7684\u8eab\u4efd\u671f\u9650\u56fa\u5b9a\u4e3a\u65e0\u9650\u671f\uff01</b><br/>")
		case personalRenderEqual(s.INFO, "NOTRIGHT"):
			literal("<b>*\u4e00\u6b21\u53ea\u80fd\u8d2d\u4e70\u5927\u4e8e[\u5f53\u524d\u6211\u7684\u8eab\u4efd\u7ea7\u522b]\u4e00\u7ea7\u7684\u8eab\u4efd\u7ea7\u522b\uff01\u8bf7\u8d2d\u4e70\u5176\u5b83\u8eab\u4efd\u7ea7\u522b\uff01</b><br/>")
		case personalRenderEqual(s.INFO, "PWERR"):
			literal("<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>")
		case personalRenderEqual(s.INFO, "NUM"):
			literal("<b>\u91d1\u989d\u9700\u8981\u6570\u5b57\uff01</b><br/>")
		case wml && personalRenderEqual(s.INFO, "NOTUSER"):
			literal("<b>\u7528\u6237\u4e0d\u5b58\uff01</b><br/>")
		case personalRenderEqual(s.INFO, "NOTMONEY"):
			add(x("<b>\u4f60\u7684RMB\u53ea\u6709"), rmb(), x("\uff01</b><br/>"))
		case wml && personalRenderEqual(s.INFO, "WAITING"):
			add(x("<b>\u8bf7\u518d\u8fc7"), s.CheckIPTime, x("\u79d2\u540e\u8d2d\u4e70\uff01</b><br/>"))
		}
	}
	showForm := func() bool {
		return !personalRenderEqual(s.INFO, "OK") && !personalRenderEqual(s.INFO, "CLOSE") && !personalRenderEqual(s.INFO, "NOTRIGHT") && !personalRenderEqual(s.INFO, "MASTERNO")
	}
	current := func() {
		add(x("\u6211\u5f53\u524dRMB:<b>\uffe5"), rmb(), x("</b>[<a href=\""), s.HTTPStart, x("chinabank_wap/selbank_wap.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">\u5145\u503c</a>]<br/>"))
		add(x("\u6211\u5f53\u524d\u8eab\u4efd\u7ea7\u522b:<b>"), myID(), x(" "), endTime(), x("</b><br/>"))
		add(x("\u4f60\u8981\u8d2d\u4e70\u7684\u7ea7\u522b:<b>"), name(), x("</b><br/>"))
	}
	post := func(key string, value legacy.Text) { add(x("<postfield name=\""+key+"\" value=\""), value, x("\"/>")) }
	hidden := func(key string, value legacy.Text) {
		add(x("<input type=\"hidden\"  name=\""+key+"\" value=\""), value, x("\"/>"))
	}
	back := func() {
		add(x("<a href=\""), s.HTTPStart, x("bbs/togroupinfo.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	}
	home := func() {
		add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u9996\u9875</a>"))
	}
	const title = "\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b|\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b|\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b"
	const notice = "<br/>\u6ce8\u610f:\u8d2d\u4e70\u4e0e\u5f53\u524d\u8eab\u4efd\u7ea7\u522b\u4e0d\u4e00\u6837\uff0c\u6709\u6548\u671f\u4ece\u8d2d\u4e70\u65e5\u7b97\u8d77\u3002"
	r.top(title)
	if personalRenderEqual(s.Ver, "1") {
		literal("<p>")
		add(s.ERROR)
		status(true)
		if showForm() {
			current()
			add(r.lang(x("\u8d2d\u4e70\u6708\u6570|\u8d2d\u4e70\u6708\u6570|month Number")), x(" <input type=\"text\" name=\"num"), s.R, x("\" value=\""), s.Num, x("\" size=\"2\"/>\u4e2a\u6708"))
			add(x("<anchor><go href=\""), s.HTTPStart, x("bbs/togroupbuy.aspx\" method=\"get\" accept-charset=\"utf-8\">"))
			post("siteid", s.SiteID)
			post("backurl", s.BackURL)
			post("toid", s.ToID)
			post("touserid", bookReplyRenderConcat(x("$(touserid"), s.R, x(")")))
			post("num", bookReplyRenderConcat(x("$(num"), s.R, x(")")))
			post("sid", s.SID)
			add(x("</go>"), r.lang(x("\u786e\u5b9a|\u786e\u5b9a|submit")), x("</anchor><br/>"))
			add(x("\u9700\u8981RMB:<b>\uffe5"), rank(), x(".00</b><br/>"))
			literal("\u6211\u7684\u5bc6\u7801\uff1a<br/>")
			add(x("<input type=\"text\" name=\"changePW"), s.R, x("\" value=\"\"/><br/>"))
			add(x("<anchor><go href=\""), s.HTTPStart, x("bbs/togroupbuy.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			post("action", x("add"))
			post("siteid", s.SiteID)
			post("backurl", s.BackURL)
			post("toid", s.ToID)
			post("touserid", bookReplyRenderConcat(x("$(touserid"), s.R, x(")")))
			post("tomoney", bookReplyRenderConcat(x("$(tomoney"), s.R, x(")")))
			post("num", bookReplyRenderConcat(x("$(num"), s.R, x(")")))
			post("changePW", bookReplyRenderConcat(x("$(changePW"), s.R, x(")")))
			post("sid", s.SID)
			add(x("</go>"), r.lang(x("\u786e\u5b9a\u652f\u4ed8|\u786e\u5b9a\u652f\u4ed8|submit pay")), x("</anchor>"+notice+"<br/>"))
		}
		back()
		home()
		add(h.vs())
		literal("</p>")
		r.write(func() legacy.Text { return html })
	} else {
		add(x("<div class=\"title\">"), r.lang(x(title)), x("</div>"))
		literal("<div class=\"tip\">")
		add(s.ERROR)
		status(false)
		literal("</div>")
		if showForm() {
			literal("<div class=\"content\">")
			current()
			add(x("<form name=\"g1\" action=\""), s.HTTPStart, x("bbs/togroupbuy.aspx\" method=\"get\">"))
			add(r.lang(x("\u8d2d\u4e70\u6708\u6570|\u8d2d\u4e70\u6708\u6570|month Number")), x(" <input type=\"text\" name=\"num\" value=\""), s.Num, x("\" size=\"2\"/>\u4e2a\u6708"))
			hidden("classid", s.ClassID)
			hidden("siteid", s.SiteID)
			hidden("toid", s.ToID)
			hidden("sid", s.SID)
			add(x(" <input type=\"submit\"  name=\"bt\" value=\""), r.lang(x("\u786e\u5b9a|\u786e\u5b9a|GO")), x("\"/></form><br/>"))
			add(x("\u4e00\u5171\u9700\u8981RMB:<b>\uffe5"), rank(), x(".00</b><br/>"))
			add(x("<form name=\"f\" action=\""), s.HTTPStart, x("bbs/togroupbuy.aspx\" method=\"post\">"))
			literal("\u6211\u7684\u5bc6\u7801\uff1a<br/>")
			literal("<input type=\"text\" name=\"changePW\" value=\"\"/><br/>")
			hidden("siteid", s.SiteID)
			hidden("backurl", s.BackURL)
			hidden("toid", s.ToID)
			hidden("num", s.Num)
			hidden("sid", s.SID)
			literal("<input type=\"hidden\" name=\"action\" value=\"add\"/>")
			add(x("<input type=\"submit\"  name=\"g\" value=\""), r.lang(x("\u786e\u5b9a\u652f\u4ed8|\u786e\u5b9a\u652f\u4ed8|submit play")), x("\" />"+notice))
			literal("</form>")
			literal("</div>")
		}
		web := h.web(s.ClassID)
		literal("<div class=\"mylink\">")
		back()
		if personalRenderEqual(web, "") {
			home()
			add(h.vs())
		}
		literal("</div>")
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", html) })
			return true, r.end()
		}
		r.write(func() legacy.Text { return html })
	}
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
