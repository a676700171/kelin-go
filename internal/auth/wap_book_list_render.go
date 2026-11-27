package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookListResponse struct {
	Write        func(legacy.Text) error
	WriteBuilder func(*legacy.Text) error
	Clear, End   func() error
}

type WAPBookListRenderSteps struct {
	Top           func(legacy.Text, *WAPWMLContext) (*legacy.Text, error)
	Down          func(*WAPWMLContext) (*legacy.Text, error)
	Convert       func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	VS            func(*WAPWMLContext) (legacy.Text, error)
	WebList       func(legacy.Text) (legacy.Text, error)
	WMLManager    func(legacy.Text, legacy.Text) (bool, error)
	HTMLManager   func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	Response      func() (*WAPBookListResponse, error)
	LiteralWrite  func(legacy.Text) error
	Model         WAPBodyUserSteps
	ClassText     func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber   func(*WAPClassModel, string) (int64, error)
	BBSText       func(*WAPBBSModel, string) (legacy.Text, error)
	BBSNumber     func(*WAPBBSModel, string) (int64, error)
	AdText        func(*WAPAdShowModel, string) (legacy.Text, error)
	Observe       func(*WAPBookListEvent) error
	ObserveBuffer func(*legacy.Text) error
}

type wapBookListRenderer struct {
	s *WAPBookListState
	p WAPBookListRenderSteps
}

var ErrWAPBookListRenderRange = errors.New("original Book_List IList index is out of range")

func wapBookRenderOp[T any](r wapBookListRenderer, stage, name string, args []any, fn func() (T, error)) T {
	return wapBookListOp(WAPBookListNewSteps{Observe: r.p.Observe}, stage, name, args, fn)
}

func wapBookRenderConcat(parts ...any) legacy.Text {
	out := legacy.Text{}
	for _, part := range parts {
		switch v := part.(type) {
		case string:
			out = append(out, legacy.TextFromString(v)...)
		case legacy.Text:
			out = append(out, v...)
		case int64:
			out = append(out, legacy.TextFromString(strconv.FormatInt(v, 10))...)
		default:
			panic("unsupported Book_List concat operand")
		}
	}
	return out
}

func (r wapBookListRenderer) classText(name string) legacy.Text {
	m := r.s.Class
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookRenderOp(r, "class-get", name, []any{m}, func() (legacy.Text, error) {
		if r.p.ClassText != nil {
			return r.p.ClassText(m, name)
		}
		return wapIndexClassText(m, name)
	})
}

func (r wapBookListRenderer) classNumber(name string) int64 {
	m := r.s.Class
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookRenderOp(r, "class-get", name, []any{m}, func() (int64, error) {
		if r.p.ClassNumber != nil {
			return r.p.ClassNumber(m, name)
		}
		switch name {
		case "articlenum":
			return m.ArticleNum, nil
		case "childid":
			return m.ParentID, nil
		}
		return 0, wapBookListPending("class getter " + name)
	})
}

func (r wapBookListRenderer) adText(name string) legacy.Text {
	m := r.s.Ad
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookRenderOp(r, "ad-get", name, []any{m}, func() (legacy.Text, error) {
		if r.p.AdText != nil {
			return r.p.AdText(m, name)
		}
		if name == "secondShowTop" {
			return m.SecondShowTop, nil
		}
		if name == "secondShowDown" {
			return m.SecondShowDown, nil
		}
		return nil, wapBookListPending("ad getter " + name)
	})
}

func (r wapBookListRenderer) row(top bool, i int) *WAPBBSModel {
	list := r.s.List
	if top {
		list = r.s.ListTop
	}
	if list == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	if i < 0 || i >= len(list.Rows) {
		panic(wapBookListFailure{ErrWAPBookListRenderRange})
	}
	return list.Rows[i]
}

