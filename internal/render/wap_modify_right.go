package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func RenderWAPModifyRight(s *auth.WAPModifyRightState, p WAPMobileAdminRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyRightPending)
	c := wapProfileRenderHelpers{r: r, p: p}
	x := legacy.TextFromString
	w := func(value string) { r.write(func() legacy.Text { return x(value) }) }
	title := x("\u89d2\u8272\u6743\u9650\u8bbf\u95ee\u8bbe\u7f6e|\u89d2\u8272\u6743\u9650\u8bbf\u95ee\u8bbe\u7f6e|close")
	options := "<option value=\"0\">0_\u5173\u95ed</option><option value=\"1\">1_\u542f\u7528</option></select><br/>"
	info := "<br/>\u8bf4\u660e\uff1a\u6b64\u529f\u80fd\u662f\u6309\u89d2\u8272\u5bf9\u5e94\u7684\u6743\u9650\u8fdb\u884c\u8bbf\u95ee\u680f\u76ee\uff0c\u8bf7\u614e\u7528\u3002\u8be6\u7ec6\u8bbe\u7f6e\u8bf7\u767b\u5f55IE\u7ba1\u7406\u540e\u53f0\uff0c\u3010\u7528\u6237\u7ba1\u7406\u3011\u2192\u3010\u89d2\u8272\u7ba1\u7406\u3011\u6709\u8be6\u7ec6\u7684\u914d\u7f6e\uff01<br/>"
	r.write(func() legacy.Text { return c.top(r.lang(title)) })
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		w("<p>")
	} else {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<div class=\"title\">"), r.lang(title), x("</div>"))
		})
	}
	if !personalRenderEqual(s.ERROR, "") {
		if !wml {
			w("<div class=\"tip\">")
		}
		r.write(func() legacy.Text { return s.ERROR })
		if wml {
			w("<br/>")
		} else {
			w("</div>")
		}
	} else if personalRenderEqual(s.INFO, "OK") {
		if !wml {
			w("<div class=\"tip\">")
		}
		w("<b>\u4fdd\u5b58\u6210\u529f\uff01</b>")
		if wml {
			w("<br/>")
		} else {
			w("</div>")
		}
	}
	if wml {
		w("\u662f\u5426\u5f00\u542f\uff1a<br />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"siteright"), s.R, x("\" value=\""), s.SiteRight, x("\">"+options))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<anchor><go href=\""), s.HTTPStart, x("bbs/ModifyRight.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		})
		w("<postfield  name=\"action\"  value=\"gomod\" />")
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
			return bookReplyRenderConcat(x("<postfield name=\"siteright\" value=\"$(siteright"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("</go>"), r.lang(x("\u4fdd \u5b58|\u4fdd \u5b58|Save")), x("</anchor>"))
		})
	} else {
		w("<div class=\"content\">")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<form name=\"f\" action=\""), s.HTTPStart, x("bbs/ModifyRight.aspx\" method=\"post\">"))
		})
		w("<input name=\"action\"  type=\"hidden\" value=\"gomod\" />")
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
			return bookReplyRenderConcat(x("<select name=\"siteright\" value=\""), s.SiteRight, x("\"><option value=\""), s.SiteRight, x("\">"), s.SiteRight, x("</option>"+options))
		})
		w("<input type=\"submit\" name=\"submit\" value=\"\u786e \u5b9a\" /><br/>")
		w("</form>")
	}
	w(info)
	if !wml {
		w("</div>")
		// The duplicate closing tags are emitted by the original template.
		w("</form></div>")
		w("<div class=\"mylink\">")
	}
	r.write(func() legacy.Text {
		return bookReplyRenderConcat(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), x("</a> "))
	})
	r.write(c.vs)
	if wml {
		w("</p>")
	} else {
		w("</div>")
	}
	r.write(c.down)
	return false, nil
}
