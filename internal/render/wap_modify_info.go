package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Original builder appends and Response calls retain their evaluation order.
func RenderWAPModifyInfo(s *auth.WAPModifyInfoState, p WAPModifyInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyInfoPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	ut := func(property string) legacy.Text {
		read := p.UserText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		return personalRenderMust(read(s.User, property))
	}
	unum := func(property string) legacy.Text {
		read := p.UserNumber
		if read == nil {
			read = auth.WAPUserModelAccessors().UserNumber
		}
		value := personalRenderMust(read(s.User, property))
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(format(value))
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
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("\u7528\u6237\u540d\uff1a"), ut("username"), legacy.TextFromString("<br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("\u7528\u6237ID\uff1a"), unum("userid"), legacy.TextFromString("<br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("\u6635\u79f0\uff1a"), ut("nickname"), legacy.TextFromString("<br/>"))...)
		body = append(body, legacy.TextFromString("\u6027\u522b\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<select name=\"sex"), s.R, legacy.TextFromString("\" value=\""), unum("sex"), legacy.TextFromString("\"><option value=\"1\">1_\u7537</option><option value=\"0\">0_\u5973</option></select><br/>"))...)
		body = append(body, legacy.TextFromString("\u5e74\u9f84\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"age"), s.R, legacy.TextFromString("\" value=\""), unum("age"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u8eab\u9ad8\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"shenggao"), s.R, legacy.TextFromString("\" value=\""), ut("shenggao"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u4f53\u91cd\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"tizhong"), s.R, legacy.TextFromString("\" value=\""), ut("tizhong"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u661f\u5ea7\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"xingzuo"), s.R, legacy.TextFromString("\" value=\""), ut("xingzuo"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u7231\u597d\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"aihao"), s.R, legacy.TextFromString("\" value=\""), s.AiHao, legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u5a5a\u5426\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"fenfuo"), s.R, legacy.TextFromString("\" value=\""), ut("fenfuo"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u804c\u52a1\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"zhiye"), s.R, legacy.TextFromString("\" value=\""), ut("zhiye"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u57ce\u5e02\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"city"), s.R, legacy.TextFromString("\" value=\""), ut("city"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u624b\u673a\u53f7\u7801\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"mobile"), s.R, legacy.TextFromString("\" value=\""), ut("mobile"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("QQ\u53f7\u7801\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"qq"), s.R, legacy.TextFromString("\" value=\""), s.QQ, legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("EMAIL\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"email"), s.R, legacy.TextFromString("\" value=\""), ut("email"), legacy.TextFromString("\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u4e2a\u6027\u7b7e\u540d\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"remark"), s.R, legacy.TextFromString("\" value=\""), ut("remark"), legacy.TextFromString("\" /><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyInfo.aspx\" method=\"post\" accept-charset=\"utf-8\">"))...)
		body = append(body, legacy.TextFromString("<postfield  name=\"action\"  value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"siteid\" value=\""), s.SiteID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"classid\"  value=\""), s.ClassID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield  name=\"sid\"  value=\""), s.SID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"sex\" value=\"$(sex"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"age\" value=\"$(age"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"shenggao\" value=\"$(shenggao"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"tizhong\" value=\"$(tizhong"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"xingzuo\" value=\"$(xingzuo"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"aihao\" value=\"$(aihao"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"fenfuo\" value=\"$(fenfuo"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"zhiye\" value=\"$(zhiye"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"city\" value=\"$(city"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"mobile\" value=\"$(mobile"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"qq\" value=\"$(qq"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"email\" value=\"$(email"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"remark\" value=\"$(remark"), s.R, legacy.TextFromString(")\"/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u4fee\u6539|\u4fee\u6539|Update")), legacy.TextFromString("</anchor><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">"), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), legacy.TextFromString("</a> "))...)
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
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<form name =\"f\" action=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyInfo.aspx\" method=\"post\">"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("\u7528\u6237\u540d\uff1a"), ut("username"), legacy.TextFromString("<br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("\u7528\u6237ID\uff1a"), unum("userid"), legacy.TextFromString("<br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("\u6635\u79f0\uff1a"), ut("nickname"), legacy.TextFromString("<br/>"))...)
		body = append(body, legacy.TextFromString("\u6027\u522b\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<select name=\"sex\"><option value=\""), unum("sex"), legacy.TextFromString("\">"), unum("sex"), legacy.TextFromString("</option><option value=\"1\">1_\u7537</option><option value=\"0\">0_\u5973</option></select><br/>"))...)
		body = append(body, legacy.TextFromString("\u5e74\u9f84\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"age\" value=\""), unum("age"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u8eab\u9ad8\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"shenggao\" value=\""), ut("shenggao"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u4f53\u91cd\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"tizhong\" value=\""), ut("tizhong"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u661f\u5ea7\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"xingzuo\" value=\""), ut("xingzuo"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u7231\u597d\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"aihao\" value=\""), s.AiHao, legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u5a5a\u5426\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"fenfuo\" value=\""), ut("fenfuo"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u804c\u52a1\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"zhiye\" value=\""), ut("zhiye"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u57ce\u5e02\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"city\" value=\""), ut("city"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u624b\u673a\u53f7\u7801\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"mobile\" value=\""), ut("mobile"), legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("QQ\u53f7\u7801\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"qq\" value=\""), s.QQ, legacy.TextFromString("\" maxlength=\"50\" /><br/>"))...)
		body = append(body, legacy.TextFromString("EMAIL\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"email\" value=\""), ut("email"), legacy.TextFromString("\" /><br/>"))...)
		body = append(body, legacy.TextFromString("\u4e2a\u6027\u7b7e\u540d\uff1a")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"remark\" value=\""), ut("remark"), legacy.TextFromString("\" /><br/>"))...)
		body = append(body, legacy.TextFromString("<input name=\"action\"  type=\"hidden\" value=\"gomod\" />")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input name=\"siteid\"  type=\"hidden\" value=\""), s.SiteID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input name=\"classid\"  type=\"hidden\" value=\""), s.ClassID, legacy.TextFromString("\"  />"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<input name=\"sid\"  type=\"hidden\" value=\""), s.SID, legacy.TextFromString("\"  />"))...)
		body = append(body, legacy.TextFromString("<input type=\"submit\" id=\"submit\" name=\"submit\" value=\"\u4fee \u6539\" /><br/>")...)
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
