package render

import (
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookReDelRenderSteps struct {
	WAPBookLockRenderSteps
	ReplyNumber func(*auth.WAPBBSReplyModel, string) (int64, error)
}

func RenderWAPBookReDel(s *auth.WAPBookReDelState, p WAPBookReDelRenderSteps) (ended bool, err error) {
	defer recoverBookReRender(&err)
	if s == nil {
		bookReRenderNull()
	}
	r := newBookReRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPBookReDelPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, bookReRenderEqual
	r.top(func() legacy.Text {
		return r.lang(t("\u8bba\u575b\u56de\u590d|\u8ad6\u58c7\u56de\u8907|Forum Replies"))
	})
	back := func(prefix string) legacy.Text {
		return cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_re.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"), r.lang(t("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")), t("</a>"))
	}
	confirm := func(sub string) {
		r.write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("bbs/book_re_del.aspx?action=godel&amp;reid="), s.ReID, t("&amp;id="), s.ID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t(sub+"&amp;lpage="), s.LPage, t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;sid="), s.SID, t("\">"), r.lang(t("\u786e\u5b9a\u5220\u9664\uff01|\u786e\u5b9a\u5220\u9664\uff01|submit")), t("</a><br/>"))
		})
	}
	choices := func() {
		user, model := s.UserID, s.Reply
		if model == nil {
			bookReRenderNull()
		}
		owner := model.UserID
		if p.ReplyNumber != nil {
			owner = bookReRenderMust(p.ReplyNumber(model, "userid"))
		}
		if user != nil && slices.Equal(user, t(strconv.FormatInt(owner, 10))) {
			r.literal("\u5220\u9664\u81ea\u5df1\u56de\u8d34\u62632\u500d\u5e01\u548c\u7ecf\u9a8c<br/>")
			confirm("")
		} else {
			r.literal("1.\u5220\u9664\u56de\u8d34\u62631\u500d\u5e01\u548c\u7ecf\u9a8c<br/>")
			confirm("&amp;sub=1")
			r.literal("2.\u5220\u9664\u56de\u8d34\u62632\u500d\u5e01\u548c\u7ecf\u9a8c<br/>")
			confirm("&amp;sub=2")
			r.literal("3.\u5220\u9664\u56de\u8d34\u4e0d\u6263\u5e01\u548c\u7ecf\u9a8c<br/>")
			confirm("&amp;sub=0")
		}
	}
	success := func() {
		r.write(func() legacy.Text {
			return cat(t("<b>"), r.lang(t("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!")), t("</b><br/>"))
		})
	}
	if eq(s.Ver, "1") {
		r.literal("<p>")
		r.write(func() legacy.Text { return s.ERROR })
		if eq(s.INFO, "") {
			choices()
		} else if eq(s.INFO, "OK") {
			success()
		}
		r.literal("<br/>\u8bf4\u660e:\u5982\u6709\u9644\u4ef6\u4e00\u5e76\u5220\u9664\u3002")
		r.write(func() legacy.Text { return back("<br/>") })
		r.literal("</p>")
	} else {
		r.write(func() legacy.Text {
			return cat(t("<div class=\"title\">"), r.lang(t("\u5220\u9664\u64cd\u4f5c|\u522a\u9664\u64cd\u4f5c|delete")), t("</div>"))
		})
		r.write(func() legacy.Text { return s.ERROR })
		if eq(s.INFO, "") {
			r.literal("<div class=\"content\">")
			choices()
			r.literal("</div>")
		} else if eq(s.INFO, "OK") {
			r.literal("<div class=\"tip\">")
			success()
			r.literal("</div>")
		}
		r.literal("<div class=\"tip\">")
		r.literal("\u8bf4\u660e:\u5982\u6709\u9644\u4ef6\u4e00\u5e76\u5220\u9664\u3002")
		r.literal("</div>")
		r.literal("<div class=\"mylink\">")
		r.write(func() legacy.Text { return back("") })
		r.literal("</div>")
	}
	r.down()
	return false, nil
}
