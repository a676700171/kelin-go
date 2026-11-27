package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookLockRenderSteps struct {
	GetLang    func(legacy.Text) (legacy.Text, error)
	Top        func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Down       func(*auth.WAPWMLContext) (legacy.Text, error)
	WEB        func(legacy.Text) (legacy.Text, error)
	Convert    func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Response   func() (func(legacy.Text) error, error)
	Write      func(legacy.Text) error
	Clear, End func() error
}

type WAPBookLockRenderError struct{ Kind string }

func (e *WAPBookLockRenderError) Error() string   { return e.Kind }
func (e *WAPBookLockRenderError) CLRType() string { return e.Kind }

type wapBookLockRenderFailure struct{ err error }

func bookLockRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookLockRenderFailure{err})
	}
	return v
}

// Unlike the menu, the action converts WEB before inserting the raw body.
func RenderWAPBookLock(s *auth.WAPBookLockState, p WAPBookLockRenderSteps) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookLockRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookLockRenderFailure{&WAPBookLockRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookLockRenderFailure{auth.ErrWAPBookLockPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(a legacy.Text, b string) bool { return a != nil && slices.Equal(a, t(b)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookLockRenderMust(p.GetLang(v))
		}
		return bookLockRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookLockRenderMust(p.Response())
		}
		if p.Write == nil {
			pending()
		}
		return p.Write
	}
	write := func(expr func() legacy.Text) {
		receiver := response()
		value := expr()
		if receiver == nil {
			null()
		}
		bookLockRenderMust(true, receiver(value))
	}
	write(func() legacy.Text { return t("\r\n") })
	cn, en := t(""), t("")
	if eq(s.Tops, "0") {
		cn, en = t("\u53d6\u6d88"), t("Cancel")
	}
	label := func(a, b, c string) legacy.Text { return lang(cat(cn, t(a+"|"), cn, t(b+"|"), en, t(c))) }
	write(func() legacy.Text {
		title := label("\u9501\u5b9a\u8d34\u5b50", "\u9501\u5b9a\u8cbc\u5b50", " Lock")
		if p.Top == nil {
			pending()
		}
		return bookLockRenderMust(p.Top(title, s.WML))
	})
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	back := func(admin bool) {
		path, text := "book_view", "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject"
		prefix := "<a href=\""
		if admin {
			path, text, prefix = "book_view_admin", "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin", " <a href=\""
		}
		url := cat(t(prefix), s.HTTPStart, t("bbs/"+path+".aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"))
		put(url, lang(t(text)), t("</a>"))
	}
	confirm := func() {
		url := cat(t("<a href=\""), s.HTTPStart, t("bbs/book_view_lock.aspx?action=gomod&amp;tops="), s.Tops, t("&amp;id="), s.ID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		put(url, lang(cat(t("\u786e\u5b9a\u8981"), cn, t("\u9501\u5b9a\u6b64\u8d34\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981"), cn, t("\u9501\u5b9a\u6b64\u8d34\u55ce\uff1f\u662f\uff01|Are you sure? YES"))), t("</a><br/>"))
	}
	field := func(wml bool, name string, value legacy.Text) {
		prefix := "<input type=\"hidden\" name=\""
		if wml {
			prefix = "<postfield name=\""
		}
		put(t(prefix+name+"\" value=\""), value, t("\"/>"))
	}
	form := func(wml bool) {
		if wml {
			put(t("\u8f93\u5165\u539f\u56e0(150\u5b57)\uff1a<br/><input type=\"text\"  name=\"con"), s.R, t("tent\" value=\""), s.WhyLock, t("\"/><br/>"))
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_view_lock.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		} else {
			put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/book_view_lock.aspx\" method=\"post\">"))
			put(t("\u8f93\u5165\u539f\u56e0(150\u5b57)\uff1a<br/><input type=\"text\"  name=\"whylock\" value=\""), s.WhyLock, t("\"/><br/>"))
		}
		field(wml, "action", t("gomod"))
		field(wml, "id", s.ID)
		field(wml, "siteid", s.SiteID)
		field(wml, "lpage", s.LPage)
		if wml {
			field(true, "whylock", cat(t("$(con"), s.R, t("tent)")))
		}
		field(wml, "classid", s.ClassID)
		field(wml, "tops", t("1"))
		field(wml, "sid", s.SID)
		if wml {
			put(t("</go>\u786e \u5b9a</anchor>"))
		} else {
			put(t("<input type=\"submit\" name=\"g\" value=\"\u786e \u5b9a\"/></form>"))
		}
	}
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"), s.ERROR)
		if eq(s.INFO, "") {
			if eq(s.Tops, "1") {
				form(true)
			} else {
				confirm()
			}
		} else if eq(s.INFO, "ERR") {
			put(t("<b>"), label("\u9501\u5b9a\u5931\u8d25\uff01", "\u9501\u5b9a\u5931\u6557\uff01", " Lock Failure!"), t("</b><br/>"))
		} else if eq(s.INFO, "OK") {
			put(t("<b>"), label("\u9501\u5b9a\u6210\u529f\uff01", "\u9501\u5b9a\u6210\u529f\uff01", " Lock successfully!"), t("</b><br/>"))
		}
		put(t("<br/>"))
		back(false)
		back(true)
		put(t("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<div class=\"title\">"), label("\u9501\u5b9a\u8d34\u5b50", "\u9501\u5b9a\u8cbc\u5b50", " Lock Notes"), t("</div>"))
		put(s.ERROR)
		if eq(s.INFO, "") {
			put(t("<div class=\"content\">"))
			if eq(s.Tops, "1") {
				form(false)
			} else {
				confirm()
			}
			put(t("</div>"))
		} else if eq(s.INFO, "ERR") {
			put(t("<div class=\"tip\"><b>"), label("\u9501\u5b9a\u5931\u8d25\uff01", "\u9501\u5b9a\u5931\u6557\uff01", " TOP Failure!"), t("</b><br/></div>"))
		} else if eq(s.INFO, "OK") {
			put(t("<div class=\"tip\"><b>"), label("\u9501\u5b9a\u6210\u529f\uff01", "\u9501\u5b9a\u6210\u529f\uff01", " TOP successfully!"), t("</b> "))
			back(false)
			put(t("</div>"))
		}
		if p.WEB == nil {
			pending()
		}
		web := bookLockRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookLockRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookLockRenderMust(p.Convert(web, s.WML))
				if converted == nil {
					null()
				}
				replaced, slot := legacy.Text{}, t("[view]")
				for i := 0; i < len(converted); {
					if i+len(slot) <= len(converted) && slices.Equal(converted[i:i+len(slot)], slot) {
						replaced = append(replaced, body...)
						i += len(slot)
					} else {
						replaced = append(replaced, converted[i])
						i++
					}
				}
				return replaced
			})
			if response() == nil {
				null()
			}
			if p.End == nil {
				pending()
			}
			ended = true
			return true, p.End()
		}
		put(t("<div class=\"mylink\">"))
		back(false)
		back(true)
		put(t("</div>"))
		write(func() legacy.Text { return slices.Clone(body) })
	}
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return bookLockRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
