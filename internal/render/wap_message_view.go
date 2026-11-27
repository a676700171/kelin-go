package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Preserve every live model/list access and original Response boundary.
func RenderWAPMessageListView(s *auth.WAPMessageListViewState, p WAPMessageListViewRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPMessageListViewPending)
	h := wapPrivateMessageRenderHelpers{r: r, c: wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}, p: p}
	r.write(func() legacy.Text {
		return h.c.top(r.lang(legacy.TextFromString("\u67e5\u770b\u4fe1\u606f|\u67e5\u770b\u4fe1\u606f|view Message")))
	})
	if personalRenderEqual(s.Ver, "1") {
		r.write(func() legacy.Text { return legacy.TextFromString("<p>") })
		r.write(func() legacy.Text { return s.ERROR })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>"), h.text(s.Book, "title")), legacy.TextFromString("</b><br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u53d1\u4ef6\u4eba:</b><a href=\""), s.HTTPStart), legacy.TextFromString("bbs/userinfo.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;touserid=")), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("&amp;backurl=")), h.encode(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("bbs/messagelist.aspx?siteid="), s.SiteID), legacy.TextFromString("&amp;classid=0&amp;types=")), s.Types))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), h.text(s.Book, "nickname")), legacy.TextFromString("</a><br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u65f6\u95f4:</b>"), h.dateText(h.date(s.Book, "addtime"))), legacy.TextFromString("<br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u5185\u5bb9:</b>"), r.convert(h.text(s.Book, "content"))), legacy.TextFromString("<br/>"))
		})
		if h.number(s.Book, "isnew") == int64(2) {
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=2&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;touserid=")), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("&amp;id=")), s.ID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u91cd\u53d1/\u8f6c\u53d1</a><br/>"))
			})
		} else {
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"text\"  name=\"content"), s.R), legacy.TextFromString("\" value=\"\" size=\"8\" />"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<anchor><go href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			})
			r.write(func() legacy.Text { return legacy.TextFromString("<postfield name=\"action\" value=\"gomod\"/>") })
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"classid\" value=\""), s.ClassID), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"types\" value=\""), s.Types), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"backurl\" value=\""), s.BackURL), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text { return legacy.TextFromString("<postfield name=\"title\" value=\"\"/>") })
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"content\" value=\"$(content"), s.R), legacy.TextFromString(")\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"touseridlist\" value=\""), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<postfield name=\"sid\" value=\""), s.SID), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("</go>"), r.lang(legacy.TextFromString("\u901f\u56de|\u901f\u56de|Send"))), legacy.TextFromString("</anchor><br/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=0&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;touserid=")), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u56de\u590d/\u8f6c\u53d1</a><br/>"))
			})
			r.write(func() legacy.Text {
				return legacy.TextFromString("\u6b64\u7528\u6237\u6700\u8fd1\u53d1\u6765\u77ed\u4fe1\u606f:<br/>--------<br/>")
			})
			html := legacy.Text{}
			for i := 0; (s.List != nil) && (i < h.count(s.List)); i++ {
				html = append(html, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(h.intText(int64((i+1))), legacy.TextFromString(".\u65f6\u95f4:")), h.dateText(h.date(h.item(s.List, i), "addtime"))), legacy.TextFromString("<br/>"))...)
				html = append(html, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("\u6807\u9898:"), h.text(h.item(s.List, i), "title")), legacy.TextFromString("<br/>"))...)
				html = append(html, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("\u5185\u5bb9:"), h.text(h.item(s.List, i), "content")), legacy.TextFromString("<br/>----------<br/>"))...)
			}
			if !personalRenderEqual(append(legacy.Text{}, html...), "") {
				r.write(func() legacy.Text { return r.convert(append(legacy.Text{}, html...)) })
			}
		}
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), s.Page), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("wapindex.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=0&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u9996\u9875</a>"))
		})
		r.write(func() legacy.Text { return h.c.vs() })
		r.write(func() legacy.Text { return legacy.TextFromString("</p>") })
	} else {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<div class=\"title\">"), r.lang(legacy.TextFromString("\u67e5\u770b\u4fe1\u606f|\u67e5\u770b\u4fe1\u606f|view Message"))), legacy.TextFromString("</div>"))
		})
		r.write(func() legacy.Text { return legacy.TextFromString("<div class=\"subtitle\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), s.BackURL), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
		})
		r.write(func() legacy.Text { return legacy.TextFromString("</div>") })
		r.write(func() legacy.Text { return legacy.TextFromString("<div class=\"content\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>"), h.text(s.Book, "title")), legacy.TextFromString("</b><br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u53d1\u4ef6\u4eba:</b><a href=\""), s.HTTPStart), legacy.TextFromString("bbs/userinfo.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;touserid=")), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("&amp;backurl=")), h.encode(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("bbs/messagelist.aspx?siteid="), s.SiteID), legacy.TextFromString("&amp;classid=0&amp;types=")), s.Types))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">")), h.text(s.Book, "nickname")), legacy.TextFromString("</a><br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u65f6\u95f4:</b>"), h.dateText(h.date(s.Book, "addtime"))), legacy.TextFromString("<br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<b>\u5185\u5bb9:</b>"), r.convert(h.text(s.Book, "content"))), legacy.TextFromString("<br/>"))
		})
		if h.number(s.Book, "isnew") == int64(2) {
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=2&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;touserid=")), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("&amp;id=")), s.ID), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u91cd\u53d1/\u8f6c\u53d1</a><br/>"))
			})
		} else {
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<form name=\"f\" action=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx\" method=\"post\">"))
			})
			r.write(func() legacy.Text {
				return legacy.TextFromString("<input type=\"text\"  name=\"content\" value=\"\" size=\"8\" />")
			})
			r.write(func() legacy.Text {
				return legacy.TextFromString("<input type=\"hidden\" name=\"action\" value=\"gomod\"/>")
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"types\" value=\""), s.Types), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"backurl\" value=\""), s.BackURL), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text { return legacy.TextFromString("<input type=\"hidden\" name=\"title\" value=\"\"/>") })
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"touseridlist\" value=\""), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"hidden\" name=\"sid\" value=\""), s.SID), legacy.TextFromString("\"/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<input type=\"submit\" name=\"g\" value=\""), r.lang(legacy.TextFromString("\u901f\u56de|\u901f\u56de|Send"))), legacy.TextFromString("\"/></form><br/>"))
			})
			r.write(func() legacy.Text {
				return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist_add.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=0&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;touserid=")), h.intText(int64(h.number(s.Book, "userid")))), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u56de\u590d/\u8f6c\u53d1</a><hr/>"))
			})
			r.write(func() legacy.Text {
				return legacy.TextFromString("\u6b64\u7528\u6237\u6700\u8fd1\u53d1\u6765\u77ed\u4fe1\u606f:<br/>--------<br/>")
			})
			html := legacy.Text{}
			for i := 0; (s.List != nil) && (i < h.count(s.List)); i++ {
				html = append(html, bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(h.intText(int64((i+1))), legacy.TextFromString(".\u65f6\u95f4:")), h.dateText(h.date(h.item(s.List, i), "addtime"))), legacy.TextFromString("<br/>"))...)
				html = append(html, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("\u6807\u9898:"), h.text(h.item(s.List, i), "title")), legacy.TextFromString("<br/>"))...)
				html = append(html, bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("\u5185\u5bb9:"), h.text(h.item(s.List, i), "content")), legacy.TextFromString("<br/>----------<br/>"))...)
			}
			if !personalRenderEqual(append(legacy.Text{}, html...), "") {
				r.write(func() legacy.Text { return r.convert(append(legacy.Text{}, html...)) })
			}
		}
		r.write(func() legacy.Text { return legacy.TextFromString("</div>") })
		r.write(func() legacy.Text { return legacy.TextFromString("<div class=\"mylink\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("bbs/messagelist.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=")), s.ClassID), legacy.TextFromString("&amp;types=")), s.Types), legacy.TextFromString("&amp;backurl=")), h.encode(s.BackURL)), legacy.TextFromString("&amp;page=")), s.Page), legacy.TextFromString("&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(bookReplyRenderConcat(legacy.TextFromString("<a href=\""), s.HTTPStart), legacy.TextFromString("wapindex.aspx?siteid=")), s.SiteID), legacy.TextFromString("&amp;classid=0&amp;sid=")), s.SID), legacy.TextFromString("\">\u8fd4\u56de\u9996\u9875</a>"))
		})
		r.write(func() legacy.Text { return h.c.vs() })
		r.write(func() legacy.Text { return legacy.TextFromString("</div>") })
	}
	r.write(func() legacy.Text { return h.c.down() })
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
