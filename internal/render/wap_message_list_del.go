package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Keep the original raw form values and per-page custom WEB boundary.
func RenderWAPMessageListDel(s *auth.WAPMessageListDelState, p WAPMessageListDelRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPMessageListDelPending)
	h := wapPrivateMessageRenderHelpers{r: r, c: wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}, p: p}
	r.literal("\r\n")
	msgbox := legacy.TextFromString("")
	_ = msgbox
	actionstr := legacy.TextFromString("")
	_ = actionstr
	if personalRenderEqual(s.Types, "0") {
		msgbox = legacy.TextFromString("\u6536\u4ef6\u7bb1|\u6536\u4ef6\u7bb1|Receive")
	} else {
		msgbox = legacy.TextFromString("\u53d1\u4ef6\u7bb1|\u53d1\u4ef6\u7bb1|Send")
	}
	strhtml := legacy.Text{}
	r.write(func() legacy.Text { return h.c.top(r.lang(legacy.TextFromString("\u5220\u9664|\u5220\u9664|delete"))) })
	if personalRenderEqual(s.Ver, "1") {
		strhtml = append(strhtml, legacy.TextFromString("<p>")...)
		strhtml = append(strhtml, s.ERROR...)
		if personalRenderEqual(s.INFO, "") {
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_del.aspx?action=go")), s.Action), legacy.TextFromString("&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;id=")), s.ID), legacy.TextFromString("&amp;page=")), s.Page), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u55ce\uff1f\u662f\uff01|Are you sure? YES"))), legacy.TextFromString("</a><br/>"))...)
		} else {
			if personalRenderEqual(s.INFO, "OK") {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>"), r.lang(legacy.TextFromString("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!"))), legacy.TextFromString("</b><br/>"))...)
			}
		}
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), s.Page), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u4e0a\u7ea7</a>"))...)
		strhtml = append(strhtml, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return strhtml })
	} else {
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<div class=\"title\">"), r.lang(legacy.TextFromString("\u5220\u9664|\u5220\u9664|delete"))), legacy.TextFromString("</div>"))...)
		strhtml = append(strhtml, s.ERROR...)
		strhtml = append(strhtml, legacy.TextFromString("<div class=\"tip\">")...)
		if personalRenderEqual(s.INFO, "") {
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_del.aspx?action=go")), s.Action), legacy.TextFromString("&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;id=")), s.ID), legacy.TextFromString("&amp;page=")), s.Page), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u55ce\uff1f\u662f\uff01|Are you sure? YES"))), legacy.TextFromString("</a><br/>"))...)
		} else {
			if personalRenderEqual(s.INFO, "OK") {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>"), r.lang(legacy.TextFromString("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!"))), legacy.TextFromString("</b><br/>"))...)
			}
		}
		strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		strhtml = append(strhtml, legacy.TextFromString("<div class=\"mylink\">")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), s.Page), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u4e0a\u7ea7</a>"))...)
		strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		isWebHtml := h.c.web(s.ClassID)
		_ = isWebHtml
		if !personalRenderEqual(isWebHtml, "") {
			r.clear()
			r.write(func() legacy.Text {
				return personalRenderReplace(r.convert(isWebHtml), "[view]", append(legacy.Text{}, strhtml...))
			})
			return true, r.end()
		}
		r.write(func() legacy.Text { return strhtml })
	}
	r.write(func() legacy.Text { return h.c.down() })
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
