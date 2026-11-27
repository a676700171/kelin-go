package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookReModRenderSteps struct {
	WAPBookLockRenderSteps
	ReplyText func(*auth.WAPBBSReplyModel, string) (legacy.Text, error)
}

func RenderWAPBookReMod(s *auth.WAPBookReModState, p WAPBookReModRenderSteps) (ended bool, err error) {
	defer recoverBookReRender(&err)
	if s == nil {
		bookReRenderNull()
	}
	r := newBookReRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPBookReModPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, bookReRenderEqual
	r.top(func() legacy.Text { return r.lang(t("\u4fee\u6539\u56de\u590d|\u4fee\u6539\u56de\u8907|Modify Reply")) })
	back := func(prefix, label string) legacy.Text {
		return cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_re.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"), r.lang(t(label)), t("</a>"))
	}
	status := func() {
		if eq(s.INFO, "OK") {
			r.write(func() legacy.Text {
				return cat(t("<b>"), r.lang(t("\u4fee\u6539\u6210\u529f\uff01|\u4fee\u6539\u6210\u529f\uff01|Modify successfully!")), t("</b> "), back("", "\u8fd4\u56de|\u8fd4\u56de|Back"), t("<br/>"))
			})
		} else if eq(s.INFO, "NULL") {
			r.write(func() legacy.Text {
				return cat(t("<b>"), r.lang(t("\u5185\u5bb9\u8981\u5927\u4e8e2\u5b57\uff01|\u5185\u5bb9\u8981\u5927\u4e8e2\u5b57\uff01|Content to more than 2 words!")), t("</b><br/>"))
			})
		}
	}
	content := func() legacy.Text {
		model := s.Reply
		if model == nil {
			bookReRenderNull()
		}
		if p.ReplyText != nil {
			return bookReRenderMust(p.ReplyText(model, "content"))
		}
		return model.Content
	}
	form := func(wml bool) {
		r.write(func() legacy.Text {
			return cat(r.lang(t("\u56de\u590d\u5185\u5bb9|\u56de\u8907\u5167\u5bb9|Reply Content")), t("*:<br/>"))
		})
		r.write(func() legacy.Text {
			name := t("content")
			if wml {
				name = cat(name, s.R)
			}
			return cat(t("<input type=\"text\"  name=\""), name, t("\" value=\""), content(), t("\" /><br/>"))
		})
		if wml {
			r.write(func() legacy.Text {
				return cat(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_re_mod.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			})
		}
		field := func(name string, value func() legacy.Text) {
			r.write(func() legacy.Text {
				prefix := "<input type=\"hidden\" name=\""
				if wml {
					prefix = "<postfield name=\""
				}
				return cat(t(prefix+name+"\" value=\""), value(), t("\"/>"))
			})
		}
		field("action", func() legacy.Text { return t("gomod") })
		field("id", func() legacy.Text { return s.ID })
		field("reid", func() legacy.Text { return s.ReID })
		field("classid", func() legacy.Text { return s.ClassID })
		field("siteid", func() legacy.Text { return s.SiteID })
		field("page", func() legacy.Text { return s.Page })
		field("lpage", func() legacy.Text { return s.LPage })
		if wml {
			field("content", func() legacy.Text { return cat(t("$(content"), s.R, t(")")) })
		}
		field("sid", func() legacy.Text { return s.SID })
		if wml {
			r.write(func() legacy.Text {
				return cat(t("</go>"), r.lang(t("\u4fee \u6539|\u4fee \u6539|Modify")), t("</anchor><br/>"))
			})
		} else {
			r.write(func() legacy.Text {
				return cat(t("<input type=\"submit\" name=\"g\" value=\""), r.lang(t("\u4fee \u6539|\u4fee \u6539|Modify")), t("\"/><br/>"))
			})
			r.literal("</form></div>")
		}
	}
	const note = "\u8bf4\u660e:\u4e3a\u5b89\u5168\u8d77\u89c1\uff0c\u666e\u901a\u4f1a\u5458\u53d1\u8868\u56de\u590d\u5185\u5bb9\u4e2d\u7684[sid]\u4f1a\u8fc7\u6ee4\u6389\uff0c\u5982\u6709\u9700\u8981\u8bf7\u6dfb\u52a0\u56de\u53bb\uff01"
	const listLabel = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
	if eq(s.Ver, "1") {
		r.literal("<p>")
		r.write(func() legacy.Text { return s.ERROR })
		status()
		form(true)
		r.literal("<br/>" + note)
		r.write(func() legacy.Text { return back("<br/>", listLabel) })
		r.literal("</p>")
	} else {
		r.write(func() legacy.Text {
			return cat(t("<div class=\"title\">"), r.lang(t("\u4fee\u6539\u64cd\u4f5c|\u4fee\u6539\u64cd\u4f5c|Modify")), t("</div>"))
		})
		r.write(func() legacy.Text { return s.ERROR })
		r.literal("<div class=\"tip\">")
		status()
		r.literal("</div>")
		r.literal("<div class=\"content\">")
		// Preserve the original aciont typo: changing it changes browser submission.
		r.write(func() legacy.Text {
			return cat(t("<form name=\"f\" aciont=\""), s.HTTPStart, t("bbs/Book_re_mod.aspx\" method=\"post\">"))
		})
		form(false)
		r.literal("<div class=\"subtitle\">")
		r.literal(note)
		r.literal("</div>")
		r.literal("<div class=\"mylink\">")
		r.write(func() legacy.Text { return back("", listLabel) })
		r.literal("</div>")
	}
	r.down()
	return false, nil
}
