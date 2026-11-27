package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceBookViewReplySteps struct {
	Common        WAPBookViewUpperRenderSteps
	HeadImage     func(legacy.Text, legacy.Text) (legacy.Text, error)
	ColorNickname func(legacy.Text, legacy.Text) (legacy.Text, error)
	ReplyText     func(*auth.WAPBBSReplyModel, string) (legacy.Text, error)
	CheckManager  func(legacy.Text, legacy.Text) (bool, error)
	FormatDate    func(legacy.CLRDateTimeValue) (legacy.Text, error)
}

// Render the prepared reply list (reference ASPX 657-801), without reloading
// replies, bypassing content filtering or fabricating the newer profile fields.
func AppendWAPReferenceBookViewReplies(s *auth.WAPBookViewState, p WAPReferenceBookViewReplySteps) (err error) {
	defer bookViewRenderRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		bookViewRenderNull()
	}
	r := wapBookViewUpperRun{s: s, p: p.Common}
	t, c, n := legacy.TextFromString, viewText, viewNumber
	list := func() *auth.WAPBBSReplyList {
		if s.ReplyList == nil {
			return nil
		}
		v, ok := s.ReplyList.(*auth.WAPBBSReplyList)
		if !ok {
			bookViewRenderPending()
		}
		return v
	}
	row := func(i int) *auth.WAPBBSReplyModel {
		v := list()
		if v == nil {
			bookViewRenderNull()
		}
		if i < 0 || i >= len(v.Rows) {
			panic(wapReplyRenderFailure{&WAPBookViewReplyRenderError{Kind: "System.ArgumentOutOfRangeException"}})
		}
		if v.Rows[i] == nil {
			bookViewRenderNull()
		}
		return v.Rows[i]
	}
	field := func(i int, name string) legacy.Text {
		v := row(i)
		if p.ReplyText == nil {
			bookViewRenderPending()
		}
		return bookViewRenderMust(p.ReplyText(v, name))
	}
	r.raw(`<div id="bbsrelist">`)
	for i := 0; list() != nil && i < len(list().Rows) && i < 5; i++ {
		if i%2 == 0 {
			r.raw(`<div class="line4">`)
		} else {
			r.raw(`<div class="line5">`)
		}
		r.append(func() legacy.Text {
			prefix := c(t(`<table><tbody><tr><td valign="top" align="center" style="width:50px;"><a href="`), s.HTTPStart,
				t(`bbs/userinfo.aspx?siteid=`), s.SiteID, t(`&amp;touserid=`), n(row(i).UserID), t(`&amp;backurl=`))
			back := r.encode(r.query())
			prefix = c(prefix, back, t(`"><div style="width:50px;height:50px;border-width: 0px;-moz-border-radius: 25px;-khtml-border-radius: 25px;-webkit-border-radius: 25px;border-radius: 25px;padding:0px; margin-top:5px; background:url(`))
			start := s.HTTPStart
			head := field(i, "headimg")
			if p.HeadImage == nil {
				bookViewRenderPending()
			}
			img := bookViewRenderMust(p.HeadImage(start, head))
			return c(prefix, img, t(`); background-size:100% 100%"></div></a><p align="center" style="font-size:14px">`))
		})
		// k is an Int32 page field; subtraction itself is unchecked Int64.
		viewCurrent(s.K)
		index := int64(uint64(r.book().BookRe) - uint64(s.K))
		if row(i).BookTop == 1 && s.CurrentPage == 1 {
			r.raw("\u9876\u697c")
		} else {
			switch index {
			case 1:
				r.raw("\u6c99\u53d1")
			case 2:
				r.raw("\u6905\u5b50")
			case 3:
				r.raw("\u5730\u677f")
			default:
				r.append(func() legacy.Text { return c(n(index), t("\u697c")) })
			}
		}
		r.append(func() legacy.Text {
			prefix := c(t(`</p></td><td style="width:100%;padding-left:5px"><a href="`), s.HTTPStart,
				t(`bbs/userinfo.aspx?siteid=`), s.SiteID, t(`&amp;touserid=`), n(row(i).UserID), t(`&amp;backurl=`))
			back := r.encode(r.query())
			id, nick := n(row(i).UserID), row(i).Nickname
			if p.ColorNickname == nil {
				bookViewRenderPending()
			}
			name := bookViewRenderMust(p.ColorNickname(id, nick))
			return c(prefix, back, t(`">`), name, t(`</a>`))
		})
		if slices.Equal(field(i, "sex"), t("1")) && slices.Equal(field(i, "isonline"), t("1")) {
			r.raw(`<img class="Sex" src="/Template/default/useinfo/mr.png" alt="." />`)
		} else if slices.Equal(field(i, "sex"), t("1")) && slices.Equal(field(i, "isonline"), t("0")) {
			r.raw(`<img class="Sex" src="/Template/default/useinfo/mr-off.png" alt="." />`)
		} else if slices.Equal(field(i, "sex"), t("0")) && slices.Equal(field(i, "isonline"), t("1")) {
			r.raw(`<img class="Sex" src="/Template/default/useinfo/miss.png" alt="." />`)
		} else {
			r.raw(`<img class="Sex" src="/Template/default/useinfo/miss-off.png" alt="." />`)
		}
		r.append(func() legacy.Text {
			date := row(i).ReDate
			var value legacy.Text
			if p.FormatDate == nil {
				value = bookViewRenderMust(legacy.FormatCLRReplyDateZhCN(t("{0:MM-dd HH:mm}"), date))
			} else {
				value = bookViewRenderMust(p.FormatDate(date))
			}
			return c(t(`<span class="right">`), value, t(`</span><br>`))
		})
		r.append(func() legacy.Text { return row(i).Content })
		if row(i).IsDown > 0 {
			r.append(func() legacy.Text {
				return c(t(`{<a href="`), s.HTTPStart, t(`bbs/book_re_addfileshow.aspx?siteid=`), s.SiteID,
					t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;reid=`), n(row(i).ID),
					t(`&amp;lpage=`), s.LPage, t("\">\u67e5\u770b"), n(row(i).IsDown), t("\u4e2a\u9644\u4ef6</a>}"))
			})
		}
		r.raw(`<p align="right">`)
		if row(i).MyGetMoney > 0 {
			r.append(func() legacy.Text { return c(t("<b>\u5f97\u91d1:"), n(row(i).MyGetMoney), t(`</b>`)) })
		}
		if slices.Equal(s.UserID, r.book().BookPub) && r.book().SendMoney > 0 && row(i).MyGetMoney == 0 {
			r.append(func() legacy.Text {
				return c(t(`&nbsp;<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/SendMoney.aspx?action=sendmoney&amp;classid=`),
					s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;reid=`), n(row(i).ID), t(`&amp;siteid=`), s.SiteID, t("\">\u8d4f\u5206</a>"))
			})
		}
		admin := r.column().Admin
		if p.CheckManager == nil {
			bookViewRenderPending()
		}
		manager := bookViewRenderMust(p.CheckManager(t("|00|01|03|04|"), admin))
		if manager {
			r.append(func() legacy.Text {
				return c(t(`<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/SendMoney_free.aspx?action=sendmoney&amp;classid=`),
					s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;reid=`), n(row(i).ID), t(`&amp;touserid=`), n(row(i).UserID),
					t(`&amp;siteid=`), s.SiteID, t("\">\u9001\u5e01</a>"))
			})
			r.append(func() legacy.Text {
				return referenceReplyAdminLink(s, row(i), "Book_re_del.aspx?action=go", true, "\u5220\u9664")
			})
			r.append(func() legacy.Text {
				return referenceReplyAdminLink(s, row(i), "Book_re_mod.aspx?action=go", true, "\u5ba1\u6838")
			})
			if row(i).BookTop == 1 {
				r.append(func() legacy.Text {
					return referenceReplyAdminLink(s, row(i), "Book_re_top.aspx?action=go&amp;tops=0", true, "\u6d88\u9876")
				})
			} else {
				r.append(func() legacy.Text {
					return referenceReplyAdminLink(s, row(i), "Book_re_top.aspx?action=go&amp;tops=1", true, "\u7f6e\u9876")
				})
			}
		} else if slices.Equal(s.UserID, n(row(i).UserID)) {
			r.append(func() legacy.Text {
				return referenceReplyAdminLink(s, row(i), "Book_re_del.aspx?action=go", true, "\u5220\u6211")
			})
		}
		r.append(func() legacy.Text {
			return c(t(`<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/Book_re.aspx?siteid=`), s.SiteID,
				t(`&amp;classid=`), s.ClassID, t(`&amp;lpage=`), s.LPage, t(`&amp;page=`), viewCurrent(s.CurrentPage),
				t(`&amp;reply=`), n(index), t(`&amp;replyid=`), n(row(i).ID), t(`&amp;id=`), s.ID, t(`&amp;touserid=`), n(row(i).UserID),
				t("&amp;ot=0\">\u56de\u590d</a><a class=\"urlbtn\" href=\""), s.HTTPStart,
				t(`bbs/book_re.aspx?action=class&amp;id=`), s.ID, t(`&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID,
				t(`&amp;mainuserid=`), n(row(i).UserID), t(`&go=`), s.R, t("\">\u53ea\u770bTA</a></p></td></tr></tbody></table>"))
		})
		viewCurrent(s.K)
		s.K = int64(int32(uint32(s.K) + 1))
		r.raw(`</div>`)
	}
	r.raw(`</div>`)
	if list() == nil {
		r.raw(`<div class="tip">`)
		r.raw("\u6682\u65e0\u56de\u590d\uff01 ")
		r.raw(`</div>`)
	} else {
		r.raw(`<div class="btBox"><div class="bt2">`)
		r.append(func() legacy.Text {
			return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_re.aspx?lpage=`), s.LPage, t(`&amp;getTotal=`), n(r.book().BookRe),
				t(`&amp;id=`), s.ID, t(`&amp;classid=`), s.ClassID, t(`&amp;siteid=`), s.SiteID,
				t("\">\u66f4\u591a\u56de\u5e16("), n(r.book().BookRe), t(`)</a> `))
		})
		r.append(func() legacy.Text {
			return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_re.aspx?action=class&amp;id=`), s.ID,
				t(`&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), viewCurrent(s.CurrentPage),
				t(`&amp;lpage=`), s.LPage, t(`&amp;ot=&amp;mainuserid=`), r.book().BookPub, t(`&amp;go=`), s.R,
				t("\">\u53ea\u770b\u697c\u4e3b\u56de\u590d</a> "))
		})
		r.raw(`</div></div>`)
	}
	return nil
}

func referenceReplyAdminLink(s *auth.WAPBookViewState, row *auth.WAPBBSReplyModel, action string, page bool, label string) legacy.Text {
	t, c, n := legacy.TextFromString, viewText, viewNumber
	prefix := c(t(`<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/`+action+`&amp;siteid=`), s.SiteID,
		t(`&amp;classid=`), s.ClassID, t(`&amp;lpage=`), s.LPage)
	if page {
		prefix = c(prefix, t(`&amp;page=`), viewCurrent(s.CurrentPage))
	}
	return c(prefix, t(`&amp;reid=`), n(row.ID), t(`&amp;id=`), s.ID, t(`&amp;ot=0">`+label+`</a>`))
}
