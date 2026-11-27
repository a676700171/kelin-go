package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookEndRenderSteps = WAPBookLockRenderSteps

type WAPBookEndRenderError struct{ Kind string }

func (e *WAPBookEndRenderError) Error() string   { return e.Kind }
func (e *WAPBookEndRenderError) CLRType() string { return e.Kind }

// The accessor preserves live reads after helper and Response callbacks.
func RenderWAPBookEnd(s *auth.WAPBookEndState, p WAPBookEndRenderSteps) (bool, error) {
	if s == nil {
		return false, &WAPBookEndRenderError{"System.NullReferenceException"}
	}
	field := func(name string) legacy.Text {
		switch name {
		case "id":
			return s.ID
		case "lpage":
			return s.LPage
		case "tops":
			return s.Tops
		case "whylock":
			return s.WhyLock
		case "INFO":
			return s.INFO
		case "ERROR":
			return s.ERROR
		}
		return nil
	}
	return renderWAPBookEndDown(func() *auth.WAPLoadBodyState { return s.WAPLoadBodyState }, field, p, false, auth.ErrWAPBookEndPending, &WAPBookEndRenderError{"System.NullReferenceException"})
}

type wapBookEndDownRenderFailure struct{ err error }

func bookEndDownRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookEndDownRenderFailure{err})
	}
	return v
}

