package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Original builder appends and Response calls retain their evaluation order.
func RenderWAPModifyUserInfo(s *auth.WAPModifyUserInfoState, p WAPModifyUserInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyUserInfoPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode, ua: p.UA}
	body := legacy.Text{}
	r.write(func() legacy.Text {
		return h.top(r.lang(legacy.TextFromString("\u4fee\u6539\u6211\u7684\u8d44\u6599|\u4fee\u6539\u6211\u7684\u8cc7\u6599|Modify my information")))
	})
	if personalRenderEqual(s.Ver, "1") {
		body = append(body, legacy.TextFromString("<p align=\"left\">")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyPW.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">01.\u4fee\u6539\u6211\u7684\u5bc6\u7801</a> <br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyNick.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">02.\u4fee\u6539\u6211\u7684\u6635\u79f0</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyHead.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">03.\u4fee\u6539\u6211\u7684\u5934\u50cf</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyRemark.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">04.\u4fee\u6539\u4e2a\u6027\u7b7e\u540d</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyInfo.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">05.\u4fee\u6539\u8be6\u7ec6\u8d44\u6599</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyCard.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">06.\u4fee\u6539\u6211\u7684\u540d\u7247</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyUserFriends.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">07.\u4fee\u6539\u4ea4\u53cb\u8d44\u6599</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("wapstyle/mobileua.html?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("&amp;backurl="), h.url(bookReplyRenderConcat(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)), legacy.TextFromString("\">08.\u4fee\u6539\u624b\u673a\u578b\u53f7</a>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<br />"), r.convert(h.userAgent(s.MyUA, s.Ver, s.Lang, s.SID, 1)))...)
		body = append(body, legacy.TextFromString("<br/>----------<br/>")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/userinfomore.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;touserid="), s.UserID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("&amp;backurl="), h.url(bookReplyRenderConcat(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)), legacy.TextFromString("\">\u6d4f\u89c8\u6211\u7684\u4e2a\u4eba\u8d44\u6599</a>"))...)
		body = append(body, legacy.TextFromString("<br/>----------<br/>")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("myfile.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("wapindex.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">\u8fd4\u56de\u9996\u9875</a>\t"))...)
		body = append(body, h.vs()...)
		body = append(body, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return body })
	} else {
		body = append(body, legacy.TextFromString("<div class=\"title\">\u4fee\u6539\u6211\u7684\u8d44\u6599</div>")...)
		body = append(body, legacy.TextFromString("<div class=\"content\">")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyPW.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">01.\u4fee\u6539\u6211\u7684\u5bc6\u7801</a> <br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyNick.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">02.\u4fee\u6539\u6211\u7684\u6635\u79f0</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyHead.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">03.\u4fee\u6539\u6211\u7684\u5934\u50cf</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyRemark.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">04.\u4fee\u6539\u4e2a\u6027\u7b7e\u540d</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyInfo.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">05.\u4fee\u6539\u8be6\u7ec6\u8d44\u6599</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyCard.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">06.\u4fee\u6539\u6211\u7684\u540d\u7247</a><br/>"))...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/ModifyUserFriends.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">07.\u4fee\u6539\u4ea4\u53cb\u8d44\u6599</a><br/>"))...)
		if !p.LatestLayoutOnly {
			body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("wapstyle/mobileua.html?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("&amp;backurl="), h.url(bookReplyRenderConcat(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)), legacy.TextFromString("\">08.\u4fee\u6539\u624b\u673a\u578b\u53f7</a>"))...)
			body = append(body, bookReplyRenderConcat(legacy.TextFromString("<br />"), r.convert(h.userAgent(s.MyUA, s.Ver, s.Lang, s.SID, 1)))...)
		}
		body = append(body, legacy.TextFromString("</div>")...)
		body = append(body, legacy.TextFromString("<div class=\"subtitle\">")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("bbs/userinfomore.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;touserid="), s.UserID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("&amp;backurl="), h.url(bookReplyRenderConcat(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)), legacy.TextFromString("\">\u6d4f\u89c8\u6211\u7684\u4e2a\u4eba\u8d44\u6599</a>"))...)
		body = append(body, legacy.TextFromString("</div>")...)
		web := h.web(s.ClassID)
		body = append(body, legacy.TextFromString("<div class=\"mylink\">")...)
		body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("myfile.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))...)
		if personalRenderEqual(web, "") {
			body = append(body, bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("wapindex.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">\u8fd4\u56de\u9996\u9875</a>\t"))...)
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
