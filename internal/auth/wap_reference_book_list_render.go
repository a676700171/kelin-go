package auth

import "kelin-go/internal/legacy"

// Presentation-only root Book_List.aspx profile. All collections are prepared
// by the retained page load; missing new-package fields stay explicit seams.
type WAPReferenceBookListRenderSteps struct {
	Common     WAPBookListRenderSteps
	Hots       legacy.Text
	TitleColor legacy.Text
	Rewrite    func() (legacy.Text, error)
	Title      func(legacy.Text, legacy.Text) (legacy.Text, error)
	ShowTime   func(legacy.CLRDateTimeValue) (legacy.Text, error)
	Nickname   func(int64, legacy.Text) (legacy.Text, error)
	MarkSixWin func(*WAPBBSModel) (int64, error)
	Date       func(*WAPBBSModel) (legacy.CLRDateTimeValue, error)
	SetText    func(*WAPBBSModel, string, legacy.Text) error
	ArrayPart  func(legacy.Text, uint16, int) (legacy.Text, error)
}

type wapReferenceBookListRenderer struct {
	wapBookListRenderer
	presentation WAPReferenceBookListRenderSteps
}

func (r wapReferenceBookListRenderer) rewrite() bool {
	v := wapBookRenderOp(r.wapBookListRenderer, "reference-list-rewrite", "", nil, func() (legacy.Text, error) {
		if r.presentation.Rewrite == nil {
			return nil, wapBookListPending("reference list ISAPI_Rewrite3_Open")
		}
		return r.presentation.Rewrite()
	})
	return textEqual(v, "1")
}

func (r wapReferenceBookListRenderer) number(top bool, i int, name string) int64 {
	if name != "topic" && name != "MarkSixWin" {
		return r.bbsNumber(top, i, name)
	}
	m := r.row(top, i)
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookRenderOp(r.wapBookListRenderer, "bbs-get", name, []any{m}, func() (int64, error) {
		if name == "MarkSixWin" {
			if r.presentation.MarkSixWin == nil {
				return 0, wapBookListPending("reference list MarkSixWin")
			}
			return r.presentation.MarkSixWin(m)
		}
		if r.p.BBSNumber != nil {
			return r.p.BBSNumber(m, name)
		}
		return m.Topic, nil
	})
}

func (r wapReferenceBookListRenderer) text(top bool, i int, name string) legacy.Text {
	if name != "book_pub" {
		return r.bbsText(top, i, name)
	}
	m := r.row(top, i)
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookRenderOp(r.wapBookListRenderer, "bbs-get", name, []any{m}, func() (legacy.Text, error) {
		if r.p.BBSText != nil {
			return r.p.BBSText(m, name)
		}
		return m.BookPub, nil
	})
}

func (r wapReferenceBookListRenderer) title(top bool, i int) legacy.Text {
	site := r.s.SiteID
	title := r.text(top, i, "book_title")
	return wapBookRenderOp(r.wapBookListRenderer, "reference-list-title", "", []any{site, title}, func() (legacy.Text, error) {
		if r.presentation.Title == nil {
			return nil, wapBookListPending("reference list CharReplaceToChar")
		}
		return r.presentation.Title(site, title)
	})
}

func (r wapReferenceBookListRenderer) time(top bool, i int) legacy.Text {
	m := r.row(top, i)
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	date := wapBookRenderOp(r.wapBookListRenderer, "bbs-get", "book_date", []any{m}, func() (legacy.CLRDateTimeValue, error) {
		if r.presentation.Date != nil {
			return r.presentation.Date(m)
		}
		return m.BookDate, nil
	})
	return wapBookRenderOp(r.wapBookListRenderer, "reference-list-time", "", []any{date}, func() (legacy.Text, error) {
		if r.presentation.ShowTime == nil {
			return nil, wapBookListPending("reference list ShowTime")
		}
		return r.presentation.ShowTime(date)
	})
}

func (r wapReferenceBookListRenderer) nickname(top bool, i int) legacy.Text {
	id := wapBookListMust(legacy.ParseCLRInt64ZhCN(r.text(top, i, "book_pub")))
	name := r.text(top, i, "book_author")
	return wapBookRenderOp(r.wapBookListRenderer, "reference-list-nickname", "", []any{id, name}, func() (legacy.Text, error) {
		if r.presentation.Nickname == nil {
			return nil, wapBookListPending("reference list ShowNickName_color")
		}
		return r.presentation.Nickname(id, name)
	})
}

