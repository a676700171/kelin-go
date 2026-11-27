package render

import (
	"reflect"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookReplyRenderSteps struct {
	GetLang       func(legacy.Text) (legacy.Text, error)
	SiteMoneyName func(legacy.Text, legacy.Text) (legacy.Text, error)
	Top           func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Down, GetVS   func(*auth.WAPWMLContext) (legacy.Text, error)
	WEB           func(legacy.Text) (legacy.Text, error)
	Convert       func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	IndexOf       func(legacy.Text, legacy.Text) (int, error)
	CheckManager  func(legacy.Text, legacy.Text) (bool, error)
	FormatDate    func(legacy.CLRDateTimeValue) (legacy.Text, error)
	ArrayPart     func(legacy.Text, uint16, int) (legacy.Text, error)
	ClassText     func(*auth.WAPClassModel, string) (legacy.Text, error)
	SiteText      func(any, string) (legacy.Text, error)
	SiteNumber    func(any, string) (int64, error)
	Response      func() (func(legacy.Text) error, error)
	Write         func(legacy.Text) error
	Clear, End    func() error
}

type WAPBookReplyRenderError struct{ Kind string }

func (e *WAPBookReplyRenderError) Error() string   { return e.Kind }
func (e *WAPBookReplyRenderError) CLRType() string { return e.Kind }

type wapBookReplyRenderFailure struct{ err error }

func bookReplyRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookReplyRenderFailure{err})
	}
	return v
}

