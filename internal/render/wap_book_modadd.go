package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookModAddRenderSteps struct {
	WAPBookLockRenderSteps
	BookText func(*auth.WAPBBSModel, string) (legacy.Text, error)
}

type WAPBookModAddRenderError struct{ Kind string }

func (e *WAPBookModAddRenderError) Error() string   { return e.Kind }
func (e *WAPBookModAddRenderError) CLRType() string { return e.Kind }

type wapBookModAddRenderFailure struct{ err error }

func bookModAddRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookModAddRenderFailure{err})
	}
	return v
}

// Continued content is a separate page field, never the stored content or Mod's replacement.
func RenderWAPBookModAdd(s *auth.WAPBookModAddState, p WAPBookModAddRenderSteps) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookModAddRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookModAddRenderFailure{&WAPBookModAddRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookModAddRenderFailure{auth.ErrWAPBookModAddPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookModAddRenderMust(p.GetLang(v))
		}
		return bookModAddRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookModAddRenderMust(p.Response())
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
		bookModAddRenderMust(true, receiver(value))
	}
	write(func() legacy.Text {
		title := lang(t("\u7eed\u8d34\u5185\u5bb9|\u7e8c\u8cbc\u5167\u5bb9|Continued posted"))
		if p.Top == nil {
			pending()
		}
		return bookModAddRenderMust(p.Top(title, s.WML))
	})
	bt := func(name string) legacy.Text {
		model := s.Book
		if model == nil {
			null()
		}
		if p.BookText != nil {
			return bookModAddRenderMust(p.BookText(model, name))
		}
		if name == "book_title" {
			return model.BookTitle
		}
		return model.BookAuthor
	}
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	link := func(kind, prefix, tail string) {
		path, label := "book_view", "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject"
		if kind == "admin" {
			path, label = "book_view_admin", "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin"
		}
		url := cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/"+path+".aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"))
		if kind == "list" {
			label = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
			url = cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		}
		put(url, lang(t(label)), t("</a>"+tail))
	}
	footer := func(wml bool) {
		prefix := ""
		if wml {
			prefix = "<br/>"
		}
		link("view", prefix, " ")
		link("list", "", " ")
		link("admin", "", " ")
	}
	status := func(wml bool) {
		if eq(s.INFO, "OK") {
			put(t("<b>"))
			put(lang(t("\u7eed\u8d34\u6210\u529f\uff01|\u7e8c\u8cbc\u6210\u529f\uff01|Successfully modified")))
			if !wml {
				link("view", "", "")
			}
			put(t("</b><br/>"))
		} else if eq(s.INFO, "NULL") {
			put(t("<b><b>\u6807\u9898\u6700\u5c11"), s.TitleMax, t("\u5b57\uff0c\u5185\u5bb9\u6700\u5c11"), s.ContentMax, t("\u5b57\uff01</b><br/></b><br/>"))
		}
	}
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"), s.ERROR)
		status(true)
		put(lang(t("\u6807\u9898|\u6a19\u984c|Title")), t(":<input type=\"text\" name=\"book_title"), s.R, t("\" value=\""), bt("book_title"), t("\"/><br/>"))
		put(lang(t("\u4f5c\u8005|\u4f5c\u8005|Author")), t(":"), bt("book_author"), t("<br/>"))
		put(lang(t("\u7eed\u5185\u5bb9|\u7eed\u5167\u5bb9|Content")), t("*:<br/>"))
		put(t("<input type=\"text\"  name=\"book_content"), s.R, t("\" value=\""), s.BookContent, t("\" /><br/>"))
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_view_modadd.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
	} else {
		put(t("<div class=\"title\">"), lang(t("\u7e8c\u8cbc\u5185\u5bb9|\u7e8c\u8cbc\u5167\u5bb9|Continued posted")), t("</div><div class=\"tip\">"))
		put(s.ERROR)
		status(false)
		put(t("</div><div class=\"content\"><form name=\"go\" action=\""), s.HTTPStart, t("bbs/book_view_modadd.aspx\" method=\"post\">"))
		put(lang(t("\u6807\u9898|\u6a19\u984c|Title")), t(":<input type=\"text\" name=\"book_title\" value=\""), bt("book_title"), t("\"/><br/>"))
		put(lang(t("\u4f5c\u8005|\u4f5c\u8005|Author")), t(":"), bt("book_author"), t("<br/>"))
		put(lang(t("\u7eed\u5185\u5bb9|\u7eed\u5167\u5bb9|Content")), t("*:<br/>"))
		put(t("<textarea name=\"book_content\" rows=\"12\" style=\"width:100%\">"), s.BookContent, t("</textarea><br/>"))
	}
	field := func(name string, value legacy.Text) {
		prefix := "<input type=\"hidden\" name=\""
		if wml {
			prefix = "<postfield name=\""
		}
		put(t(prefix+name+"\" value=\""), value, t("\"/>"))
	}
	field("action", t("gomod"))
	field("id", s.ID)
	field("classid", s.ClassID)
	field("siteid", s.SiteID)
	field("lpage", s.LPage)
	if wml {
		field("book_title", cat(t("$(book_title"), s.R, t(")")))
		field("book_content", cat(t("$(book_content"), s.R, t(")")))
	}
	field("sid", s.SID)
	if wml {
		put(t("</go>"), lang(t("\u786e \u5b9a|\u786e \u5b9a|Submit")), t("</anchor><br/><br/>"))
		footer(true)
		put(t("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<input type=\"submit\" name=\"bt\" value=\""), lang(t("\u63d0 \u4ea4|\u63d0 \u4ea4|Submit")), t("\"/></form></div>"))
		if p.WEB == nil {
			pending()
		}
		web := bookModAddRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookModAddRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookModAddRenderMust(p.Convert(web, s.WML))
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
		footer(false)
		put(t("</div>"))
		write(func() legacy.Text { return slices.Clone(body) })
	}
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return bookModAddRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
