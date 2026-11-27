package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Keep the original builder writes and state-backed form values live.
func RenderWAPModifyHead(s *auth.WAPModifyHeadState, p WAPModifyHeadRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyHeadPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	index := func(source, pattern legacy.Text) int {
		if source == nil {
			personalRenderNull()
		}
		if pattern == nil {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentNullException"}})
		}
		r.need(p.IndexOf != nil)
		return personalRenderMust(p.IndexOf(source, pattern))
	}
	toInt64 := func(value legacy.Text) int64 {
		if p.ConvertInt64 != nil {
			return personalRenderMust(p.ConvertInt64(value))
		}
		if value == nil {
			return 0
		}
		return personalRenderMust(legacy.ParseCLRInt64ZhCN(value))
	}
	intText := func(value int64) legacy.Text {
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(format(value))
	}
	r.write(func() legacy.Text {
		return h.top(r.lang(legacy.TextFromString("\u4fee\u6539\u6211\u7684\u5934\u50cf|\u4fee\u6539\u6211\u7684\u5934\u50cf|Change My Avatar")))
	})
	body := legacy.Text{}
	if personalRenderEqual(s.Ver, "1") {
		body = append(body, legacy.TextFromString("<p>")...)
		if !personalRenderEqual(s.ERROR, "") {
			body = append(body, s.ERROR...)
			body = append(body, legacy.TextFromString("<br/>")...)
		}
		if personalRenderEqual(s.INFO, "OK") {
			body = append(body, legacy.TextFromString("<b>\u66f4\u65b0\u6210\u529f\uff01</b>")...)
			body = append(body, legacy.TextFromString("<br/>")...)
		} else if personalRenderEqual(s.INFO, "NULL") {
			body = append(body, legacy.TextFromString("<b>\u4e0d\u80fd\u4e3a\u7a7a\uff01</b>")...)
			body = append(body, legacy.TextFromString("<br/>")...)
		}
		body = append(body, legacy.TextFromString("\u6211\u73b0\u5728\u7684\u5934\u50cf\uff1a<br/>")...)
		if index(s.ToHeadImg, legacy.TextFromString("/")) > 0 {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), s.ToHeadImg), legacy.TextFromString("\" alt=\"\u5934\u50cf\" /><br/>"))...)
		} else {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("bbs/head/")), s.ToHeadImg), legacy.TextFromString("\" alt=\"\u5934\u50cf\" /><br/>"))...)
		}
		body = append(body, legacy.TextFromString("<b>A.\u9009\u62e9\u7cfb\u7edf\u5934\u50cf\uff1a</b><br/>")...)
		if personalRenderEqual(s.SysImg, "") {
			s.SysImg = legacy.TextFromString("1")
		}
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("bbs/head/")), s.SysImg), legacy.TextFromString(".gif\" alt=\"\u5934\u50cf\" /><br/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=1&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u7537</a> "))...)
		body = append(body, legacy.TextFromString("&nbsp;&nbsp;")...)
		if toInt64(s.SysImg) > 1 && toInt64(s.SysImg) < 64 {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=")), intText((toInt64(s.SysImg)-1))), legacy.TextFromString("&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u4e0a\u4e00\u5f20</a> &nbsp;&nbsp;"))...)
		}
		if toInt64(s.SysImg) < 63 {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=")), intText((toInt64(s.SysImg)+1))), legacy.TextFromString("&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u4e0b\u4e00\u5f20</a> &nbsp;&nbsp;"))...)
		}
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=63&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u5973</a> <br />"))...)
		body = append(body, legacy.TextFromString("<b>B.\u81ea\u5b9a\u4e49\u7167\u7247\u5730\u5740\uff1a</b><br/>")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(s.HTTPStart, legacy.TextFromString("<input type=\"text\" name=\"toheadimg")), s.R), legacy.TextFromString("\" /><br/>"))...)
		body = append(body, legacy.TextFromString("(\u65b9\u6cd5\u4e00:\u8bba\u575b\u4e0a\u4f20\u76f8\u7247\u4f8b\u8f93\u5165:bbs/upload/123.gif)<br/>")...)
		body = append(body, legacy.TextFromString("(\u65b9\u6cd5\u4e8c:\u76f8\u518c\u4e0a\u4f20\u540e\uff0c\u76f4\u63a5\u8bbe\u4e3a\u5934\u50cf)<br/>")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart), legacy.TextFromString("bbs/ModifyHead.aspx\" method=\"post\" accept-charset=\"utf-8\">"))...)
		body = append(body, legacy.TextFromString("<postfield  name=\"action\"  value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"classid\"  value=\""), s.ClassID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"sid\"  value=\""), s.SID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"sysimg\"  value=\""), s.SysImg), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"toheadimg\" value=\"$(toheadimg"), s.R), legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u4fee\u6539|\u4fee\u6539|Update"))), legacy.TextFromString("</anchor><br/>"))...)
		body = append(body, legacy.TextFromString("<br />")...)
		body = append(body, legacy.TextFromString("\u6ce8\u610f\uff1a\u4f18\u5148\u7ea7\u6700\u9ad8\u4e3aB(7\u4e2a\u5b57\u7b26\u4ee5\u4e0a)\u3002<br/>")...)
		body = append(body, legacy.TextFromString("\u5982\u679c\u8981\u9009A\u4e2d\u5934\u50cf\u8981\u4fdd\u8bc1B\u4e2d\u7684\u8f93\u5165\u6846\u662f\u7a7a\u7684\uff01<br/>")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set"))), legacy.TextFromString("</a> "))...)
		body = append(body, h.vs()...)
		body = append(body, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return body })
	} else {
		body = append(body, legacy.TextFromString("<div class=\"title\">\u4fee\u6539\u6211\u7684\u5934\u50cf</div>")...)
		if !personalRenderEqual(s.ERROR, "") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, s.ERROR...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		if personalRenderEqual(s.INFO, "OK") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u66f4\u65b0\u6210\u529f\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		} else if personalRenderEqual(s.INFO, "NULL") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u4e0d\u80fd\u4e3a\u7a7a\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		body = append(body, legacy.TextFromString("<div class=\"content\">")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<form name =\"f\" action=\""), s.HTTPStart), legacy.TextFromString("bbs/ModifyHead.aspx\" method=\"post\">"))...)
		body = append(body, legacy.TextFromString("\u6211\u73b0\u5728\u7684\u5934\u50cf\uff1a<br/>")...)
		if index(s.ToHeadImg, legacy.TextFromString("/")) > 0 {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), s.ToHeadImg), legacy.TextFromString("\" alt=\"\u5934\u50cf\" /><br/>"))...)
		} else {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("bbs/head/")), s.ToHeadImg), legacy.TextFromString("\" alt=\"\u5934\u50cf\" /><br/>"))...)
		}
		body = append(body, legacy.TextFromString("<b>A.\u9009\u62e9\u7cfb\u7edf\u5934\u50cf\uff1a</b><br/>")...)
		if personalRenderEqual(s.SysImg, "") {
			s.SysImg = legacy.TextFromString("1")
		}
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("bbs/head/")), s.SysImg), legacy.TextFromString(".gif\" alt=\"\u5934\u50cf\" /><br/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=1&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u7537</a> "))...)
		body = append(body, legacy.TextFromString("&nbsp;&nbsp;")...)
		if toInt64(s.SysImg) > 1 && toInt64(s.SysImg) < 64 {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=")), intText((toInt64(s.SysImg)-1))), legacy.TextFromString("&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u4e0a\u4e00\u5f20</a> &nbsp;&nbsp;"))...)
		}
		if toInt64(s.SysImg) < 63 {
			body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=")), intText((toInt64(s.SysImg)+1))), legacy.TextFromString("&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u4e0b\u4e00\u5f20</a> &nbsp;&nbsp;"))...)
		}
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyhead.aspx?sysimg=63&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u5973</a> <br />"))...)
		body = append(body, legacy.TextFromString("<b>B.\u81ea\u5b9a\u4e49\u7167\u7247\u5730\u5740\uff1a</b><br/>")...)
		body = append(body, bookReplyRenderConcat(s.HTTPStart, legacy.TextFromString("<input type=\"text\" name=\"toheadimg\" /><br/>"))...)
		body = append(body, legacy.TextFromString("(\u65b9\u6cd5\u4e00:\u8bba\u575b\u4e0a\u4f20\u76f8\u7247\u4f8b\u8f93\u5165:bbs/upload/123.gif)<br/>")...)
		body = append(body, legacy.TextFromString("(\u65b9\u6cd5\u4e8c:\u76f8\u518c\u4e0a\u4f20\u540e\uff0c\u76f4\u63a5\u8bbe\u4e3a\u5934\u50cf)<br/>")...)
		body = append(body, legacy.TextFromString("<input name=\"action\"  type=\"hidden\" value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"siteid\"  type=\"hidden\" value=\""), s.SiteID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"classid\"  type=\"hidden\" value=\""), s.ClassID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"sysimg\"  type=\"hidden\" value=\""), s.SysImg), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"sid\"  type=\"hidden\" value=\""), s.SID), legacy.TextFromString("\"  />"))...)
		body = append(body, legacy.TextFromString("<input type=\"submit\" id=\"submit\" name=\"submit\" value=\"\u4fee \u6539\" /><br/>")...)
		body = append(body, legacy.TextFromString("</form>")...)
		body = append(body, legacy.TextFromString("<br />")...)
		body = append(body, legacy.TextFromString("\u6ce8\u610f\uff1a\u4f18\u5148\u7ea7\u6700\u9ad8\u4e3aB(7\u4e2a\u5b57\u7b26\u4ee5\u4e0a)\u3002<br/>")...)
		body = append(body, legacy.TextFromString("\u5982\u679c\u8981\u9009A\u4e2d\u5934\u50cf\u8981\u4fdd\u8bc1B\u4e2d\u7684\u8f93\u5165\u6846\u662f\u7a7a\u7684\uff01<br/>")...)
		body = append(body, legacy.TextFromString("</div>")...)
		web := h.web(s.ClassID)
		body = append(body, legacy.TextFromString("<div class=\"mylink\">")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set"))), legacy.TextFromString("</a> "))...)
		if personalRenderEqual(web, "") {
			body = append(body, h.vs()...)
		}
		body = append(body, legacy.TextFromString("</div>")...)
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text {
				return personalRenderReplace(r.convert(web), "[view]", append(legacy.Text{}, body...))
			})
			return true, r.end()
		}
		r.write(func() legacy.Text { return body })
	}
	r.write(func() legacy.Text { return h.down() })
	return false, nil
}
