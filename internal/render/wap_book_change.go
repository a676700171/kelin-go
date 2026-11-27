package render

import (
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookChangeRenderSteps struct {
	WAPBookLockRenderSteps
	ClassText   func(*auth.WAPClassModel, string) (legacy.Text, error)
	ClassNumber func(*auth.WAPClassModel, string) (int64, error)
	Classes     func() (*auth.WAPClassList, error)
}

type WAPBookChangeRenderError struct{ Kind string }

func (e *WAPBookChangeRenderError) Error() string   { return e.Kind }
func (e *WAPBookChangeRenderError) CLRType() string { return e.Kind }

type wapBookChangeRenderFailure struct{ err error }

func bookChangeRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookChangeRenderFailure{err})
	}
	return v
}

// Preserve the original live List reads, relative form action and target-class subject link.
func RenderWAPBookChange(s *auth.WAPBookChangeState, p WAPBookChangeRenderSteps) (ended bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookChangeRenderFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	null := func() { panic(wapBookChangeRenderFailure{&WAPBookChangeRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookChangeRenderFailure{auth.ErrWAPBookChangePending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	lang := func(v legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookChangeRenderMust(p.GetLang(v))
		}
		return bookChangeRenderMust(auth.GetWAPLang(v, s.Lang))
	}
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookChangeRenderMust(p.Response())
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
		bookChangeRenderMust(true, receiver(value))
	}
	write(func() legacy.Text {
		title := lang(t("\u8f6c\u79fb\u680f\u76ee|\u8f49\u79fb\u6b04\u76ee|Transfer part"))
		if p.Top == nil {
			pending()
		}
		return bookChangeRenderMust(p.Top(title, s.WML))
	})
	ct := func(model *auth.WAPClassModel) legacy.Text {
		if model == nil {
			null()
		}
		if p.ClassText != nil {
			return bookChangeRenderMust(p.ClassText(model, "classname"))
		}
		return model.Name
	}
	cn := func(model *auth.WAPClassModel) legacy.Text {
		if model == nil {
			null()
		}
		value := model.ClassID
		if p.ClassNumber != nil {
			value = bookChangeRenderMust(p.ClassNumber(model, "classid"))
		}
		return t(strconv.FormatInt(value, 10))
	}
	classes := func() *auth.WAPClassList {
		if p.Classes != nil {
			return bookChangeRenderMust(p.Classes())
		}
		return s.ClassList
	}
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	link := func(kind, prefix string) {
		path, label := "book_view", "\u8fd4\u56de\u4e3b\u9898|\u8fd4\u56de\u4e3b\u9898|Back to subject"
		if kind == "admin" {
			path, label = "book_view_admin", "\u8fd4\u56de\u7ba1\u7406|\u8fd4\u56de\u4e0a\u7d1a|Back to admin"
		}
		url := cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/"+path+".aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"))
		if kind == "view" {
			url = cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ToClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID, t("&amp;sid="), s.SID, t("\">"))
		}
		if kind == "list" {
			label = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
			url = cat(t(prefix+"<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
		}
		put(url, lang(t(label)), t("</a> "))
	}
	footer := func(wml bool) {
		prefix := "<br/>"
		link("view", prefix)
		link("list", "")
		link("admin", "")
	}
	status := func(wml bool) {
		if eq(s.INFO, "OK") {
			put(t("<b>"))
			put(lang(t("\u8f6c\u79fb\u6210\u529f\uff01|\u8f49\u79fb\u6210\u529f\uff01|Transfer modified")))
			if !wml {
				link("list", "")
			}
			put(t("</b><br/>"))
		} else if eq(s.INFO, "SELECT") {
			put(t("<b>"), lang(t("\u8bf7\u9009\u62e9\u680f\u76ee\uff01|\u8acb\u9078\u64c7\u6b04\u76ee\uff01|Please select the part!")), t("</b><br/>"))
		}
	}
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"), s.ERROR)
		status(true)
		put(lang(t("\u539f\u680f\u76eeID|\u539f\u6b04\u76eeID|Original classID")), t(": "), s.ClassID, t("<br/>"))
		put(lang(t("\u539f\u680f\u76ee\u540d|\u539f\u6b04\u76ee\u540d|Class Name")), t(": "), ct(s.Class), t("<br/>"))
		put(lang(t("\u8f6c\u79fb\u540e\u680f\u76ee|\u8f49\u79fb\u5f8c\u6b04\u76ee|Change ClassID")), t("*:<br/>"))
	} else {
		put(t("<div class=\"title\">"), lang(t("\u8f6c\u79fb\u64cd\u4f5c|\u8f49\u79fb\u64cd\u4f5c|Change operation")), t("</div><div class=\"tip\">"))
		put(s.ERROR)
		status(false)
		put(t("</div><div class=\"content\">"))
		put(lang(t("\u539f\u680f\u76eeID|\u539f\u6b04\u76eeID|Original classID")), t(": "), s.ClassID, t("<br/>"))
		put(lang(t("\u539f\u680f\u76ee\u540d|\u539f\u6b04\u76ee\u540d|Class Name")), t(": "), ct(s.Class), t("<br/>"))
		put(lang(t("\u8f6c\u79fb\u540e\u680f\u76ee|\u8f49\u79fb\u5f8c\u6b04\u76ee|Change ClassID")), t("*:<br/>"))
		put(t("<form name=\"go\" action=\"book_view_change.aspx\" method=\"post\">"))
	}
	name := t("toclassid")
	if wml {
		name = cat(name, s.R)
	}
	put(t("<select name=\""), name, t("\" value=\""), s.ClassID, t("\">"))
	for i := 0; ; i++ {
		if classes() == nil {
			break
		}
		list := classes()
		if list == nil {
			null()
		}
		if i >= len(list.Rows) {
			break
		}
		row := func() *auth.WAPClassModel {
			live := classes()
			if live == nil {
				null()
			}
			if i >= len(live.Rows) {
				panic(wapBookChangeRenderFailure{&WAPBookChangeRenderError{"System.ArgumentOutOfRangeException"}})
			}
			return live.Rows[i]
		}
		put(t("<option value=\""), cn(row()), t("\">"), cn(row()), t("_"), ct(row()), t("</option>"))
	}
	put(t("</select><br/>"))
	if wml {
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_view_change.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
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
		field("toclassid", cat(t("$(toclassid"), s.R, t(")")))
	}
	field("sid", s.SID)
	if wml {
		put(t("</go>"), lang(t("\u786e \u5b9a|\u78ba \u5b9a|sure? really")), t("</anchor><br/><br/>"))
		footer(true)
		put(t("</p>"))
		write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<input type=\"submit\" name=\"bt\" value=\""), lang(t("\u786e \u5b9a|\u78ba \u5b9a|sure? really")), t("\"/></form></div>"))
		if p.WEB == nil {
			pending()
		}
		web := bookChangeRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookChangeRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if p.Convert == nil {
					pending()
				}
				converted := bookChangeRenderMust(p.Convert(web, s.WML))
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
		return bookChangeRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
