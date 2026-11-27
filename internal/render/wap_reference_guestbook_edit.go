package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceGuestbookEditRenderSteps struct {
	WAPReferenceGuestbookRenderSteps
	GetReplyActionToken  func() (legacy.Text, error)
	GetDeleteActionToken func() (legacy.Text, error)
}

func guestbookEditRenderRuntime(s *auth.WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditRenderSteps) wapPersonalRenderRuntime {
	if s == nil || s.WAPReferenceGuestbookState == nil {
		personalRenderNull()
	}
	return newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPReferenceGuestbookPending)
}

func guestbookEditRenderDown(r wapPersonalRenderRuntime) {
	r.write(func() legacy.Text {
		r.need(r.p.Down != nil)
		return personalRenderMust(r.p.Down(r.s.WML))
	})
}

func guestbookEditRenderError(s *auth.WAPReferenceGuestbookEditState, r wapPersonalRenderRuntime) bool {
	if personalRenderEqual(s.ERROR, "") {
		return false
	}
	r.write(func() legacy.Text { return s.ERROR })
	guestbookEditRenderDown(r)
	return true
}

// The value getter stays inside Response.Write, after its receiver is acquired.
func guestbookEditRenderField(r wapPersonalRenderRuntime, wml bool, name string, value func() legacy.Text) {
	r.write(func() legacy.Text {
		prefix := "<input type=\"hidden\" name=\""
		if wml {
			prefix = "<postfield name=\""
		}
		return bookReplyRenderConcat(legacy.TextFromString(prefix+name+"\" value=\""), value(), legacy.TextFromString("\"/>"))
	})
}

