package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Preserve each original Response.Write, including raw input values and links.
func RenderWAPModifySMS(s *auth.WAPModifySMSState, p WAPMobileAdminRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPModifySMSPending)
	c := wapProfileRenderHelpers{r: r, p: p}
	x := legacy.TextFromString
	w := func(v string) { r.write(func() legacy.Text { return x(v) }) }
	options := "<option value=\"0\">0_\u53ea\u5f00\u624b\u52a8\u6ce8\u518c</option><option value=\"1\">1_\u53ea\u5f00\u77ed\u4fe1\u6ce8\u518c</option><option value=\"2\">2_\u5173\u95ed\u6240\u6709\u6ce8\u518c</option><option value=\"3\">3_\u663e\u793a\u77ed\u4fe1\u6ce8\u518c\u548c\u624b\u52a8\u6ce8\u518c</option><option value=\"4\">4_\u53ea\u5f00\u624b\u52a8\u6ce8\u518c+\u9080\u8bf7\u7801\u9a8c\u8bc1</option></select><br/>"
	fields := []struct {
		name, label, max string
		value            func() legacy.Text
	}{
		{"myorder", "\u77ed\u4fe1\u6307\u4ee4\uff1a<br />", "50", func() legacy.Text { return s.MyOrder }},
		{"myorderid", "\u77ed\u4fe1\u6307\u4ee4ID\uff1a<br />", "50", func() legacy.Text { return s.MyOrderID }},
		{"checkcode", "\u6821\u9a8c\u7801\uff1a(\u82f1\u6587\u6216\u6570\u5b57)\uff1a<br />", "50", func() legacy.Text { return s.CheckCode }},
		{"firstname", "\u9ed8\u8ba4\u6635\u79f0(\u56db\u4e2a\u5b57\u5185)\uff1a<br />", "4", func() legacy.Text { return s.FirstName }},
		{"remark", "\u5907\u6ce8\u8bf4\u660e\uff1a<br />", "", func() legacy.Text { return s.Remark }},
	}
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
		if personalRenderEqual(s.INFO, "UPOK") {
			if !wml {
				w("<div class=\"tip\">")
			}
			w("<b>\u66f4\u65b0\u6210\u529f\uff01</b>")
			if wml {
				w("<br/>")
			} else {
				w("</div>")
			}
		} else if personalRenderEqual(s.INFO, "ADDOK") {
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
	}
	inputs := func(wml bool) {
		for _, field := range fields {
			w(field.label)
			r.write(func() legacy.Text {
				name := x(field.name)
				if wml {
					name = bookReplyRenderConcat(name, s.R)
				}
				suffix := "\""
				if field.max != "" {
					suffix += " maxlength=\"" + field.max + "\""
				}
				return bookReplyRenderConcat(x("<input type=\"text\" name=\""), name, x("\" value=\""), field.value(), x(suffix+" /><br/>"))
			})
		}
	}
	instructions := func() {
		w("<b>\u6b65\u9aa4\u4e00:</b>\u7535\u8111IE\u6216WAP\u8bbf\u95ee<a href=\"http://sms.kelink.com\">http://sms.kelink.com</a>\uff0c\u6ca1\u6ce8\u518c\u7684\u5148\u6ce8\u518c\u3002<br/>")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<b>\u6b65\u9aa4\u4e8c:</b>\u767b\u5f55\u540e\u70b9\u51fb\uff1a\u3010\u77ed\u4fe1\u6307\u4ee4\u4e1a\u52a1\u3011&gt;&gt;\u3010\u77ed\u4fe1\u6307\u4ee4\u7ba1\u7406 &gt;&gt;\u3010\u6211\u8981\u7533\u8bf7\u77ed\u4fe1\u6307\u4ee4\u3011\uff0c\u00a0\u77ed\u4fe1\u6307\u4ee4\uff1a\u8f93\u5165\u4f60\u8981\u7684\u77ed\u4fe1\u6307\u4ee4\uff0c\u5982hello\u00a0\u63a5\u6536\u5730\u5740\u8f93\u5165:<u>"), s.ToMyLink, x("admin/smsreg.aspx?siteid="), s.SiteID, x("&amp;checkcode=\u6821\u9a8c\u7801(\u82f1\u6587\u6216\u6570\u5b57)</u><br/>"))
		})
		w("<b>\u6b65\u9aa4\u4e09:</b>\u7533\u8bf7\u5b8c\u6210\u540e\uff0c\u53ef\u4ee5\u67e5\u770b\u5230\u6307\u4ee4ID\uff0c\u5c06\u77ed\u4fe1\u6307\u4ee4\uff0c\u6307\u4ee4ID\uff0c\u6821\u9a8c\u7801 \u4e09\u4e2a\u53c2\u6570\u5206\u522b\u586b\u5165\u4e0a\u8fb9\u7684\u8f93\u5165\u6846\uff0c\u5e76\u9009\u62e9\u5f00\u542f\u77ed\u4fe1\u6ce8\u518c\uff01<br/>")
		w("<b>\u6b65\u9aa4\u56db:</b>\u6253\u5f00WAP\u7f51\u7ad9\uff0c\u70b9\u51fb\u514d\u8d39\u6ce8\u518c\u67e5\u770b\u6ce8\u518c\u8bf4\u660e\u662f\u5426\u6b63\u786e\u663e\u793a\u3002<br/>")
		w("<b>\u6b65\u9aa4\u4e94:</b>\u7b49\u5f85\u4e94\u5206\u949f\u540e\uff0c\u77ed\u4fe1\u6ce8\u518c\u4f1a\u5458\u751f\u6548\uff01<br/>")
		w("<b>\u8bf7\u6ce8\u610f:</b><br/>\u6ce8\u518c\u4f1a\u5458\u77ed\u4fe1\u6307\u4ee4\u683c\u5f0f\u4e3a\uff1a \u77ed\u4fe1\u6307\u4ee4 \u00a0<br/>")
		w("\u6ce8\u518c\u4f1a\u5458\u5956\u52b1\u63a8\u8350\u683c\u5f0f\u4e3a\uff1a \u77ed\u4fe1\u6307\u4ee4#\u63a8\u8350\u4ebaID \u00a0<br/>")
		w("\u5956\u52b1\u5206\u503c\u5728\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e--&gt;\u5e01\u79cd\u4f7f\u7528\u89c4\u5219\u4e2d \u8bbe\u7f6e\u3002 <br/>")
	}
	back := func() {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), x("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
	}
	r.write(func() legacy.Text {
		return c.top(r.lang(x("\u5f00\u901a\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e|\u5f00\u901a\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e|SMS Registry Settings")))
	})
	if personalRenderEqual(s.Ver, "1") {
		w("<p>")
		status(true)
		inputs(true)
		w("\u662f\u5426\u5f00\u542f\uff1a<br />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"isclose"), s.R, x("\" value=\""), s.IsClose, x("\">"+options))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<anchor><go href=\""), s.HTTPStart, x("bbs/ModifySMS.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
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
		for _, name := range []string{"myorder", "myorderid", "checkcode", "firstname", "remark", "isclose"} {
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(x("<postfield name=\""+name+"\" value=\"$("+name), s.R, x(")\"/>"))
			})
		}
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("</go>"), r.lang(x("\u4fdd \u5b58|\u4fdd \u5b58|Save")), x("</anchor>"))
		})
		w("<br/>")
		instructions()
		back()
		w("</p>")
	} else {
		w("<div class=\"title\">\u5f00\u901a\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e</div>")
		status(false)
		w("<div class=\"content\">")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<form name=\"f\" action=\""), s.HTTPStart, x("bbs/ModifySMS.aspx\" method=\"post\">"))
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
		inputs(false)
		w("\u662f\u5426\u5f00\u542f\uff1a<br />")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"isclose\" value=\""), s.IsClose, x("\"><option value=\""), s.IsClose, x("\">"), s.IsClose, x("</option>"+options))
		})
		w("<input type=\"submit\" name=\"submit\" value=\"\u786e \u5b9a\" /><br/>")
		w("</form>")
		w("</div>")
		w("<div class=\"line1\">")
		instructions()
		w("</div>")
		w("<div class=\"mylink\">")
		back()
		w("</div>")
	}
	r.write(func() legacy.Text { return c.down() })
	return false, nil
}