// Only the rendered structure is shared. Submission and permission rules are
// intentionally outside this renderer and remain separate for each action.
func renderWAPBookEndDown(base func() *auth.WAPLoadBodyState, field func(string) legacy.Text, p WAPBookLockRenderSteps, down bool, missing, nullError error) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookEndDownRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookEndDownRenderFailure{nullError}) }
	pending := func() { panic(wapBookEndDownRenderFailure{missing}) }
	if base() == nil || base().SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(a legacy.Text, b string) bool { return a != nil && slices.Equal(a, t(b)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookEndDownRenderMust(p.GetLang(v))
		}
		return bookEndDownRenderMust(auth.GetWAPLang(v, base().Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookEndDownRenderMust(p.Response())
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
		bookEndDownRenderMust(true, receiver(value))
	}
	write(func() legacy.Text { return t("\r\n") })
	cn, en := t(""), t("")
	if eq(field("tops"), "0") {
		cn, en = t("\u53d6\u6d88"), t("Cancel")
	}
	verb, headerEN, titleEN, wmlStatusEN := "\u7ed3\u675f", " Lock", " Lock Notes", " Lock"
	path := "book_view_end"
	if down {
		verb, headerEN, titleEN, wmlStatusEN, path = "\u8bbe\u6c89", " Top Good", " Top Notes", " TOP", "book_view_down"
	}
	label := func(a, b, c string) legacy.Text { return lang(cat(cn, t(a+"|"), cn, t(b+"|"), en, t(c))) }
	write(func() legacy.Text {
		title := label(verb+"\u8d34\u5b50", verb+"\u8cbc\u5b50", headerEN)
		if p.Top == nil {
			pending()
		}
		return bookEndDownRenderMust(p.Top(title, base().WML))
	})
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	back := func(admin bool) {
		path, text, prefix := "book_view", "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject", "<a href=\""
		if admin {
			path, text, prefix = "book_view_admin", "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin", " <a href=\""
		}
		url := cat(t(prefix), base().HTTPStart, t("bbs/"+path+".aspx?siteid="), base().SiteID, t("&amp;classid="), base().ClassID, t("&amp;lpage="), field("lpage"), t("&amp;id="), field("id"), t("&amp;sid="), base().SID, t("\">"))
		put(url, lang(t(text)), t("</a>"))
	}
	confirm := func(wml bool) {
		url := cat(t("<a href=\""), base().HTTPStart, t("bbs/"+path+".aspx?action=gomod&amp;tops="), field("tops"), t("&amp;id="), field("id"), t("&amp;siteid="), base().SiteID, t("&amp;classid="), base().ClassID, t("&amp;lpage="), field("lpage"), t("&amp;sid="), base().SID, t("\">"))
		tail := "</a><br/>"
		if down {
			if wml {
				tail += "<br/>"
			}
			tail += "\u6ce8\u610f\uff1a\u5982\u6709\u9644\u4ef6\u8bf7\u4e0d\u8981\u64cd\u4f5c\uff0c\u5426\u5219\u770b\u4e0d\u5230\u9644\u4ef6\uff01<br/>"
		}
		put(url, lang(cat(t("\u786e\u5b9a\u8981"), cn, t(verb+"\u6b64\u8d34\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981"), cn, t(verb+"\u6b64\u8d34\u55ce\uff1f\u662f\uff01|Are you sure? YES"))), t(tail))
	}
	formField := func(wml bool, name string, value legacy.Text) {
		prefix := "<input type=\"hidden\" name=\""
		if wml {
			prefix = "<postfield name=\""
		}
		put(t(prefix+name+"\" value=\""), value, t("\"/>"))
	}
	form := func(wml bool) {
		if wml {
			put(t("\u8f93\u5165\u539f\u56e0(150\u5b57)\uff1a<br/><input type=\"text\"  name=\"con"), base().R, t("tent\" value=\""), field("whylock"), t("\"/><br/>"))
			put(t("<anchor><go href=\""), base().HTTPStart, t("bbs/book_view_end.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		} else {
			put(t("<form name=\"f\" action=\""), base().HTTPStart, t("bbs/book_view_end.aspx\" method=\"post\">"))
			put(t("\u8f93\u5165\u539f\u56e0(150\u5b57)\uff1a<br/><input type=\"text\"  name=\"whylock\" value=\""), field("whylock"), t("\"/><br/>"))
		}
		formField(wml, "action", t("gomod"))
		formField(wml, "id", field("id"))
		formField(wml, "siteid", base().SiteID)
		formField(wml, "lpage", field("lpage"))
		if wml {
			formField(true, "whylock", cat(t("$(con"), base().R, t("tent)")))
		}
		formField(wml, "classid", base().ClassID)
		formField(wml, "tops", t("2"))
		formField(wml, "sid", base().SID)
		if wml {
			put(t("</go>\u786e \u5b9a</anchor>"))
		} else {
			put(t("<input type=\"submit\" name=\"g\" value=\"\u786e \u5b9a\"/></form>"))
		}
	}
	status := func(wml bool) {
		if eq(field("INFO"), "") {
			if !wml {
				put(t("<div class=\"content\">"))
			}
			if !down && eq(field("tops"), "2") {
				form(wml)
			} else {
				confirm(wml)
			}
			if !wml {
				put(t("</div>"))
			}
		} else if eq(field("INFO"), "ERR") {
			if !wml {
				put(t("<div class=\"tip\">"))
			}
			english := " TOP Failure!"
			if wml {
				english = wmlStatusEN + " Failure!"
			}
			put(t("<b>"), label(verb+"\u5931\u8d25\uff01", verb+"\u5931\u6557\uff01", english), t("</b><br/>"))
			if !wml {
				put(t("</div>"))
			}
		} else if down && eq(field("INFO"), "NOTDOWN") {
			if !wml {
				put(t("<div class=\"tip\">"))
			}
			put(t("<b>\u9644\u4ef6\u8d34\u4e0d\u80fd\u8bbe\u7f6e</b><br/>"))
			if !wml {
				put(t("</div>"))
			}
		} else if eq(field("INFO"), "OK") {
			if !wml {
				put(t("<div class=\"tip\">"))
			}
			english, tail := " TOP successfully!", "</b> "
			if wml {
				english, tail = wmlStatusEN+" successfully!", "</b><br/>"
			}
			put(t("<b>"), label(verb+"\u6210\u529f\uff01", verb+"\u6210\u529f\uff01", english), t(tail))
			if !wml {
				back(false)
				put(t("</div>"))
			}
		}
	}
	wml := eq(base().Ver, "1")
	if wml {
		put(t("<p>"), field("ERROR"))
		status(true)
		put(t("<br/>"))
		back(false)
		back(true)
		put(t("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<div class=\"title\">"), label(verb+"\u8d34\u5b50", verb+"\u8cbc\u5b50", titleEN), t("</div>"))
		put(field("ERROR"))
		status(false)
		if p.WEB == nil {
			pending()
		}
		web := bookEndDownRenderMust(p.WEB(base().ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookEndDownRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookEndDownRenderMust(p.Convert(web, base().WML))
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
		return bookEndDownRenderMust(p.Down(base().WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