func (r wapBookListRenderer) bbsNumber(top bool, i int, name string) int64 {
	m := r.row(top, i)
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookRenderOp(r, "bbs-get", name, []any{m}, func() (int64, error) {
		if r.p.BBSNumber != nil {
			return r.p.BBSNumber(m, name)
		}
		switch name {
		case "book_top":
			return m.BookTop, nil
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
		case "book_classid":
			return m.BookClassID, nil
		case "id":
			return m.ID, nil
		case "book_re":
			return m.BookRe, nil
		case "book_click":
			return m.BookClick, nil
		}
		return 0, wapBookListPending("bbs getter " + name)
	})
}

func (r wapBookListRenderer) bbsText(top bool, i int, name string) legacy.Text {
	m := r.row(top, i)
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookRenderOp(r, "bbs-get", name, []any{m}, func() (legacy.Text, error) {
		if r.p.BBSText != nil {
			return r.p.BBSText(m, name)
		}
		if name == "book_title" {
			return m.BookTitle, nil
		}
		if name == "book_author" {
			return m.BookAuthor, nil
		}
		return nil, wapBookListPending("bbs getter " + name)
	})
}

// The receiver is captured before evaluating arguments, just like callvirt.
func (r wapBookListRenderer) append(buffer *legacy.Text, value func() legacy.Text) {
	v := value()
	if buffer == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookRenderOp(r, "append", "", []any{buffer, v}, func() (bool, error) {
		*buffer = append(*buffer, v...)
		return true, nil
	})
}

func (r wapBookListRenderer) response() *WAPBookListResponse {
	return wapBookRenderOp(r, "response", "", nil, func() (*WAPBookListResponse, error) {
		if r.p.Response == nil {
			return nil, wapBookListPending("Response")
		}
		return r.p.Response()
	})
}

func (r wapBookListRenderer) writeText(value func() legacy.Text) {
	receiver := r.response()
	v := value()
	if receiver == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookRenderOp(r, "write-text", "", []any{v}, func() (bool, error) {
		if receiver.Write == nil {
			return false, wapBookListPending("Response.Write(string)")
		}
		return true, receiver.Write(v)
	})
}

func (r wapBookListRenderer) writeBuilder(value func() *legacy.Text) {
	receiver := r.response()
	v := value()
	if receiver == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookRenderOp(r, "write-builder", "", []any{v}, func() (bool, error) {
		if receiver.WriteBuilder == nil {
			return false, wapBookListPending("Response.Write(object)")
		}
		return true, receiver.WriteBuilder(v)
	})
}

func (r wapBookListRenderer) responseAction(name string) {
	receiver := r.response()
	if receiver == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookRenderOp(r, name, "", nil, func() (bool, error) {
		fn := receiver.Clear
		if name == "end" {
			fn = receiver.End
		}
		if fn == nil {
			return false, wapBookListPending("Response." + name)
		}
		return true, fn()
	})
}

func (r wapBookListRenderer) convert(v legacy.Text) legacy.Text {
	wml := r.s.WML
	return wapBookRenderOp(r, "convert", "", []any{v, wml}, func() (legacy.Text, error) {
		if r.p.Convert == nil {
			return nil, wapBookListPending("ToWML")
		}
		return r.p.Convert(v, wml)
	})
}

func (r wapBookListRenderer) vs() legacy.Text {
	wml := r.s.WML
	return wapBookRenderOp(r, "vs", "", []any{wml}, func() (legacy.Text, error) {
		if r.p.VS == nil {
			return nil, wapBookListPending("GetVS")
		}
		return r.p.VS(wml)
	})
}

func (r wapBookListRenderer) fixed() bool {
	return (textEqual(r.s.Action, "") || textEqual(r.s.Action, "class")) && textEqual(r.s.SType, "")
}

