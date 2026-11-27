package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Each original Response.Write remains independent, including the duplicate
// HTML form closing tags and the raw current-value option.
func RenderWAPModifySMSClose(s *auth.WAPModifySMSCloseState, p WAPMobileAdminRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifySMSClosePending)
	c := wapProfileRenderHelpers{r: r, p: p}
	x := legacy.TextFromString
	w := func(v string) { r.write(func() legacy.Text { return x(v) }) }
	options := "<option value=\"0\">0_\u53ea\u5f00\u624b\u52a8\u6ce8\u518c</option><option value=\"1\">1_\u53ea\u5f00\u77ed\u4fe1\u6ce8\u518c</option><option value=\"2\">2_\u5173\u95ed\u6240\u6709\u6ce8\u518c</option><option value=\"3\">3_\u663e\u793a\u77ed\u4fe1\u6ce8\u518c\u548c\u624b\u52a8\u6ce8\u518c</option><option value=\"4\">4_\u53ea\u5f00\u624b\u52a8\u6ce8\u518c+\u9080\u8bf7\u7801\u9a8c\u8bc1</option></select><br/>"
	title := "\u6ce8\u518c\u5f00\u5173\u8bbe\u7f6e|\u6ce8\u518c\u5f00\u5173\u8bbe\u7f6e|close"
	r.write(func() legacy.Text { return c.top(r.lang(x(title))) })
	if personalRenderEqual(s.Ver, "1") {
		w("<p>")
		if !personalRenderEqual(s.ERROR, "") {
			r.write(func() legacy.Text { return s.ERROR })
			w("<br/>")
		}
		if personalRenderEqual(s.INFO, "UPOK") {
			w("<b>\u66f4\u65b0\u6210\u529f\uff01</b>")
			w("<br/>")
		} else if personalRenderEqual(s.INFO, "ADDOK") {
			w("<b>\u4fdd\u5b58\u6210\u529f\uff01</b>")
			w("<br/>")
		}
		w("\u662f\u5426\u5f00\u542f\uff1a<br />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"isclose"), s.R, x("\" value=\""), s.IsClose, x("\">"+options))
		})
		w("\u8be6\u7ec6\u8bf4\u660e\uff1a<br />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"remark"), s.R, x("\" value=\""), s.Remark, x("\" /><br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<anchor><go href=\""), s.HTTPStart, x("bbs/ModifySMS_close.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		})
		w("<postfield  name=\"action\"  value=\"edit\" />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield  name=\"siteid\" value=\""), s.SiteID, x("\"  />"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield  name=\"classid\"  value=\""), s.ClassID, x("\"  />"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield  name=\"sid\"  value=\""), s.SID, x("\"  />"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"remark\" value=\"$(remark"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"isclose\" value=\"$(isclose"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("</go>"), r.lang(x("\u4fdd \u5b58|\u4fdd \u5b58|Save")), x("</anchor>"))
		})
		w("<br/>\u8bf4\u660e\uff1a\u5982\u679c\u5173\u95ed\u7f51\u7ad9\u6ce8\u518c\u8bf7\u9009 2 \uff0c\u5e76\u5199\u4e0a\u5173\u95ed\u6ce8\u518c\u8bf4\u660e\uff01<br/>")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), x("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
		w("</p>")
	} else {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<div class=\"title\">"), r.lang(x(title)), x("</div>"))
		})
		if !personalRenderEqual(s.ERROR, "") {
			w("<div class=\"tip\">")
			r.write(func() legacy.Text { return s.ERROR })
			w("</div>")
		}
		if personalRenderEqual(s.INFO, "UPOK") {
			w("<div class=\"tip\">")
			w("<b>\u66f4\u65b0\u6210\u529f\uff01</b>")
			w("</div>")
		} else if personalRenderEqual(s.INFO, "ADDOK") {
			w("<div class=\"tip\">")
			w("<b>\u4fdd\u5b58\u6210\u529f\uff01</b>")
			w("</div>")
		}
		w("<div class=\"content\">")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<form name=\"f\" action=\""), s.HTTPStart, x("bbs/ModifySMS_close.aspx\" method=\"post\">"))
		})
		w("<input name=\"action\"  type=\"hidden\" value=\"edit\" />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input name=\"siteid\"  type=\"hidden\" value=\""), s.SiteID, x("\"  />"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input name=\"classid\"  type=\"hidden\" value=\""), s.ClassID, x("\"  />"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input name=\"sid\"  type=\"hidden\" value=\""), s.SID, x("\"  />"))
		})
		w("\u662f\u5426\u5f00\u542f\uff1a<br />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"isclose\" value=\""), s.IsClose, x("\"><option value=\""), s.IsClose, x("\">"), s.IsClose, x("</option>"+options))
		})
		w("\u8be6\u7ec6\u8bf4\u660e\uff1a<br />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"remark\" value=\""), s.Remark, x("\" /><br/>"))
		})
		w("<input type=\"submit\" name=\"submit\" value=\"\u786e \u5b9a\" /><br/>")
		w("</form>")
		w("<br/>\u8bf4\u660e\uff1a\u5982\u679c\u5173\u95ed\u7f51\u7ad9\u6ce8\u518c\u8bf7\u9009 2 \uff0c\u5e76\u5199\u4e0a\u5173\u95ed\u6ce8\u518c\u8bf4\u660e\uff01<br/>")
		w("</div>")
		w("</form></div>")
		w("<div class=\"mylink\">")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), x("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
		w("</div>")
	}
	r.write(func() legacy.Text { return c.down() })
	return false, nil
}
