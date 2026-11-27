package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Original builder appends and Response calls retain their evaluation order.
func RenderWAPModifyPW(s *auth.WAPModifyPWState, p WAPModifyPWRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyPWPending)
	h := wapProfileRenderHelpers{r: r, p: p}
	r.write(func() legacy.Text {
		return h.top(r.lang(legacy.TextFromString("\u4fee\u6539\u6211\u7684\u5bc6\u7801|\u4fee\u6539\u6211\u7684\u5bc6\u7801|Change My Password")))
	})
	body := legacy.Text{}
	if personalRenderEqual(s.Ver, "1") {
		body = append(body, legacy.TextFromString("<p>")...)
		if !personalRenderEqual(s.ERROR, "") {
			body = append(body, s.ERROR...)
			body = append(body, legacy.TextFromString("<br/>")...)
		}
		if personalRenderEqual(s.INFO, "OK") {
			body = append(body, legacy.TextFromString("<b>\u66f4\u65b0\u6210\u529f\uff01\u8bf7\u8fd4\u56de\u91cd\u65b0\u767b\u5f55\uff01</b>")...)
			body = append(body, legacy.TextFromString("<br/>")...)
		} else if personalRenderEqual(s.INFO, "NULL") {
			body = append(body, legacy.TextFromString("<b>\u4e0d\u80fd\u4e3a\u7a7a\uff01</b>")...)
			body = append(body, legacy.TextFromString("<br/>")...)
		} else if personalRenderEqual(s.INFO, "OLDERR") {
			body = append(body, legacy.TextFromString("<b>\u539f\u5bc6\u7801\u9519\u8bef\uff01</b>")...)
			body = append(body, legacy.TextFromString("<br/>")...)
		} else if personalRenderEqual(s.INFO, "TWOERR") {
			body = append(body, legacy.TextFromString("<b>\u539f\u5bc6\u7801\u548c\u65e7\u5bc6\u7801\u4e0d\u4e00\u6837\uff01</b>")...)
			body = append(body, legacy.TextFromString("<br/>")...)
		}
		body = append(body, legacy.TextFromString("\u539f\u5bc6\u7801\uff1a<br />")...)
		body = append(body, legacy.TextFromString("<input type=\"password\" name=\"txtoldPW\"  maxlength=\"50\" /><br/>")...)
		body = append(body, legacy.TextFromString("\u65b0\u5bc6\u7801\uff1a<br />")...)
		body = append(body, legacy.TextFromString("<input type=\"password\" name=\"txtnewPW\"  maxlength=\"50\" /><br/>")...)
		body = append(body, legacy.TextFromString("\u786e\u8ba4\u65b0\u5bc6\u7801\uff1a<br />")...)
		body = append(body, legacy.TextFromString("<input type=\"password\" name=\"txtrePW\"  maxlength=\"50\" /><br/>")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyPW.aspx\" method=\"post\" accept-charset=\"utf-8\">"))...)
		body = append(body, legacy.TextFromString("<postfield  name=\"action\"  value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"siteid\" value=\""), s.SiteID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"classid\"  value=\""), s.ClassID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"sid\"  value=\""), s.SID, legacy.TextFromString("\"  />"))...)
		body = append(body, legacy.TextFromString("<postfield name=\"txtoldPW\" value=\"$(txtoldPW)\"/>")...)
		body = append(body, legacy.TextFromString("<postfield name=\"txtnewPW\" value=\"$(txtnewPW)\"/>")...)
		body = append(body, legacy.TextFromString("<postfield name=\"txtrePW\" value=\"$(txtrePW)\"/>")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u4fee\u6539|\u4fee\u6539|Update")), legacy.TextFromString("</anchor><br/>"))...)
		body = append(body, legacy.TextFromString("\u6ce8\u610f\uff1a\u4fee\u6539\u5bc6\u7801\u540e\uff0c\u65e7\u4e66\u7b7e\u5730\u5740\u5c06\u65e0\u6548\uff0c\u8bf7\u767b\u5f55\u540e\u91cd\u65b0\u52a0\u5165\u4e66\u7b7e\uff01<br/>")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">"), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), legacy.TextFromString("</a> "))...)
		body = append(body, h.vs()...)
		body = append(body, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return body })
	} else {
		body = append(body, legacy.TextFromString("<div class=\"title\">\u4fee\u6539\u6211\u7684\u5bc6\u7801</div>")...)
		if !personalRenderEqual(s.ERROR, "") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, s.ERROR...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		if personalRenderEqual(s.INFO, "OK") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u66f4\u65b0\u6210\u529f\uff01\u8bf7\u8fd4\u56de\u91cd\u65b0\u767b\u5f55\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		} else if personalRenderEqual(s.INFO, "NULL") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u4e0d\u80fd\u4e3a\u7a7a\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		} else if personalRenderEqual(s.INFO, "OLDERR") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u539f\u5bc6\u7801\u9519\u8bef\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		} else if personalRenderEqual(s.INFO, "TWOERR") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u539f\u5bc6\u7801\u548c\u65e7\u5bc6\u7801\u4e0d\u4e00\u6837\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		body = append(body, legacy.TextFromString("<div class=\"content\">")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<form name =\"f\" action=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyPW.aspx\" method=\"post\">"))...)
		body = append(body, legacy.TextFromString("<input name=\"action\"  type=\"hidden\" value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input name=\"siteid\"  type=\"hidden\" value=\""), s.SiteID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input name=\"classid\"  type=\"hidden\" value=\""), s.ClassID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input name=\"sid\"  type=\"hidden\" value=\""), s.SID, legacy.TextFromString("\"  />"))...)
		body = append(body, legacy.TextFromString("\u539f\u5bc6\u7801\uff1a<br />")...)
		body = append(body, legacy.TextFromString("<input type=\"password\" name=\"txtoldPW\"  maxlength=\"50\" /><br/>")...)
		body = append(body, legacy.TextFromString("\u65b0\u5bc6\u7801\uff1a<br />")...)
		body = append(body, legacy.TextFromString("<input type=\"password\" name=\"txtnewPW\"  maxlength=\"50\" /><br/>")...)
		body = append(body, legacy.TextFromString("\u786e\u8ba4\u65b0\u5bc6\u7801\uff1a<br />")...)
		body = append(body, legacy.TextFromString("<input type=\"password\" name=\"txtrePW\"  maxlength=\"50\" /><br/>")...)
		body = append(body, legacy.TextFromString("<input type=\"submit\" id=\"submit\" name=\"submit\" value=\"\u4fee \u6539\" /><br/><br/>")...)
		body = append(body, legacy.TextFromString("\u6ce8\u610f\uff1a\u4fee\u6539\u5bc6\u7801\u540e\uff0c\u65e7\u4e66\u7b7e\u5730\u5740\u5c06\u65e0\u6548\uff0c\u8bf7\u767b\u5f55\u540e\u91cd\u65b0\u52a0\u5165\u4e66\u7b7e\uff01")...)
		body = append(body, legacy.TextFromString("</form>")...)
		body = append(body, legacy.TextFromString("</div>")...)
		web := h.web(s.ClassID)
		body = append(body, legacy.TextFromString("<div class=\"mylink\">")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">"), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), legacy.TextFromString("</a> "))...)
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