func (r wapBookListRenderer) topButtons() legacy.Text {
	s := r.s
	return wapBookRenderConcat("<a href=\"", s.HTTPStart, "bbs/book_view_add.aspx?page=", s.CurrentPage,
		"&amp;classid=", s.ClassID, "&amp;siteid=", s.SiteID, "&amp;sid=", s.SID, "\">\u53d1\u8d34</a>.<a href=\"",
		s.HTTPStart, "bbs/showadmin.aspx?classid=", s.ClassID, "&amp;siteid=", s.SiteID, "&amp;page=", s.CurrentPage,
		"&amp;sid=", s.SID, "\">\u7248\u52a1</a>.<a href=\"", s.HTTPStart, "bbs/book_list.aspx?action=good&amp;classid=",
		s.ClassID, "&amp;siteid=", s.SiteID, "&amp;sid=", s.SID, "\">\u7cbe\u534e</a>.<a href=\"", s.HTTPStart,
		"bbs/showTopic.aspx?classid=", s.ClassID, "&amp;siteid=", s.SiteID, "&amp;sid=", s.SID, "\">\u4e13\u9898</a>")
}

func (r wapBookListRenderer) bottomButtons() legacy.Text {
	s := r.s
	return wapBookRenderConcat("<a href=\"", s.HTTPStart, "bbs/book_search.aspx?siteid=", s.SiteID,
		"&amp;classid=", s.ClassID, "&amp;sid=", s.SID, "\">\u641c\u7d22</a>.<a href=\"", s.HTTPStart,
		"bbs/book_list.aspx?action=search&amp;siteid=", s.SiteID, "&amp;classid=", s.ClassID,
		"&amp;type=days&amp;key=1&amp;sid=", s.SID, "\">\u4eca\u65e5</a>.<a href=\"", s.HTTPStart,
		"bbs/Log_List.aspx?action=class&amp;siteid=", s.SiteID, "&amp;classid=", s.ClassID,
		"&amp;sid=", s.SID, "\">\u65e5\u5fd7</a>.<a href=\"", s.HTTPStart, "bbs/onlist.aspx?siteid=",
		s.SiteID, "&amp;classid=", s.ClassID, "&amp;sid=", s.SID, "\">\u5728\u7ebf</a>")
}

func (r wapBookListRenderer) post(top bool, i int, br, tail string) legacy.Text {
	s := r.s
	n := func(name string) int64 { return r.bbsNumber(top, i, name) }
	t := func(name string) legacy.Text { return r.bbsText(top, i, name) }
	// Split at getters: Go does not order a plain field read against a call
	// within one argument list, whereas the original concatenation is left to right.
	out := wapBookRenderConcat("<a href=\"", s.HTTPStart, "bbs/book_view.aspx?siteid=", s.SiteID, "&amp;classid=")
	out = wapBookRenderConcat(out, n("book_classid"), "&amp;id=")
	out = wapBookRenderConcat(out, n("id"), "&amp;lpage=")
	out = wapBookRenderConcat(out, s.CurrentPage, s.STypeLink, "&amp;sid=", s.SID, "\">")
	out = wapBookRenderConcat(out, t("book_title"), "</a>", br, "[")
	out = wapBookRenderConcat(out, t("book_author"), "/<a href=\"")
	out = wapBookRenderConcat(out, s.HTTPStart, "bbs/book_re.aspx?actoin=class&amp;siteid=", s.SiteID, "&amp;classid=")
	out = wapBookRenderConcat(out, n("book_classid"), "&amp;id=")
	out = wapBookRenderConcat(out, n("id"), "&amp;getTotal=")
	out = wapBookRenderConcat(out, n("book_re"), "&amp;lpage=")
	out = wapBookRenderConcat(out, s.CurrentPage, "&amp;sid=", s.SID, "\">")
	out = wapBookRenderConcat(out, n("book_re"), "</a>\u56de/")
	return wapBookRenderConcat(out, n("book_click"), "\u9605]", tail)
}