func (r wapReferenceBookListRenderer) intro() {
	s := r.s
	if !textEqual(r.classText("siteimg"), "UploadFiles/no.gif") && !textEqual(r.classText("siteimg"), "NetImages/no.gif") {
		r.append(s.HTML, func() legacy.Text {
			prefix := wapBookRenderConcat("<div class=\"logo\"><img src=\"", s.HTTPStart)
			return wapBookRenderConcat(prefix, r.classText("siteimg"), "\" alt=\"LOGO\"/></div>")
		})
	}
	if !textEqual(r.classText("introduce"), "") {
		r.append(s.HTML, func() legacy.Text { return r.classText("introduce") })
	}
	if textEqual(s.Type, "pub") {
		userid, user := s.UserID, s.User
		if wapNullModelReference(user) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		level := wapBookRenderOp(r.wapBookListRenderer, "user-get", "managerlvl", []any{user}, func() (legacy.Text, error) {
			if r.p.Model.UserText == nil {
				return nil, wapBookListPending("user managerlvl getter")
			}
			return r.p.Model.UserText(user, "managerlvl")
		})
		allowed := wapBookRenderOp(r.wapBookListRenderer, "html-manager", "", []any{userid, level}, func() (bool, error) {
			if r.p.HTMLManager == nil {
				return false, wapBookListPending("IsUserManager")
			}
			return r.p.HTMLManager(userid, level, legacy.TextFromString(""))
		})
		if allowed {
			r.append(s.HTML, func() legacy.Text {
				return wapBookRenderConcat("<div class=\"tip\"><a class=\"urlbtn\" href=\"", s.HTTPStart,
					"bbs/Book_List_delmy.aspx?action=go&amp;siteid=", s.SiteID, "&amp;classid=", s.ClassID,
					"&amp;page=", s.CurrentPage, "&amp;touserid=", s.Key, "\">\u6e05\u7a7a(", s.Key,
					")\u7684\u6240\u6709\u5e16\u5b50</a></div>")
			})
		}
	}
	if !textEqual(r.adText("secondShowTop"), "") {
		r.append(s.HTML, func() legacy.Text { return r.adText("secondShowTop") })
	}
}

func (r wapReferenceBookListRenderer) arrayPart() legacy.Text {
	m := r.s.Class
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	value := wapBookRenderOp(r.wapBookListRenderer, "class-get", "smallimg", []any{m}, func() (legacy.Text, error) {
		if r.p.ClassText != nil {
			return r.p.ClassText(m, "smallimg")
		}
		return m.SmallImg, nil
	})
	return wapBookRenderOp(r.wapBookListRenderer, "reference-list-array", "", []any{value, uint16('|'), 39}, func() (legacy.Text, error) {
		if r.presentation.ArrayPart == nil {
			return nil, wapBookListPending("reference list getArryString")
		}
		return r.presentation.ArrayPart(value, '|', 39)
	})
}

func (r wapReferenceBookListRenderer) topButtons(buffer *legacy.Text) {
	add, rank := legacy.TextFromString("bbs/book_view_add.aspx?"), "bbs/book_list_rank.aspx?"
	if !textEqual(r.arrayPart(), "") {
		add = wapBookRenderConcat("bbs/marksix/doit.aspx?mymarksix=", r.arrayPart(), "&amp;")
		rank = "bbs/marksix/rank.aspx?"
	}
	s := r.s
	r.append(buffer, func() legacy.Text {
		return wapBookRenderConcat("<div class=\"btBox\"><div class=\"bt5\"><a href=\"", s.HTTPStart, add,
			"page=", s.CurrentPage, "&amp;classid=", s.ClassID, "&amp;siteid=", s.SiteID, "\">\u53d1\u5e16</a> <a href=\"",
			s.HTTPStart, "bbs/showadmin.aspx?classid=", s.ClassID, "&amp;siteid=", s.SiteID, "&amp;page=", s.CurrentPage,
			"\">\u7248\u52a1</a> <a href=\"", s.HTTPStart, "bbs/book_list.aspx?action=good&amp;classid=", s.ClassID,
			"&amp;siteid=", s.SiteID, "\">\u7cbe\u534e</a> <a href=\"", s.HTTPStart, "bbs/showTopic.aspx?classid=", s.ClassID,
			"&amp;siteid=", s.SiteID, "\">\u4e13\u9898</a> <a href=\"", s.HTTPStart, rank, "classid=", s.ClassID,
			"&amp;siteid=", s.SiteID, "\">\u6392\u884c</a>")
	})
	r.append(buffer, func() legacy.Text { return legacy.TextFromString("</div></div>") })
}

