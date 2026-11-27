package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSmallTypeModRenderSteps struct {
	WAPMobileAdminRenderSteps
	ModelText   func(*auth.WAPSmallTypeModel, string) (legacy.Text, error)
	ModelNumber func(*auth.WAPSmallTypeModel, string) (int64, error)
	Int64Text   func(int64) (legacy.Text, error)
}

func RenderWAPSmallTypeMod(s *auth.WAPSmallTypeModState, p WAPSmallTypeModRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPSmallTypeListPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	x := legacy.TextFromString
	text := func() legacy.Text {
		if p.ModelText != nil {
			return personalRenderMust(p.ModelText(s.BookVo, "subclassName"))
		}
		if s.BookVo == nil {
			personalRenderNull()
		}
		return s.BookVo.SubclassName
	}
	rank := func() legacy.Text {
		var n int64
		if p.ModelNumber != nil {
			n = personalRenderMust(p.ModelNumber(s.BookVo, "rank"))
		} else {
			if s.BookVo == nil {
				personalRenderNull()
			}
			n = s.BookVo.Rank
		}
		if p.Int64Text != nil {
			return personalRenderMust(p.Int64Text(n))
		}
		return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(n))
	}
	strhtml := legacy.Text{}
	add := func(values ...legacy.Text) { strhtml = append(strhtml, bookReplyRenderConcat(values...)...) }
	literal := func(v string) { add(x(v)) }
	title := x("\u4fee\u6539\u5206\u7c7b|\u4fee\u6539\u5206\u7c7b|modify class")
	success := x("\u4fee\u6539\u6210\u529f\uff01|\u4fee\u6539\u6210\u529f\uff01|modify successfully!")
	nullTip := x("\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u4e0d\u80fd\u4e3a\u7a7a\uff01|not null!")
	submit := x("\u4fee\u6539|\u4fee\u6539|submit")
	back := func() {
		add(x("<a href=\""), s.HTTPStart, s.BackURL, x("&amp;sid="), s.SID, x("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
	}
	up := func() {
		add(x("<a href=\""), s.HTTPStart, x("bbs/smalltypelist.aspx?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	}
	home := func() {
		add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u9996\u9875</a>"))
	}
	r.write(func() legacy.Text { return h.top(r.lang(title)) })
	if personalRenderEqual(s.Ver, "1") {
		literal("<p align=\"left\">")
		if personalRenderEqual(s.INFO, "MODOK") {
			add(x("<b>"), r.lang(success), x("</b><br/>"))
		} else if personalRenderEqual(s.INFO, "NULL") {
			add(x("<b>"), r.lang(nullTip), x("</b><br/>"))
		}
		back()
		if !personalRenderEqual(s.INFO, "MODOK") {
			literal("\u5206\u7c7b\u540d\u79f0\u6216\u56fe\u7247\u5730\u5740:<br/>")
			add(x("<input type=\"text\" name=\"subjectname"), s.R, x("\" value=\""), text(), x("\"/><br/>"))
			literal("\u8d2d\u4e70\u9700\u8981RMB(0\u4e3a\u5173\u95ed\u8d2d\u4e70\u529f\u80fd):<br/>")
			add(x("<input type=\"text\" name=\"ordernum"), s.R, x("\" value=\""), rank(), x("\" size=\"5\"/><br/>"))
			add(x("<anchor><go href=\""), s.HTTPStart, x("bbs/smalltypelist_mod.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			literal("<postfield name=\"action\" value=\"gomod\" />")
			add(x("<postfield name=\"siteid\" value=\""), s.SiteID, x("\" />"))
			add(x("<postfield name=\"classid\" value=\""), s.ClassID, x("\" />"))
			add(x("<postfield name=\"id\" value=\""), s.ID, x("\" />"))
			add(x("<postfield name=\"subjectname\" value=\"$(subjectname"), s.R, x(")\" />"))
			add(x("<postfield name=\"ordernum\" value=\"$(ordernum"), s.R, x(")\" />"))
			add(x("<postfield name=\"backurl\" value=\""), s.BackURL, x("\" />"))
			add(x("<postfield name=\"sid\" value=\""), s.SID, x("\" />"))
			add(x("</go>"), r.lang(submit), x("</anchor><br/>"))
		}
		literal("----------<br/>")
		up()
		home()
		add(h.vs())
		literal("</p>")
		r.write(func() legacy.Text { return strhtml })
	} else {
		add(x("<div class=\"title\">"), r.lang(title), x("</div>"))
		literal("<div class=\"tip\">")
		if personalRenderEqual(s.INFO, "MODOK") {
			add(x("<b>"), r.lang(success), x("</b> "))
			up()
		} else if personalRenderEqual(s.INFO, "NULL") {
			add(x("<b>"), r.lang(nullTip), x("</b><br/>"))
		}
		literal("</div>")
		literal("<div class=\"subtitle\">")
		back()
		literal("</div>")
		literal("<div class=\"content\">")
		if !personalRenderEqual(s.INFO, "MODOK") {
			add(x("<form name=\"f\" action=\""), s.HTTPStart, x("bbs/smalltypelist_mod.aspx\" method=\"post\">"))
			literal("\u5206\u7c7b\u540d\u79f0\u6216\u56fe\u7247\u5730\u5740:<br/>")
			add(x("<input type=\"text\" name=\"subjectname\" value=\""), text(), x("\"/><br/>"))
			literal("\u8d2d\u4e70\u9700\u8981RMB(0\u4e3a\u5173\u95ed\u8d2d\u4e70\u529f\u80fd):<br/>")
			add(x("<input type=\"text\" name=\"ordernum\" value=\""), rank(), x("\" size=\"5\"/><br/>"))
			literal("<input type=\"hidden\" name=\"action\" value=\"gomod\" />")
			add(x("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID, x("\" />"))
			add(x("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID, x("\" />"))
			add(x("<input type=\"hidden\" name=\"id\" value=\""), s.ID, x("\" />"))
			add(x("<input type=\"hidden\" name=\"backurl\" value=\""), s.BackURL, x("\" />"))
			add(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" />"))
			add(x("<input type=\"submit\" name=\"g\" value=\""), r.lang(submit), x("\"/>"))
			literal("</form>")
		}
		literal("</div>")
		web := h.web(s.ClassID)
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", strhtml) })
			return true, r.end()
		}
		literal("<div class=\"mylink\">")
		up()
		home()
		add(h.vs())
		literal("</div>")
		r.write(func() legacy.Text { return strhtml })
	}
	// Original ERROR is appended only after the builder's last normal Write.
	add(s.ERROR)
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
