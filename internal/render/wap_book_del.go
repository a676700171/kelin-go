package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookDelRenderSteps struct {
	WAPBookLockRenderSteps
	BookText func(*auth.WAPBBSModel, string) (legacy.Text, error)
}

type WAPBookDelRenderError struct{ Kind string }

func (e *WAPBookDelRenderError) Error() string   { return e.Kind }
func (e *WAPBookDelRenderError) CLRType() string { return e.Kind }

type wapBookDelRenderFailure struct{ err error }

func bookDelRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookDelRenderFailure{err})
	}
	return v
}

// The two confirmation surfaces deliberately keep their different methods and
// action/sub fields. Deletion and penalty decisions stay in the page loader.
func RenderWAPBookDel(s *auth.WAPBookDelState, p WAPBookDelRenderSteps) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookDelRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookDelRenderFailure{&WAPBookDelRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookDelRenderFailure{auth.ErrWAPBookDelPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(a legacy.Text, b string) bool { return a != nil && slices.Equal(a, t(b)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookDelRenderMust(p.GetLang(v))
		}
		return bookDelRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookDelRenderMust(p.Response())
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
		bookDelRenderMust(true, receiver(value))
	}
	write(func() legacy.Text {
		title := lang(t("\u5220\u9664\u8d34\u5b50|\u522a\u9664\u8cbc\u5b50|Delete posts"))
		if p.Top == nil {
			pending()
		}
		return bookDelRenderMust(p.Top(title, s.WML))
	})
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	own := func() bool {
		user := s.UserID
		model := s.Book
		if model == nil {
			null()
		}
		pub := model.BookPub
		if p.BookText != nil {
			pub = bookDelRenderMust(p.BookText(model, "book_pub"))
		}
		if pub == nil {
			null()
		} // Original string book_pub.ToString().
		return bookReplyRenderEqual(user, pub)
	}
	self := func() {
		put(t("\u5220\u9664\u81ea\u5df1\u8d34\u5b50\u62632\u500d\u5e01\u548c\u7ecf\u9a8c<br/>"))
		url := cat(t("<a href=\""), s.HTTPStart, t("bbs/book_view_del.aspx?action=godel&amp;id="), s.ID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		put(url, lang(t("\u786e\u5b9a\u5220\u9664\uff01|\u786e\u5b9a\u5220\u9664\uff01|submit")), t("</a><br/>"))
	}
	postField := func(name string, value legacy.Text) {
		put(t("<postfield name=\""+name+"\" value=\""), value, t("\" />"))
	}
	otherWML := func() {
		put(t("\u5220\u8d34\u7406\u7531:<input type=\"text\" name=\"why\" value=\""), s.Why, t("\"/><br/>"))
		for _, choice := range []struct{ sub, label string }{{"1", "1.\u5220\u9664\u8d34\u5b50\u62631\u500d\u5e01\u548c\u7ecf\u9a8c"}, {"2", "2.\u5220\u9664\u8d34\u5b50\u62632\u500d\u5e01\u548c\u7ecf\u9a8c"}, {"0", "3.\u5220\u9664\u8d34\u5b50\u4e0d\u6263\u5e01\u548c\u7ecf\u9a8c"}} {
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_view_del.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			postField("action", t("godel"))
			postField("siteid", s.SiteID)
			postField("classid", s.ClassID)
			postField("why", t("$(why)"))
			postField("id", s.ID)
			postField("lpage", s.LPage)
			postField("sub", t(choice.sub))
			postField("sid", s.SID)
			put(t("</go>" + choice.label + "</anchor> <br/>"))
		}
	}
	otherHTML := func() {
		put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/book_view_del.aspx\" method=\"get\">"))
		put(t("\u5220\u8d34\u7406\u7531:<input type=\"text\" name=\"why\" value=\""), s.Why, t("\" /><br/>"))
		field := func(name string, value legacy.Text) {
			put(t("<input type=\"hidden\" name=\""+name+"\" value=\""), value, t("\" />"))
		}
		field("siteid", s.SiteID)
		field("classid", s.ClassID)
		field("id", s.ID)
		field("lpage", s.LPage)
		field("sid", s.SID)
		for _, choice := range []struct{ action, label string }{{"Del_1", "1.\u5220\u9664\u8d34\u5b50\u62631\u500d\u5e01\u548c\u7ecf\u9a8c"}, {"Del_2", "2.\u5220\u9664\u8d34\u5b50\u62632\u500d\u5e01\u548c\u7ecf\u9a8c"}, {"Del_3", "3.\u5220\u9664\u8d34\u5b50\u4e0d\u6263\u5e01\u548c\u7ecf\u9a8c"}} {
			put(t(choice.label + "<br/><input type=\"submit\" name=\"action\" value=\"" + choice.action + "\"/><br/>"))
		}
		put(t("</form>"))
	}
	link := func(kind string) {
		text, path := "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject", "book_view"
		if kind == "admin" {
			text, path = "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin", "book_view_admin"
		}
		url := cat(t("<a href=\""), s.HTTPStart, t("bbs/"+path+".aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"))
		if kind == "list" {
			text = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
			url = cat(t("<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		}
		put(url, lang(t(text)), t("</a> "))
	}
	footer := func() { link("view"); link("list"); link("admin") }
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"), s.ERROR)
		if eq(s.INFO, "") {
			if own() {
				self()
			} else {
				otherWML()
			}
		} else if eq(s.INFO, "OK") {
			put(t("<b>"), lang(t("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!")), t("</b><br/>"))
		}
		put(t("<br/>"))
		footer()
		put(t("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<div class=\"title\">"), lang(t("\u5220\u9664\u64cd\u4f5c|\u522a\u9664\u64cd\u4f5c|delete")), t("</div>"))
		put(s.ERROR)
		if eq(s.INFO, "") {
			put(t("<div class=\"content\">"))
			if own() {
				self()
			} else {
				otherHTML()
			}
			put(t("</div>"))
		} else if eq(s.INFO, "OK") {
			put(t("<div class=\"tip\"><b>"), lang(t("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!")), t("</b> "))
			link("list")
			put(t("</div>"))
		}
		if p.WEB == nil {
			pending()
		}
		web := bookDelRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookDelRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookDelRenderMust(p.Convert(web, s.WML))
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
		footer()
		put(t("</div>"))
		write(func() legacy.Text { return slices.Clone(body) })
	}
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return bookDelRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