func (r wapReferenceBookListRenderer) bottomButtons(buffer *legacy.Text) {
	s := r.s
	r.append(buffer, func() legacy.Text {
		return wapBookRenderConcat("<div class=\"btBox\"><div class=\"bt5\"><a href=\"", s.HTTPStart,
			"bbs/book_search.aspx?siteid=", s.SiteID, "&amp;classid=", s.ClassID, "\">\u641c\u7d22</a> <a href=\"",
			s.HTTPStart, "bbs/book_list.aspx?action=search&amp;siteid=", s.SiteID, "&amp;classid=", s.ClassID,
			"&amp;type=days&amp;key=1\">\u4eca\u65e5</a> <a href=\"", s.HTTPStart,
			"bbs/Log_List.aspx?action=class&amp;siteid=", s.SiteID, "&amp;classid=", s.ClassID,
			"\">\u65e5\u5fd7</a> <a href=\"", s.HTTPStart, "bbs/onlist.aspx?siteid=", s.SiteID,
			"&amp;classid=", s.ClassID, "\">\u5728\u7ebf</a> <a href=\"", s.HTTPStart,
			"bbs/lockuser_list.aspx?action=class&amp;backurlid=3&amp;siteid=", s.SiteID, "&amp;classid=", s.ClassID,
			"\">\u76d1\u72f1</a></div></div>")
	})
}

func (r wapReferenceBookListRenderer) flags(buffer *legacy.Text, top bool, i int) {
	flag := func(css, label string) {
		r.append(buffer, func() legacy.Text { return wapBookRenderConcat("<span class=\"", css, "\">", label, "</span>") })
	}
	n := func(name string) int64 { return r.number(top, i, name) }
	if top {
		if n("book_top") == 1 {
			flag("zhiding", "\u7f6e\u9876")
		} else if n("book_top") == 2 {
			flag("quanding", "\u5168\u9876")
		}
	}
	click := n("book_click")
	threshold := wapBookListMust(legacy.ParseCLRInt64ZhCN(r.presentation.Hots))
	if click >= threshold {
		flag("hot", "\u70ed\u95e8")
	}
	if n("topic") != 0 && textEqual(r.s.SType, "") {
		flag("zhuanti", "\u4e13\u9898")
	}
	for _, f := range []struct {
		name, css, label string
		value            int64
		positive         bool
	}{
		{"book_good", "jinghua", "\u7cbe\u534e", 1, false},
		{"islock", "suoding", "\u9501\u5b9a", 1, false},
		{"islock", "jieshu", "\u7ed3\u675f", 2, false},
		{"sendMoney", "xuanshang", "\u60ac\u8d4f", 0, true},
		{"isVote", "toupiao", "\u6295\u7968", 0, true},
		{"isdown", "fujian", "\u9644\u4ef6", 1, false},
		{"isdown", "chentie", "\u6c89\u5e16", 2, false},
		{"freeMoney", "hot", "\u9001\u793c", 0, true},
		{"MarkSixWin", "hot", "\u4e2d\u5f69", 1, false},
	} {
		value := n(f.name)
		if (!f.positive && value == f.value) || (f.positive && value > 0) {
			if !top && f.css == "chentie" {
				r.append(buffer, func() legacy.Text { return legacy.TextFromString("pan class=\"chentie\">\u6c89\u5e16</span>") })
			} else {
				flag(f.css, f.label)
			}
		}
	}
}

func (r wapReferenceBookListRenderer) colorTitle(i int) {
	trimmed := wapBookListMust(wapChromeTrim(r.presentation.TitleColor))
	if textEqual(trimmed, "") {
		return
	}
	// Capture the setter receiver before title conversion can replace list rows.
	receiver := r.row(true, i)
	prefix := wapBookRenderConcat("<font color=\"#", r.presentation.TitleColor, "\">")
	value := wapBookRenderConcat(prefix, r.title(true, i), "</font>")
	if receiver == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookRenderOp(r.wapBookListRenderer, "bbs-set", "book_title", []any{receiver, value}, func() (bool, error) {
		if r.presentation.SetText != nil {
			return true, r.presentation.SetText(receiver, "book_title", value)
		}
		receiver.BookTitle = value
		return true, nil
	})
}

