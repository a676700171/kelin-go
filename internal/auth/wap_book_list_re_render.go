package auth

import "kelin-go/internal/legacy"

// Explicit new-package presentation around the retained old page frame.
// Hots is the raw site setting; parsing remains at each source row boundary.
type WAPBookListReRenderSteps struct {
	Common   WAPBookListRenderSteps
	Hots     legacy.Text
	Rewrite  func() (legacy.Text, error)
	Title    func(legacy.Text, legacy.Text) (legacy.Text, error)
	ShowTime func(legacy.CLRDateTimeValue) (legacy.Text, error)
	Nickname func(int64, legacy.Text) (legacy.Text, error)
	Text     func(*WAPBBSReModel, string) (legacy.Text, error)
	Number   func(*WAPBBSReModel, string) (int64, error)
	Date     func(*WAPBBSReModel) (legacy.CLRDateTimeValue, error)
}

type wapBookListReRenderer struct {
	wapBookListRenderer
	state *WAPBookListReState
	steps WAPBookListReRenderSteps
}

func (r wapBookListReRenderer) reRow(i int) *WAPBBSReModel {
	if r.state.ReList == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	if i < 0 || i >= len(r.state.ReList) {
		panic(wapBookListFailure{ErrWAPBookListRenderRange})
	}
	m := r.state.ReList[i]
	if m == nil || m.WAPBBSModel == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return m
}

func (r wapBookListReRenderer) number(i int, name string) int64 {
	m := r.reRow(i)
	return wapBookRenderOp(r.wapBookListRenderer, "re-bbs-get", name, []any{m}, func() (int64, error) {
		if r.steps.Number != nil {
			return r.steps.Number(m, name)
		}
		switch name {
		case "id":
			return m.ID, nil
		case "book_classid":
			return m.BookClassID, nil
		case "book_re":
			return m.BookRe, nil
		case "book_click":
			return m.BookClick, nil
		case "topic":
			return m.Topic, nil
		case "book_good":
			return m.BookGood, nil
		case "islock":
			return m.IsLock, nil
		case "sendMoney":
			return m.SendMoney, nil
		case "isVote":
			return m.IsVote, nil
		case "isdown":
			return m.IsDown, nil
		case "freeMoney":
			return m.FreeMoney, nil
		case "MarkSixWin":
			return int64(m.MarkSixWin), nil
		}
		return 0, wapBookListPending("re number getter " + name)
	})
}

func (r wapBookListReRenderer) text(i int, name string) legacy.Text {
	m := r.reRow(i)
	return wapBookRenderOp(r.wapBookListRenderer, "re-bbs-get", name, []any{m}, func() (legacy.Text, error) {
		if r.steps.Text != nil {
			return r.steps.Text(m, name)
		}
		switch name {
		case "book_title":
			return m.BookTitle, nil
		case "book_pub":
			return m.BookPub, nil
		case "book_author":
			return m.BookAuthor, nil
		}
		return nil, wapBookListPending("re text getter " + name)
	})
}

func (r wapBookListReRenderer) rewrite() bool {
	v := wapBookRenderOp(r.wapBookListRenderer, "re-rewrite", "", nil, func() (legacy.Text, error) {
		if r.steps.Rewrite == nil {
			return nil, wapBookListPending("re ISAPI_Rewrite3_Open")
		}
		return r.steps.Rewrite()
	})
	return textEqual(v, "1")
}

func (r wapBookListReRenderer) title(i int) legacy.Text {
	site := r.s.SiteID
	title := r.text(i, "book_title")
	return wapBookRenderOp(r.wapBookListRenderer, "re-title", "", []any{site, title}, func() (legacy.Text, error) {
		if r.steps.Title == nil {
			return nil, wapBookListPending("re CharReplaceToChar")
		}
		return r.steps.Title(site, title)
	})
}

func (r wapBookListReRenderer) showTime(i int) legacy.Text {
	m := r.reRow(i)
	date := wapBookRenderOp(r.wapBookListRenderer, "re-bbs-get", "book_date", []any{m}, func() (legacy.CLRDateTimeValue, error) {
		if r.steps.Date != nil {
			return r.steps.Date(m)
		}
		return m.BookDate, nil
	})
	return wapBookRenderOp(r.wapBookListRenderer, "re-show-time", "", []any{date}, func() (legacy.Text, error) {
		if r.steps.ShowTime == nil {
			return nil, wapBookListPending("re ShowTime")
		}
		return r.steps.ShowTime(date)
	})
}