func bookReplyRenderConcat(parts ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

func bookReplyRenderEqual(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

// This is Book_Re.aspx's independent builder and response sequence. It never
// borrows Book_View's quick reply, numbering, business catch or page frame.
func RenderWAPBookReply(s *auth.WAPBookReplyState, p WAPBookReplyRenderSteps) (ended bool, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookReplyRenderFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	null := func() { panic(wapBookReplyRenderFailure{&WAPBookReplyRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapBookReplyRenderFailure{auth.ErrWAPBookReplyPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	n := func(v int64) legacy.Text { return t(strconv.FormatInt(v, 10)) }
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	// Append captures its CLR receiver before evaluating any helper argument.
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
			return bookReplyRenderMust(p.Response())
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
		bookReplyRenderMust(true, receiver(value))
	}
	lang := func(value legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return bookReplyRenderMust(p.GetLang(value))
		}
		return bookReplyRenderMust(auth.GetWAPLang(value, s.Lang))
	}
	ct := func(name string) legacy.Text {
		if s.Class == nil {
			null()
		}
		if p.ClassText != nil {
			return bookReplyRenderMust(p.ClassText(s.Class, name))
		}
		switch name {
		case "smallimg":
			return s.Class.SmallImg
		case "position":
			return s.Class.Position
		case "adminusername":
			return s.Class.Admin
		}
		pending()
		return nil
	}
	st := func(name string) legacy.Text {
		model := s.Site
		if model == nil || reflect.ValueOf(model).Kind() == reflect.Pointer && reflect.ValueOf(model).IsNil() {
			null()
		}
		if p.SiteText != nil {
			return bookReplyRenderMust(p.SiteText(model, name))
		}
		return bookReplyRenderMust(auth.WAPUserModelAccessors().UserText(model, name))
	}
	sn := func(name string) int64 {
		model := s.Site
		if model == nil || reflect.ValueOf(model).Kind() == reflect.Pointer && reflect.ValueOf(model).IsNil() {
			null()
		}
		if p.SiteNumber != nil {
			return bookReplyRenderMust(p.SiteNumber(model, name))
		}
		return bookReplyRenderMust(auth.WAPUserModelAccessors().UserNumber(model, name))
	}
	book := func() *auth.WAPBBSModel {
		if s.Book == nil {
			null()
		}
		return s.Book
	}
	list := func() *auth.WAPBBSReplyList {
		if s.ReplyList == nil {
			return nil
		}
		v, ok := s.ReplyList.(*auth.WAPBBSReplyList)
		if !ok {
			pending()
		}
		return v
	}
	row := func(i int32) *auth.WAPBBSReplyModel {
		v := list()
		if v == nil {
			null()
		}
		if i < 0 || int64(i) >= int64(len(v.Rows)) {
			panic(wapBookReplyRenderFailure{&WAPBookReplyRenderError{"System.ArgumentOutOfRangeException"}})
		}
		if v.Rows[i] == nil {
			null()
		}
		return v.Rows[i]
	}
	convert := func(value legacy.Text) legacy.Text {
		if p.Convert == nil {
			pending()
		}
		return bookReplyRenderMust(p.Convert(value, s.WML))
	}
	if eq(s.INFO, "OK") {
		value := ct("smallimg")
		var flag legacy.Text
		if p.ArrayPart != nil {
			flag = bookReplyRenderMust(p.ArrayPart(value, '|', 1))
		} else {
			flag = auth.BasePageArrayPart(value, '|', 1)
		}
		path := "bbs/book_re.aspx?siteid="
		if eq(flag, "1") {
			path = "bbs/book_view.aspx?siteid="
		}
		if s.WML == nil {
			null()
		}
		s.WML.Timer = t("3")
		s.WML.URL = cat(t(path), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage)
	}
	write(func() legacy.Text {
		title := lang(t("\u67e5\u770b\u56de\u590d|\u67e5\u770b\u56de\u8907|View Reply"))
		if p.Top == nil {
			pending()
		}
		return bookReplyRenderMust(p.Top(title, s.WML))
	})
	wml := eq(s.Ver, "1")
	var web legacy.Text
	if wml {
		emit(func() legacy.Text { return cat(t("<p align=\""), ct("position"), t("\">")) })
	} else {
		if p.WEB == nil {
			pending()
		}
		web = bookReplyRenderMust(p.WEB(s.ClassID))
		emit(func() legacy.Text {
			return cat(t("<div class=\"title\">"), lang(t("\u67e5\u770b\u56de\u590d|\u67e5\u770b\u56de\u8907|View Reply")), t("</div>"))
		})
	}
	put(s.ERROR)
	if eq(s.INFO, "OK") {
		if !wml {
			put(t("<div class=\"tip\">"))
		}
		put(t("<b>\u56de\u590d\u6210\u529f\uff01</b> "))
		if sn("isCheck") == 1 {
			put(t("<b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> "))
		}
		emit(func() legacy.Text {
			name, language := st("sitemoneyname"), s.Lang
			if p.SiteMoneyName == nil {
				pending()
			}
			money := bookReplyRenderMust(p.SiteMoneyName(name, language))
			return cat(t("\u83b7\u5f97"), money, t(":"), n(s.AllMoney), t("\uff0c\u83b7\u5f97\u7ecf\u9a8c:"), s.GetExpr, t("<br/> "))
		})
		emit(func() legacy.Text {
			prefix := cat(t("\u8df3\u8f6c\u4e2d...<a href=\""), s.HTTPStart)
			if s.WML == nil {
				null()
			}
			return cat(prefix, s.WML.URL, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de</a><br/>"))
		})
		if !wml {
			put(t("</div>"))
		}
	} else {
		var status legacy.Text
		switch {
		case eq(s.INFO, "NULL"):
			status = cat(t("<b>\u56de\u590d\u5185\u5bb9\u6700\u5c11"), s.ContentMax, t("\u5b57\uff01</b><br/>"))
		case eq(s.INFO, "ERR_FORMAT"):
			status = t("<b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><br/>")
		case eq(s.INFO, "REPEAT"):
			status = t("<b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><br/>")
		case eq(s.INFO, "WAITING"):
			status = cat(t("<b>\u8bf7\u518d\u8fc7"), s.CheckIPTime, t("\u79d2\u540e\u64cd\u4f5c\uff01</b><br/>"))
		case eq(s.INFO, "MAX"):
			ending := " \u4e2a\u56de\u8d34\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>"
			if wml {
				ending = " \u4e2a\u56de\u8d34\u5b50\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>"
			}
			status = cat(t("<b>\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7\u56de\u8d34\u9650\u5236\uff1a"), s.CheckBBSReCount, t(ending))
		case eq(s.INFO, "LOCK"):
			status = t("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u8d34\u89c4\u5219\uff01</b><br/>")
		}
		if status != nil {
			if !wml {
				put(t("<div class=\"tip\">"))
			}
			put(status)
			if !wml {
				put(t("</div>"))
			}
		}
	}
	if eq(s.INFO, "") {
		if !wml {
			put(t("<div class=\"subtitle\">"))
		}
		refresh := func(order legacy.Text, label string) {
			put(t("<a href=\""), s.HTTPStart, t("bbs/book_re.aspx?action=class&amp;id="), s.ID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), n(int64(s.CurrentPage)), t("&amp;lpage="), s.LPage, t("&amp;ot="), order, t("&amp;go="), s.R, t("&amp;sid="), s.SID, t("\">"+label+"</a> "))
		}
		refresh(s.OT, "\u5237\u65b0")
		if eq(s.OT, "1") {
			refresh(t("0"), "\u6309\u6700\u65b0\u56de\u590d")
		} else {
			refresh(t("1"), "\u6309\u6700\u65e9\u56de\u590d")
		}
		put(t("<br/>"))
		bookReplyRenderLinks(s, put)
		put(t("<br/>"))
		if book().IsLock == 0 {
			if !eq(s.Reply, "") {
				put(t("<b>\u56de\u590d"), s.Reply, t("\u697c:</b><br/>"))
			}
			if !wml {
				put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/book_re.aspx\" method=\"get\">"))
			}
			put(t("<select name=\"face\"><option value=\"\">\u8868\u60c5</option>"))
			for i := int32(0); s.FaceImages != nil && int64(i) < int64(len(s.FaceImages)); i++ {
				emit(func() legacy.Text {
					image := s.FaceImages[i]
					if s.Faces == nil {
						null()
					}
					if int64(i) >= int64(len(s.Faces)) {
						panic(wapBookReplyRenderFailure{&WAPBookReplyRenderError{"System.IndexOutOfRangeException"}})
					}
					return cat(t("<option value=\""), image, t("\">"), s.Faces[i], t("</option>"))
				})
			}
			put(t("</select>"))
			if wml {
				put(t("<select name=\"sendmsg"), s.R, t("\" value=\"\"><option value=\"0\">\u901a\u77e5\u697c\u4e3b\uff1f</option>"))
			} else {
				put(t("<select name=\"sendmsg\"><option value=\"\">\u901a\u77e5\u697c\u4e3b\uff1f</option>"))
			}
			put(t("<option value=\"0\">\u5426</option><option value=\"1\">\u662f</option></select><br/>"))
			if wml {
				put(t("<input type=\"text\" name=\"con"), s.R, t("tent\" value=\""), s.ReplyShowInfo, t("\" maxlength=\"500\"/><br/>"))
				put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/book_re.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			} else {
				put(t("<textarea name=\"content\" rows=\"2\" style=\"width:100%\">"), s.ReplyShowInfo, t("</textarea><br/>"))
			}
			field := func(name string, value legacy.Text) {
				if wml {
					put(t("<postfield name=\""+name+"\" value=\""), value, t("\"/>"))
				} else {
					put(t("<input type=\"hidden\" name=\""+name+"\" value=\""), value, t("\"/>"))
				}
			}
			field("action", t("add"))
			field("id", s.ID)
			field("siteid", s.SiteID)
			field("lpage", s.LPage)
			if wml {
				field("content", cat(t("$(con"), s.R, t("tent)")))
				field("sendmsg", cat(t("$(sendmsg"), s.R, t(")")))
				field("face", t("$(face)"))
			}
			field("classid", s.ClassID)
			field("reply", s.Reply)
			field("sid", s.SID)
			button := "<input type=\"submit\" name=\"g\" value=\"\u53d1\u8868\u56de\u590d\"/> "
			if wml {
				button = "</go>\u53d1\u8868\u56de\u590d</anchor> "
			}
			emit(func() legacy.Text {
				prefix := cat(t(button+"<a href=\""), s.HTTPStart, t("bbs/book_re_addfile.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage, t("&amp;sid="), s.SID, t("\">"))
				return cat(prefix, lang(t("\u6587\u4ef6\u56de\u8d34|\u6587\u4ef6\u56de\u8d34|upload file")), t("</a>"))
			})
			if wml {
				put(t("<br/>"))
			} else {
				put(t("</form>"))
			}
		}
		if !wml {
			put(t("</div>"))
		}
		s.K = s.K + (s.CurrentPage-1)*s.PageSize - 1
		for i := int32(0); list() != nil && int64(i) < int64(len(list().Rows)); i++ {
			if !wml {
				put(t("<div class=\"line" + strconv.Itoa(int(i%2)+1) + "\">"))
			}
			if eq(s.OT, "1") {
				s.Index = int64(s.K + 1)
			} else {
				s.Index = s.Total - int64(s.K)
			}
			if row(i).BookTop == 1 && s.CurrentPage == 1 {
				put(t("[\u9876\u697c]"))
			} else {
				switch s.Index {
				case 1:
					put(t("[\u6c99\u53d1]"))
				case 2:
					put(t("[\u6905\u5b50]"))
				case 3:
					put(t("[\u677f\u51f3]"))
				default:
					put(t("["), n(s.Index), t("\u697c]"))
				}
			}
			if bookReplyRenderEqual(s.UserID, book().BookPub) && book().SendMoney > 0 && row(i).MyGetMoney == 0 {
				put(t("[<a href=\""), s.HTTPStart, t("bbs/SendMoney.aspx?action=sendmoney&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;reid="), n(row(i).ID), t("&amp;siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u8d4f\u5206</a>]"))
			}
			if row(i).MyGetMoney > 0 {
				put(t("[<b>\u5f97\u91d1:"), n(row(i).MyGetMoney), t("</b>]"))
			}
			if p.CheckManager == nil {
				pending()
			}
			manager := bookReplyRenderMust(p.CheckManager(t("|00|01|03|04|"), ct("adminusername")))
			manageLink := func(path, extra, label string) {
				put(t("[<a href=\""), s.HTTPStart, t(path+"?action=go"+extra+"&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;page="), n(int64(s.CurrentPage)), t("&amp;reid="), n(row(i).ID), t("&amp;id="), s.ID, t("&amp;ot="), s.OT, t("&amp;sid="), s.SID, t("\">"+label+"</a>]"))
			}
			if manager {
				manageLink("bbs/Book_re_del.aspx", "", "\u5220")
				manageLink("bbs/Book_re_mod.aspx", "", "\u5ba1")
				if row(i).BookTop == 1 {
					manageLink("bbs/Book_re_top.aspx", "&amp;tops=0", "\u6d88\u9876")
				} else {
					manageLink("bbs/Book_re_top.aspx", "&amp;tops=1", "\u9876")
				}
			} else if slices.Equal(s.UserID, n(row(i).UserID)) {
				manageLink("bbs/Book_re_del.aspx", "", "\u5220")
			}
			put(t("[<a href=\""), s.HTTPStart, t("bbs/Book_re.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;page="), n(int64(s.CurrentPage)), t("&amp;reply="), n(s.Index), t("&amp;id="), s.ID, t("&amp;ot="), s.OT, t("&amp;sid="), s.SID, t("\">\u56de</a>]"))
			if row(i).Reply != 0 {
				put(t("\u56de\u590d"), n(row(i).Reply), t("\u697c:"))
			}
			put(row(i).Content)
			if row(i).IsDown > 0 {
				put(t("{<a href=\""), s.HTTPStart, t("bbs/book_re_addfileshow.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;reid="), n(row(i).ID), t("&amp;lpage="), s.LPage, t("&amp;sid="), s.SID, t("\">\u67e5\u770b"), n(row(i).IsDown), t("\u4e2a\u9644\u4ef6</a>}"))
			}
			emit(func() legacy.Text {
				prefix := cat(t("<br/><a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), n(row(i).UserID), t("&amp;backurl=&amp;sid="), s.SID, t("\">"), row(i).Nickname, t("("), n(row(i).UserID), t(")</a> "))
				var date legacy.Text
				if p.FormatDate != nil {
					date = bookReplyRenderMust(p.FormatDate(row(i).ReDate))
				} else {
					date = bookReplyRenderMust(legacy.FormatCLRReplyDateZhCN(t("{0:MM-dd HH:mm}"), row(i).ReDate))
				}
				end := "</div>"
				if wml {
					end = "<br/>"
				}
				return cat(prefix, date, t(end))
			})
			s.K++
		}
		if list() == nil {
			if wml {
				put(t("\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01<br/>"))
			} else {
				put(t("<div class=\"tip\">\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01</div>"))
			}
		}
		put(s.LinkURL)
	}
	if !wml && !eq(web, "") {
		if s.HTML == nil {
			null()
		}
		body := slices.Clone(*s.HTML)
		if p.IndexOf == nil {
			pending()
		}
		index := bookReplyRenderMust(p.IndexOf(body, t("<div class=\"title\">")))
		if index < 0 || index > len(body) {
			return false, &WAPBookReplyRenderError{"System.ArgumentOutOfRangeException"}
		}
		body = body[index:]
		if response() == nil {
			null()
		}
		if p.Clear == nil {
			pending()
		}
		bookReplyRenderMust(true, p.Clear())
		write(func() legacy.Text {
			if web == nil {
				null()
			}
			replaced := legacy.Text{}
			old := t("[view]")
			for i := 0; i < len(web); {
				if i+len(old) <= len(web) && slices.Equal(web[i:i+len(old)], old) {
					replaced = append(replaced, body...)
					i += len(old)
				} else {
					replaced = append(replaced, web[i])
					i++
				}
			}
			return convert(replaced)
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
	if !wml {
		put(t("<div class=\"mylink\">"))
	}
	bookReplyRenderLinks(s, put)
	emit(func() legacy.Text {
		if p.GetVS == nil {
			pending()
		}
		return bookReplyRenderMust(p.GetVS(s.WML))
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
		return convert(slices.Clone(*s.HTML))
	})
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return bookReplyRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t("\r\n") })
	return false, nil
}

func bookReplyRenderLinks(s *auth.WAPBookReplyState, put func(...legacy.Text)) {
	t := legacy.TextFromString
	put(t("<a href=\""), s.HTTPStart, t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e3b\u9898</a> "))
	put(t("<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u5217\u8868</a> "))
}
