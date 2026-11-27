package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Keep the original builder writes and state-backed form values live.
func RenderWAPModifyRemark(s *auth.WAPModifyRemarkState, p WAPModifyRemarkRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyRemarkPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	ut := func(property string) legacy.Text {
		read := p.UserText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		return personalRenderMust(read(s.User, property))
	}
	r.write(func() legacy.Text {
		return h.top(r.lang(legacy.TextFromString("\u4fee\u6539\u8be6\u7ec6\u8d44\u6599|\u4fee\u6539\u8be6\u7ec6\u8d44\u6599|Modify Details")))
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
		}
		body = append(body, legacy.TextFromString("\u6211\u7684\u4e2a\u6027\u7b7e\u540d\uff1a<br/>")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"remark"), s.R), legacy.TextFromString("\" value=\"")), ut("remark")), legacy.TextFromString("\" /><br/>"))...)
		body = append(body, legacy.TextFromString("(50\u5b57\u5185)<br/>")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart), legacy.TextFromString("bbs/ModifyRemark.aspx\" method=\"post\" accept-charset=\"utf-8\">"))...)
		body = append(body, legacy.TextFromString("<postfield  name=\"action\"  value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"classid\"  value=\""), s.ClassID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"sid\"  value=\""), s.SID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"remark\" value=\"$(remark"), s.R), legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u4fee\u6539|\u4fee\u6539|Update"))), legacy.TextFromString("</anchor><br/>"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set"))), legacy.TextFromString("</a> "))...)
		body = append(body, h.vs()...)
		body = append(body, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return body })
	} else {
		body = append(body, legacy.TextFromString("<div class=\"title\">\u4fee\u6539\u6211\u7684\u8d44\u6599</div>")...)
		if !personalRenderEqual(s.ERROR, "") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, s.ERROR...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		if personalRenderEqual(s.INFO, "OK") {
			body = append(body, legacy.TextFromString("<div class=\"tip\">")...)
			body = append(body, legacy.TextFromString("<b>\u66f4\u65b0\u6210\u529f\uff01</b>")...)
			body = append(body, legacy.TextFromString("</div>")...)
		}
		body = append(body, legacy.TextFromString("<div class=\"content\">")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<form name =\"f\" action=\""), s.HTTPStart), legacy.TextFromString("bbs/ModifyRemark.aspx\" method=\"post\">"))...)
		body = append(body, legacy.TextFromString("\u6211\u7684\u4e2a\u6027\u7b7e\u540d\uff1a<br/>")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"remark\" value=\""), ut("remark")), legacy.TextFromString("\" /><br/>"))...)
		body = append(body, legacy.TextFromString("(50\u5b57\u5185)<br/>")...)
		body = append(body, legacy.TextFromString("<input name=\"action\"  type=\"hidden\" value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"siteid\"  type=\"hidden\" value=\""), s.SiteID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"classid\"  type=\"hidden\" value=\""), s.ClassID), legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input name=\"sid\"  type=\"hidden\" value=\""), s.SID), legacy.TextFromString("\"  />"))...)
		body = append(body, legacy.TextFromString("<input type=\"submit\" id=\"submit\" name=\"submit\" value=\"\u4fee \u6539\" /><br/>")...)
		body = append(body, legacy.TextFromString("</form>")...)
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