func (r wapBookListReRenderer) nickname(i int) legacy.Text {
	id := wapBookListMust(legacy.ParseCLRInt64ZhCN(r.text(i, "book_pub")))
	name := r.text(i, "book_author")
	return wapBookRenderOp(r.wapBookListRenderer, "re-nickname", "", []any{id, name}, func() (legacy.Text, error) {
		if r.steps.Nickname == nil {
			return nil, wapBookListPending("re ShowNickName_color")
		}
		return r.steps.Nickname(id, name)
	})
}

func (r wapBookListReRenderer) flags(buffer *legacy.Text, i int, wml bool) {
	flag := func(css, label, short string) {
		receiver := buffer
		if wml {
			receiver = r.s.HTML
		}
		r.append(receiver, func() legacy.Text {
			if wml {
				return wapBookRenderConcat("<b>[", short, "]</b>")
			}
			return wapBookRenderConcat("<span class=\"", css, "\">", label, "</span>")
		})
	}
	topic := func() {
		if r.number(i, "topic") != 0 && textEqual(r.s.SType, "") {
			flag("zhuanti", "\u4e13\u9898", "\u4e13")
		}
	}
	hot := func() {
		click := r.number(i, "book_click")
		threshold := wapBookListMust(legacy.ParseCLRInt64ZhCN(r.steps.Hots))
		if click >= threshold {
			flag("hot", "\u70ed\u95e8", "\u706b")
		}
	}
	if wml {
		topic()
		hot()
	} else {
		hot()
		topic()
	}
	for _, f := range []struct {
		name, css, label, short string
		value                   int64
		positive                bool
	}{
		{"book_good", "jinghua", "\u7cbe\u534e", "\u7cbe", 1, false},
		{"islock", "suoding", "\u9501\u5b9a", "\u9501", 1, false},
		{"islock", "jieshu", "\u7ed3\u675f", "\u7ed3", 2, false},
		{"sendMoney", "xuanshang", "\u60ac\u8d4f", "\u8d4f", 0, true},
		{"isVote", "toupiao", "\u6295\u7968", "\u6295", 0, true},
		{"isdown", "fujian", "\u9644\u4ef6", "\u9644", 1, false},
		{"isdown", "chentie", "\u6c89\u5e16", "\u6c89", 2, false},
		{"freeMoney", "hot", "\u9001\u793c", "\u793c", 0, true},
		{"MarkSixWin", "hot", "\u4e2d\u5f69", "\u4e2d", 1, false},
	} {
		n := r.number(i, f.name)
		if (!f.positive && n == f.value) || (f.positive && n > 0) {
			if !wml && f.css == "chentie" {
				// This malformed literal is present in the new ordinary-row source.
				r.append(buffer, func() legacy.Text { return legacy.TextFromString("pan class=\"chentie\">\u6c89\u5e16</span>") })
			} else {
				flag(f.css, f.label, f.short)
			}
		}
	}
}

func (r wapBookListReRenderer) post(i int, wml bool, pageLink legacy.Text, br string) legacy.Text {
	s, cat := r.s, wapBookRenderConcat
	var out legacy.Text
	if wml {
		out = cat("<a href=\"", s.HTTPStart, "bbs/book_view.aspx?siteid=", s.SiteID, "&amp;classid=")
		out = cat(out, r.number(i, "book_classid"), "&amp;id=")
		out = cat(out, r.number(i, "id"), "&amp;lpage=")
		out = cat(out, s.CurrentPage, s.STypeLink, "\">")
		out = cat(out, r.title(i), "</a>", br, "[")
		out = cat(out, r.nickname(i), "/<a href=\"")
	} else {
		if r.rewrite() {
			if textEqual(pageLink, "") {
				if s.STypeLink == nil {
					panic(wapBookListFailure{legacy.ErrCLRNullString})
				}
				s.STypeLink = replaceWAPMessageText(s.STypeLink, "&amp;", legacy.TextFromString("?"))
			}
			out = cat("<span class=\"biaoti\"><a href=\"", s.HTTPStart, "bbs-")
			out = cat(out, r.number(i, "id"), ".html")
		} else {
			out = cat("<span class=\"biaoti\"><a href=\"", s.HTTPStart, "bbs/view.aspx?id=")
			out = cat(out, r.number(i, "id"))
		}
		out = cat(out, pageLink, s.STypeLink, "\">")
		out = cat(out, r.title(i), "</a></span><span class=\"right\">")
		out = cat(out, r.showTime(i), "</span><br/>")
		out = cat(out, r.nickname(i), "<span class=\"huifu\"><a href=\"")
	}
	out = cat(out, s.HTTPStart, "bbs/book_re.aspx?actoin=class&amp;siteid=", s.SiteID, "&amp;classid=")
	out = cat(out, r.number(i, "book_classid"), "&amp;id=")
	out = cat(out, r.number(i, "id"), "&amp;getTotal=")
	out = cat(out, r.number(i, "book_re"), "&amp;lpage=")
	out = cat(out, s.CurrentPage, "\">")
	if wml {
		out = cat(out, r.number(i, "book_re"), "</a>\u56de/")
		return cat(out, r.number(i, "book_click"), "\u9605]<br/>")
	}
	out = cat(out, r.number(i, "book_re"), "</a></span><span class=\"yue\">")
	return cat(out, r.number(i, "book_click"), "</span></div>")
}

