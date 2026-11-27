package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookTopAllRenderSteps = WAPBookLockRenderSteps

type WAPBookTopAllRenderError struct{ Kind string }

func (e *WAPBookTopAllRenderError) Error() string   { return e.Kind }
func (e *WAPBookTopAllRenderError) CLRType() string { return e.Kind }

// TopAll has its own action URL and HTML success link; it is not the Top page.
func RenderWAPBookTopAll(s *auth.WAPBookTopAllState, p WAPBookTopAllRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	null := func() {
		panic(wapPersonalRenderFailure{&WAPBookTopAllRenderError{"System.NullReferenceException"}})
	}
	need := func(ok bool) {
		if !ok {
			panic(wapPersonalRenderFailure{auth.ErrWAPBookTopAllPending})
		}
	}
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	x, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	lang := func(value legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return personalRenderMust(p.GetLang(value))
		}
		return personalRenderMust(auth.GetWAPLang(value, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return personalRenderMust(p.Response())
		}
		need(p.Write != nil)
		return p.Write
	}
	write := func(expression func() legacy.Text) {
		// The original receiver is acquired before argument helpers execute.
		receiver := response()
		value := expression()
		if receiver == nil {
			null()
		}
		personalRenderMust(true, receiver(value))
	}
	write(func() legacy.Text { return x("\r\n") })
	cn, en := x(""), x("")
	if eq(s.Tops, "0") {
		cn, en = x("\u53d6\u6d88"), x("Cancel")
	}
	label := func(a, b, c string) legacy.Text {
		return lang(cat(cn, x(a+"|"), cn, x(b+"|"), en, x(c)))
	}
	heading := func() legacy.Text {
		return label("\u7f6e\u9802\u8d34\u5b50", "\u7f6e\u9802\u8cbc\u5b50", " Top Notes")
	}
	write(func() legacy.Text {
		title := heading()
		need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	back := func(admin bool) {
		path, title, prefix := "book_view", "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject", "<a href=\""
		if admin {
			path, title, prefix = "book_view_admin", "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin", " <a href=\""
		}
		url := cat(x(prefix), s.HTTPStart, x("bbs/"+path+".aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
			x("&amp;lpage="), s.LPage, x("&amp;id="), s.ID, x("&amp;sid="), s.SID, x("\">"))
		put(url, lang(x(title)), x("</a>"))
	}
	confirm := func() {
		url := cat(x("<a href=\""), s.HTTPStart, x("bbs/Book_View_topall.aspx?action=gomod&amp;tops="), s.Tops,
			x("&amp;id="), s.ID, x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
			x("&amp;lpage="), s.LPage, x("&amp;sid="), s.SID, x("\">"))
		put(url, lang(cat(x("\u786e\u5b9a\u8981"), cn, x("\u7f6e\u9876\u6b64\u8d34\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981"),
			cn, x("\u7f6e\u9802\u6b64\u8d34\u55ce\uff1f\u662f\uff01|Are you sure? YES"))), x("</a><br/>"))
	}
	status := func(wml bool) {
		if eq(s.INFO, "") {
			if !wml {
				put(x("<div class=\"content\">"))
			}
			confirm()
			if !wml {
				put(x("</div>"))
			}
		} else if eq(s.INFO, "ERR") {
			if !wml {
				put(x("<div class=\"tip\">"))
			}
			put(x("<b>"), label("\u7f6e\u9876\u5931\u8d25\uff01", "\u7f6e\u9802\u5931\u6557\uff01", " TOP Failure!"), x("</b><br/>"))
			if !wml {
				put(x("</div>"))
			}
		} else if eq(s.INFO, "OK") {
			if !wml {
				put(x("<div class=\"tip\">"))
			}
			tail := "</b> "
			if wml {
				tail = "</b><br/>"
			}
			put(x("<b>"), label("\u7f6e\u9876\u6210\u529f\uff01", "\u7f6e\u9802\u6210\u529f\uff01", " TOP successfully!"), x(tail))
			if !wml {
				back(false)
				put(x("</div>"))
			}
		}
	}
	if eq(s.Ver, "1") {
		put(x("<p>"), s.ERROR)
		status(true)
		put(x("<br/>"))
		back(false)
		back(true)
		put(x("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(x("<div class=\"title\">"), heading(), x("</div>"))
		put(s.ERROR)
		status(false)
		need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			need(p.Clear != nil)
			personalRenderMust(true, p.Clear())
			write(func() legacy.Text {
				need(p.Convert != nil)
				converted := personalRenderMust(p.Convert(web, s.WML))
				if converted == nil {
					null()
				}
				return personalRenderReplace(converted, "[view]", body)
			})
			if response() == nil {
				null()
			}
			need(p.End != nil)
			personalRenderMust(true, p.End())
			return true, nil
		}
		put(x("<div class=\"mylink\">"))
		back(false)
		back(true)
		put(x("</div>"))
		write(func() legacy.Text { return slices.Clone(body) })
	}
	write(func() legacy.Text {
		need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return x("\r\n\r\n\r\n") })
	return false, nil
}
