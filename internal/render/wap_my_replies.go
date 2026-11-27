package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"strconv"
)

type WAPMyRepliesRenderSteps = WAPBookReplyRenderSteps

// Original CP936 Book_Re_My.aspx body. Raw reply/nickname HTML, null-list
// distinction, pager fragments and the original admin link are preserved.
func RenderWAPMyReplies(s *auth.WAPMyRepliesState, p WAPMyRepliesRenderSteps) (ended bool, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookReplyRenderFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	null := func() { panic(wapBookReplyRenderFailure{&WAPBookReplyRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookReplyRenderFailure{auth.ErrWAPMyRepliesPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	num := func(n int64) legacy.Text { return t(strconv.FormatInt(n, 10)) }
	eq := func(v legacy.Text, x string) bool { return bookReplyRenderEqual(v, t(x)) }
	write := func(value func() legacy.Text) {
		receiver := p.Write
		if p.Response != nil {
			receiver = bookReplyRenderMust(p.Response())
		}
		if receiver == nil {
			pending()
		}
		bookReplyRenderMust(true, receiver(value()))
	}
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookReplyRenderMust(p.GetLang(v))
		}
		return bookReplyRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	write(func() legacy.Text {
		if p.Top == nil {
			pending()
		}
		return bookReplyRenderMust(p.Top(lang(cat(t("\u67e5\u770b"), s.ToUserID, t("\u56de\u590d|\u67e5\u770b+this.touserid+\u56de\u8907|View Reply"))), s.WML))
	})
	put := func(v ...legacy.Text) { s.StrHTML = append(s.StrHTML, cat(v...)...) }
	wml := eq(s.Ver, "1")
	if wml {
		if s.Class == nil {
			null()
		}
		position := s.Class.Position
		if p.ClassText != nil {
			position = bookReplyRenderMust(p.ClassText(s.Class, "position"))
		}
		put(t("<p align=\""), position, t("\">"), s.ERROR)
	} else {
		put(s.ERROR, t("<div class=\"mylink\">"))
	}
	nav := func(ot legacy.Text) legacy.Text {
		return cat(s.HTTPStart, t("bbs/book_re_my.aspx?action=class&amp;touserid="), s.ToUserID,
			t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), num(int64(s.CurrentPage)),
			t("&amp;lpage="), s.LPage, t("&amp;ot="), ot, t("&amp;go="), s.R, t("&amp;sid="), s.SID)
	}
	put(t("<a href=\""), nav(s.OT), t("\">\u5237\u65b0</a> "))
	if eq(s.OT, "1") {
		put(t("<a href=\""), nav(t("0")), t("\">\u6309\u6700\u65b0\u56de\u590d</a> "))
	} else {
		put(t("<a href=\""), nav(t("1")), t("\">\u6309\u6700\u65e9\u56de\u590d</a> "))
	}
	if wml {
		put(t("<br/>"))
	} else {
		put(t("</div>"))
	}
	if p.CheckManager == nil {
		pending()
	}
	if bookReplyRenderMust(p.CheckManager(t("04"), t(""))) {
		if !wml {
			put(t("<div class=\"tip\">"))
		}
		put(t("<a href=\""), s.HTTPStart, t("bbs/Book_re_delmy.aspx?action=go&amp;siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;page="), num(int64(s.CurrentPage)),
			t("&amp;touserid="), s.ToUserID, t("&amp;ot="), s.OT, t("&amp;sid="), s.SID,
			t("\">\u6e05\u7a7a("), s.ToUserID, t(")\u7684\u6240\u6709\u56de\u590d</a><br/>"))
		if !wml {
			put(t("</div>"))
		}
	}
	put(s.LinkTOP)
	s.KK = s.KK + ((s.CurrentPage - 1) * s.PageSize) - 1
	if s.List != nil {
		for i, row := range s.List.Rows {
			if !wml {
				if i%2 == 0 {
					put(t("<div class=\"line1\">"))
				} else {
					put(t("<div class=\"line2\">"))
				}
			}
			if eq(s.OT, "1") {
				s.Index = int64(s.KK + 1)
			} else {
				s.Index = s.Total - int64(s.KK)
			}
			if row == nil {
				null()
			}
			put(num(s.Index), t(".<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
				t("&amp;touserid="), num(row.UserID), t("&amp;backurl=&amp;sid="), s.SID, t("\">"),
				row.Nickname, t("("), num(row.UserID), t(")</a>:"), row.Content, t("<br/> "))
			date := legacy.Text(nil)
			if p.FormatDate != nil {
				date = bookReplyRenderMust(p.FormatDate(row.ReDate))
			} else {
				date = bookReplyRenderMust(legacy.FormatCLRReplyDateZhCN(t("{0:MM-dd HH:mm}"), row.ReDate))
			}
			put(date, t(" <a href=\""), s.HTTPStart, t("bbs/book_view.aspx?siteid="), s.SiteID,
				t("&amp;classid="), num(row.ClassID), t("&amp;id="), num(row.BookID), t("&amp;sid="), s.SID, t("\">\u67e5\u770b</a>"))
			if wml {
				put(t("<br/>"))
			} else {
				put(t("</div>"))
			}
			s.KK++
		}
	}
	if s.List == nil {
		if wml {
			put(t("\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01<br/>"))
		} else {
			put(t("<div class=\"tip\">\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01</div>"))
		}
	}
	put(s.LinkURL)
	if !wml {
		put(t("<div class=\"mylink\">"))
	}
	put(t("<a href=\""), s.HTTPStart, t("myfile.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID,
		t("\">\u6211\u7684\u5730\u76d8</a> <a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID,
		t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>"))
	if p.GetVS == nil {
		pending()
	}
	put(bookReplyRenderMust(p.GetVS(s.WML)))
	if wml {
		put(t("</p>"))
	} else {
		put(t("</div>"))
	}
	write(func() legacy.Text {
		if p.Convert == nil {
			pending()
		}
		return bookReplyRenderMust(p.Convert(s.StrHTML, s.WML))
	})
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return bookReplyRenderMust(p.Down(s.WML))
	})
	return false, nil
}
