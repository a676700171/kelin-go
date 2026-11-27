package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Keep the original builder writes and state-backed form values live.
func RenderWAPModifyNick(s *auth.WAPModifyNickState, p WAPModifyNickRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyNickPending)
	h := wapProfileRenderHelpers{r: r, p: p}
	r.write(func() legacy.Text {
		return h.top(r.lang(legacy.TextFromString("\u4fee\u6539\u6211\u7684\u6635\u79f0|\u4fee\u6539\u6211\u7684\u6635\u79f0|Change My NickName")))
	})
	body := legacy.Text{}
	if personalRenderEqual(s.Ver, "1") {
		body = append(body, legacy.TextFromString("<p>")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))...)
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
		} else if personalRenderEqual(s.INFO, "HASEXIST") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u672c\u7f51\u7ad9\u4e2d\u6b64\u6635\u79f0\u5df2\u5b58\u5728\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		body = append(body, legacy.TextFromString("\u65b0\u6635\u79f0\uff1a<br />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"tonickname"), s.R), legacy.TextFromString("\" value=\"")), s.ToNickname), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart), legacy.TextFromString("bbs/ModifyNick.aspx\" method=\"post\" accept-charset=\"utf-8\">"))...)
		body = append(body, legacy.TextFromString("<postfield  name=\"action\"  value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"classid\"  value=\""), s.ClassID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"sid\"  value=\""), s.SID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"backurl\"  value=\""), s.BackURL), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"tonickname\" value=\"$(tonickname"), s.R), legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u4fee\u6539|\u4fee\u6539|Update"))), legacy.TextFromString("</anchor><br/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set"))), legacy.TextFromString("</a> "))...)
		body = append(body, h.vs()...)
		body = append(body, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return body })
	} else {
		body = append(body, legacy.TextFromString("<div class=\"title\">\u4fee\u6539\u6211\u7684\u6635\u79f0</div>")...)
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
		} else if personalRenderEqual(s.INFO, "HASEXIST") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u672c\u7f51\u7ad9\u4e2d\u6b64\u6635\u79f0\u5df2\u5b58\u5728\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		body = append(body, legacy.TextFromString("<div class=\"content\">")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<Form name=\"f\" action=\""), s.HTTPStart), legacy.TextFromString("bbs/ModifyNick.aspx\" method=\"post\">"))...)
		body = append(body, legacy.TextFromString("<input name=\"action\"  type=\"hidden\" value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"siteid\"  type=\"hidden\" value=\""), s.SiteID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"classid\"  type=\"hidden\" value=\""), s.ClassID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"sid\"  type=\"hidden\" value=\""), s.SID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"backurl\"  type=\"hidden\" value=\""), s.BackURL), legacy.TextFromString("\"  />"))...)
		body = append(body, legacy.TextFromString("\u65b0\u6635\u79f0\uff1a<br />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"tonickname\" value=\""), s.ToNickname), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("<input type=\"submit\" id=\"submit\" name=\"submit\" value=\"\u4fee \u6539\" /><br/>")...)
		body = append(body, legacy.TextFromString("</Form>")...)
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
	r.literal("\r\n\r\n\r\n\r\n")
	return false, nil
}
