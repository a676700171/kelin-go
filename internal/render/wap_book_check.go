package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookCheckRenderSteps = WAPBookLockRenderSteps

type WAPBookCheckRenderError struct{ Kind string }

func (e *WAPBookCheckRenderError) Error() string   { return e.Kind }
func (e *WAPBookCheckRenderError) CLRType() string { return e.Kind }

type wapBookCheckRenderFailure struct{ err error }

func bookCheckRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookCheckRenderFailure{err})
	}
	return v
}

// This page restores filtered SID placeholders; its form does not read a post model.
func RenderWAPBookCheck(s *auth.WAPBookCheckState, p WAPBookCheckRenderSteps) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookCheckRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookCheckRenderFailure{&WAPBookCheckRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookCheckRenderFailure{auth.ErrWAPBookCheckPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookCheckRenderMust(p.GetLang(v))
		}
		return bookCheckRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookCheckRenderMust(p.Response())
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
		bookCheckRenderMust(true, receiver(value))
	}
	write(func() legacy.Text {
		title := lang(t("\u5ba1\u6838\u5185\u5bb9|\u5ba1\u6838\u5167\u5bb9|content modification"))
		if p.Top == nil {
			pending()
		}
		return bookCheckRenderMust(p.Top(title, s.WML))
	})
	content := t("\u666e\u901a\u4f1a\u5458\u53d1\u5e03\u5185\u5bb9\u4e2d\u5e26\u6709=[sid]\u6216=[sid1]\u65f6\uff0c\u4e3a\u9632\u6b62\u76d7\u53f7\u7cfb\u7edf\u8fc7\u6ee4\u6210=[sid2]\u3002\u6b64\u529f\u80fd\u662f\u64cd\u4f5c\u540e\u53d8\u56de=[sid]\uff0c\u6ce8\u610f[sid2]\u524d\u9762\u6709=\u53f7\u624d\u5904\u7406\u3002<br/>")
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	link := func(kind, prefix string) {
		path, label := "book_view", "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject"
		if kind == "admin" {
			path, label = "book_view_admin", "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin"
		}
		url := cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/"+path+".aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"))
		if kind == "list" {
			label = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
			url = cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		}
		put(url, lang(t(label)), t("</a> "))
	}
	footer := func(wml bool) {
		prefix := ""
		if wml {
			prefix = "<br/>"
		}
		link("view", prefix)
		link("list", "")
		link("admin", "")
	}
	status := func(wml bool) {
		if eq(s.INFO, "OK") {
			put(t("<b>"))
			put(lang(t("\u5ba1\u6838\u6210\u529f\uff01|\u5ba1\u6838\u6210\u529f\uff01|Successfully modified")))
			if !wml {
				link("view", "")
			}
			put(t("</b><br/>"))
		}
	}
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"), s.ERROR)
		status(true)
		put(content)
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_view_check.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
	} else {
		put(t("<div class=\"title\">"), lang(t("\u5ba1\u6838\u64cd\u4f5c|\u5ba1\u6838\u64cd\u4f5c|Modify operation")), t("</div><div class=\"tip\">"))
		put(s.ERROR)
		status(false)
		put(t("</div><div class=\"content\"><form name=\"go\" action=\""), s.HTTPStart, t("bbs/book_view_check.aspx\" method=\"post\">"))
		put(content)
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
	field("sid", s.SID)
	if wml {
		put(t("</go>"), lang(t("\u786e\u5b9a|\u786e\u5b9a|submit")), t("</anchor><br/><br/>"))
		footer(true)
		put(t("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<input type=\"submit\" name=\"bt\" value=\""), lang(t("\u786e\u5b9a|\u786e\u5b9a|submit")), t("\"/></form></div>"))
		if p.WEB == nil {
			pending()
		}
		web := bookCheckRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookCheckRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookCheckRenderMust(p.Convert(web, s.WML))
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
		return bookCheckRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
