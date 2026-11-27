package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookTopRenderSteps = WAPBookLockRenderSteps

type WAPBookTopRenderError struct{ Kind string }

func (e *WAPBookTopRenderError) Error() string   { return e.Kind }
func (e *WAPBookTopRenderError) CLRType() string { return e.Kind }

func RenderWAPBookTop(s *auth.WAPBookTopState, p WAPBookTopRenderSteps) (bool, error) {
	if s == nil {
		return false, &WAPBookTopRenderError{"System.NullReferenceException"}
	}
	field := func(name string) legacy.Text {
		switch name {
		case "id":
			return s.ID
		case "lpage":
			return s.LPage
		case "tops":
			return s.Tops
		case "INFO":
			return s.INFO
		case "ERROR":
			return s.ERROR
		}
		return nil
	}
	return renderWAPBookTopGood(func() *auth.WAPLoadBodyState { return s.WAPLoadBodyState }, field, p, false, auth.ErrWAPBookTopPending, &WAPBookTopRenderError{"System.NullReferenceException"})
}

type wapBookTopGoodRenderFailure struct{ err error }

func bookTopGoodRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookTopGoodRenderFailure{err})
	}
	return v
}

// This shares only the unchanged page structure, not either reward or
// permission flow. Each accessor reads the original page's live fields.
func renderWAPBookTopGood(base func() *auth.WAPLoadBodyState, field func(string) legacy.Text, p WAPBookLockRenderSteps, good bool, missing, nullError error) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookTopGoodRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookTopGoodRenderFailure{nullError}) }
	pending := func() { panic(wapBookTopGoodRenderFailure{missing}) }
	if base() == nil || base().SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(a legacy.Text, b string) bool { return a != nil && slices.Equal(a, t(b)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookTopGoodRenderMust(p.GetLang(v))
		}
		return bookTopGoodRenderMust(auth.GetWAPLang(v, base().Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookTopGoodRenderMust(p.Response())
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
		bookTopGoodRenderMust(true, receiver(value))
	}
	write(func() legacy.Text { return t("\r\n") })
	cn, en := t(""), t("")
	if eq(field("tops"), "0") {
		cn, en = t("\u53d6\u6d88"), t("Cancel")
	}
	verb, traditional, heading, headerEN, path := "\u7f6e\u9876", "\u7f6e\u9802", "\u7f6e\u9802", " Top Notes", "book_view_top"
	if good {
		verb, traditional, heading, headerEN, path = "\u52a0\u7cbe", "\u52a0\u7cbe", "\u52a0\u7cbe", " Top Good", "book_view_good"
	}
	label := func(a, b, c string) legacy.Text { return lang(cat(cn, t(a+"|"), cn, t(b+"|"), en, t(c))) }
	write(func() legacy.Text {
		title := label(heading+"\u8d34\u5b50", heading+"\u8cbc\u5b50", headerEN)
		if p.Top == nil {
			pending()
		}
		return bookTopGoodRenderMust(p.Top(title, base().WML))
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
	confirm := func() {
		url := cat(t("<a href=\""), base().HTTPStart, t("bbs/"+path+".aspx?action=gomod&amp;tops="), field("tops"), t("&amp;id="), field("id"), t("&amp;siteid="), base().SiteID, t("&amp;classid="), base().ClassID, t("&amp;lpage="), field("lpage"), t("&amp;sid="), base().SID, t("\">"))
		put(url, lang(cat(t("\u786e\u5b9a\u8981"), cn, t(verb+"\u6b64\u8d34\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981"), cn, t(traditional+"\u6b64\u8d34\u55ce\uff1f\u662f\uff01|Are you sure? YES"))), t("</a><br/>"))
	}
	status := func(wml bool) {
		if eq(field("INFO"), "") {
			if !wml {
				put(t("<div class=\"content\">"))
			}
			confirm()
			if !wml {
				put(t("</div>"))
			}
		} else if eq(field("INFO"), "ERR") {
			if !wml {
				put(t("<div class=\"tip\">"))
			}
			put(t("<b>"), label(verb+"\u5931\u8d25\uff01", traditional+"\u5931\u6557\uff01", " TOP Failure!"), t("</b><br/>"))
			if !wml {
				put(t("</div>"))
			}
		} else if eq(field("INFO"), "OK") {
			if !wml {
				put(t("<div class=\"tip\">"))
			}
			tail := "</b> "
			if wml {
				tail = "</b><br/>"
			}
			put(t("<b>"), label(verb+"\u6210\u529f\uff01", traditional+"\u6210\u529f\uff01", " TOP successfully!"), t(tail))
			if !wml {
				back(true)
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
		put(t("<div class=\"title\">"), label(heading+"\u8d34\u5b50", heading+"\u8cbc\u5b50", " Top Notes"), t("</div>"))
		put(field("ERROR"))
		status(false)
		if p.WEB == nil {
			pending()
		}
		web := bookTopGoodRenderMust(p.WEB(base().ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookTopGoodRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookTopGoodRenderMust(p.Convert(web, base().WML))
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
		return bookTopGoodRenderMust(p.Down(base().WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
