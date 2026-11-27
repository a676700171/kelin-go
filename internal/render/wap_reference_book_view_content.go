package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceBookViewContentSteps struct {
	Common WAPBookViewUpperRenderSteps
	// The second package adds this property; the original model cannot imply zero.
	MyGetMoney func(*auth.WAPBBSModel) (int64, error)
}

// The reference prelude differs from the old ASPX: a null author skips the
// city normalization, although a later author-card access may still fail.
func BeginWAPReferenceBookViewRender(s *auth.WAPBookViewState, p WAPBookViewBeginRenderSteps) (err error) {
	defer bookViewRenderRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		bookViewRenderNull()
	}
	if p.Response == nil {
		bookViewRenderPending()
	}
	write := bookViewRenderMust(p.Response())
	if s.Book == nil {
		bookViewRenderNull()
	}
	if p.Top == nil {
		bookViewRenderPending()
	}
	top := bookViewRenderMust(p.Top(s.Book.BookTitle, s.WML))
	if write == nil {
		bookViewRenderNull()
	}
	bookViewRenderMust(true, write(top))
	if s.ToUser != nil {
		user, ok := s.ToUser.(*auth.WAPUserModel)
		if !ok {
			bookViewRenderPending()
		}
		if user != nil {
			if user.City == nil {
				bookViewRenderNull()
			}
			if len(user.City.Trim()) == 0 {
				bookViewRenderUser(s.ToUser).City = legacy.TextFromString("\u4ea4\u53cb")
			}
		}
	}
	if s.Book == nil {
		bookViewRenderNull()
	}
	if s.Book.IsLock == 1 {
		s.Content = legacy.TextFromString("")
	}
	return nil
}