func (r wapBookListReRenderer) reLists(buffer *legacy.Text, wml bool) {
	push := func(value func() legacy.Text) {
		receiver := buffer
		if wml {
			receiver = r.s.HTML
		}
		r.append(receiver, value)
	}
	br, pageLink := "", legacy.TextFromString("")
	if wml {
		if r.classNumber("articlenum") == 1 {
			br = "<br/>"
		}
	} else {
		if r.s.CurrentPage > 1 {
			prefix := "&amp;lpage="
			if r.rewrite() {
				prefix = "?lpage="
			}
			pageLink = wapBookRenderConcat(prefix, r.s.CurrentPage)
		}
		push(func() legacy.Text { return legacy.TextFromString("<!--listS-->") })
	}
	for i := 0; r.state.ReList != nil && i < len(r.state.ReList); i++ {
		if !wml {
			line := "<div class=\"bbsline1\">"
			if i%2 != 0 {
				line = "<div class=\"bbsline2\">"
			}
			push(func() legacy.Text { return legacy.TextFromString(line) })
		}
		r.s.Index += r.s.KK
		if wml {
			push(func() legacy.Text { return wapBookRenderConcat(r.s.Index, ".") })
		}
		r.flags(buffer, i, wml)
		push(func() legacy.Text { return r.post(i, wml, pageLink, br) })
	}
	if r.state.ReList == nil {
		push(func() legacy.Text {
			if wml {
				return legacy.TextFromString("\u6682\u65e0\u8bb0\u5f55\uff01<br/>")
			}
			return legacy.TextFromString("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>")
		})
	}
	if !wml {
		push(func() legacy.Text { return legacy.TextFromString("<!--listE-->") })
	}
}

func (r wapBookListReRenderer) reIntro(wml bool) {
	s, cat := r.s, wapBookRenderConcat
	if !textEqual(r.classText("siteimg"), "UploadFiles/no.gif") && !textEqual(r.classText("siteimg"), "NetImages/no.gif") {
		r.append(s.HTML, func() legacy.Text {
			prefix, suffix := "<div class=\"logo\"><img src=\"", "\" alt=\"LOGO\"/></div>"
			if wml {
				prefix, suffix = "<img src=\"", "\" alt=\"LOGO\"/><br/>"
			}
			out := cat(prefix, s.HTTPStart)
			return cat(out, r.classText("siteimg"), suffix)
		})
	}
	if !textEqual(r.classText("introduce"), "") {
		r.append(s.HTML, func() legacy.Text {
			v := r.classText("introduce")
			if wml {
				return cat(v, "<br/>")
			}
			return v
		})
	}
	// showRE never assigns Type=pub. Do not silently adopt unrelated actions.
	if !textEqual(s.Type, "") {
		panic(wapBookListFailure{wapBookListPending("re unexpected nonempty type")})
	}
	if !textEqual(r.adText("secondShowTop"), "") {
		r.append(s.HTML, func() legacy.Text {
			v := r.adText("secondShowTop")
			if wml {
				return cat(v, "<br/>")
			}
			return v
		})
	}
}

