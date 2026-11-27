package render

import (
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookAdminRenderSteps struct {
	GetLang     func(legacy.Text) (legacy.Text, error)
	Top         func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Down, GetVS func(*auth.WAPWMLContext) (legacy.Text, error)
	WEB         func(legacy.Text) (legacy.Text, error)
	Convert     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	SmallType   func(legacy.Text, legacy.Text) (legacy.Text, error)
	FormatDate  func(legacy.CLRDateTimeValue) (legacy.Text, error)
	ClassText   func(*auth.WAPClassModel, string) (legacy.Text, error)
	ClassNumber func(*auth.WAPClassModel, string) (int64, error)
	Response    func() (func(legacy.Text) error, error)
	Write       func(legacy.Text) error
	Clear, End  func() error
}

type WAPBookAdminRenderError struct{ Kind string }

func (e *WAPBookAdminRenderError) Error() string   { return e.Kind }
func (e *WAPBookAdminRenderError) CLRType() string { return e.Kind }

type wapBookAdminRenderFailure struct{ err error }

func bookAdminRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookAdminRenderFailure{err})
	}
	return v
}

// This menu exposes the original links to every visitor. Each action page,
// rather than this renderer, performs its own login and permission checks.
func RenderWAPBookAdmin(s *auth.WAPBookAdminState, p WAPBookAdminRenderSteps) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookAdminRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookAdminRenderFailure{&WAPBookAdminRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookAdminRenderFailure{auth.ErrWAPBookAdminPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	n := func(v int64) legacy.Text { return t(strconv.FormatInt(v, 10)) }
	book := func() *auth.WAPBBSModel {
		if s.Book == nil {
			null()
		}
		return s.Book
	}
	ct := func(name string) legacy.Text {
		if s.Class == nil {
			null()
		}
		if p.ClassText != nil {
			return bookAdminRenderMust(p.ClassText(s.Class, name))
		}
		switch name {
		case "position":
			return s.Class.Position
		case "classname":
			return s.Class.Name
		}
		pending()
		return nil
	}
	cn := func() legacy.Text {
		if s.Class == nil {
			null()
		}
		if p.ClassNumber != nil {
			return n(bookAdminRenderMust(p.ClassNumber(s.Class, "classid")))
		}
		return n(s.Class.ClassID)
	}
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookAdminRenderMust(p.GetLang(v))
		}
		return bookAdminRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookAdminRenderMust(p.Response())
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
		bookAdminRenderMust(true, receiver(value))
	}
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	write(func() legacy.Text {
		title := lang(t("\u7ba1\u7406\u8d34\u5b50|\u7ba1\u7406\u8cbc\u5b50|Management Notes"))
		if p.Top == nil {
			pending()
		}
		return bookAdminRenderMust(p.Top(title, s.WML))
	})
	wml := s.Ver != nil && slices.Equal(s.Ver, t("1"))
	if wml {
		put(t("<p align=\""), ct("position"), t("\">"))
	} else {
		put(t("<div class=\"title\">"), lang(t("\u7ba1\u7406\u8d34\u5b50|\u7ba1\u7406\u8cbc\u5b50|Management Notes")), t("</div><div class=\"content\">"))
	}
	viewURL := func() legacy.Text {
		return cat(s.HTTPStart, t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID)
	}
	listURL := func() legacy.Text {
		return cat(s.HTTPStart, t("bbs/book_list.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, t("&amp;sid="), s.SID)
	}
	put(t("\u6807\u9898:<a href=\""), viewURL(), t("\">"), book().BookTitle, t("</a><br/>"))
	put(t("\u4f5c\u8005:<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), book().BookPub, t("&amp;sid="), s.SID, t("\">"), book().BookAuthor, t("(ID:"), book().BookPub, t(")</a><br/>"))
	if p.FormatDate == nil {
		pending()
	}
	put(t("\u65f6\u95f4:"), bookAdminRenderMust(p.FormatDate(book().BookDate)), t("<br/>"))
	put(t("\u6240\u5c5e:<a href=\""), listURL(), t("\">"), ct("classname"), t("(ID:"), cn(), t(")</a><br/>"))
	if wml {
		put(t("----------<br/>\u697c\u4e3b\u53ef\u9009\u62e9\u64cd\u4f5c\uff1a<br/>"))
	} else {
		put(t("</div><div class=\"subtitle\">\u697c\u4e3b\u53ef\u9009\u62e9\u64cd\u4f5c</div><div class=\"content\">"))
	}
	actionURL := func(path string, tops *string) legacy.Text {
		prefix := cat(s.HTTPStart, t("bbs/"+path+".aspx?action=go"))
		if tops != nil {
			prefix = cat(prefix, t("&amp;tops="+*tops))
		}
		return cat(prefix, t("&amp;id="), s.ID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;sid="), s.SID)
	}
	link := func(path, label string) { put(t("[<a href=\""), actionURL(path, nil), t("\">"+label+"</a>]")) }
	toggle := func(path string, on bool, yesValue, noValue, yesLabel, noLabel string) {
		value, label := noValue, noLabel
		if on {
			value, label = yesValue, yesLabel
		}
		put(t("[<a href=\""), actionURL(path, &value), t("\">"+label+"</a>]"))
	}
	file := func() {
		prefix := cat(t("[<a href=\""), s.HTTPStart, t("bbs/book_view_addfileadd.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		put(prefix, lang(t("\u6587\u4ef6\u7eed\u4f20|\u6587\u4ef6\u7eed\u4f20|upload file")), t("</a>]"))
	}
	black := func(label string) {
		put(t("[<a href=\""), s.HTTPStart, t("bbs/lockuser_list.aspx?action=class&amp;backurlid=0&amp;id="), s.ID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), book().BookPub, t("&amp;sid="), s.SID, t("\">"+label+"</a>]"))
	}
	end := func() {
		toggle("book_view_end", book().IsLock == 2, "0", "2", "\u89e3\u9664\u7ed3\u8d34", "\u7ed3\u675f\u8d34\u5b50")
	}
	link("book_view_mod", "\u4fee\u6539\u8d34\u5b50")
	link("book_view_modadd", "\u7eed\u7eed\u8d34\u5b50")
	put(t("<br/>"))
	file()
	link("book_view_del", "\u5220\u9664\u5e16\u5b50")
	put(t("<br/>"))
	end()
	black("\u67e5\u770b\u52a0\u9ed1")
	put(t("<br/>"))
	link("book_view_modfile", "\u9644\u4ef6\u7ba1\u7406")
	if wml {
		put(t("<br/>----------<br/>\u7248\u4e3b\u53ef\u9009\u62e9\u64cd\u4f5c\uff1a<br/>"))
	} else {
		put(t("</div><div class=\"subtitle\">\u7248\u4e3b\u53ef\u9009\u62e9\u64cd\u4f5c</div><div class=\"content\">"))
	}
	toggle("book_view_top", book().BookTop == 1, "0", "1", "\u53d6\u6d88\u7f6e\u9876", "\u7f6e\u9876\u8d34\u5b50")
	toggle("book_view_good", book().BookGood == 1, "0", "1", "\u53d6\u6d88\u52a0\u7cbe", "\u52a0\u7cbe\u8d34\u5b50")
	put(t("<br/>"))
	link("book_view_mod", "\u4fee\u6539\u8d34\u5b50")
	link("book_view_check", "\u5ba1\u6838\u8d34\u5b50")
	put(t("<br/>"))
	link("book_view_modadd", "\u7eed\u7eed\u8d34\u5b50")
	file()
	put(t("<br/>"))
	link("book_view_change", "\u8f6c\u79fb\u8d34\u5b50")
	link("book_view_del", "\u5220\u9664\u5e16\u5b50")
	put(t("<br/>"))
	toggle("book_view_lock", book().IsLock == 1, "0", "1", "\u89e3\u9664\u9501\u8d34", "\u9501\u5b9a\u8d34\u5b50")
	end()
	put(t("<br/>"))
	// The source tests isdown == 2 but sends tops=1 when setting it.
	toggle("book_view_down", book().IsDown == 2, "0", "1", "\u89e3\u9664\u6c89\u8d34", "\u8bbe\u7f6e\u6c89\u8d34")
	black("\u52a0\u9ed1\u7528\u6237")
	put(t("<br/>"))
	link("book_view_modfile", "\u9644\u4ef6\u7ba1\u7406")
	put(t("<br/>"))
	toggle("book_view_topall", book().BookTop == 2, "0", "1", "\u53d6\u6d88\u5168\u533a\u7f6e\u9876", "\u7f6e\u9876\u4e3a\u5168\u533a\u8d34\u5b50")
	put(t("<br/>"))
	link("book_view_chtoDown", "\u9644\u4ef6\u8d34\u63a8\u9001\u5230\u4e0b\u8f7d\u6a21\u5757")
	put(t("<br/>"))
	prefix := cat(t("[<a href=\""), actionURL("book_view_chtopic", nil), t("\">\u8bbe\u4e3a\u4e13\u9898</a>] \u6240\u5c5e:"))
	site, id := s.SiteID, n(book().Topic)
	if p.SmallType == nil {
		pending()
	}
	put(prefix, bookAdminRenderMust(p.SmallType(site, id)))
	if !wml {
		put(t("</div>"))
		if p.WEB == nil {
			pending()
		}
		web := bookAdminRenderMust(p.WEB(s.ClassID))
		if web == nil || !slices.Equal(web, t("")) {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookAdminRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if web == nil {
					null()
				}
				if p.Convert == nil {
					pending()
				}
				replaced := legacy.Text{}
				slot := t("[view]")
				for i := 0; i < len(web); {
					if i+len(slot) <= len(web) && slices.Equal(web[i:i+len(slot)], slot) {
						replaced = append(replaced, body...)
						i += len(slot)
					} else {
						replaced = append(replaced, web[i])
						i++
					}
				}
				return bookAdminRenderMust(p.Convert(replaced, s.WML))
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
	} else {
		put(t("<br/>----------<br/>"))
	}
	prefix = cat(t("<a href=\""), viewURL(), t("\">"))
	put(prefix, lang(t("\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject")), t("</a>"))
	prefix = cat(t(" <a href=\""), listURL(), t("\">"))
	put(prefix, lang(t("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")), t("</a>"))
	if p.GetVS == nil {
		pending()
	}
	put(bookAdminRenderMust(p.GetVS(s.WML)))
	if wml {
		put(t("</p>"))
	} else {
		put(t("</div>"))
	}
	write(func() legacy.Text { return slices.Clone(body) })
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return bookAdminRenderMust(p.Down(s.WML))
	})
	return false, nil
}
