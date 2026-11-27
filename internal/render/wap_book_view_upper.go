package render

import (
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookViewBeginRenderSteps struct {
	Response func() (func(legacy.Text) error, error)
	Top      func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
}

type WAPBookViewUpperRenderSteps struct {
	ShowWEBView   func(legacy.Text) (legacy.Text, error)
	GetLang       func(legacy.Text) (legacy.Text, error)
	Query         func() (legacy.Text, error)
	URLEncode     func(legacy.Text) (legacy.Text, error)
	Date          func(legacy.CLRDateTimeValue) (legacy.Text, error)
	Handle, Level func(legacy.Text, int64, int64, legacy.Text) (legacy.Text, error)
	Medal         func(legacy.Text, legacy.Text) (legacy.Text, error)
	Online        func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	OLTime        func(legacy.Text, legacy.Text, int64) (legacy.Text, error)
	MyID          func(legacy.Text, legacy.Text) (legacy.Text, error)
	SmallType     func(legacy.Text, legacy.Text) (legacy.Text, error)
	Votes         func(*auth.WAPBookViewState, bool) error
}

func bookViewRenderRecover(err *error) {
	if caught := recover(); caught != nil {
		if failure, ok := caught.(wapReplyRenderFailure); ok {
			*err = failure.err
		} else {
			panic(caught)
		}
	}
}

func bookViewRenderMust[T any](value T, err error) T {
	if err != nil {
		panic(wapReplyRenderFailure{err})
	}
	return value
}

func bookViewRenderNull() {
	panic(wapReplyRenderFailure{&WAPBookViewReplyRenderError{Kind: "System.NullReferenceException"}})
}
func bookViewRenderPending() { panic(wapReplyRenderFailure{auth.ErrWAPBookViewPending}) }

type wapBookViewUpperRun struct {
	s   *auth.WAPBookViewState
	p   WAPBookViewUpperRenderSteps
	wml bool
}

func (r wapBookViewUpperRun) book() *auth.WAPBBSModel {
	if r.s.Book == nil {
		bookViewRenderNull()
	}
	return r.s.Book
}
func (r wapBookViewUpperRun) column() *auth.WAPClassModel {
	if r.s.Class == nil {
		bookViewRenderNull()
	}
	return r.s.Class
}
func bookViewRenderUser(value any) *auth.WAPUserModel {
	if value == nil {
		bookViewRenderNull()
	}
	m, ok := value.(*auth.WAPUserModel)
	if !ok {
		bookViewRenderPending()
	}
	if m == nil {
		bookViewRenderNull()
	}
	return m
}
func (r wapBookViewUpperRun) user() *auth.WAPUserModel { return bookViewRenderUser(r.s.ToUser) }
func (r wapBookViewUpperRun) site() *auth.WAPUserModel { return bookViewRenderUser(r.s.Site) }
func (r wapBookViewUpperRun) ad() *auth.WAPAdShowModel {
	if r.s.Ad == nil {
		bookViewRenderNull()
	}
	return r.s.Ad
}
func viewText(parts ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, v := range parts {
		out = append(out, v...)
	}
	return out
}
func viewNumber(value int64) legacy.Text { return legacy.TextFromString(strconv.FormatInt(value, 10)) }
func viewCurrent(value int64) legacy.Text {
	if value < -2147483648 || value > 2147483647 {
		bookViewRenderPending()
	}
	return viewNumber(value)
}

// Capture the original Append receiver before evaluating its concatenation.
// A callback may replace page.HTML, but that call still appends to the old one.
func (r wapBookViewUpperRun) append(build func() legacy.Text) {
	owner := r.s.HTML
	value := build()
	if owner == nil {
		bookViewRenderNull()
	}
	*owner = append(*owner, value...)
}
func (r wapBookViewUpperRun) raw(value string) {
	r.append(func() legacy.Text { return legacy.TextFromString(value) })
}
func (r wapBookViewUpperRun) encode(v legacy.Text) legacy.Text {
	if r.p.URLEncode != nil {
		return bookViewRenderMust(r.p.URLEncode(v))
	}
	return legacy.TextFromString(legacy.URLEncode(v))
}
func (r wapBookViewUpperRun) query() legacy.Text {
	if r.p.Query == nil {
		bookViewRenderPending()
	}
	return bookViewRenderMust(r.p.Query())
}
func (r wapBookViewUpperRun) handle() legacy.Text {
	if r.p.Handle == nil {
		bookViewRenderPending()
	}
	return bookViewRenderMust(r.p.Handle(r.site().LvlNumer, r.user().Expr, r.user().Money, r.s.Type))
}
func (r wapBookViewUpperRun) level() legacy.Text {
	if r.p.Level == nil {
		bookViewRenderPending()
	}
	return bookViewRenderMust(r.p.Level(r.site().LvlNumer, r.user().Expr, r.user().Money, r.s.Type))
}
func (r wapBookViewUpperRun) medal() legacy.Text {
	if r.p.Medal == nil {
		bookViewRenderPending()
	}
	return bookViewRenderMust(r.p.Medal(r.user().MoneyName, r.s.HTTPStart))
}
func (r wapBookViewUpperRun) online() legacy.Text {
	if r.p.Online == nil {
		return bookViewRenderMust(auth.GetWAPProfileOnline(r.s.HTTPStart, r.user().IsOnline, viewNumber(r.user().Sex)))
	}
	return bookViewRenderMust(r.p.Online(r.s.HTTPStart, r.user().IsOnline, viewNumber(r.user().Sex)))
}
func (r wapBookViewUpperRun) olTime() legacy.Text {
	if r.p.OLTime == nil {
		return bookViewRenderMust(auth.GetWAPProfileOLTimePic(r.s.HTTPStart, r.site().LvlTimeImg, r.user().LoginTimes, auth.WAPProfileOnlineSteps{}))
	}
	return bookViewRenderMust(r.p.OLTime(r.s.HTTPStart, r.site().LvlTimeImg, r.user().LoginTimes))
}
func (r wapBookViewUpperRun) myID() legacy.Text {
	if r.p.MyID == nil {
		bookViewRenderPending()
	}
	return bookViewRenderMust(r.p.MyID(r.user().IDName, r.s.Lang))
}
func (r wapBookViewUpperRun) date() legacy.Text {
	if r.p.Date != nil {
		return bookViewRenderMust(r.p.Date(r.book().BookDate))
	}
	return bookViewRenderMust(legacy.FormatCLRVisitGeneralDateZhCN(r.book().BookDate))
}

func BeginWAPBookViewRender(s *auth.WAPBookViewState, p WAPBookViewBeginRenderSteps) (err error) {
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
	user := bookViewRenderUser(s.ToUser)
	if user.City == nil {
		bookViewRenderNull()
	}
	if len(user.City.Trim()) == 0 {
		bookViewRenderUser(s.ToUser).City = legacy.TextFromString("交友")
	}
	if s.Book == nil {
		bookViewRenderNull()
	}
	if s.Book.IsLock == 1 {
		s.Content = legacy.TextFromString("")
	}
	return nil
}

func (r wapBookViewUpperRun) buttons() {
	s, t, c := r.s, legacy.TextFromString, viewText
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_list.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), s.LPage, s.STypeLink, t(`&amp;sid=`), s.SID, t(`">返回</a>.`))
	})
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_view_add.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;sid=`), s.SID, t(`">发贴</a>.`))
	})
	r.append(func() legacy.Text {
		prefix := c(t(`<a href="`), s.HTTPStart, t(`bbs/toDefine.aspx?siteid=`), s.SiteID, t(`&amp;backurl=`))
		back := r.encode(c(t(`bbs/book_view.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage))
		return c(prefix, back, t(`&amp;sid=`), s.SID, t(`">设置</a>.`))
	})
	r.append(func() legacy.Text {
		end := `">管理</a>`
		if r.wml {
			end += `<br/>`
		}
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/Book_View_admin.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t(`&amp;sid=`), s.SID, t(end))
	})
}
func (r wapBookViewUpperRun) rewards(free bool) {
	t, c, n := legacy.TextFromString, viewText, viewNumber
	if r.book().SendMoney > 0 {
		r.append(func() legacy.Text {
			return c(t("悬赏:"), n(r.book().SendMoney), t(" 已赏:"), n(r.book().HasMoney), t("<br/>"))
		})
	}
	if !free {
		return
	}
	if r.book().FreeMoney > 0 {
		r.append(func() legacy.Text {
			return c(t("总礼金:"), n(r.book().FreeMoney), t(" 已派:"), n(int64(uint64(r.book().FreeMoney)-uint64(r.book().FreeLeftMoney))), t("(余"), n(r.book().FreeLeftMoney), t(")<br/>"))
		})
		r.raw("方式:")
		v := r.book().FreeRule
		if v == nil {
			bookViewRenderNull()
		}
		parts := splitViewUnits(v, '_')
		first := splitViewUnits(parts[0], '|')
		if len(parts) < 2 {
			panic(wapReplyRenderFailure{&WAPBookViewReplyRenderError{Kind: "System.IndexOutOfRangeException"}})
		}
		second := splitViewUnits(parts[1], '|')
		get := func(i int) legacy.Text {
			if i >= len(second) {
				panic(wapReplyRenderFailure{&WAPBookViewReplyRenderError{Kind: "System.IndexOutOfRangeException"}})
			}
			return second[i]
		}
		if len(first) == 1 {
			r.append(func() legacy.Text { return c(t("每人每日一次派礼:"), get(0)) })
		} else {
			for i := range first {
				r.append(func() legacy.Text { return c(t("<br/>楼层:"), first[i], t("派礼:"), get(i)) })
			}
		}
		r.raw("<br/>--------<br/>")
	}
}
func splitViewUnits(v legacy.Text, sep uint16) []legacy.Text {
	out := []legacy.Text{}
	start := 0
	for i, x := range v {
		if x == sep {
			out = append(out, v[start:i])
			start = i + 1
		}
	}
	return append(out, v[start:])
}

func (r wapBookViewUpperRun) topic(full bool) {
	s, t, c, n := r.s, legacy.TextFromString, viewText, viewNumber
	if r.book().Topic > 0 {
		r.append(func() legacy.Text {
			label := "专题:"
			if full {
				label = "[专题]:"
			}
			if r.p.SmallType == nil {
				bookViewRenderPending()
			}
			prefix := c(t(label+`<a href="`), s.HTTPStart, t(`bbs/book_list.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;stype=`), n(r.book().Topic), t(`&amp;sid=`), s.SID, t(`">`))
			name := bookViewRenderMust(r.p.SmallType(s.SiteID, n(r.book().Topic)))
			return c(prefix, name, t("</a><br/>"))
		})
	}
}
func (r wapBookViewUpperRun) board(full bool) {
	s, t, c := r.s, legacy.TextFromString, viewText
	r.append(func() legacy.Text {
		label, end := "所属:", "</a>"
		if full {
			label = "[版块]:"
		}
		if r.wml || full {
			end += "<br/>"
		}
		return c(t(label+`<a href="`), s.HTTPStart, t(`bbs/book_list.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;&amp;sid=`), s.SID, t(`">`), r.column().Name, t(end))
	})
}
func (r wapBookViewUpperRun) whyLock(full bool) {
	s, t, c := r.s, legacy.TextFromString, viewText
	if r.book().WhyLock == nil || len(r.book().WhyLock) != 0 {
		if !r.wml && full {
			r.raw(`<div class="tip">`)
		}
		if r.book().WhyLock == nil {
			bookViewRenderNull()
		}
		r.book().WhyLock = r.book().WhyLock.Replace("<br/>", "|")
		parts := splitViewUnits(r.book().WhyLock, '|')
		r.book().WhyLock = parts[0]
		if !r.wml && !full {
			r.raw(`<div class="tip">`)
		}
		r.append(func() legacy.Text { return r.book().WhyLock })
		if r.wml {
			r.raw("<br/>")
		} else if full {
			r.raw("")
		}
		if len(parts) > 2 {
			r.append(func() legacy.Text {
				prefix, end := "", `">更多&gt;&gt;</a>`
				if !r.wml && full {
					prefix = "<br/>"
				}
				if r.wml {
					end += "<br/>"
				}
				return c(t(prefix+`<a href="`), s.HTTPStart, t(`bbs/Book_View_log.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t(`&amp;sid=`), s.SID, t(end))
			})
		}
		if !r.wml {
			r.raw("</div>")
		}
	}
}
func (r wapBookViewUpperRun) author(full bool) {
	s, t, c := r.s, legacy.TextFromString, viewText
	r.append(func() legacy.Text {
		label := ""
		if full {
			label = "[楼主]:"
		}
		prefix := c(t(label+`<a href="`), s.HTTPStart, t(`bbs/userinfo.aspx?siteid=`), s.SiteID, t(`&amp;touserid=`), r.book().BookPub, t(`&amp;backurl=`))
		back := r.encode(r.query())
		prefix = c(prefix, back, t(`&amp;sid=`), s.SID, t(`">`), r.book().BookAuthor, t("("))
		handle := r.handle()
		prefix = c(prefix, handle, t(")</a>"))
		online := r.online()
		prefix = c(prefix, online)
		time := r.olTime()
		return c(prefix, time, t("<br/>"))
	})
	if full {
		r.append(func() legacy.Text { return c(t("[等级]:"), r.level(), t("<br/>")) })
		r.append(func() legacy.Text { return c(t("[荣誉]:"), r.medal(), t("<br/>")) })
		r.append(func() legacy.Text { return c(t("[身份]:"), r.myID(), t("<br/>")) })
	} else {
		r.append(func() legacy.Text { return c(t("等级:"), r.level(), t(" 勋章:"), r.medal(), t("<br/>")) })
	}
	r.append(func() legacy.Text {
		prefix := "[地区]:"
		if !full {
			prefix = ""
		}
		var id legacy.Text
		if !full {
			id = c(r.myID(), t(" 地区: "))
		}
		before := c(t(prefix), id, t(`<a href="`), s.HTTPStart, t(`search/book_search.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;backurl=`))
		back := r.encode(r.query())
		return c(before, back, t(`&amp;sid=`), s.SID, t(`">`), r.user().City, t("</a><br/>"))
	})
}
func (r wapBookViewUpperRun) related(prefix string) {
	s, t, c := r.s, legacy.TextFromString, viewText
	r.append(func() legacy.Text {
		return c(t(prefix+`<a href="`), s.HTTPStart, t(`rizhi/myrizhi.aspx?siteid=`), s.SiteID, t(`&amp;classid=0&amp;touserid=`), r.book().BookPub, t(`&amp;sid=`), s.SID, t(`">博客</a>.<a href="`), s.HTTPStart, t(`album/myalbum.aspx?siteid=`), s.SiteID, t(`&amp;classid=0&amp;touserid=`), r.book().BookPub, t(`&amp;sid=`), s.SID, t(`">相册</a>.<a href="`), s.HTTPStart, t(`bbs/book_list.aspx?action=search&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;type=pub&amp;key=`), r.book().BookPub, t(`&amp;sid=`), s.SID, t(`">贴子</a>.<a href="`), s.HTTPStart, t(`bbs/book_re_my.aspx?action=class&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;touserid=`), r.book().BookPub, t(`&amp;&amp;sid=`), s.SID, t(`">回复</a><br/>`))
	})
}
func (r wapBookViewUpperRun) reactions() {
	s, t, c, n := r.s, legacy.TextFromString, viewText, viewNumber
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_view.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;state=1&amp;vpage=`), viewCurrent(s.CurrentPage), t(`&amp;lpage=`), s.LPage, t(`&amp;id=`), s.ID, t(`&amp;sid=`), s.SID, t(`">送<img src="`), s.HTTPStart, t(`NetImages/flower.gif" alt="花"/></a>(`), n(r.book().Suport), t(`) <a href="`), s.HTTPStart, t(`bbs/book_view.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;state=2&amp;vpage=`), viewCurrent(s.CurrentPage), t(`&amp;lpage=`), s.LPage, t(`&amp;id=`), s.ID, t(`&amp;sid=`), s.SID, t(`">扔<img src="`), s.HTTPStart, t(`NetImages/egg.gif" alt="蛋"/></a>(`), n(r.book().Oppose), t(")<br/>"))
	})
}
func (r wapBookViewUpperRun) operations(full bool) {
	s, t, c := r.s, legacy.TextFromString, viewText
	r.append(func() legacy.Text {
		prefix, sep, report, download, last := "[", "/", "Report_add.aspx", "分享/下载", "]<br/> "
		if full {
			prefix, sep, report, download, last = "[操作]:", ".", "Report_add.aspx", "下载", "<br/> "
		}
		return c(t(prefix+`<a href="`), s.HTTPStart, t(`bbs/Book_View_admin.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t(`&amp;sid=`), s.SID, t(`">管理</a>`+sep+`<a href="`), s.HTTPStart, t("bbs/"+report+"?siteid="), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), s.LPage, t(`&amp;id=`), s.ID, t(`&amp;sid=`), s.SID, t(`">举报</a>`+sep+`<a href="`), s.HTTPStart, t(`bbs/share.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;vpage=`), viewCurrent(s.CurrentPage), t(`&amp;lpage=`), s.LPage, t(`&amp;sid=`), s.SID, t(`">`+download+`</a>`+sep+`<a href="`), s.HTTPStart, t(`bbs/Share.aspx?action=fav&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;vpage=`), viewCurrent(s.CurrentPage), t(`&amp;lpage=`), s.LPage, t(`&amp;sid=`), s.SID, t(`">收藏</a>`+last))
	})
}
func (r wapBookViewUpperRun) shares() {
	s, t, c := r.s, legacy.TextFromString, viewText
	r.append(func() legacy.Text {
		share := func() legacy.Text {
			return r.encode(c(s.HTTPStart, t(`bbs/book_view.aspx?siteid=`), s.SiteID, t(`&classid=`), s.ClassID, t(`&id=`), s.ID))
		}
		return c(t(`[分享]:<a href="http://v.t.sina.com.cn/share/share.php?url=`), share(), t(`&amp;title=`), r.encode(r.book().BookTitle), t(`">新浪</a>.<a href="http://v.t.qq.com/share/share.php?url=`), share(), t(`&amp;title=`), r.encode(r.book().BookTitle), t(`">腾讯</a>.<a href="http://w.sohu.com/t2/share.do?url=`), share(), t(`&amp;title=`), r.encode(r.book().BookTitle), t(`&amp;content=utf-8">搜狐</a>.<a href="`), s.HTTPStart, t(`bbs/share.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;vpage=`), viewCurrent(s.CurrentPage), t(`&amp;lpage=`), s.LPage, t(`&amp;sid=`), s.SID, t(`">更多</a><br/>`))
	})
}

// Only the upper ASPX branches. WEB is a local result returned to the tail,
// not BookView.View. No Page_Load catch or response-success route is added.
func AppendWAPBookViewUpper(s *auth.WAPBookViewState, wml bool, p WAPBookViewUpperRenderSteps) (web legacy.Text, err error) {
	defer bookViewRenderRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		bookViewRenderNull()
	}
	r := wapBookViewUpperRun{s: s, p: p, wml: wml}
	t, c, n := legacy.TextFromString, viewText, viewNumber
	if wml {
		r.append(func() legacy.Text { return c(t(`<p align="`), r.column().Position, t(`">`)) })
	} else {
		if p.ShowWEBView == nil {
			bookViewRenderPending()
		}
		web = bookViewRenderMust(p.ShowWEBView(s.ClassID))
	}
	if r.book().IsCheck == 2 {
		if wml {
			r.raw("<b>此贴已在回收站！<br/></b>")
		} else {
			r.raw(`<div class="tip"><b>此贴已在回收站！</b></div>`)
		}
	}
	if !wml {
		r.append(func() legacy.Text {
			if p.GetLang == nil {
				bookViewRenderPending()
			}
			return c(t(`<div class="title">`), bookViewRenderMust(p.GetLang(t("查看贴子|查看贴子|查看贴子"))), t("</div>"))
		})
	}
	if r.ad().ThreeShowTop == nil || len(r.ad().ThreeShowTop) != 0 {
		r.append(func() legacy.Text {
			if wml {
				return c(r.ad().ThreeShowTop, t("<br/>"))
			}
			return r.ad().ThreeShowTop
		})
	}
	if !wml {
		r.raw(`<div class="subtitle">`)
	}
	r.buttons()
	if !wml {
		r.raw("</div>")
	}
	if wml {
		r.rewards(true)
	}
	full := slices.Equal(s.ThreePageType, t("1"))
	if !wml {
		r.raw(`<div class="content">`)
		r.rewards(full)
	}
	if full {
		r.append(func() legacy.Text {
			return c(t("[标题]:"), r.book().BookTitle, t("-阅("), n(r.book().BookClick), t(")<br/>"))
		})
		r.append(func() legacy.Text { return c(t("[时间]:"), r.date(), t("<br/>")) })
		r.topic(true)
		r.board(true)
		r.raw("----------<br/>")
	} else {
		r.append(func() legacy.Text {
			left, right := "标题:", ")<br/>"
			if !wml {
				left, right = "标题:<b>", ")</b><br/>"
			}
			return c(t(left), r.book().BookTitle, t("-阅("), n(r.book().BookClick), t(right))
		})
		r.author(false)
		r.append(func() legacy.Text {
			if wml {
				return c(t(""), r.date(), t("<br/>"))
			}
			return c(t(""), r.date())
		})
		if !wml {
			r.raw("<br/>")
		}
	}
	r.append(func() legacy.Text {
		end := "<br/>"
		if !wml {
			end = "</div>"
		}
		return c(s.Content, t(end))
	})
	r.append(func() legacy.Text { return s.LinkURL })
	if !full {
		if !wml {
			r.raw(`<div class="content">`)
		}
		r.topic(false)
		r.board(false)
		if !wml {
			r.raw("</div>")
		}
	}
	if p.Votes != nil {
		bookViewRenderMust(true, p.Votes(s, wml))
	} else {
		bookViewRenderMust(true, AppendWAPBookViewVotes(s, wml))
	}
	r.whyLock(full)
	if !wml {
		r.raw(`<div class="subtitle">`)
	}
	if full {
		r.author(true)
		r.related("[相关]:")
		r.operations(true)
		r.shares()
		r.append(func() legacy.Text { return c(t("[签名]:<u>"), r.user().Remark, t("</u><br/>")) })
		r.reactions()
	} else {
		r.reactions()
		r.operations(false)
		if wml {
			r.raw("------------<br/>")
		}
		r.related("楼主:")
		r.append(func() legacy.Text { return c(t("<u>签名:"), r.user().Remark, t("</u><br/>")) })
	}
	if !wml {
		r.raw("</div>")
	} else {
		r.raw("------------<br/>")
	}
	return web, nil
}