func (r wapBookListReRenderer) reFooter(wml bool) {
	s, cat := r.s, wapBookRenderConcat
	if !textEqual(r.adText("secondShowDown"), "") {
		r.append(s.HTML, func() legacy.Text {
			v := r.adText("secondShowDown")
			if wml {
				return cat(v, "<br/>")
			}
			return v
		})
	}
	if !textEqual(s.DownLink, "") {
		r.append(s.HTML, func() legacy.Text { return s.DownLink })
	} else {
		if !wml {
			r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("<div class=\"btBox\"><div class=\"bt2\">") })
		}
		rewrite := !wml && r.rewrite()
		r.append(s.HTML, func() legacy.Text {
			if rewrite {
				out := cat("<a href=\"", s.HTTPStart, "wapindex-", s.SiteID, "-")
				return cat(out, r.classNumber("childid"), ".html\">\u8fd4\u56de\u4e0a\u7ea7</a> ")
			}
			out := cat("<a href=\"", s.HTTPStart, "wapindex.aspx?siteid=", s.SiteID, "&amp;classid=")
			out = cat(out, r.classNumber("childid"), "\">\u8fd4\u56de\u4e0a\u7ea7</a>")
			if wml {
				return cat(out, "-")
			}
			return cat(out, " ")
		})
		r.append(s.HTML, func() legacy.Text {
			if rewrite {
				return cat("<a href=\"", s.HTTPStart, "wapindex-", s.SiteID, "-0.html\">\u8fd4\u56de\u9996\u9875</a>")
			}
			return cat("<a href=\"", s.HTTPStart, "wapindex.aspx?siteid=", s.SiteID, "&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>")
		})
		if !wml {
			r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("</div></div>") })
		}
	}
	r.append(s.HTML, r.vs)
	if wml {
		if !textEqual(r.classText("sitedowntip"), "") {
			r.append(s.HTML, func() legacy.Text { return cat("<br/>", r.classText("sitedowntip")) })
		}
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("</p>") })
	} else {
		r.append(s.HTML, func() legacy.Text { return r.classText("sitedowntip") })
	}
	r.writeText(func() legacy.Text {
		if s.HTML == nil {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		return r.convert(append(legacy.Text{}, (*s.HTML)...))
	})
}

// New ordinary-list ASPX branches only; the old renderer/model remain intact.
// Dependencies are deliberately lazy and preserve partial response/buffer state.
func RenderWAPBookListRe(s *WAPBookListReState, p WAPBookListReRenderSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookListFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPBookListState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if !textEqual(s.Action, "re") {
		return wapBookListPending("re renderer requires explicit re action")
	}
	r := wapBookListReRenderer{wapBookListRenderer{s.WAPBookListState, p.Common}, s, p}
	if !textEqual(s.SType, "") {
		model := s.Class
		prefix := wapBookRenderConcat(s.STypeName, "(")
		value := wapBookRenderConcat(prefix, r.classText("classname"), ")")
		if model == nil {
			return legacy.ErrCLRNullString
		}
		model.Name = value
	}
	r.writeBuilder(func() *legacy.Text {
		name := r.classText("classname")
		w := s.WML
		return wapBookRenderOp(r.wapBookListRenderer, "top", "", []any{name, w}, func() (*legacy.Text, error) {
			if p.Common.Top == nil {
				return nil, wapBookListPending("showTop")
			}
			return p.Common.Top(name, w)
		})
	})
	wml := textEqual(s.Ver, "1")
	if wml {
		r.append(s.HTML, func() legacy.Text { return wapBookRenderConcat("<p align=\"", r.classText("position"), "\">") })
		r.reIntro(true)
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("------------<br/>") })
		r.append(s.HTML, func() legacy.Text { return s.LinkTOP })
		r.reLists(s.HTML, true)
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("------------<br/>") })
		r.append(s.HTML, func() legacy.Text { return s.LinkURL })
	} else {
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
		r.reIntro(false)
		r.reLists(&local, false)
		r.append(&local, func() legacy.Text { return s.LinkURL })
		if textEqual(template, "") {
			r.append(s.HTML, func() legacy.Text { return local })
		} else {
			r.responseAction("clear")
			r.writeText(func() legacy.Text {
				value := append(legacy.Text{}, local...)
				if template == nil {
					panic(wapBookListFailure{legacy.ErrCLRNullString})
				}
				return r.convert(replaceWAPIndexView(template, value))
			})
			r.responseAction("end")
		}
	}
	r.reFooter(wml)
	r.writeText(func() legacy.Text { return s.ERROR })
	r.writeBuilder(func() *legacy.Text {
		w := s.WML
		return wapBookRenderOp(r.wapBookListRenderer, "down", "", []any{w}, func() (*legacy.Text, error) {
			if p.Common.Down == nil {
				return nil, wapBookListPending("showDown")
			}
			return p.Common.Down(w)
		})
	})
	if p.Common.LiteralWrite == nil {
		return wapBookListPending("ASPX literal tail")
	}
	return p.Common.LiteralWrite(legacy.TextFromString("\r\n"))
}