// AppendWAPReferenceBookViewContent implements the selected reference ASPX's
// HTML body prefix (lines 324-459). Content must already have passed the original
// visibility/charge lifecycle. This stage never reads BookContent or reruns Load.
func AppendWAPReferenceBookViewContent(s *auth.WAPBookViewState, p WAPReferenceBookViewContentSteps) (web legacy.Text, err error) {
	defer bookViewRenderRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		bookViewRenderNull()
	}
	r := wapBookViewUpperRun{s: s, p: p.Common}
	t, c, n := legacy.TextFromString, viewText, viewNumber
	if p.Common.ShowWEBView == nil {
		bookViewRenderPending()
	}
	web = bookViewRenderMust(p.Common.ShowWEBView(s.ClassID))
	if r.ad().ThreeShowTop == nil || len(r.ad().ThreeShowTop) != 0 {
		r.append(func() legacy.Text { return r.ad().ThreeShowTop })
	}
	r.raw("<!--web-->")
	if r.book().IsCheck == 2 {
		r.raw("<div class=\"tip\"><b>\u6b64\u5e16\u5df2\u5728\u56de\u6536\u7ad9\uff01</b></div>")
	}
	r.raw(`<div class="content2">`)
	r.raw(`<div class="bbsvivetop">`)
	r.append(func() legacy.Text { return c(t(`<h2 class="titleview">`), r.book().BookTitle, t("</h2> ")) })
	r.append(func() legacy.Text {
		return c(t(`<span class="subtitleview2">`), r.date(), t("&nbsp;&nbsp;\u4eba\u6c14 "), n(r.book().BookClick), t("&nbsp;&nbsp;&nbsp;&nbsp;"))
	})
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_list.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;">`), r.column().Name, t("</a>&nbsp;&nbsp;"))
	})
	r.raw("</div>")
	r.raw(`<div class="bbscontent">`)
	if r.book().Topic > 0 {
		r.raw(`<div class="con">`)
		r.append(func() legacy.Text {
			prefix := c(t("\u4e13\u9898\uff1a<a href=\""), s.HTTPStart, t(`bbs/book_list.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;stype=`), n(r.book().Topic), t(`">`))
			if p.Common.SmallType == nil {
				bookViewRenderPending()
			}
			name := bookViewRenderMust(p.Common.SmallType(s.SiteID, n(r.book().Topic)))
			return c(prefix, name, t("</a> "))
		})
		r.raw("</div>")
	}
	if r.book().SendMoney > 0 {
		r.raw(`<div class="con">`)
		r.append(func() legacy.Text {
			return c(t("\u60ac\u8d4f:"), n(r.book().SendMoney), t(" \u5df2\u8d4f:"), n(r.book().HasMoney), t("<br/>"))
		})
		r.raw("</div>")
	}
	if r.book().FreeMoney > 0 {
		r.raw(`<div class="con">`)
		r.append(func() legacy.Text {
			return c(t("\u603b\u793c\u91d1:"), n(r.book().FreeMoney), t(" \u5df2\u6d3e:"), n(int64(uint64(r.book().FreeMoney)-uint64(r.book().FreeLeftMoney))), t("(\u4f59"), n(r.book().FreeLeftMoney), t(")<br/>"))
		})
		r.raw("\u65b9\u5f0f:")
		rule := r.book().FreeRule
		if rule == nil {
			bookViewRenderNull()
		}
		parts := splitViewUnits(rule, '_')
		first := splitViewUnits(parts[0], '|')
		if len(parts) < 2 {
			panic(wapReplyRenderFailure{&WAPBookViewReplyRenderError{Kind: "System.IndexOutOfRangeException"}})
		}
		second := splitViewUnits(parts[1], '|')
		amount := func(i int) legacy.Text {
			if i >= len(second) {
				panic(wapReplyRenderFailure{&WAPBookViewReplyRenderError{Kind: "System.IndexOutOfRangeException"}})
			}
			return second[i]
		}
		if len(first) == 1 {
			r.append(func() legacy.Text { return c(t("\u6bcf\u4eba\u6bcf\u65e5\u4e00\u6b21\u6d3e\u793c:"), amount(0)) })
		} else {
			for i := range first {
				r.append(func() legacy.Text { return c(t("<br/>\u697c\u5c42:"), first[i], t("\u6d3e\u793c:"), amount(i)) })
			}
		}
		r.raw("</div>")
	}
	reward := func() int64 {
		book := r.book()
		if p.MyGetMoney == nil {
			bookViewRenderPending()
		}
		return bookViewRenderMust(p.MyGetMoney(book))
	}
	if reward() > 0 {
		r.raw(`<div class="con">`)
		r.append(func() legacy.Text {
			return c(t("<br/>[\u5956\u52b1]: <b>"), n(reward()), t(" "), r.site().SiteMoneyName, t("</b>"))
		})
		r.raw("</div>")
	}
	r.append(func() legacy.Text { return s.Content })
	r.append(func() legacy.Text { return s.LinkURL })
	if r.book().IsVote == 1 {
		r.raw(`<div class="fujian">`)
		r.raw("\u6295\u7968\u9009\u9879\uff1a<br/>")
		var list *auth.WAPBBSVoteList
		if s.VoteList != nil {
			var ok bool
			list, ok = s.VoteList.(*auth.WAPBBSVoteList)
			if !ok {
				bookViewRenderPending()
			}
		}
		for i := 0; list != nil && i < len(list.Rows); i++ {
			r.append(func() legacy.Text {
				row := list.Rows[i]
				if row == nil {
					bookViewRenderNull()
				}
				return c(t(`[<a href="`), s.HTTPStart, t(`bbs/book_view_toVote.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;vid=`), n(row.VID), t(`&amp;vpage=`), viewCurrent(s.CurrentPage), t(`&amp;lpage=`), s.LPage, t(`&amp;id=`), s.ID, t("\">\u6295</a>]"), viewCurrent(int64(i)+1), t("."), row.VoteTitle, t("("), n(row.VoteClick), t(")<br/>"))
			})
		}
		r.raw("</div>")
	}
	if r.book().WhyLock == nil || len(r.book().WhyLock) != 0 {
		r.raw(`<div class="Record">`)
		if r.book().WhyLock == nil {
			bookViewRenderNull()
		}
		r.book().WhyLock = r.book().WhyLock.Replace("<br/>", "|")
		parts := splitViewUnits(r.book().WhyLock, '|')
		r.book().WhyLock = parts[0]
		r.append(func() legacy.Text { return r.book().WhyLock.Replace("{", "").Replace("}", "") })
		r.raw("")
		if len(parts) > 2 {
			r.append(func() legacy.Text {
				return c(t(`&nbsp;&nbsp;&nbsp;<a href="`), s.HTTPStart, t(`bbs/Book_View_log.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t("\">\u66f4\u591a</a>"))
			})
		}
		r.raw("</div>")
	}
	r.raw("</div>")
	return web, nil
}
