package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Preserve every live model/list access and original Response boundary.
func RenderWAPMessageList(s *auth.WAPMessageListState, p WAPMessageListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPMessageListPending)
	h := wapPrivateMessageRenderHelpers{r: r, c: wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}, p: p}
	msgbox := legacy.TextFromString("")
	if personalRenderEqual(s.Types, "0") {
		msgbox = legacy.TextFromString("\u6536\u4ef6\u7bb1|\u6536\u4ef6\u7bb1|Receive")
	} else {
		msgbox = legacy.TextFromString("\u53d1\u4ef6\u7bb1|\u53d1\u4ef6\u7bb1|Send")
	}
	strhtml := legacy.Text{}
	r.write(func() legacy.Text { return h.c.top(r.lang(msgbox)) })
	if personalRenderEqual(s.Ver, "1") {
		strhtml = append(strhtml, legacy.TextFromString("<p align=\"left\">")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u53d1\u77ed\u4fe1\u606f</a>-"))...)
		if personalRenderEqual(s.Types, "0") {
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=2&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u53d1\u4ef6\u7bb1|\u53d1\u4ef6\u7bb1|Send"))), legacy.TextFromString("</a><br/>"))...)
		} else {
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=0&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u6536\u4ef6\u7bb1|\u6536\u4ef6\u7bb1|Receive"))), legacy.TextFromString("</a><br/>"))...)
		}
		strhtml = append(strhtml, legacy.TextFromString("---------<br/>")...)
		strhtml = append(strhtml, s.LinkTOP...)
		for i := 0; (s.List != nil) && (i < h.count(s.List)); i++ {
			s.Index = (s.Index + s.KK)
			strhtml = append(strhtml, bookReplyRenderConcat(h.intText(int64(s.Index)), legacy.TextFromString("."))...)
			if h.length(h.text(h.item(s.List, i), "title")) > 20 {
				h.setText(h.item(s.List, i), "title", bookReplyRenderConcat(h.substring(h.text(h.item(s.List, i), "title"), 0, 20), legacy.TextFromString("...")))
			}
			if h.number(h.item(s.List, i), "issystem") == int64(1) {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("NetImages/msg.png\" alt=\"\u7cfb\u7edf\"/>"))...)
			}
			if h.number(h.item(s.List, i), "isnew") == int64(1) {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("NetImages/new.gif\" alt=\"\u65b0\"/>"))...)
			}
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_view.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;id=")), h.intText(int64(h.number(h.item(s.List, i), "id")))), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;key=")), h.encode(s.Key)), legacy.TextFromString("&amp;page=")), h.intText(int64(s.CurrentPage))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), h.text(h.item(s.List, i), "title")), legacy.TextFromString("</a>\u6765\u81ea")), h.text(h.item(s.List, i), "nickname")), legacy.TextFromString("[<a href=\"")), s.HTTPStart), legacy.TextFromString("bbs/messagelist_del.aspx?action=del&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;id=")), h.intText(int64(h.number(h.item(s.List, i), "id")))), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), h.intText(int64(s.CurrentPage))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u5220</a>]<br/>(")), h.dateText(h.date(h.item(s.List, i), "addtime"))), legacy.TextFromString(")<br/>"))...)
		}
		if s.List == nil {
			strhtml = append(strhtml, legacy.TextFromString("\u6682\u65e0\u77ed\u4fe1\uff01<br/>")...)
		}
		strhtml = append(strhtml, s.LinkURL...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"key\" value=\""), s.Key), legacy.TextFromString("\" size=\"8\"/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx\" method=\"get\" accept-charset=\"utf-8\">"))...)
		strhtml = append(strhtml, legacy.TextFromString("<postfield name=\"action\" value=\"class\" />")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"classid\" value=\""), s.ClassID), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, legacy.TextFromString("<postfield name=\"key\" value=\"$(key)\" />")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"backurl\" value=\""), s.BackURL), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"types\" value=\""), s.Types), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"sid\" value=\""), s.SID), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u641c\u7d22|\u641c\u7d22|Search"))), legacy.TextFromString("</anchor><br/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_del.aspx?action=delall&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), h.intText(int64(s.CurrentPage))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u6e05\u7a7a")), r.lang(msgbox)), legacy.TextFromString("</a><br/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("wapindex.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=0&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u9996\u9875</a>"))...)
		strhtml = append(strhtml, h.c.vs()...)
		strhtml = append(strhtml, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return strhtml })
	} else {
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<div class=\"title\">"), r.lang(msgbox)), legacy.TextFromString("</div>"))...)
		strhtml = append(strhtml, legacy.TextFromString("<div class=\"subtitle\">")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<form name=\"f\" action=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx\" method=\"post\">"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("\u5173\u952e\u5b57:<input type=\"text\" name=\"key\" value=\""), s.Key), legacy.TextFromString("\" size=\"8\"/>"))...)
		strhtml = append(strhtml, legacy.TextFromString("<input type=\"hidden\" name=\"action\" value=\"class\" />")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"backurl\" value=\""), s.BackURL), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"types\" value=\""), s.Types), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"sid\" value=\""), s.SID), legacy.TextFromString("\" />"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"submit\" name=\"g\" value=\""), r.lang(legacy.TextFromString("\u641c\u7d22|\u641c\u7d22|Search"))), legacy.TextFromString("\"/><br/>"))...)
		strhtml = append(strhtml, legacy.TextFromString("</form>")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u53d1\u77ed\u4fe1\u606f</a>-"))...)
		if personalRenderEqual(s.Types, "0") {
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=2&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u53d1\u4ef6\u7bb1|\u53d1\u4ef6\u7bb1|Send"))), legacy.TextFromString("</a><br/>"))...)
		} else {
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=0&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u6536\u4ef6\u7bb1|\u6536\u4ef6\u7bb1|Receive"))), legacy.TextFromString("</a>"))...)
		}
		strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		strhtml = append(strhtml, s.LinkTOP...)
		for i := 0; (s.List != nil) && (i < h.count(s.List)); i++ {
			if (i % 2) == 0 {
				strhtml = append(strhtml, legacy.TextFromString("<div class=\"line1\">")...)
			} else {
				strhtml = append(strhtml, legacy.TextFromString("<div class=\"line2\">")...)
			}
			s.Index = (s.Index + s.KK)
			strhtml = append(strhtml, bookReplyRenderConcat(h.intText(int64(s.Index)), legacy.TextFromString("."))...)
			if h.length(h.text(h.item(s.List, i), "title")) > 20 {
				h.setText(h.item(s.List, i), "title", bookReplyRenderConcat(h.substring(h.text(h.item(s.List, i), "title"), 0, 20), legacy.TextFromString("...")))
			}
			if h.number(h.item(s.List, i), "issystem") == int64(1) {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("NetImages/msg.png\" alt=\"\u7cfb\u7edf\"/>"))...)
			}
			if h.number(h.item(s.List, i), "isnew") == int64(1) {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<img src=\""), s.HTTPStart), legacy.TextFromString("NetImages/new.gif\" alt=\"\u65b0\"/>"))...)
			}
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_view.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;id=")), h.intText(int64(h.number(h.item(s.List, i), "id")))), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;key=")), h.encode(s.Key)), legacy.TextFromString("&amp;page=")), h.intText(int64(s.CurrentPage))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), h.text(h.item(s.List, i), "title")), legacy.TextFromString("</a>\u6765\u81ea")), h.text(h.item(s.List, i), "nickname")), legacy.TextFromString("[<a href=\"")), s.HTTPStart), legacy.TextFromString("bbs/messagelist_del.aspx?action=del&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;id=")), h.intText(int64(h.number(h.item(s.List, i), "id")))), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), h.intText(int64(s.CurrentPage))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u5220</a>]<br/>(")), h.dateText(h.date(h.item(s.List, i), "addtime"))), legacy.TextFromString(")"))...)
			strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		}
		if s.List == nil {
			strhtml = append(strhtml, legacy.TextFromString("<div class=\"tip\">\u6682\u65e0\u77ed\u4fe1\uff01</div>")...)
		}
		strhtml = append(strhtml, s.LinkURL...)
		isWebHtml := h.c.web(s.ClassID)
		if !personalRenderEqual(isWebHtml, "") {
			r.clear()
			r.write(func() legacy.Text {
				return personalRenderReplace(r.convert(isWebHtml), "[view]", append(legacy.Text{}, strhtml...))
			})
			return true, r.end()
		}
		strhtml = append(strhtml, legacy.TextFromString("<div class=\"mylink\">")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_del.aspx?action=delall&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), h.intText(int64(s.CurrentPage))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u6e05\u7a7a")), r.lang(msgbox)), legacy.TextFromString("</a><br/>"))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("wapindex.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=0&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u9996\u9875</a>"))...)
		strhtml = append(strhtml, h.c.vs()...)
		strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		r.write(func() legacy.Text { return strhtml })
	}
	r.write(func() legacy.Text { return s.ERROR })
	r.write(func() legacy.Text { return h.c.down() })
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