func (r wapReferenceBookListRenderer) post(top bool, i int, lpage legacy.Text, rewrite bool) legacy.Text {
	s := r.s
	n := func(name string) int64 { return r.number(top, i, name) }
	path, suffix := "bbs/view.aspx?id=", ""
	if rewrite {
		path, suffix = "bbs-", ".html"
	}
	out := wapBookRenderConcat("<span class=\"biaoti\"><a href=\"", s.HTTPStart, path)
	out = wapBookRenderConcat(out, n("id"), suffix)
	out = wapBookRenderConcat(out, lpage, s.STypeLink, "\">")
	out = wapBookRenderConcat(out, r.title(top, i), "</a></span><span class=\"right\">")
	out = wapBookRenderConcat(out, r.time(top, i), "</span><br/>")
	out = wapBookRenderConcat(out, r.nickname(top, i))
	if top {
		out = wapBookRenderConcat(out, " ")
	}
	out = wapBookRenderConcat(out, "<span class=\"huifu\"><a href=\"", s.HTTPStart,
		"bbs/book_re.aspx?actoin=class&amp;siteid=", s.SiteID, "&amp;classid=")
	out = wapBookRenderConcat(out, n("book_classid"), "&amp;id=")
	out = wapBookRenderConcat(out, n("id"), "&amp;getTotal=")
	out = wapBookRenderConcat(out, n("book_re"), "&amp;lpage=")
	out = wapBookRenderConcat(out, s.CurrentPage, "\">")
	out = wapBookRenderConcat(out, n("book_re"), "</a></span><span class=\"yue\">")
	return wapBookRenderConcat(out, n("book_click"), "</span></div>")
}

func (r wapReferenceBookListRenderer) lists(buffer *legacy.Text, lpage legacy.Text) {
	r.append(buffer, func() legacy.Text { return legacy.TextFromString("<!--listS-->") })
	for _, top := range []bool{true, false} {
		for i := 0; ; i++ {
			list := r.s.List
			if top {
				list = r.s.ListTop
			}
			if list == nil || i >= len(list.Rows) {
				break
			}
			line := "<div class=\"bbsline1\">"
			if i%2 != 0 {
				line = "<div class=\"bbsline2\">"
			}
			r.append(buffer, func() legacy.Text { return legacy.TextFromString(line) })
			if !top {
				r.s.Index += r.s.KK
			}
			r.flags(buffer, top, i)
			if top {
				r.colorTitle(i)
			}
			rewrite := r.rewrite()
			if !top && rewrite && textEqual(lpage, "") {
				value := r.s.STypeLink
				if value == nil {
					panic(wapBookListFailure{legacy.ErrCLRNullString})
				}
				r.s.STypeLink = value.Replace("&amp;", "?")
			}
			r.append(buffer, func() legacy.Text { return r.post(top, i, lpage, rewrite) })
		}
	}
	if r.s.List == nil {
		r.append(buffer, func() legacy.Text {
			return legacy.TextFromString("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>")
		})
	}
	r.append(buffer, func() legacy.Text { return legacy.TextFromString("<!--listE-->") })
}

func (r wapReferenceBookListRenderer) footer() {
	s := r.s
	if !textEqual(r.adText("secondShowDown"), "") {
		r.append(s.HTML, func() legacy.Text { return r.adText("secondShowDown") })
	}
	search := textEqual(s.Action, "search")
	if search || (textEqual(s.Action, "good") && !textEqual(s.ClassID, "0")) {
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("<div class=\"bt1\">") })
		if search {
			r.append(s.HTML, func() legacy.Text {
				return wapBookRenderConcat("<a href=\"", s.HTTPStart, "bbs/book_search.aspx?siteid=", s.SiteID,
					"&amp;classid=", s.ClassID, "\">\u8fd4\u56de\u641c\u7d22</a> ")
			})
		} else {
			r.append(s.HTML, func() legacy.Text {
				return wapBookRenderConcat("<a href=\"", s.HTTPStart, "bbs/book_list.aspx?action=good&amp;siteid=",
					s.SiteID, "&amp;classid=0\">\u5168\u90e8\u7cbe\u534e</a> ")
			})
		}
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("</div>") })
	}
	if !textEqual(s.DownLink, "") {
		r.append(s.HTML, func() legacy.Text { return s.DownLink })
	} else {
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("<div class=\"btBox\"><div class=\"bt2\">") })
		rewrite := r.rewrite()
		r.append(s.HTML, func() legacy.Text {
			if rewrite {
				prefix := wapBookRenderConcat("<a href=\"", s.HTTPStart, "wapindex-", s.SiteID, "-")
				return wapBookRenderConcat(prefix, r.classNumber("childid"), ".html\">\u8fd4\u56de\u4e0a\u7ea7</a> ")
			}
			prefix := wapBookRenderConcat("<a href=\"", s.HTTPStart, "wapindex.aspx?siteid=", s.SiteID, "&amp;classid=")
			return wapBookRenderConcat(prefix, r.classNumber("childid"), "\">\u8fd4\u56de\u4e0a\u7ea7</a> ")
		})
		r.append(s.HTML, func() legacy.Text {
			if rewrite {
				return wapBookRenderConcat("<a href=\"", s.HTTPStart, "wapindex-", s.SiteID, "-0.html\">\u8fd4\u56de\u9996\u9875</a>")
			}
			return wapBookRenderConcat("<a href=\"", s.HTTPStart, "wapindex.aspx?siteid=", s.SiteID,
				"&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>")
		})
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("</div></div>") })
	}
	r.append(s.HTML, r.vs)
	r.append(s.HTML, func() legacy.Text { return r.classText("sitedowntip") })
	r.writeText(func() legacy.Text {
		if s.HTML == nil {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		return r.convert(append(legacy.Text{}, (*s.HTML)...))
	})
}