// These ASPX pages write each expression directly, without converting the page.
func RenderWAPReferenceGuestbookReply(s *auth.WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	r := guestbookEditRenderRuntime(s, p)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	r.top("\u56de\u590d\u7559\u8a00|\u56de\u590d\u7559\u8a00| Reply")
	if guestbookEditRenderError(s, r) {
		return true, r.end()
	}
	wml := eq(s.Ver, "1")
	write := r.write
	content := func() legacy.Text {
		if s.Item == nil {
			personalRenderNull()
		}
		return r.convert(s.Item.Content)
	}
	back := func(prefix string, targetFirst bool, label string, suffix string) {
		write(func() legacy.Text {
			value := cat(t(prefix), s.HTTPStart, t("bbs/userguessbook.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID)
			if targetFirst {
				value = cat(value, t("&amp;touserid="), s.ToUserID, t("&amp;page="), s.Page, t("&amp;ot="), s.OT)
			} else {
				value = cat(value, t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;touserid="), s.ToUserID)
			}
			return cat(value, t("\">"), r.lang(t(label)), t(suffix))
		})
	}
	face := func() {
		write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("bbs/userguessbook_pic.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page,
				t("&amp;touserid="), s.ToUserID, t("&amp;ot="), s.OT, t("&amp;go="), s.R, t("&amp;reid="), s.ReID,
				t("\"><img src=\""), s.HTTPStart, t("bbs/face/"), s.Face, t(".gif\" alt=\"\u8868\u60c5\"/></a>"))
		})
	}
	if wml {
		r.literal("<p>")
	} else {
		write(func() legacy.Text {
			return cat(t("<div class=\"subtitle\">"), r.lang(t("\u56de\u590d\u7559\u8a00|\u56de\u590d\u7559\u8a00|Replay")), t("</div>"))
		})
	}
	write(func() legacy.Text { return s.ERROR })
	if !wml {
		r.literal("<div class=\"tip\">")
	}
	if eq(s.INFO, "OK") {
		write(func() legacy.Text {
			label := "\u56de\u590d\u7559\u8a00\u6210\u529f\uff01|\u56de\u590d\u7559\u8a00\u6210\u529f\uff01| successfully!"
			if !wml {
				label = "\u56de\u590d\u7559\u8a00\u6210\u529f\uff01|\u56de\u590d\u7559\u8a00\u6210\u529f\uff01|replay successfully!"
			}
			value := cat(t("<b>"), r.lang(t(label)), t("</b> <a href=\""), s.HTTPStart, t("bbs/userguessbook.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID)
			if wml {
				value = cat(value, t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;touserid="), s.ToUserID)
			} else {
				value = cat(value, t("&amp;touserid="), s.ToUserID, t("&amp;page="), s.Page, t("&amp;ot="), s.OT)
			}
			return cat(value, t("\">"), r.lang(t("\u8fd4\u56de|\u8fd4\u56de|Back")), t("</a><br/>"))
		})
	} else if eq(s.INFO, "NULL") {
		write(func() legacy.Text {
			return cat(t("<b>"), r.lang(t("\u5185\u5bb9\u8981\u5927\u4e8e2\u5b57\uff01|\u5185\u5bb9\u8981\u5927\u4e8e2\u5b57\uff01|Content to more than 2 words!")), t("</b><br/>"))
		})
	}
	if !wml {
		r.literal("</div>")
		r.literal("<div class=\"content\">")
	}
	write(content)
	if wml {
		r.literal("<br/>--------<br/>")
	} else {
		r.literal("</div>")
		r.literal("<div class=\"content\">")
		write(func() legacy.Text {
			return cat(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/userguessbook_re.aspx\" method=\"post\">"))
		})
	}
	write(func() legacy.Text {
		return cat(r.lang(t("\u56de\u590d\u5185\u5bb9|\u56de\u8907\u5167\u5bb9|Reply Content")), t("*:<br/>"))
	})
	face()
	if wml {
		write(func() legacy.Text {
			return cat(t("<input type=\"text\"  name=\"content"), s.R, t("\" value=\"\" maxlength=\"1000\"/><br/>"))
		})
		write(func() legacy.Text {
			return cat(t("<anchor><go href=\""), s.HTTPStart, t("bbs/userguessbook_re.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		})
	} else {
		r.literal("<textarea name=\"content\" maxlength=\"1000\" rows=\"5\" class=\"KL_textarea\" style=\"width:100%\"></textarea><br/>")
	}
	field := func(name string, value func() legacy.Text) { guestbookEditRenderField(r, wml, name, value) }
	field("action", func() legacy.Text { return t("gomod") })
	field("actiontoken", func() legacy.Text {
		r.need(p.GetReplyActionToken != nil)
		return personalRenderMust(p.GetReplyActionToken())
	})
	if wml {
		field("reid", func() legacy.Text { return s.ReID })
		field("classid", func() legacy.Text { return s.ClassID })
		field("siteid", func() legacy.Text { return s.SiteID })
		field("page", func() legacy.Text { return s.Page })
		field("ot", func() legacy.Text { return s.OT })
		field("face", func() legacy.Text { return s.Face })
		field("touserid", func() legacy.Text { return s.ToUserID })
		field("content", func() legacy.Text { return cat(t("$(content"), s.R, t(")")) })
	} else {
		field("ot", func() legacy.Text { return s.OT })
		field("touserid", func() legacy.Text { return s.ToUserID })
		field("reid", func() legacy.Text { return s.ReID })
		field("classid", func() legacy.Text { return s.ClassID })
		field("siteid", func() legacy.Text { return s.SiteID })
		field("page", func() legacy.Text { return s.Page })
		field("face", func() legacy.Text { return s.Face })
	}
	field("sid", func() legacy.Text { return s.SID })
	if wml {
		write(func() legacy.Text {
			return cat(t("</go>"), r.lang(t("\u63d0 \u4ea4|\u63d0 \u4ea4|Submit")), t("</anchor><br/>"))
		})
		back("<br/><a href=\"", false, "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", "</a>")
		r.literal("</p>")
	} else {
		write(func() legacy.Text {
			return cat(t("<input type=\"submit\" name=\"g\" class=\"btn\" value=\""), r.lang(t("\u63d0 \u4ea4|\u63d0 \u4ea4|Submit")), t("\"/><br/>"))
		})
		r.literal("</form></div>")
		r.literal("<div class=\"btBox\"><div class=\"bt1\">")
		back("<a href=\"", true, "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", "</a>")
		r.literal("</div></div>")
	}
	guestbookEditRenderDown(r)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}

func RenderWAPReferenceGuestbookDelete(s *auth.WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	r := guestbookEditRenderRuntime(s, p)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	r.top("\u5220\u9664\u7559\u8a00|\u5220\u9664\u7559\u8a00|delete guessbook")
	if guestbookEditRenderError(s, r) {
		return true, r.end()
	}
	wml := eq(s.Ver, "1")
	if wml {
		r.literal("<p>")
	} else {
		r.write(func() legacy.Text {
			return cat(t("<div class=\"subtitle\">"), r.lang(t("\u5220\u9664\u64cd\u4f5c|\u522a\u9664\u64cd\u4f5c|delete")), t("</div>"))
		})
	}
	r.write(func() legacy.Text { return s.ERROR })
	if eq(s.INFO, "") {
		if wml {
			r.write(func() legacy.Text {
				return cat(t("<anchor><go href=\""), s.HTTPStart, t("bbs/userguessbook_del.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			})
		} else {
			r.literal("<div class=\"content\">")
			r.write(func() legacy.Text {
				return cat(t("<form action=\""), s.HTTPStart, t("bbs/userguessbook_del.aspx\" method=\"post\">"))
			})
		}
		field := func(name string, value func() legacy.Text) { guestbookEditRenderField(r, wml, name, value) }
		field("action", func() legacy.Text { return t("godel") })
		field("actiontoken", func() legacy.Text {
			r.need(p.GetDeleteActionToken != nil)
			return personalRenderMust(p.GetDeleteActionToken())
		})
		field("reid", func() legacy.Text { return s.ReID })
		field("siteid", func() legacy.Text { return s.SiteID })
		field("classid", func() legacy.Text { return s.ClassID })
		field("touserid", func() legacy.Text { return s.ToUserID })
		field("page", func() legacy.Text { return s.Page })
		field("ot", func() legacy.Text { return s.OT })
		field("sid", func() legacy.Text { return s.SID })
		r.write(func() legacy.Text {
			prefix, suffix := "<input type=\"submit\" class=\"btn\" value=\"", "\"/>"
			if wml {
				prefix, suffix = "</go>", "</anchor><br/>"
			}
			return cat(t(prefix), r.lang(t("\u786e\u5b9a\u8981\u5220\u9664\u6b64\u7559\u8a00\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u6b64\u7559\u8a00\u55ce\uff1f\u662f\uff01|Are you sure? YES")), t(suffix))
		})
		if !wml {
			r.literal("</form>")
			r.literal("</div>")
		}
	} else if eq(s.INFO, "OK") {
		if !wml {
			r.literal("<div class=\"tip\">")
		}
		r.write(func() legacy.Text {
			return cat(t("<b>"), r.lang(t("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!")), t("</b><br/>"))
		})
		if !wml {
			r.literal("</div>")
		}
	}
	if !wml {
		r.literal("<div class=\"btBox\"><div class=\"bt1\">")
	}
	r.write(func() legacy.Text {
		prefix := "<a href=\""
		if wml {
			prefix = "<br/><a href=\""
		}
		return cat(t(prefix), s.HTTPStart, t("bbs/userguessbook.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page,
			t("&amp;touserid="), s.ToUserID, t("&amp;ot="), s.OT, t("\">"), r.lang(t("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")), t("</a>"))
	})
	if wml {
		r.literal("</p>")
	} else {
		r.literal("</div></div>")
	}
	guestbookEditRenderDown(r)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}

func RenderWAPReferenceGuestbookFace(s *auth.WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	r := guestbookEditRenderRuntime(s, p)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	r.top("\u9009\u62e9\u8868\u60c5|\u9009\u62e9\u8868\u60c5|select face")
	if guestbookEditRenderError(s, r) {
		return true, r.end()
	}
	path := t("userguessbook.aspx?")
	if !eq(s.ReID, "") {
		path = cat(t("userguessbook_re.aspx?reid="), s.ReID, t("&amp;"))
	}
	wml := eq(s.Ver, "1")
	if wml {
		r.literal("<p>")
	} else {
		r.write(func() legacy.Text {
			return cat(t("<div class=\"subtitle\">"), r.lang(t("\u9009\u62e9\u8868\u60c5|\u9009\u62e9\u8868\u60c5|select face")), t("</div>"))
		})
	}
	r.write(func() legacy.Text { return s.ERROR })
	if !wml {
		r.literal("<div class=\"content\">")
	}
	for i := int64(0); i < 21; i++ {
		r.write(func() legacy.Text {
			num := func() legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(i)) }
			return cat(t("<a href=\""), s.HTTPStart, t("bbs/"), path, t("action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page,
				t("&amp;touserid="), s.ToUserID, t("&amp;face="), num(), t("&amp;ot="), s.OT, t("&amp;go="), s.R,
				t("\"><img src=\""), s.HTTPStart, t("bbs/face/"), num(), t(".gif\" alt=\""), num(), t(".gif\"/></a> "))
		})
	}
	if !wml {
		r.literal("</div>")
		r.literal("<div class=\"btBox\"><div class=\"bt1\">")
	}
	r.write(func() legacy.Text {
		prefix := "<a href=\""
		if wml {
			prefix = "<br/><a href=\""
		}
		return cat(t(prefix), s.HTTPStart, t("bbs/"), path, t("action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page,
			t("&amp;ot="), s.OT, t("&amp;touserid="), s.ToUserID, t("\">"), r.lang(t("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ebf|Back to list")), t("</a>"))
	})
	if wml {
		r.literal("</p>")
	} else {
		r.literal("</div></div>")
	}
	guestbookEditRenderDown(r)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
