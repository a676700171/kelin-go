package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBaseSiteModifyWMLInfoRenderSteps struct {
	WAPMobileAdminRenderSteps
	UserText   func(any, string) (legacy.Text, error)
	UserNumber func(any, string) (int64, error)
	SiteVIP    func(legacy.Text) (legacy.Text, error)
	ListCount  func(*auth.WAPSiteTypeList) (int, error)
	ListItem   func(*auth.WAPSiteTypeList, int) (*auth.WAPSiteTypeModel, error)
	ListText   func(*auth.WAPSiteTypeModel, string) (legacy.Text, error)
	ListNumber func(*auth.WAPSiteTypeModel, string) (int64, error)
	Int64Text  func(int64) (legacy.Text, error)
}

type wapBasicSiteRenderHelpers struct {
	r wapPersonalRenderRuntime
	s *auth.WAPBaseSiteModifyWMLInfoState
	p WAPBaseSiteModifyWMLInfoRenderSteps
}

func (h wapBasicSiteRenderHelpers) vip() legacy.Text {
	h.r.need(h.p.UserText != nil && h.p.SiteVIP != nil)
	v := personalRenderMust(h.p.UserText(h.s.Site, "siteVIP"))
	return personalRenderMust(h.p.SiteVIP(v))
}
func (h wapBasicSiteRenderHelpers) check() int64 {
	h.r.need(h.p.UserNumber != nil)
	return personalRenderMust(h.p.UserNumber(h.s.Site, "isCheck"))
}
func (h wapBasicSiteRenderHelpers) count() int {
	list := h.s.ListVo
	if list == nil {
		personalRenderNull()
	}
	if h.p.ListCount != nil {
		return personalRenderMust(h.p.ListCount(list))
	}
	return len(list.Values)
}
func (h wapBasicSiteRenderHelpers) item(i int) *auth.WAPSiteTypeModel {
	list := h.s.ListVo
	if list == nil {
		personalRenderNull()
	}
	if h.p.ListItem != nil {
		return personalRenderMust(h.p.ListItem(list, i))
	}
	if i < 0 || i >= len(list.Values) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	return list.Values[i]
}
func (h wapBasicSiteRenderHelpers) number(i int) legacy.Text {
	m := h.item(i)
	if m == nil {
		personalRenderNull()
	}
	n := m.ID
	if h.p.ListNumber != nil {
		n = personalRenderMust(h.p.ListNumber(m, "ID"))
	}
	if h.p.Int64Text != nil {
		return personalRenderMust(h.p.Int64Text(n))
	}
	return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(n))
}
func (h wapBasicSiteRenderHelpers) text(i int) legacy.Text {
	m := h.item(i)
	if m == nil {
		personalRenderNull()
	}
	if h.p.ListText != nil {
		return personalRenderMust(h.p.ListText(m, "classname"))
	}
	return m.ClassName
}
func (h wapBasicSiteRenderHelpers) options() {
	for i := 0; h.s.ListVo != nil && i < h.count(); i++ {
		h.r.write(func() legacy.Text {
			return bookReplyRenderConcat(legacy.TextFromString("<option value=\""), h.number(i), legacy.TextFromString("\">"), h.number(i), legacy.TextFromString("_"), h.text(i), legacy.TextFromString("</option>"))
		})
	}
}

