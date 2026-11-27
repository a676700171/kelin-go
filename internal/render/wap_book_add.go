package render

import (
	"reflect"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookAddRenderSteps struct {
	GetLang       func(legacy.Text) (legacy.Text, error)
	SiteMoneyName func(legacy.Text, legacy.Text) (legacy.Text, error)
	Top           func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Down, GetVS   func(*auth.WAPWMLContext) (legacy.Text, error)
	WEB           func(legacy.Text) (legacy.Text, error)
	Convert       func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	URLEncode     func(legacy.Text) (legacy.Text, error)
	SiteText      func(any, string) (legacy.Text, error)
	SiteNumber    func(any, string) (int64, error)
	UserNumber    func(any, string) (int64, error)
	Response      func() (func(legacy.Text) error, error)
	Write         func(legacy.Text) error
	Clear, End    func() error
}

type WAPBookAddRenderError struct{ Kind string }

func (e *WAPBookAddRenderError) Error() string   { return e.Kind }
func (e *WAPBookAddRenderError) CLRType() string { return e.Kind }

type wapBookAddRenderFailure struct{ err error }

func bookAddRenderMust[T any](value T, err error) T {
	if err != nil {
		panic(wapBookAddRenderFailure{err})
	}
	return value
}

func bookAddRenderConcat(parts ...legacy.Text) legacy.Text {
	value := legacy.Text{}
	for _, part := range parts {
		value = append(value, part...)
	}
	return value
}

// Book_View_add.aspx keeps its original independent UTF16 builder, complete
// form and link surface. Normal Write is raw; only custom WEB calls ToWML.
func RenderWAPBookAdd(s *auth.WAPBookAddState, p WAPBookAddRenderSteps) (ended bool, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapBookAddRenderFailure); ok {
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	null := func() { panic(wapBookAddRenderFailure{&WAPBookAddRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookAddRenderFailure{auth.ErrWAPBookAddPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookAddRenderConcat
	eq := func(value legacy.Text, want string) bool { return value != nil && slices.Equal(value, t(want)) }
	number := func(value int64) legacy.Text { return t(strconv.FormatInt(value, 10)) }
	emit := func(expr func() legacy.Text) {
		receiver := s.HTML
		value := expr()
		if receiver == nil {
			null()
		}
		*receiver = append(*receiver, value...)
	}
	put := func(parts ...legacy.Text) { emit(func() legacy.Text { return cat(parts...) }) }
	response := func() func(legacy.Text) error {
		if p.Response != nil {
			return bookAddRenderMust(p.Response())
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
		bookAddRenderMust(true, receiver(value))
	}
	lang := func(value legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookAddRenderMust(p.GetLang(value))
		}
		return bookAddRenderMust(auth.GetWAPLang(value, s.Lang))
	}
	model := func(value any) any {
		if value == nil || reflect.ValueOf(value).Kind() == reflect.Pointer && reflect.ValueOf(value).IsNil() {
			null()
		}
		return value
	}
	siteText := func(name string) legacy.Text {
		value := model(s.Site)
		if p.SiteText != nil {
			return bookAddRenderMust(p.SiteText(value, name))
		}
		return bookAddRenderMust(auth.WAPUserModelAccessors().UserText(value, name))
	}
	siteNumber := func(name string) int64 {
		value := model(s.Site)
		if p.SiteNumber != nil {
			return bookAddRenderMust(p.SiteNumber(value, name))
		}
		return bookAddRenderMust(auth.WAPUserModelAccessors().UserNumber(value, name))
	}
	userNumber := func(name string) int64 {
		value := model(s.User)
		if p.UserNumber != nil {
			return bookAddRenderMust(p.UserNumber(value, name))
		}
		return bookAddRenderMust(auth.WAPUserModelAccessors().UserNumber(value, name))
	}
	if eq(s.INFO, "OK") {
		if s.WML == nil {
			null()
		}
		s.WML.Timer = t("3")
		s.WML.URL = cat(t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), number(s.GetID))
	}
	write(func() legacy.Text {
		title := lang(t("\u53d1\u8868\u4e3b\u9898|\u767c\u8868\u4e3b\u984c|add subject"))
		if p.Top == nil {
			pending()
		}
		return bookAddRenderMust(p.Top(title, s.WML))
	})
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"))
	} else {
		put(t("<div class=\"title\">\u53d1\u8868\u4e3b\u9898</div>"))
	}
	put(s.ERROR)
	if !wml {
		put(t("<div class=\"tip\">"))
	}
	switch {
	case eq(s.INFO, "OK"):
		put(t("<b>\u53d1\u8868\u4e3b\u9898\u6210\u529f\uff01</b> "))
		if siteNumber("isCheck") == 1 {
			put(t("<b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> "))
		}
		emit(func() legacy.Text {
			name, language := siteText("sitemoneyname"), s.Lang
			if p.SiteMoneyName == nil {
				pending()
			}
			money := bookAddRenderMust(p.SiteMoneyName(name, language))
			return cat(t("\u83b7\u5f97"), money, t(":"), s.GetMoney, t("\uff0c\u83b7\u5f97\u7ecf\u9a8c:"), s.GetExpr, t("<br/> "))
		})
		put(t("<a href=\""), s.HTTPStart, t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), number(s.GetID), t("&amp;sid="), s.SID, t("\">\u81ea\u52a8\u8fd4\u56de\u4e3b\u9898</a><br/>"))
	case eq(s.INFO, "NULL"):
		put(t("<b>\u6807\u9898\u6700\u5c11"), s.TitleMax, t("\u5b57\uff0c\u5185\u5bb9\u6700\u5c11"), s.ContentMax, t("\u5b57\uff01</b><br/>"))
	case eq(s.INFO, "ERR_FORMAT"):
		put(t("<b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><br/>"))
	case eq(s.INFO, "REPEAT"):
		put(t("<b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><br/>"))
	case eq(s.INFO, "PWERROR"):
		put(t("<b>\u5bc6\u7801\u9519\u8bef\uff0c\u8bf7\u91cd\u65b0\u5f55\u5165\u6211\u7684\u5bc6\u7801\uff01</b><br/>"))
	case eq(s.INFO, "MAX"):
		put(t("<b>\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7\u53d1\u8d34\u9650\u5236\uff1a"), s.CheckBBSCount, t(" \u4e2a\u8d34\u5b50\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>"))
	case eq(s.INFO, "SENDMONEY"):
		emit(func() legacy.Text {
			first := cat(t("<b>\u4f60\u5f53\u524d\u7684\u53ea\u6709:"), number(userNumber("money")), t("\u4e2a\uff0c\u6240\u4ee5\u4f60\u60ac\u8d4f\u503c\u53ea\u80fd\u5c0f\u4e8e\u6216\u7b49\u4e8e"))
			return cat(first, number(userNumber("money")), t("\u4e2a</b><br/>"))
		})
	case eq(s.INFO, "LOCK"):
		put(t("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u8d34\u89c4\u5219\uff01</b><br/>"))
	}
	if !wml {
		put(t("</div><div class=\"content\">"))
	}
	if !eq(s.INFO, "OK") {
		if !wml {
			put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/book_view_add.aspx\" method=\"post\">"))
		}
		put(t("<select name=\"face\"><option value=\"\">\u8868\u60c5</option>"))
		for i := 0; s.Faces != nil && i < len(s.Faces); i++ {
			emit(func() legacy.Text {
				if s.FaceImages == nil {
					null()
				}
				if i >= len(s.FaceImages) {
					panic(wapBookAddRenderFailure{&WAPBookAddRenderError{"System.IndexOutOfRangeException"}})
				}
				return cat(t("<option value=\""), s.FaceImages[i], t("\">"), s.Faces[i], t("</option>"))
			})
		}
		put(t("</select><select name=\"stype\"><option value=\"\">\u7c7b\u522b</option>"))
		for i := 0; s.Types != nil && i < len(s.Types); i++ {
			put(t("<option value=\""), s.Types[i], t("\">"), s.Types[i], t("</option>"))
		}
		put(t("</select><br/>"))
		emit(func() legacy.Text { return cat(lang(t("\u6807\u9898|\u6a19\u984c|Title")), t("*:<br/>")) })
		suffix := t("")
		if wml {
			suffix = s.R
		}
		put(t("<input type=\"text\" name=\"book_title"), suffix, t("\" value=\""), s.BookTitle, t("\"/><br/>"))
		emit(func() legacy.Text {
			if eq(s.Action, "friends") {
				label := lang(t("\u5185\u5bb9|\u5167\u5bb9|Content"))
				return cat(label, t("*:<a href=\""), s.HTTPStart, t("bbs/ModifyUserFriends.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u5b8c\u5584\u4ea4\u53cb\u8d44\u6599</a><br/>"))
			}
			return cat(lang(t("\u5185\u5bb9|\u5167\u5bb9|Content")), t("*:<br/>"))
		})
		if wml {
			put(t("<input type=\"text\"  name=\"book_content"), s.R, t("\" value=\""), s.BookContent, t("\" /><br/>"))
		} else {
			put(t("<textarea name=\"book_content\" rows=\"5\" style=\"width:100%\">"), s.BookContent, t("</textarea><br/>"))
		}
		if s.IsAdmin {
			put(t("\u6bcf\u65e5\u7b7e\u5230\u9001\u5e01\uff1a<input type=\"text\" format=\"*N\" name=\"reshow\" value=\""), s.ReShow, t("\" size=\"4\"/><br/>"))
		}
		put(t("\u60ac\u8d4f\u5e01:<input type=\"text\" format=\"*N\" name=\"sendmoney\" value=\""), s.SendMoney, t("\" size=\"4\" /><br/>"))
		put(t("<select name=\"viewtype\" value=\""), s.ViewType, t("\">"))
		put(t("<option value=\"0\">0_\u7279\u6b8a\u8d34\u2193</option><option value=\"1\">1_\u767b\u5f55\u53ef\u89c1</option><option value=\"2\">2_\u624b\u673a\u53ef\u89c1</option><option value=\"3\">3_\u56de\u590d\u53ef\u89c1</option><option value=\"4\">4_\u91d1\u94b1\u53ef\u89c1\u9700\u8981</option><option value=\"5\">5_\u7ecf\u9a8c\u53ef\u89c1\u9700\u8981</option>"))
		emit(func() legacy.Text {
			return cat(t("<option value=\"6\">6_\u4ed8\u8d39"), siteText("sitemoneyname"), t("\u53ef\u89c1\u9700\u8981</option>"))
		})
		put(t("<option value=\"7\">7_\u4ed8\u8d39RMB\u53ef\u89c1\u9700\u8981</option></select><br/>"))
		put(t("\u9700\u8981:<input type=\"text\" format=\"*N\" name=\"viewmoney\" value=\""), s.ViewMoney, t("\" size=\"4\" /><br/>"))
		if eq(s.NeedPasswordFlag, "1") {
			put(t("\u6211\u7684\u5bc6\u7801*:<input type=\"text\" name=\"needpw\" value=\""), s.NeedPassword, t("\" size=\"10\" /><br/>"))
		}
		if wml {
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_view_add.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		}
		field := func(name string, value legacy.Text) {
			start := "<input type=\"hidden\" name=\""
			if wml {
				start = "<postfield name=\""
			}
			put(t(start+name+"\" value=\""), value, t("\"/>"))
		}
		field("action", t("gomod"))
		field("classid", s.ClassID)
		field("siteid", s.SiteID)
		field("page", s.Page)
		if wml {
			field("book_title", cat(t("$(book_title"), s.R, t(")")))
			field("book_content", cat(t("$(book_content"), s.R, t(")")))
			field("face", t("$(face)"))
			field("stype", t("$(stype)"))
			field("viewtype", t("$(viewtype)"))
			field("viewmoney", t("$(viewmoney)"))
			if s.IsAdmin {
				field("reshow", t("$(reshow)"))
			}
			if eq(s.NeedPasswordFlag, "1") {
				field("needpw", t("$(needpw)"))
			}
			field("sendmoney", t("$(sendmoney)"))
		}
		field("sid", s.SID)
		if wml {
			emit(func() legacy.Text {
				return cat(t("</go>"), lang(t("\u53d1 \u8868|\u53d1 \u8868|submit new subject")), t("</anchor><br/><br/>"))
			})
		} else {
			emit(func() legacy.Text {
				return cat(t("<input type=\"submit\" name=\"g\" value=\""), lang(t("\u53d1\u8868\u65b0\u8d34\u5b50|\u53d1\u8868\u65b0\u8d34\u5b50|submit new subject")), t("\"/>"))
			})
			put(t("</form><br/>"))
		}
	}
	if wml || !eq(s.INFO, "OK") {
		put(t("\u8bf4\u660e:\u4e0b\u62c9\u64cd\u4f5c\u7684\u7279\u6b8a\u8d34\u63a7\u5236\u5f00\u59cb[go]\uff0c\u81ea\u5b9a\u4e49\u5206\u9875[next]\u3002\u4e5f\u53ef\u4ee5\u5b8c\u5168\u7528UBB\u7279\u6b8a\u8d34\u6765\u5b9e\u73b0\uff0c\u8bf7\u67e5\u770bUBB\u65b9\u6cd5\u3002<br/>"))
	}
	if !wml {
		put(t("</div><div class=\"content\">"))
	}
	put(t("<a href=\""), s.HTTPStart, t("bbs/book_view_sendmoney.aspx?action=class&amp;classid="), s.ClassID, t("&amp;siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u53d1\u8868\u6d3e\u5e01\u8d34</a><br/>"))
	put(t("<a href=\""), s.HTTPStart, t("bbs/book_view_add.aspx?action=friends&amp;classid="), s.ClassID, t("&amp;siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u53d1\u8868\u4ea4\u53cb\u8d34</a><br/>"))
	for _, link := range []struct{ path, label string }{{"book_view_addvote.aspx", "\u53d1\u8868\u6295\u7968\u8d34|\u53d1\u8868\u6295\u7968\u8d34|add vote"}, {"book_view_addfile.aspx", "\u53d1\u8868\u6587\u4ef6\u8d34|\u53d1\u8868\u6587\u4ef6\u8d34|upload file"}} {
		emit(func() legacy.Text {
			prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/"+link.path+"?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page, t("&amp;sid="), s.SID, t("\">"))
			return cat(prefix, lang(t(link.label)), t("</a><br/>"))
		})
	}
	emit(func() legacy.Text {
		prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/book_view_ubb.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page, t("&amp;sid="), s.SID, t("&amp;backurl="))
		back := cat(t("bbs/book_view_add.aspx?siteid="), s.SiteID, t("&classid="), s.ClassID)
		var encoded legacy.Text
		if p.URLEncode != nil {
			encoded = bookAddRenderMust(p.URLEncode(back))
		} else {
			encoded = t(legacy.URLEncode(back))
		}
		prefix = cat(prefix, encoded, t("\">"))
		ending := "</a>"
		if wml {
			ending = "</a><br/><br/>"
		}
		return cat(prefix, lang(t("\u67e5\u770bUBB\u65b9\u6cd5|\u67e5\u770bUBB\u65b9\u6cd5|view UBB fuction")), t(ending))
	})
	if !wml {
		put(t("</div>"))
		if p.WEB == nil {
			pending()
		}
		web := bookAddRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			if response() == nil {
				null()
			}
			if p.Clear == nil {
				pending()
			}
			bookAddRenderMust(true, p.Clear())
			write(func() legacy.Text {
				if web == nil || s.HTML == nil {
					null()
				}
				body := slices.Clone(*s.HTML)
				replaced, old := legacy.Text{}, t("[view]")
				for i := 0; i < len(web); {
					if i+len(old) <= len(web) && slices.Equal(web[i:i+len(old)], old) {
						replaced = append(replaced, body...)
						i += len(old)
					} else {
						replaced = append(replaced, web[i])
						i++
					}
				}
				if p.Convert == nil {
					pending()
				}
				return bookAddRenderMust(p.Convert(replaced, s.WML))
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
	}
	emit(func() legacy.Text {
		prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page, t("&amp;sid="), s.SID, t("\">"))
		return cat(prefix, lang(t("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")), t("</a> "))
	})
	emit(func() legacy.Text {
		prefix := cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">"))
		return cat(prefix, lang(t("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9875|Back to index")), t("</a> "))
	})
	emit(func() legacy.Text {
		if p.GetVS == nil {
			pending()
		}
		return bookAddRenderMust(p.GetVS(s.WML))
	})
	if wml {
		put(t("</p>"))
	} else {
		put(t("</div>"))
	}
	write(func() legacy.Text {
		if s.HTML == nil {
			null()
		}
		return slices.Clone(*s.HTML)
	})
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return bookAddRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n\r\n\r\n") })
	return false, nil
}