// The caller selects the old WML renderer before entering this profile.
// A real Response.End adapter terminates with its error; a returning adapter
// preserves source fallthrough, like the retained original renderer.
func RenderWAPReferenceBookList(s *WAPBookListState, p WAPReferenceBookListRenderSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookListFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if textEqual(s.Ver, "1") {
		return wapBookListPending("reference list requires caller-selected non-WML version")
	}
	r := wapReferenceBookListRenderer{wapBookListRenderer{s, p.Common}, p}
	if !textEqual(s.SType, "") {
		receiver := s.Class
		prefix := wapBookRenderConcat(s.STypeName, "(")
		value := wapBookRenderConcat(prefix, r.classText("classname"), ")")
		if receiver == nil {
			return legacy.ErrCLRNullString
		}
		receiver.Name = value
	}
	r.writeBuilder(func() *legacy.Text {
		name := r.classText("classname")
		wml := s.WML
		return wapBookRenderOp(r.wapBookListRenderer, "top", "", []any{name, wml}, func() (*legacy.Text, error) {
			if p.Common.Top == nil {
				return nil, wapBookListPending("showTop")
			}
			return p.Common.Top(name, wml)
		})
	})
	column := s.ClassID
	template := wapBookRenderOp(r.wapBookListRenderer, "web-list", "", []any{column}, func() (legacy.Text, error) {
		if p.Common.WebList == nil {
			return nil, wapBookListPending("ShowWEB_list")
		}
		return p.Common.WebList(column)
	})
	local := legacy.Text{}
	if p.Common.ObserveBuffer != nil {
		wapBookListMust(true, p.Common.ObserveBuffer(&local))
	}
	r.intro()
	if r.fixed() {
		r.topButtons(&local)
	}
	lpage := legacy.TextFromString("")
	if s.CurrentPage > 1 {
		prefix := "&amp;lpage="
		if r.rewrite() {
			prefix = "?lpage="
		}
		lpage = wapBookRenderConcat(prefix, s.CurrentPage)
	}
	r.lists(&local, lpage)
	r.append(&local, func() legacy.Text { return s.LinkURL })
	if r.fixed() {
		r.bottomButtons(&local)
	}
	if !textEqual(template, "") {
		r.responseAction("clear")
		r.writeText(func() legacy.Text {
			value := append(legacy.Text{}, local...)
			if template == nil {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			return r.convert(replaceWAPIndexView(template, value))
		})
		r.responseAction("end")
	} else {
		r.append(s.HTML, func() legacy.Text { return local })
	}
	r.footer()
	r.writeText(func() legacy.Text { return s.ERROR })
	r.writeBuilder(func() *legacy.Text {
		wml := s.WML
		return wapBookRenderOp(r.wapBookListRenderer, "down", "", []any{wml}, func() (*legacy.Text, error) {
			if p.Common.Down == nil {
				return nil, wapBookListPending("showDown")
			}
			return p.Common.Down(wml)
		})
	})
	if p.Common.LiteralWrite == nil {
		return wapBookListPending("ASPX literal tail")
	}
	return p.Common.LiteralWrite(legacy.TextFromString("\r\n"))
}