// Literal fragments, expression writes, and source control flow retain the
// original ASPX boundaries, including the whitespace-prefixed expression tags.
func RenderWAPBaseSiteModifyWMLInfo(s *auth.WAPBaseSiteModifyWMLInfoState, p WAPBaseSiteModifyWMLInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPBaseSiteModifyWMLInfoPending)
	c := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	h := wapBasicSiteRenderHelpers{r: r, s: s, p: p}
	r.write(func() legacy.Text {
		return c.top(r.lang(legacy.TextFromString("\u7f51\u7ad9\u57fa\u672c\u8bbe\u7f6e|\u7f51\u7ad9\u57fa\u672c\u8bbe\u7f6e|site setup")))
	})
	if personalRenderEqual(s.Ver, "1") {
		r.literal("<p>")
		r.write(func() legacy.Text { return s.ERROR })
		if personalRenderEqual(s.INFO, "OK") {
			r.literal("<b>")
			r.write(func() legacy.Text {
				return r.lang(legacy.TextFromString("\u66f4\u65b0\u6210\u529f\uff01|\u66f4\u65b0\u6210\u529f\uff01|Successfully Update"))
			})
			r.literal("</b><br/>")
		} else if personalRenderEqual(s.INFO, "NULL") {
			r.literal("<div class=\"tip\"><b>")
			r.write(func() legacy.Text {
				return r.lang(legacy.TextFromString("\u5e26*\u53f7\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u5e26*\u53f7\u4e0d\u80fd\u4e3a\u7a7a\uff01|not Null"))
			})
			r.literal("</b></div>")
		} else {
			r.literal("\r\n")
			r.write(func() legacy.Text { return h.vip() })
			if h.check() == 1 {
				r.literal("\u5185\u5bb9\u9700\u8981\u5ba1\u6838<br/>")
			} else {
				r.literal("\u5185\u5bb9\u65e0\u9700\u5ba1\u6838<br/>")
			}
			r.literal("\r\n\u7a7a\u95f4\u5927\u5c0f:")
			r.write(func() legacy.Text { return s.SiteSpace })
			r.literal(" M \r\n<br />\u5df2\u7528\u7a7a\u95f4:")
			r.write(func() legacy.Text { return s.MySpace })
			r.literal(" KB\r\n<br/>\u8fc7\u671f\u65f6\u95f4:")
			r.write(func() legacy.Text { return s.EndTime })
			r.literal("\r\n<br/>\u7f51\u7ad9\u6807\u9898*\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"sitename")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.SiteName })
			r.literal("\"/>\r\n\r\n<br/>\u7f51\u7ad9\u4f7f\u7528\u5e01\u79cd*\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"sitemoneyname")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.SiteMoneyName })
			r.literal("\"/>\r\n<br/>\u6bcf\u9875\u5217\u8868\u6570(30\u5185)*\uff1a\r\n<br/><input type=\"text\" format=\"*N\" name=\"MaxPerPage_Default")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.MaxPerPageDefault })
			r.literal("\" maxlength=\"3\" size=\"5\"/>\r\n\r\n<br/>\r\n\u6bcf\u9875\u5185\u5bb9\u663e\u793a\u6570(3W\u5185)*\uff1a\r\n<br/><input type=\"text\" format=\"*N\" name=\"MaxPerPage_Content")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.MaxPerPageContent })
			r.literal("\" maxlength=\"5\" size=\"5\"/>\r\n<br/>\u4e0a\u4f20\u6587\u4ef6\u5927\u5c0f\u9650\u5236*\uff1a\r\n<br/><input type=\"text\" format=\"*N\" name=\"MaxFileSize")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.MaxFileSize })
			r.literal("\" maxlength=\"9\"/> KB\r\n<br/>\u5141\u8bb8\u7684\u4e0a\u4f20\u6587\u4ef6\u7c7b\u578b\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"UpFileType")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.UpFileType })
			r.literal("\"/>\r\n<br/>\u8fc7\u6ee4\u5b57\u7b26\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"charfilter")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.CharFilter })
			r.literal("\"/>\r\n<br />--------\r\n<br />\u8fc7\u6ee4\u624b\u673aUA\u5173\u952e\u5b57\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"UAFilter")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.UAFilter })
			r.literal("\"/>\r\n<br/>\u8fc7\u6ee4IP\u8bbf\u95ee\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"IPFilter")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.IPFilter })
			r.literal("\"/>\r\n<br/>\u5982\u679c\u591a\u4e2a\u8bf7\u7528\"|\"\u53f7\u5206\u5f00\r\n<br/><b>\u6b63\u7ad9\u957f\u8eab\u4efd\u8bbf\u95ee\u4e0d\u8fc7\u6ee4</b>\r\n<br />-------\r\n<br/>\u65b0\u4f1a\u5458\u6ce8\u518c\u77ed\u4fe1\u606f(250\u5b57)\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"MailServer")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.MailServer })
			r.literal("\"/>\r\n<br/>\u65b0\u4f1a\u5458\u6ce8\u518c\u9001\u5e01(4\u4f4d):\r\n<br/><input type=\"text\" format=\"*m\" name=\"MailServerPassWord")
			r.write(func() legacy.Text { return s.R })
			r.literal("\" value=\"")
			r.write(func() legacy.Text { return s.MailServerPassWord })
			r.literal("\"/>\r\n<br/>\u7f51\u7ad9\u7c7b\u522b:")
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(legacy.TextFromString("<select name=\"sitetype"), s.R, legacy.TextFromString("\" value=\""), s.SiteType, legacy.TextFromString("\">"))
			})
			h.options()
			r.literal("</select><br/>")
			r.literal("\r\n<br/><anchor><go href=\"")
			r.write(func() legacy.Text { return s.HTTPStart })
			r.literal("admin/BaseSiteModifyWMLInfo.aspx\" method=\"post\">\r\n<postfield name=\"action\" value=\"gomod\"/>\r\n<postfield name=\"sitename\" value=\"$(sitename")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\t\r\n<postfield name=\"sitemoneyname\" value=\"$(sitemoneyname")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"MaxPerPage_Default\" value=\"$(MaxPerPage_Default")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"MaxPerPage_Content\" value=\"$(MaxPerPage_Content")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\t\r\n<postfield name=\"MaxFileSize\" value=\"$(MaxFileSize")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\t\r\n<postfield name=\"UpFileType\" value=\"$(UpFileType")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\t\r\n<postfield name=\"charfilter\" value=\"$(charfilter")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"UAFilter\" value=\"$(UAFilter")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"IPFilter\" value=\"$(IPFilter")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"MailServer\" value=\"$(MailServer")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"MailServerPassWord\" value=\"$(MailServerPassWord")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"sitetype\" value=\"$(sitetype")
			r.write(func() legacy.Text { return s.R })
			r.literal(")\"/>\r\n<postfield name=\"sid\" value=\"")
			r.write(func() legacy.Text { return s.SID })
			r.literal("\"/>\r\n</go>\u786e\u5b9a\u66f4\u65b0</anchor>\r\n\r\n\r\n\r\n\r\n")
		}
		r.literal("<br/>------------<br/>")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">"), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), legacy.TextFromString("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
		r.literal("</p>")
	} else {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(legacy.TextFromString("<div class=\"title\">"), r.lang(legacy.TextFromString("\u7f51\u7ad9\u57fa\u672c\u8bbe\u7f6e|\u7f51\u7ad9\u57fa\u672c\u8bbe\u7f6e|site setup")), legacy.TextFromString("</div>"))
		})
		r.write(func() legacy.Text { return s.ERROR })
		if personalRenderEqual(s.INFO, "OK") {
			r.literal("<div class=\"tip\"><b>")
			r.write(func() legacy.Text {
				return r.lang(legacy.TextFromString("\u66f4\u65b0\u6210\u529f\uff01|\u66f4\u65b0\u6210\u529f\uff01|Successfully Update"))
			})
			r.literal("</b></div>")
		} else if personalRenderEqual(s.INFO, "NULL") {
			r.literal("<div class=\"tip\"><b>")
			r.write(func() legacy.Text {
				return r.lang(legacy.TextFromString("\u5e26*\u53f7\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u5e26*\u53f7\u4e0d\u80fd\u4e3a\u7a7a\uff01|not Null"))
			})
			r.literal("</b></div>")
		} else {
			r.literal("\r\n<form name=\"f\" action=\"")
			r.write(func() legacy.Text { return s.HTTPStart })
			r.literal("admin/BaseSiteModifyWMLInfo.aspx\" method=\"post\">\r\n <div class=\\\"content\\\">\r\n\r\n")
			r.write(func() legacy.Text { return h.vip() })
			if h.check() == 1 {
				r.literal("\u5185\u5bb9\u9700\u8981\u5ba1\u6838<br/>")
			} else {
				r.literal("\u5185\u5bb9\u65e0\u9700\u5ba1\u6838<br/>")
			}
			r.literal("\r\n\u7a7a\u95f4\u5927\u5c0f:")
			r.write(func() legacy.Text { return s.SiteSpace })
			r.literal(" M \r\n<br />\u5df2\u7528\u7a7a\u95f4:")
			r.write(func() legacy.Text { return s.MySpace })
			r.literal(" KB\r\n<br/>\u8fc7\u671f\u65f6\u95f4:")
			r.write(func() legacy.Text { return s.EndTime })
			r.literal("\r\n<br/>\u7f51\u7ad9\u6807\u9898*\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"sitename\" value=\"")
			r.write(func() legacy.Text { return s.SiteName })
			r.literal("\"/>\r\n\r\n<br/>\u7f51\u7ad9\u4f7f\u7528\u5e01\u79cd*\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"sitemoneyname\" value=\"")
			r.write(func() legacy.Text { return s.SiteMoneyName })
			r.literal("\"/>\r\n<br/>\u6bcf\u9875\u5217\u8868\u6570(30\u5185)*\uff1a\r\n<br/><input type=\"text\" format=\"*N\" name=\"MaxPerPage_Default\" value=\"")
			r.write(func() legacy.Text { return s.MaxPerPageDefault })
			r.literal("\" maxlength=\"3\" size=\"5\"/>\r\n\r\n<br/>\r\n\u6bcf\u9875\u5185\u5bb9\u663e\u793a\u6570(3W\u5185)*\uff1a\r\n<br/><input type=\"text\" format=\"*N\" name=\"MaxPerPage_Content\" value=\"")
			r.write(func() legacy.Text { return s.MaxPerPageContent })
			r.literal("\" maxlength=\"5\" size=\"5\"/>\r\n<br/>\u4e0a\u4f20\u6587\u4ef6\u5927\u5c0f\u9650\u5236*\uff1a\r\n<br/><input type=\"text\" format=\"*N\" name=\"MaxFileSize\" value=\"")
			r.write(func() legacy.Text { return s.MaxFileSize })
			r.literal("\" maxlength=\"9\"/> KB\r\n<br/>\u5141\u8bb8\u7684\u4e0a\u4f20\u6587\u4ef6\u7c7b\u578b\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"UpFileType\" value=\"")
			r.write(func() legacy.Text { return s.UpFileType })
			r.literal("\"/>\r\n<br/>\u8fc7\u6ee4\u5b57\u7b26\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"charfilter\" value=\"")
			r.write(func() legacy.Text { return s.CharFilter })
			r.literal("\"/>\r\n<br />--------\r\n<br />\u8fc7\u6ee4\u624b\u673aUA\u5173\u952e\u5b57\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"UAFilter\" value=\"")
			r.write(func() legacy.Text { return s.UAFilter })
			r.literal("\"/>\r\n<br/>\u8fc7\u6ee4IP\u8bbf\u95ee\uff1a\r\n<br/><input type=\"text\" format=\"*m\" name=\"IPFilter\" value=\"")
			r.write(func() legacy.Text { return s.IPFilter })
			r.literal("\"/>\r\n<br/>\u5982\u679c\u591a\u4e2a\u8bf7\u7528\"|\"\u53f7\u5206\u5f00\r\n<br/><b>\u6b63\u7ad9\u957f\u8eab\u4efd\u8bbf\u95ee\u4e0d\u8fc7\u6ee4</b>\r\n<br />--------\r\n<br/>\u65b0\u4f1a\u5458\u6ce8\u518c\u77ed\u4fe1\u606f(250\u5b57)\uff1a\r\n<br/><textarea name=\"MailServer\" rows=\"6\" style=\"width:100%\">")
			r.write(func() legacy.Text { return s.MailServer })
			r.literal("</textarea>\r\n<br />(\u652f\u6301UBB\u65b9\u6cd5)\r\n<br/>\u65b0\u4f1a\u5458\u6ce8\u518c\u9001\u5e01(4\u4f4d):\r\n<br/><input type=\"text\" format=\"*m\" name=\"MailServerPassWord\" value=\"")
			r.write(func() legacy.Text { return s.MailServerPassWord })
			r.literal("\"/>\r\n<br />\u7f51\u7ad9\u7c7b\u522b:\r\n")
			r.literal("<select name=\"sitetype\" >")
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(legacy.TextFromString("<option value=\""), s.SiteType, legacy.TextFromString("\">"), s.SiteType, legacy.TextFromString("</option>"))
			})
			h.options()
			r.literal("</select><br/>")
			r.literal("\r\n<input type=\"hidden\" name=\"action\" value=\"gomod\"/>\r\n<input type=\"hidden\" name=\"sid\" value=\"")
			r.write(func() legacy.Text { return s.SID })
			r.literal("\"/>\r\n<input type=\"submit\" name=\"g\" value=\"\u786e\u5b9a\u66f4\u65b0\" />\r\n </div>\r\n </form> \r\n    \r\n    \r\n    ")
		}
		r.literal("<div class=\"mylink\">")
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart, legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;sid="), s.SID, legacy.TextFromString("\">"), r.lang(legacy.TextFromString("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), legacy.TextFromString("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
		r.literal("</div>")
	}
	r.write(func() legacy.Text { return c.down() })
	r.literal("\r\n\r\n\r\n")

	return false, nil
}
