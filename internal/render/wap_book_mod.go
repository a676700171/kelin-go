package render

import (
	"reflect"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookModRenderSteps struct {
	WAPBookLockRenderSteps
	BookText   func(*auth.WAPBBSModel, string) (legacy.Text, error)
	BookNumber func(*auth.WAPBBSModel, string) (int64, error)
	SiteText   func(any, string) (legacy.Text, error)
}

type WAPBookModRenderError struct{ Kind string }

func (e *WAPBookModRenderError) Error() string   { return e.Kind }
func (e *WAPBookModRenderError) CLRType() string { return e.Kind }

type wapBookModRenderFailure struct{ err error }

func bookModRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookModRenderFailure{err})
	}
	return v
}

// Every INFO branch keeps the original editable form. This uses a local
// builder, not the Add/Reply page's HTML pointer or submission lifecycle.
func RenderWAPBookMod(s *auth.WAPBookModState, p WAPBookModRenderSteps) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookModRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookModRenderFailure{&WAPBookModRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookModRenderFailure{auth.ErrWAPBookModPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	number := func(v int64) legacy.Text { return t(strconv.FormatInt(v, 10)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookModRenderMust(p.GetLang(v))
		}
		return bookModRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookModRenderMust(p.Response())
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
		bookModRenderMust(true, receiver(value))
	}
	book := func() *auth.WAPBBSModel {
		if s.Book == nil {
			null()
		}
		return s.Book
	}
	bt := func(name string) legacy.Text {
		model := book()
		if p.BookText != nil {
			return bookModRenderMust(p.BookText(model, name))
		}
		switch name {
		case "book_title":
			return model.BookTitle
		case "book_author":
			return model.BookAuthor
		case "book_content":
			return model.BookContent
		}
		pending()
		return nil
	}
	bn := func(name string) legacy.Text {
		model := book()
		if p.BookNumber != nil {
			return number(bookModRenderMust(p.BookNumber(model, name)))
		}
		if name == "viewtype" {
			return number(model.ViewType)
		}
		return number(model.ViewMoney)
	}
	st := func() legacy.Text {
		model := s.Site
		if model == nil || reflect.ValueOf(model).Kind() == reflect.Pointer && reflect.ValueOf(model).IsNil() {
			null()
		}
		if p.SiteText != nil {
			return bookModRenderMust(p.SiteText(model, "sitemoneyname"))
		}
		return bookModRenderMust(auth.WAPUserModelAccessors().UserText(model, "sitemoneyname"))
	}
	write(func() legacy.Text {
		title := lang(t("\u4fee\u6539\u5185\u5bb9|\u4fee\u6539\u5167\u5bb9|content modification"))
		if p.Top == nil {
			pending()
		}
		return bookModRenderMust(p.Top(title, s.WML))
	})
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	link := func(kind, prefix, tail string) {
		path, text := "book_view", "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject"
		if kind == "admin" {
			path, text = "book_view_admin", "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin"
		}
		url := cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/"+path+".aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"))
		if kind == "list" {
			text = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
			url = cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		}
		put(url, lang(t(text)), t("</a>"+tail))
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
			put(lang(t("\u4fee\u6539\u6210\u529f\uff01|\u4fee\u6539\u6210\u529f\uff01|Successfully modified")))
			if wml {
				put(t("</b><br/>"))
			} else {
				put(t("</b> "))
				link("view", "", "<br/>")
			}
		} else if eq(s.INFO, "NULL") {
			put(t("<b><b>\u6807\u9898\u6700\u5c11"), s.TitleMax, t("\u5b57\uff0c\u5185\u5bb9\u6700\u5c11"), s.ContentMax, t("\u5b57\uff01</b><br/></b><br/>"))
		}
	}
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"), s.ERROR)
		status(true)
	} else {
		put(t("<div class=\"title\">"), lang(t("\u4fee\u6539\u64cd\u4f5c|\u4fee\u6539\u64cd\u4f5c|Modify operation")), t("</div><div class=\"tip\">"))
		put(s.ERROR)
		status(false)
		put(t("</div><div class=\"content\"><form name=\"go\" action=\""), s.HTTPStart, t("bbs/book_view_mod.aspx\" method=\"post\">"))
	}
	put(lang(t("\u6807\u9898|\u6a19\u984c|Title")), t("*:<br/>"))
	if wml {
		put(t("<input type=\"text\" name=\"book_title"), s.R, t("\" value=\""), bt("book_title"), t("\"/><br/>"))
	} else {
		put(t("<input type=\"text\" name=\"book_title\" value=\""), bt("book_title"), t("\"/><br/>"))
	}
	put(lang(t("\u4f5c\u8005|\u4f5c\u8005|Author")), t(":"), bt("book_author"), t("<br/>"))
	put(lang(t("\u5185\u5bb9|\u5167\u5bb9|Content")), t("*:<br/>"))
	if wml {
		put(t("<input type=\"text\"  name=\"book_content"), s.R, t("\" value=\""), bt("book_content"), t("\" /><br/>"))
	} else {
		content := bt("book_content")
		if content == nil {
			null()
		}
		put(t("<textarea name=\"book_content\" rows=\"12\" style=\"width:100%\">"), content.Replace("[br]", "\r\n"), t("</textarea><br/>"))
	}
	if wml {
		put(t("\u7279\u6b8a\u8d34:<select name=\"viewtype"), s.R, t("\" value=\""), bn("viewtype"), t("\">"))
	} else {
		put(t("\u7279\u6b8a\u8d34:<select name=\"viewtype\"><option value=\""), bn("viewtype"), t("\">"), bn("viewtype"), t("</option>"))
	}
	put(t("<option value=\"0\">0_\u7279\u6b8a\u8d34\u2193</option><option value=\"1\">1_\u767b\u5f55\u53ef\u89c1</option><option value=\"2\">2_\u624b\u673a\u53ef\u89c1</option><option value=\"3\">3_\u56de\u590d\u53ef\u89c1</option><option value=\"4\">4_\u91d1\u94b1\u53ef\u89c1\u9700\u8981</option><option value=\"5\">5_\u7ecf\u9a8c\u53ef\u89c1\u9700\u8981</option><option value=\"6\">6_\u4ed8\u8d39"), st(), t("\u53ef\u89c1\u9700\u8981</option><option value=\"7\">7_\u4ed8\u8d39RMB\u53ef\u89c1\u9700\u8981</option></select><br/>"))
	// Keep the randomized name as UTF16, including isolated surrogate units.
	nameText := t("viewmoney")
	if wml {
		nameText = cat(nameText, s.R)
	}
	put(t("\u9700\u8981:<input type=\"text\" format=\"*N\" name=\""), nameText, t("\" value=\""), bn("viewmoney"), t("\" size=\"4\" /><br/>"))
	field := func(wml bool, name string, value legacy.Text) {
		prefix := "<input type=\"hidden\" name=\""
		if wml {
			prefix = "<postfield name=\""
		}
		put(t(prefix+name+"\" value=\""), value, t("\"/>"))
	}
	if wml {
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_view_mod.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
	}
	field(wml, "action", t("gomod"))
	field(wml, "id", s.ID)
	field(wml, "classid", s.ClassID)
	field(wml, "siteid", s.SiteID)
	field(wml, "lpage", s.LPage)
	if wml {
		for _, name := range []string{"book_title", "book_content", "viewtype", "viewmoney"} {
			field(true, name, cat(t("$("+name), s.R, t(")")))
		}
	}
	field(wml, "sid", s.SID)
	if wml {
		put(t("</go>"), lang(t("\u4fee \u6539|\u4fee \u6539|Modify")), t("</anchor><br/><br/>"))
		footer(true)
		put(t("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<input type=\"submit\" name=\"bt\" value=\""), lang(t("\u4fee \u6539|\u4fee \u6539|Modify")), t("\"/></form></div>"))
		if p.WEB == nil {
			pending()
		}
		web := bookModRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookModRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookModRenderMust(p.Convert(web, s.WML))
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
		return bookModRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
