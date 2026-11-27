package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Keep the original raw form values and per-page custom WEB boundary.
func RenderWAPMessageListAdd(s *auth.WAPMessageListAddState, p WAPMessageListAddRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPMessageListAddPending)
	h := wapPrivateMessageRenderHelpers{r: r, c: wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}, p: p}

	strhtml := legacy.Text{}
	r.write(func() legacy.Text {
		return h.c.top(r.lang(legacy.TextFromString("\u53d1\u77ed\u4fe1\u606f|\u53d1\u77ed\u4fe1\u606f|Send message")))
	})
	if personalRenderEqual(s.Ver, "1") {
		strhtml = append(strhtml, legacy.TextFromString("<p>")...)
		strhtml = append(strhtml, s.ERROR...)
		if personalRenderEqual(s.INFO, "OK") {
			strhtml = append(strhtml, legacy.TextFromString("<b>\u53d1\u9001\u4fe1\u606f\u6210\u529f\uff01</b><br/>")...)
		} else {
			if personalRenderEqual(s.INFO, "NULL") {
				strhtml = append(strhtml, legacy.TextFromString("<b>\u7528\u6237ID\u548c\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01</b><br/>")...)
			} else {
				if personalRenderEqual(s.INFO, "WAITING") {
					strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u8bf7\u518d\u8fc7"), s.KLCheckIPTime), legacy.TextFromString("\u79d2\u540e\u64cd\u4f5c\uff01</b><br/>"))...)
				} else {
					if personalRenderEqual(s.INFO, "PWERROR") {
						strhtml = append(strhtml, legacy.TextFromString("<b>\u5bc6\u7801\u9519\u8bef\uff0c\u8bf7\u91cd\u65b0\u5f55\u5165\u6211\u7684\u5bc6\u7801\uff01</b><br/>")...)
					} else {
						if personalRenderEqual(s.INFO, "MAX1") {
							strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u4e00\u6b21\u53ea\u80fd\u53d1 "), s.KLSendMSGCount), legacy.TextFromString(" \u6761\u7684\u4fe1\u606f\uff01</b><br/>"))...)
						} else {
							if personalRenderEqual(s.INFO, "MAX") {
								strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7 "), s.KLSendMSGCount), legacy.TextFromString(" \u6761\u7684\u53d1\u4fe1\u9650\u5236\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>"))...)
							} else {
								if personalRenderEqual(s.INFO, "LOCK") {
									strhtml = append(strhtml, legacy.TextFromString("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u8d34\u89c4\u5219\uff01</b><br/>")...)
								}
							}
						}
					}
				}
			}
		}
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))...)
		if !personalRenderEqual(s.INFO, "OK") {
			if s.IsAdmin == true {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;who=all&amp;sid=")), s.SID), legacy.TextFromString("\">\u5bfc\u5165\u672c\u7ad9\u6240\u6709\u4f1a\u5458ID</a><br/>"))...)
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;who=admin&amp;sid=")), s.SID), legacy.TextFromString("\">\u5bfc\u5165\u680f\u76ee\u7ba1\u7406\u5458/\u7248\u4e3bID</a><br/>"))...)
			}
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;who=friedn&amp;sid=")), s.SID), legacy.TextFromString("\">\u5bfc\u5165\u6211\u7684\u597d\u53cbID</a><br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(r.lang(legacy.TextFromString("\u5bf9\u65b9\u4f1a\u5458ID|\u5bf9\u65b9\u4f1a\u5458|to userID")), legacy.TextFromString("*:<br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"touseridlist"), s.R), legacy.TextFromString("\" value=\"")), s.ToUserIDListAll), legacy.TextFromString("\"/><br/>"))...)
			strhtml = append(strhtml, legacy.TextFromString("(\u591a\u4e2a\u7528\u6237\u7528\u70b9\u53f7.\u9694\u5f00)<br/>")...)
			strhtml = append(strhtml, bookReplyRenderConcat(r.lang(legacy.TextFromString("\u5185\u5bb9|\u5167\u5bb9|Content")), legacy.TextFromString("*:<br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\"  name=\"content"), s.R), legacy.TextFromString("\" value=\"")), s.Content), legacy.TextFromString("\" /><br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(r.lang(legacy.TextFromString("\u6807\u9898(\u53ef\u7559\u7a7a)|\u6a19\u984c|Title")), legacy.TextFromString(":<br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"title"), s.R), legacy.TextFromString("\" value=\"")), s.Title), legacy.TextFromString("\"/><br/>"))...)
			if personalRenderEqual(s.NeedPWFlag, "1") {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("\u6211\u7684\u5bc6\u7801*:<input type=\"text\" name=\"needpw\" value=\""), s.NeedPW), legacy.TextFromString("\" size=\"10\" /><br/>"))...)
			}
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx\" method=\"post\" accept-charset=\"utf-8\">"))...)
			strhtml = append(strhtml, legacy.TextFromString("<postfield name=\"action\" value=\"gomod\"/>")...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"classid\" value=\""), s.ClassID), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"types\" value=\""), s.Types), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"backurl\" value=\""), s.BackURL), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"title\" value=\"$(title"), s.R), legacy.TextFromString(")\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"content\" value=\"$(content"), s.R), legacy.TextFromString(")\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"touseridlist\" value=\"$(touseridlist"), s.R), legacy.TextFromString(")\"/>"))...)
			strhtml = append(strhtml, legacy.TextFromString("<postfield name=\"needpw\" value=\"$(needpw)\"/>")...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"sid\" value=\""), s.SID), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u53d1 \u9001|\u53d1 \u9001|Send"))), legacy.TextFromString("</anchor><br/><br/>"))...)
		}
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?action=class&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"))), legacy.TextFromString("</a> "))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("wapindex.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9875|Back to index"))), legacy.TextFromString("</a> "))...)
		strhtml = append(strhtml, h.c.vs()...)
		strhtml = append(strhtml, legacy.TextFromString("</p>")...)
		r.write(func() legacy.Text { return strhtml })
	} else {
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<div class=\"title\">"), r.lang(legacy.TextFromString("\u53d1\u77ed\u4fe1\u606f|\u53d1\u77ed\u4fe1\u606f|Send message"))), legacy.TextFromString("</div>"))...)
		strhtml = append(strhtml, s.ERROR...)
		strhtml = append(strhtml, legacy.TextFromString("<div class=\"tip\">")...)
		if personalRenderEqual(s.INFO, "OK") {
			strhtml = append(strhtml, legacy.TextFromString("<b>\u53d1\u9001\u4fe1\u606f\u6210\u529f\uff01</b><br/>")...)
		} else {
			if personalRenderEqual(s.INFO, "NULL") {
				strhtml = append(strhtml, legacy.TextFromString("<b>\u7528\u6237ID\u548c\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01</b><br/>")...)
			} else {
				if personalRenderEqual(s.INFO, "WAITING") {
					strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u8bf7\u518d\u8fc7"), s.KLCheckIPTime), legacy.TextFromString("\u79d2\u540e\u64cd\u4f5c\uff01</b><br/>"))...)
				} else {
					if personalRenderEqual(s.INFO, "PWERROR") {
						strhtml = append(strhtml, legacy.TextFromString("<b>\u5bc6\u7801\u9519\u8bef\uff0c\u8bf7\u91cd\u65b0\u5f55\u5165\u6211\u7684\u5bc6\u7801\uff01</b><br/>")...)
					} else {
						if personalRenderEqual(s.INFO, "MAX1") {
							strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u4e00\u6b21\u53ea\u80fd\u53d1 "), s.KLSendMSGCount), legacy.TextFromString(" \u6761\u7684\u4fe1\u606f\uff01</b><br/>"))...)
						} else {
							if personalRenderEqual(s.INFO, "MAX") {
								strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7 "), s.KLSendMSGCount), legacy.TextFromString(" \u6761\u7684\u53d1\u4fe1\u9650\u5236\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>"))...)
							} else {
								if personalRenderEqual(s.INFO, "LOCK") {
									strhtml = append(strhtml, legacy.TextFromString("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u8d34\u89c4\u5219\uff01</b><br/>")...)
								}
							}
						}
					}
				}
			}
		}
		strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		strhtml = append(strhtml, legacy.TextFromString("<div class=\"subtitle\">")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a>"))...)
		strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		if !personalRenderEqual(s.INFO, "OK") {
			strhtml = append(strhtml, legacy.TextFromString("<div class=\"content\">")...)
			if s.IsAdmin == true {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;who=all&amp;sid=")), s.SID), legacy.TextFromString("\">\u5bfc\u5165\u672c\u7ad9\u6240\u6709\u4f1a\u5458ID</a><br/>"))...)
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;who=admin&amp;sid=")), s.SID), legacy.TextFromString("\">\u5bfc\u5165\u680f\u76ee\u7ba1\u7406\u5458/\u7248\u4e3bID</a><br/>"))...)
			}
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;who=friedn&amp;sid=")), s.SID), legacy.TextFromString("\">\u5bfc\u5165\u6211\u7684\u597d\u53cbID</a><br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<form name=\"f\" action=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx\" method=\"post\">"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(r.lang(legacy.TextFromString("\u5bf9\u65b9\u4f1a\u5458ID|\u5bf9\u65b9\u4f1a\u5458|to userID")), legacy.TextFromString("*:<br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"touseridlist\" value=\""), s.ToUserIDListAll), legacy.TextFromString("\"/><br/>"))...)
			strhtml = append(strhtml, legacy.TextFromString("(\u591a\u4e2a\u7528\u6237\u7528\u70b9\u53f7.\u9694\u5f00)<br/>")...)
			strhtml = append(strhtml, bookReplyRenderConcat(r.lang(legacy.TextFromString("\u5185\u5bb9|\u5167\u5bb9|Content")), legacy.TextFromString("*:<br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\"  name=\"content\" value=\""), s.Content), legacy.TextFromString("\" /><br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(r.lang(legacy.TextFromString("\u6807\u9898(\u53ef\u7559\u7a7a)|\u6a19\u984c|Title")), legacy.TextFromString(":<br/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\" name=\"title\" value=\""), s.Title), legacy.TextFromString("\"/><br/>"))...)
			if personalRenderEqual(s.NeedPWFlag, "1") {
				strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("\u6211\u7684\u5bc6\u7801*:<input type=\"text\" name=\"needpw\" value=\""), s.NeedPW), legacy.TextFromString("\" size=\"10\" /><br/>"))...)
			}
			strhtml = append(strhtml, legacy.TextFromString("<input type=\"hidden\" name=\"action\" value=\"gomod\"/>")...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"types\" value=\""), s.Types), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"backurl\" value=\""), s.BackURL), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"sid\" value=\""), s.SID), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"submit\" name=\"g\" value=\""), r.lang(legacy.TextFromString("\u53d1 \u9001|\u53d1 \u9001|Send"))), legacy.TextFromString("\"/>"))...)
			strhtml = append(strhtml, legacy.TextFromString("</form>")...)
			strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		}
		isWebHtml := h.c.web(s.ClassID)
		_ = isWebHtml
		if !personalRenderEqual(isWebHtml, "") {
			r.clear()
			r.write(func() legacy.Text {
				return personalRenderReplace(r.convert(isWebHtml), "[view]", append(legacy.Text{}, strhtml...))
			})
			return true, r.end()
		}
		strhtml = append(strhtml, legacy.TextFromString("<div class=\"mylink\">")...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?action=class&amp;siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"))), legacy.TextFromString("</a> "))...)
		strhtml = append(strhtml, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("wapindex.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), r.lang(legacy.TextFromString("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9875|Back to index"))), legacy.TextFromString("</a> "))...)
		strhtml = append(strhtml, h.c.vs()...)
		strhtml = append(strhtml, legacy.TextFromString("</div>")...)
		r.write(func() legacy.Text { return strhtml })
	}
	r.write(func() legacy.Text { return h.c.down() })
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
