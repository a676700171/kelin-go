package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPShareSiteRenderSteps struct {
	WAPMobileAdminRenderSteps
	SiteText     func(any, string) (legacy.Text, error)
	DomainText   func(any) (legacy.Text, error)
	Regular      func(legacy.Text, int32) (int64, error)
	Int64Text    func(int64) (legacy.Text, error)
	CheckManager func(legacy.Text, legacy.Text) (bool, error)
}

// Each original Response.Write is independent, including its saved receiver.
func RenderWAPShareSite(s *auth.WAPShareSiteState, p WAPShareSiteRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPShareSitePending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	site := func(field string) legacy.Text {
		if s.Site == nil {
			personalRenderNull()
		}
		read := p.SiteText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		return personalRenderMust(read(s.Site, field))
	}
	format := func(value int64) legacy.Text {
		convert := p.Int64Text
		if convert == nil {
			convert = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(convert(value))
	}
	domain := func() legacy.Text {
		if s.Domain == nil {
			personalRenderNull()
		}
		r.need(p.DomainText != nil)
		value := personalRenderMust(p.DomainText(s.Domain))
		value = personalRenderReplace(value, "wap.", x(""))
		return personalRenderReplace(value, "www.", x(""))
	}
	first := func(tail string) {
		r.write(func() legacy.Text {
			return cat(x("\u5ba3\u4f20\u5730\u5740\u4e00:<br/><input type=\"text\" name=\"t\" value=\""), s.HTTPStart,
				x("t.aspx?id="), s.SiteID, x("_"), s.UserID, x("\"/>"+tail))
		})
	}
	second := func() {
		r.write(func() legacy.Text {
			user := s.UserID
			host := domain()
			return cat(x("\u5ba3\u4f20\u5730\u5740\u4e8c:<br/><input type=\"text\" name=\"u\" value=\"http://"),
				user, x(".zone."), host, x("\"/><br/>"))
		})
	}
	rewards := func(wml bool) {
		r.write(func() legacy.Text {
			value := site("moneyregular")
			r.need(p.Regular != nil)
			amount := personalRenderMust(p.Regular(value, 4))
			name := x("\u5e01")
			if !wml {
				name = site("sitemoneyname")
			}
			return cat(x("\u5956\u52b1:"), format(amount), x("\u4e2a"), name, x("<br/>"))
		})
		r.write(func() legacy.Text {
			value := site("lvlRegular")
			r.need(p.Regular != nil)
			amount := personalRenderMust(p.Regular(value, 4))
			return cat(x("\u5956\u52b1:"), format(amount), x("\u4e2a\u7ecf\u9a8c<br/>"))
		})
		r.write(func() legacy.Text {
			return cat(x("\u3010<a href=\""), s.HTTPStart, x("bbs/FriendList.aspx?siteid="), s.SiteID,
				x("&amp;classid=0&amp;friendtype=5&amp;sid="), s.SID, x("\">\u67e5\u770b\u6211\u63a8\u8350\u7684\u4f1a\u5458</a>\u3011<br/>"))
		})
		r.write(func() legacy.Text {
			return cat(x("\u3010\u63a8\u8350\u6211\u7684\u4eba\uff1a"), s.WhoTelMe, x("\u3011<br/>"))
		})
		r.need(p.CheckManager != nil)
		if personalRenderMust(p.CheckManager(x("|00|01|"), x(""))) {
			r.write(func() legacy.Text {
				return cat(x("\u3010<a href=\""), s.HTTPStart, x("bbs/tjlist.aspx?siteid="), s.SiteID,
					x("&amp;classid=0&amp;sid="), s.SID, x("\">\u7ad9\u957f\u67e5\u8be2\u63a8\u8350\u4eba</a>\u3011<br/>"))
			})
		}
	}
	back := func(prefix string) {
		r.write(func() legacy.Text {
			return cat(x(prefix+"<a href=\""), s.HTTPStart, x("myfile.aspx?sid="), s.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a>"))
		})
		r.write(func() legacy.Text {
			r.need(p.VS != nil)
			return personalRenderMust(p.VS(s.WML))
		})
	}
	r.top("\u63a8\u8350\u5956\u52b1|\u63a8\u8350\u5956\u52b1|\u63a8\u8350\u5956\u52b1 ")
	const explanation = "(\u6211\u7684\u4e2a\u4eba\u7a7a\u95f4\u57df\u540d\uff0c\u9700\u8981\u72ec\u7acbIP+\u6cdb\u57df\u540d\u89e3\u6790\u652f\u6301)"
	const introduction = "\u6e38\u5ba2\u901a\u8fc7\u4ee5\u4e0a\u5730\u5740\u8bbf\u95ee\u6210\u529f\u6ce8\u518c\u4f1a\u5458\u60a8\u5c06\u5230\u4ee5\u4e0b\u5956\u8d4f\uff1a<br/>"
	if personalRenderEqual(s.Ver, "1") {
		r.literal("<p>")
		first("<br/><br/>")
		second()
		r.literal(explanation + "<br/><br/>")
		r.literal(introduction)
		rewards(true)
		back("<br/>")
		r.literal("</p>")
	} else {
		r.literal("<div class=\"line1\">")
		first("")
		r.literal("</div>")
		r.literal("<div class=\"line2\">")
		second()
		r.literal(explanation)
		r.literal("</div>")
		r.literal("<div class=\"subtitle\">")
		r.literal(introduction)
		r.literal("</div>")
		r.literal("<div class=\"content\">")
		rewards(false)
		r.literal("</div>")
		r.literal("<div class=\"mylink\">")
		back("")
		r.literal("</div>")
	}
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
