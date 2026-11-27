package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookReTopRenderSteps = WAPBookLockRenderSteps

func RenderWAPBookReTop(s *auth.WAPBookReTopState, p WAPBookReTopRenderSteps) (ended bool, err error) {
	defer recoverBookReRender(&err)
	if s == nil {
		bookReRenderNull()
	}
	r := newBookReRenderRuntime(s.WAPLoadBodyState, p, auth.ErrWAPBookReTopPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, bookReRenderEqual
	r.literal("\r\n")
	cn, en := t(""), t("")
	if eq(s.Tops, "0") {
		cn, en = t("\u53d6\u6d88"), t("Cancel")
	}
	r.top(func() legacy.Text {
		return r.lang(cat(cn, t("\u7f6e\u9802\u56de\u590d|"), cn, t("\u7f6e\u9802\u56de\u8907|"), en, t(" Top Replies")))
	})
	back := func(prefix string) legacy.Text {
		return cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_re.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"), r.lang(t("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")), t("</a>"))
	}
	confirm := func() {
		r.write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("bbs/book_re_top.aspx?action=gomod&amp;tops="), s.Tops, t("&amp;reid="), s.ReID, t("&amp;id="), s.ID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;sid="), s.SID, t("\">"), r.lang(cat(t("\u786e\u5b9a\u8981"), cn, t("\u7f6e\u9876\u6b64\u56de\u590d\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981"), cn, t("\u7f6e\u9802\u6b64\u56de\u8907\u55ce\uff1f\u662f\uff01|Are you sure? YES"))), t("</a><br/>"))
		})
	}
	success := func() {
		r.write(func() legacy.Text {
			return cat(t("<b>"), r.lang(cat(cn, t("\u7f6e\u9876\u6210\u529f\uff01|"), cn, t("\u7f6e\u9802\u6210\u529f\uff01|"), en, t(" TOP successfully!"))), t("</b><br/>"))
		})
	}
	if eq(s.Ver, "1") {
		r.literal("<p>")
		r.write(func() legacy.Text { return s.ERROR })
		if eq(s.INFO, "") {
			confirm()
		} else if eq(s.INFO, "OK") {
			success()
		}
		r.write(func() legacy.Text { return back("<br/>") })
		r.literal("</p>")
	} else {
		r.write(func() legacy.Text {
			return cat(t("<div class=\"title\">"), r.lang(t("\u7f6e\u9876\u64cd\u4f5c|\u7f6e\u9802\u64cd\u4f5c|TOP")), t("</div>"))
		})
		r.write(func() legacy.Text { return s.ERROR })
		if eq(s.INFO, "") {
			r.literal("<div class=\"content\">")
			confirm()
			r.literal("</div>")
		} else if eq(s.INFO, "OK") {
			r.literal("<div class=\"tip\">")
			success()
			r.literal("</div>")
		}
		r.literal("<div class=\"mylink\">")
		r.write(func() legacy.Text { return back("") })
		r.literal("</div>")
	}
	r.down()
	return false, nil
}
