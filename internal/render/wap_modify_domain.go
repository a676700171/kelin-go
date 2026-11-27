package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Original code blocks are separated by a literal CRLF; form closing defects
// and the PD-only display branch remain unchanged.
func RenderWAPModifyDomain(s *auth.WAPModifyDomainState, p WAPMobileAdminRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifyDomainPending)
	c := wapProfileRenderHelpers{r: r, p: p}
	x := legacy.TextFromString
	w := func(v string) { r.write(func() legacy.Text { return x(v) }) }
	title := "\u7f51\u7ad9\u57df\u540d\u7ed1\u5b9a\u8bbe\u7f6e|\u7f51\u7ad9\u57df\u540d\u7ed1\u5b9a\u8bbe\u7f6e|Domain Settings"
	status := func(wml bool) {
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
		}
		emit := func(kind string) {
			if !wml {
				w("<div class=\"tip\">")
			}
			if kind == "HASEXIST" {
				r.write(func() legacy.Text {
					return bookReplyRenderConcat(x("<b>\u57df\u540d "), s.Domain, x(" \u5df2\u5b58\u5728\uff01</b>"))
				})
			} else if kind == "UPOK" {
				w("<b>\u66f4\u65b0\u6210\u529f\uff01</b>")
			} else if kind == "ADDOK" {
				w("<b>\u4fdd\u5b58\u6210\u529f\uff01</b>")
			} else {
				w("<b>\u6682\u65f6\u5173\u95ed\u57df\u540d\u7ed1\u5b9a\u529f\u80fd\uff01</b>")
			}
			if wml {
				w("<br/>")
			} else {
				w("</div>")
			}
		}
		if personalRenderEqual(s.INFO, "UPOK") {
			emit("UPOK")
		} else if personalRenderEqual(s.INFO, "ADDOK") {
			emit("ADDOK")
		} else if personalRenderEqual(s.INFO, "HASEXIST") {
			emit("HASEXIST")
		} else if personalRenderEqual(s.INFO, "CLOSE") {
			emit("CLOSE")
		}
	}
	back := func() {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), x("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
	}
	externalInstruction := func() {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("\u8bf4\u660e:\u5c06\u6211\u7684\u57df\u540d\u89e3\u6790IP\u81f3 "), s.HostIP, x("\uff0c\u7136\u540e\u767b\u5f55\u7a7a\u95f4\u7ba1\u7406\u540e\u53f0\uff0c\u7ed1\u5b9a\u57df\u540d\u3002<br/>"))
		})
	}
	r.write(func() legacy.Text { return c.top(r.lang(x(title))) })
	w("\r\n")
	if personalRenderEqual(s.Ver, "1") {
		w("<p>")
		status(true)
		if !s.PD {
			w("\u6211\u7684\u57df\u540d\uff1a<br />")
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("<input type=\"text\" name=\"domain"), s.R, x("\" value=\""), s.Domain, x("\" /><br/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("<anchor><go href=\""), s.HTTPStart, x("bbs/ModifyDomain.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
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
				return bookReplyRenderConcat(x("<postfield name=\"domain\" value=\"$(domain"), s.R, x(")\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("</go>"), r.lang(x("\u4fdd \u5b58|\u4fdd \u5b58|Save")), x("</anchor><br/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("\u8bf4\u660e:\u5c06\u6211\u7684\u57df\u540d\u89e3\u6790IP\u81f3 "), s.HostIP, x("<br/>"))
			})
		} else {
			externalInstruction()
		}
		back()
		w("</p>")
	} else {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<div class=\"title\">"), r.lang(x(title)), x("</div>"))
		})
		status(false)
		w("<div class=\"content\">")
		if !s.PD {
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("<form name=\"f\" action=\""), s.HTTPStart, x("bbs/ModifyDomain.aspx\" method=\"post\">"))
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
			w("\u6211\u7684\u57df\u540d\uff1a<br />")
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("<input type=\"text\" name=\"domain\" value=\""), s.Domain, x("\" /><br/>"))
			})
			w("<input type=\"submit\" name=\"submit\" value=\"\u786e \u5b9a\" /><br/>")
			w("</form>")
			w("</div>")
			w("</form></div>")
			w("<div class=\"tip\">")
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("\u8bf4\u660e:\u5c06\u6211\u7684\u57df\u540d\u89e3\u6790IP\u81f3 "), s.HostIP)
			})
		} else {
			externalInstruction()
		}
		w("</div>")
		w("<div class=\"mylink\">")
		back()
		w("</div>")
	}
	r.write(func() legacy.Text { return c.down() })
	return false, nil
}