func (r wapBookListRenderer) flag(label, image string, wml bool) legacy.Text {
	if wml {
		return wapBookRenderConcat("<b>[", label, "]</b>")
	}
	return wapBookRenderConcat("<img src=\"", r.s.HTTPStart, "NetImages/", image, ".gif\" alt=\"", label, "\"/>")
}

func (r wapBookListRenderer) lists(buffer *legacy.Text, wml bool) {
	push := func(value func() legacy.Text) {
		receiver := buffer
		if wml {
			receiver = r.s.HTML
		}
		r.append(receiver, value)
	}
	br := ""
	if r.classNumber("articlenum") == 1 {
		br = "<br/>"
	}
	for _, top := range []bool{true, false} {
		for i := 0; ; i++ {
			list := r.s.List
			if top {
				list = r.s.ListTop
			}
			if list == nil || i >= len(list.Rows) {
				break
			}
			if !wml {
				line := "<div class=\"line1\">"
				if i%2 != 0 {
					line = "<div class=\"line2\">"
				}
				push(func() legacy.Text { return legacy.TextFromString(line) })
			}
			if top {
				if r.bbsNumber(true, i, "book_top") == 1 {
					push(func() legacy.Text { return r.flag("\u9876", "ding", wml) })
				} else if r.bbsNumber(true, i, "book_top") == 2 {
					push(func() legacy.Text { return r.flag("\u603b\u9876", "top", wml) })
				}
			} else {
				r.s.Index += r.s.KK
				push(func() legacy.Text { return wapBookRenderConcat(r.s.Index, ".") })
				for _, flag := range []struct {
					name, label, image string
					value              int64
					positive           bool
				}{
					{"book_good", "\u7cbe", "jing", 1, false}, {"islock", "\u9501", "suo", 1, false},
					{"islock", "\u7ed3", "jie", 2, false}, {"sendMoney", "\u8d4f", "shang", 0, true},
					{"isVote", "\u6295", "tuo", 0, true}, {"isdown", "\u9644", "file", 1, false},
					{"isdown", "\u6c89", "d", 2, false}, {"freeMoney", "\u793c", "li", 0, true},
				} {
					n := r.bbsNumber(false, i, flag.name)
					if (!flag.positive && n == flag.value) || (flag.positive && n > 0) {
						push(func() legacy.Text { return r.flag(flag.label, flag.image, wml) })
					}
				}
			}
			tail := "</div>"
			if wml {
				tail = "<br/>"
			}
			push(func() legacy.Text { return r.post(top, i, br, tail) })
		}
	}
	if r.s.List == nil {
		push(func() legacy.Text {
			if wml {
				return legacy.TextFromString("\u6682\u65e0\u8bb0\u5f55\uff01<br/>")
			}
			return legacy.TextFromString("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>")
		})
	}
}

