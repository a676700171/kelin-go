package render

import (
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookViewReplyRenderSteps struct {
	GetLang    func(legacy.Text) (legacy.Text, error)
	FormatDate func(legacy.CLRDateTimeValue) (legacy.Text, error)
}

type WAPBookViewReplyRenderError struct{ Kind string }

func (e *WAPBookViewReplyRenderError) Error() string   { return e.Kind }
func (e *WAPBookViewReplyRenderError) CLRType() string { return e.Kind }

type wapReplyRenderFailure struct{ err error }

// Append the original WML/HTML quick-reply and five-row fragment to the same
// page builder. This is not a complete ASPX response or a Page_Load catch.
func AppendWAPBookViewReplies(s *auth.WAPBookViewState, wml bool, p WAPBookViewReplyRenderSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapReplyRenderFailure); ok {
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	fail := func(kind string) { panic(wapReplyRenderFailure{&WAPBookViewReplyRenderError{Kind: kind}}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		fail("System.NullReferenceException")
	}
	text := legacy.TextFromString
	writeTo := func(receiver *legacy.Text, parts ...legacy.Text) {
		if receiver == nil {
			fail("System.NullReferenceException")
		}
		for _, part := range parts {
			*receiver = append(*receiver, part...)
		}
	}
	write := func(parts ...legacy.Text) { writeTo(s.HTML, parts...) }
	number := func(value int64) legacy.Text { return text(strconv.FormatInt(value, 10)) }
	int32Field := func(value int64) int64 {
		if value < -2147483648 || value > 2147483647 {
			panic(wapReplyRenderFailure{auth.ErrWAPBookViewPending})
		}
		return value
	}
	book := func() *auth.WAPBBSModel {
		if s.Book == nil {
			fail("System.NullReferenceException")
		}
		return s.Book
	}
	list := func() *auth.WAPBBSReplyList {
		if s.ReplyList == nil {
			return nil
		}
		value, ok := s.ReplyList.(*auth.WAPBBSReplyList)
		if !ok {
			panic(wapReplyRenderFailure{auth.ErrWAPBookViewPending})
		}
		return value
	}
	row := func(index int32) *auth.WAPBBSReplyModel {
		value := list()
		if value == nil {
			fail("System.NullReferenceException")
		}
		if index < 0 || int64(index) >= int64(len(value.Rows)) {
			fail("System.ArgumentOutOfRangeException")
		}
		if value.Rows[index] == nil {
			fail("System.NullReferenceException")
		}
		return value.Rows[index]
	}
	floor := func() int64 { return int64(uint64(book().BookRe) - uint64(int32Field(s.K))) }
	var previous legacy.Text
	if s.PreNextTitle != nil {
		previous = *s.PreNextTitle
	}
	write(previous)
	if wml {
		if s.PreNextTitle == nil {
			fail("System.NullReferenceException")
		}
		if len(*s.PreNextTitle) != 0 {
			write(text("------------<br/>"))
		}
	} else {
		write(text("<div class=\"content\">"))
	}
	if book().IsLock == 0 {
		if !wml {
			write(text("<form name=\"f\" action=\""), s.HTTPStart, text("bbs/book_re.aspx\" method=\"post\">"))
		}
		write(text("<select name=\"face\"><option value=\"\">\u8868\u60c5</option>"))
		for i := int32(0); s.FaceImages != nil && int64(i) < int64(len(s.FaceImages)); i++ {
			image := s.FaceImages[i]
			if s.Faces == nil {
				fail("System.NullReferenceException")
			}
			if int64(i) >= int64(len(s.Faces)) {
				fail("System.IndexOutOfRangeException")
			}
			write(text("<option value=\""), image, text("\">"), s.Faces[i], text("</option>"))
		}
		write(text("</select>"))
		if wml {
			write(text("<select name=\"sendmsg"), s.R, text("\" value=\"\">"))
		} else {
			write(text("<select name=\"sendmsg\">"))
		}
		write(text("<option value=\"0\">\u901a\u77e5\u697c\u4e3b\uff1f</option><option value=\"0\">\u5426</option><option value=\"1\">\u662f</option></select><br/>"))
		if wml {
			write(text("<input type=\"text\" name=\"con"), s.R, text("tent\" value=\""), s.ReplyShowInfo, text("\" maxlength=\"200\"/><br/>"))
			write(text("<anchor><go href=\""), s.HTTPStart, text("bbs/book_re.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			write(text("<postfield name=\"action\" value=\"add\"/>"))
			write(text("<postfield name=\"id\" value=\""), s.ID, text("\"/>"))
			write(text("<postfield name=\"siteid\" value=\""), s.SiteID, text("\"/>"))
			write(text("<postfield name=\"lpage\" value=\""), s.LPage, text("\"/>"))
			write(text("<postfield name=\"content\" value=\"$(con"), s.R, text("tent)\"/>"))
			write(text("<postfield name=\"sendmsg\" value=\"$(sendmsg"), s.R, text(")\"/>"))
			write(text("<postfield name=\"face\" value=\"$(face)\"/>"))
			write(text("<postfield name=\"classid\" value=\""), s.ClassID, text("\"/>"))
			write(text("<postfield name=\"sid\" value=\""), s.SID, text("\"/>"))
		} else {
			write(text("<textarea name=\"content\" rows=\"2\" style=\"width:100%\">"), s.ReplyShowInfo, text("</textarea><br/>"))
			write(text("<input type=\"hidden\" name=\"action\" value=\"add\"/>"))
			for _, field := range []struct {
				name  string
				value legacy.Text
			}{{"id", s.ID}, {"siteid", s.SiteID}, {"lpage", s.LPage}, {"classid", s.ClassID}, {"sid", s.SID}} {
				write(text("<input type=\"hidden\"  name=\""+field.name+"\" value=\""), field.value, text("\"/>"))
			}
		}
		button := "<input type=\"submit\" name=\"g\" value=\"\u5feb\u901f\u56de\u590d\"/> "
		if wml {
			button = "</go>\u5feb\u901f\u56de\u590d</anchor> "
		}
		// The original Append receiver and left concatenation are evaluated
		// before GetLang, which may change the live page's builder/fields.
		labelReceiver := s.HTML
		labelPrefix := legacy.Text{}
		for _, part := range []legacy.Text{text(button + "<a href=\""), s.HTTPStart, text("bbs/book_re_addfile.aspx?action=class&amp;siteid="), s.SiteID, text("&amp;classid="), s.ClassID, text("&amp;id="), s.ID, text("&amp;lpage="), s.LPage, text("&amp;sid="), s.SID, text("\">")} {
			labelPrefix = append(labelPrefix, part...)
		}
		var label legacy.Text
		var labelErr error
		if p.GetLang != nil {
			label, labelErr = p.GetLang(text("\u6587\u4ef6\u56de\u8d34|\u6587\u4ef6\u56de\u8d34|upload file"))
		} else {
			label, labelErr = auth.GetWAPLang(text("\u6587\u4ef6\u56de\u8d34|\u6587\u4ef6\u56de\u8d34|upload file"), s.Lang)
		}
		if labelErr != nil {
			panic(wapReplyRenderFailure{labelErr})
		}
		writeTo(labelReceiver, labelPrefix, label, text("</a><br/>"))
		if wml {
			write(text("------------<br/>"))
		} else {
			write(text("</form>"))
		}
	}
	for i := int32(0); list() != nil && int64(i) < int64(len(list().Rows)) && i < 5; i++ {
		if row(i).BookTop == 1 {
			write(text("[\u9876\u697c]"))
		} else if floor() == 1 {
			write(text("[\u6c99\u53d1]"))
		} else if floor() == 2 {
			write(text("[\u6905\u5b50]"))
		} else if floor() == 3 {
			write(text("[\u677f\u51f3]"))
		} else {
			write(text("["), number(floor()), text("\u697c]"))
		}
		if row(i).MyGetMoney > 0 {
			write(text("[<b>\u5f97\u91d1:"), number(row(i).MyGetMoney), text("</b>]"))
		}
		write(text("[<a href=\""), s.HTTPStart, text("bbs/Book_re.aspx?siteid="), s.SiteID, text("&amp;classid="), s.ClassID, text("&amp;lpage="), s.LPage, text("&amp;vpage="), number(int32Field(s.CurrentPage)), text("&amp;reply="), number(floor()), text("&amp;id="), s.ID, text("&amp;sid="), s.SID, text("\">\u56de</a>]"))
		write(text("<a href=\""), s.HTTPStart, text("bbs/userinfo.aspx?siteid="), s.SiteID, text("&amp;touserid="), number(row(i).UserID), text("&amp;backurl=&amp;sid="), s.SID, text("\">"), row(i).Nickname, text("("), number(row(i).UserID), text(")</a>"))
		if row(i).Reply != 0 {
			write(text("\u56de\u590d"), number(row(i).Reply), text("\u697c"))
		}
		write(text(":"))
		write(row(i).Content)
		if row(i).IsDown > 0 {
			write(text("{<a href=\""), s.HTTPStart, text("bbs/book_re_addfileshow.aspx?siteid="), s.SiteID, text("&amp;classid="), s.ClassID, text("&amp;id="), s.ID, text("&amp;reid="), number(row(i).ID), text("&amp;lpage="), s.LPage, text("&amp;sid="), s.SID, text("\">\u67e5\u770b"), number(row(i).IsDown), text("\u4e2a\u9644\u4ef6</a>}"))
		}
		dateReceiver := s.HTML
		var date legacy.Text
		var dateErr error
		if p.FormatDate != nil {
			date, dateErr = p.FormatDate(row(i).ReDate)
		} else {
			date, dateErr = legacy.FormatCLRReplyDateZhCN(text("{0:MM-dd HH:mm}"), row(i).ReDate)
		}
		if dateErr != nil {
			panic(wapReplyRenderFailure{dateErr})
		}
		writeTo(dateReceiver, text("("), date, text(")<br/>"))
		// The original page field is Int32, even though shared Go snapshots use
		// Int64 storage for numeric fields. Preserve its unchecked increment.
		s.K = int64(int32(uint32(int32Field(s.K)) + 1))
	}
	if list() == nil {
		write(text("\u6682\u65e0\u56de\u590d\uff01<br/>"))
	} else {
		write(text("<a href=\""), s.HTTPStart, text("bbs/book_re.aspx?lpage="), s.LPage, text("&amp;getTotal="), number(book().BookRe), text("&amp;id="), s.ID, text("&amp;classid="), s.ClassID, text("&amp;siteid="), s.SiteID, text("&amp;sid="), s.SID, text("\">\u66f4\u591a\u8bc4\u8bba("), number(book().BookRe), text(")</a><br/>"))
	}
	if wml {
		write(text("------------<br/>"))
	} else {
		write(text("</div>"))
	}
	return nil
}