func (r wapBookListRenderer) intro(wml bool) {
	s := r.s
	if !textEqual(r.classText("siteimg"), "UploadFiles/no.gif") && !textEqual(r.classText("siteimg"), "NetImages/no.gif") {
		r.append(s.HTML, func() legacy.Text {
			if wml {
				prefix := wapBookRenderConcat("<img src=\"", s.HTTPStart)
				return wapBookRenderConcat(prefix, r.classText("siteimg"), "\" alt=\"LOGO\"/><br/>")
			}
			prefix := wapBookRenderConcat("<div class=\"logo\"><img src=\"", s.HTTPStart)
			return wapBookRenderConcat(prefix, r.classText("siteimg"), "\" alt=\"LOGO\"/></div>")
		})
	}
	if !textEqual(r.classText("introduce"), "") {
		r.append(s.HTML, func() legacy.Text {
			if wml {
				return wapBookRenderConcat(r.classText("introduce"), "<br/>")
			}
			return r.classText("introduce")
		})
	}
	if textEqual(s.Type, "pub") {
		allowed := false
		if wml {
			allowed = wapBookRenderOp(r, "wml-manager", "", nil, func() (bool, error) {
				if r.p.WMLManager == nil {
					return false, wapBookListPending("CheckManagerLvl")
				}
				return r.p.WMLManager(legacy.TextFromString("04"), legacy.TextFromString(""))
			})
		} else {
			userid, user := s.UserID, s.User
			if wapNullModelReference(user) {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			level := wapBookRenderOp(r, "user-get", "managerlvl", []any{user}, func() (legacy.Text, error) {
				if r.p.Model.UserText == nil {
					return nil, wapBookListPending("user managerlvl getter")
				}
				return r.p.Model.UserText(user, "managerlvl")
			})
			allowed = wapBookRenderOp(r, "html-manager", "", []any{userid, level}, func() (bool, error) {
				if r.p.HTMLManager == nil {
					return false, wapBookListPending("IsUserManager")
				}
				return r.p.HTMLManager(userid, level, legacy.TextFromString(""))
			})
		}
		if allowed {
			r.append(s.HTML, func() legacy.Text {
				prefix, suffix := "", "<br/>"
				if !wml {
					prefix, suffix = "<div class=\"tip\">", "</div>"
				}
				return wapBookRenderConcat(prefix, "<a href=\"", s.HTTPStart, "bbs/Book_List_delmy.aspx?action=go&amp;siteid=",
					s.SiteID, "&amp;classid=", s.ClassID, "&amp;page=", s.CurrentPage, "&amp;touserid=", s.Key,
					"&amp;sid=", s.SID, "\">\u6e05\u7a7a(", s.Key, ")\u7684\u6240\u6709\u8d34\u5b50</a>", suffix)
			})
		}
	}
	if !textEqual(r.adText("secondShowTop"), "") {
		r.append(s.HTML, func() legacy.Text {
			if wml {
				return wapBookRenderConcat(r.adText("secondShowTop"), "<br/>")
			}
			return r.adText("secondShowTop")
		})
	}
}

func (r wapBookListRenderer) footer(wml bool) {
	s := r.s
	if !textEqual(r.adText("secondShowDown"), "") {
		r.append(s.HTML, func() legacy.Text {
			if wml {
				return wapBookRenderConcat(r.adText("secondShowDown"), "<br/>")
			}
			return r.adText("secondShowDown")
		})
	}
	if !wml {
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("<div class=\"mylink\">") })
	}
	if textEqual(s.Action, "search") {
		r.append(s.HTML, func() legacy.Text {
			return wapBookRenderConcat("<a href=\"", s.HTTPStart,
				"bbs/book_search.aspx?siteid=", s.SiteID, "&amp;classid=", s.ClassID, "&amp;sid=", s.SID, "\">\u8fd4\u56de\u641c\u7d22</a><br/>")
		})
	} else if textEqual(s.Action, "good") && !textEqual(s.ClassID, "0") {
		r.append(s.HTML, func() legacy.Text {
			return wapBookRenderConcat("<a href=\"", s.HTTPStart,
				"bbs/book_list.aspx?action=good&amp;siteid=", s.SiteID, "&amp;classid=0&amp;sid=", s.SID, "\">\u5168\u90e8\u7cbe\u534e</a><br/>")
		})
	}
	if !textEqual(s.DownLink, "") {
		r.append(s.HTML, func() legacy.Text { return s.DownLink })
	} else {
		r.append(s.HTML, func() legacy.Text {
			prefix := wapBookRenderConcat("<a href=\"", s.HTTPStart, "wapindex.aspx?siteid=", s.SiteID, "&amp;classid=")
			parent := r.classNumber("childid")
			return wapBookRenderConcat(prefix, parent, "&amp;sid=", s.SID, "\">\u8fd4\u56de\u4e0a\u7ea7</a>-")
		})
		r.append(s.HTML, func() legacy.Text {
			return wapBookRenderConcat("<a href=\"", s.HTTPStart,
				"wapindex.aspx?siteid=", s.SiteID, "&amp;classid=0&amp;sid=", s.SID, "\">\u8fd4\u56de\u9996\u9875</a>")
		})
	}
	r.append(s.HTML, r.vs)
	if !wml {
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("</div>") })
	}
	if wml {
		if !textEqual(r.classText("sitedowntip"), "") {
			r.append(s.HTML, func() legacy.Text { return wapBookRenderConcat("<br/>", r.classText("sitedowntip")) })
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

// This is the original ASPX render block, not html/template: output is raw
// UTF-16 and failures retain all preceding builder, response and index effects.
func RenderWAPBookList(s *WAPBookListState, p WAPBookListRenderSteps) (err error) {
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
	r := wapBookListRenderer{s: s, p: p}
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
		wml := s.WML
		return wapBookRenderOp(r, "top", "", []any{name, wml}, func() (*legacy.Text, error) {
			if p.Top == nil {
				return nil, wapBookListPending("showTop")
			}
			return p.Top(name, wml)
		})
	})
	wml := textEqual(s.Ver, "1")
	if wml {
		r.append(s.HTML, func() legacy.Text { return wapBookRenderConcat("<p align=\"", r.classText("position"), "\">") })
		r.intro(true)
		if r.fixed() {
			r.append(s.HTML, func() legacy.Text { return wapBookRenderConcat(r.topButtons(), "<br/>") })
		}
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("------------<br/>") })
		r.append(s.HTML, func() legacy.Text { return s.LinkTOP })
		r.lists(s.HTML, true)
		r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("------------<br/>") })
		r.append(s.HTML, func() legacy.Text { return s.LinkURL })
		if r.fixed() {
			r.append(s.HTML, func() legacy.Text { return wapBookRenderConcat(r.bottomButtons(), "<br/>") })
			r.append(s.HTML, func() legacy.Text { return legacy.TextFromString("------------<br/>") })
		}
	} else {
		column := s.ClassID
		template := wapBookRenderOp(r, "web-list", "", []any{column}, func() (legacy.Text, error) {
			if p.WebList == nil {
				return nil, wapBookListPending("ShowWEB_list")
			}
			return p.WebList(column)
		})
		local := make(legacy.Text, 0, 16)
		if p.ObserveBuffer != nil {
			wapBookListMust(true, p.ObserveBuffer(&local))
		}
		r.intro(false)
		if r.fixed() {
			r.append(&local, func() legacy.Text { return wapBookRenderConcat("<div class=\"subtitle\">", r.topButtons(), "</div>") })
		}
		r.append(&local, func() legacy.Text { return s.LinkTOP })
		r.lists(&local, false)
		r.append(&local, func() legacy.Text { return s.LinkURL })
		if r.fixed() {
			r.append(&local, func() legacy.Text {
				return wapBookRenderConcat("<div class=\"subtitle\">", r.bottomButtons(), "</div>")
			})
		}
		if textEqual(template, "") {
			r.append(s.HTML, func() legacy.Text { return local })
		} else {
			r.responseAction("clear")
			r.writeText(func() legacy.Text {
				// Replace's arguments are evaluated before its null receiver check.
				value := append(legacy.Text{}, local...)
				if template == nil {
					panic(wapBookListFailure{legacy.ErrCLRNullString})
				}
				return r.convert(replaceWAPIndexView(template, value))
			})
			r.responseAction("end")
		}
	}
	r.footer(wml)
	r.writeText(func() legacy.Text { return s.ERROR })
	r.writeBuilder(func() *legacy.Text {
		wml := s.WML
		return wapBookRenderOp(r, "down", "", []any{wml}, func() (*legacy.Text, error) {
			if p.Down == nil {
				return nil, wapBookListPending("showDown")
			}
			return p.Down(wml)
		})
	})
	if p.LiteralWrite == nil {
		return wapBookListPending("ASPX literal tail")
	}
	return p.LiteralWrite(legacy.TextFromString("\r\n"))
}
