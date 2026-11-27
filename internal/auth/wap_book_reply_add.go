package auth

import (
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookReplyAddSteps struct {
	ClassText                func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber              func(*WAPClassModel, string) (int64, error)
	BookText                 func(*WAPBBSModel, string) (legacy.Text, error)
	BookNumber               func(*WAPBBSModel, string) (int64, error)
	BookSetNumber            func(*WAPBBSModel, string, int64) error
	SiteText                 func(any, string) (legacy.Text, error)
	SiteNumber               func(any, string) (int64, error)
	UserNumber               func(any, string) (int64, error)
	UserDate                 func(any, string) (legacy.CLRDateTimeValue, error)
	RequestValue             func(legacy.Text) (legacy.Text, error)
	ArrayPart                func(legacy.Text, uint16, int) (legacy.Text, error)
	SiteDefault              func(legacy.Text, int32) (legacy.Text, error)
	IsNumeric                func(legacy.Text) (bool, error)
	ParseInt64, ConvertInt64 func(legacy.Text) (int64, error)
	IndexOf                  WAPCultureIndexOf
	Lower                    func(legacy.Text) (legacy.Text, error)
	Now                      func() (legacy.CLRDateTimeValue, error)
	ConcatBoxes              func([]any) (legacy.Text, error)
	DateDiff                 func(legacy.CLRDateTimeValue, legacy.CLRDateTimeValue, legacy.Text) (int64, error)
	Session                  func() (any, error)
	SessionGet               func(any, legacy.Text) (any, error)
	SessionSet               func(any, legacy.Text, legacy.Text) error
	StringEqualsObject       func(legacy.Text, any) (bool, error)
	ShowTip                  func(legacy.Text, legacy.Text) error
	NeedPassword             func() error
	IsLogin                  func(legacy.Text, legacy.Text) error
	IPTime                   func(int64) (bool, error)
	DailyCount               func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (bool, error)
	LockUser                 func(legacy.Text, legacy.Text, legacy.Text) (int64, error)
	HasReplyToday            func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	NewModel                 func() (*WAPBBSReplyModel, error)
	ReplySet                 func(*WAPBBSReplyModel, string, any) error
	NewReplyBLL              func(legacy.Text) (any, error)
	Add                      func(any, *WAPBBSReplyModel) (int64, error)
	UpdateSQL                func(any, legacy.Text) (int64, error)
	ClearCache               func(legacy.Text) error
	GetShowImg               func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	Visit                    func(legacy.Text) error
	ShowClass                func(*WAPBookReplyState) error
	// The reference token is rotated after the retained business catch, before
	// the WAITING visit. The original profile leaves this continuation unset.
	AfterBusiness   func(*WAPBookReplyState) error
	ExceptionString func(error) (legacy.Text, error)
	ErrorToString   func(legacy.Text) (legacy.Text, error)
	IsPending       func(error) bool
	Observe         func(*WAPBookReplyEvent) error
}

type wapBookReplyAddRun struct {
	s *WAPBookReplyState
	p WAPBookReplyAddSteps
}

func wapBookReplyAddOp[T any](r *wapBookReplyAddRun, stage, name string, offset int, args []any, action func() (T, error)) T {
	if r.p.Observe != nil {
		wapBookReplyMust(true, r.p.Observe(&WAPBookReplyEvent{Stage: stage, Name: name, Offset: offset, Args: args}))
	}
	value := wapBookReplyMust(action())
	if r.p.Observe != nil {
		wapBookReplyMust(true, r.p.Observe(&WAPBookReplyEvent{Stage: stage + "-completed", Name: name, Offset: offset, Value: value}))
	}
	return value
}

func (r *wapBookReplyAddRun) event(stage, name string, offset int, value any) {
	if r.p.Observe != nil {
		wapBookReplyMust(true, r.p.Observe(&WAPBookReplyEvent{Stage: stage, Name: name, Offset: offset, Value: value}))
	}
}

func (r *wapBookReplyAddRun) store(name string, offset int, value legacy.Text) {
	r.event("store-"+name, name, offset, value)
}

func wapBookReplyAddNumber(value int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(value, 10))
}

func wapBookReplyAddPending(err error, p WAPBookReplyAddSteps) bool {
	return errors.Is(err, ErrWAPBookReplyPending) || errors.Is(err, ErrWAPBBSReplyAddPending) || errors.Is(err, legacy.ErrCLRVisitFormatPending) ||
		wapBookReplyShowClassPending(err, WAPBookReplyShowClassSteps{IsPending: p.IsPending})
}

func (r *wapBookReplyAddRun) classText(name string, offset int) legacy.Text {
	m := r.s.Class
	return wapBookReplyAddOp(r, "getter", name, offset, []any{"class", m}, func() (legacy.Text, error) {
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		if r.p.ClassText != nil {
			return r.p.ClassText(m, name)
		}
		if name == "smallimg" {
			return m.SmallImg, nil
		}
		return nil, wapBookReplyPending("add class text " + name)
	})
}

func (r *wapBookReplyAddRun) classNumber(name string, offset int) int64 {
	m := r.s.Class
	return wapBookReplyAddOp(r, "getter", name, offset, []any{"class", m}, func() (int64, error) {
		if m == nil {
			return 0, legacy.ErrCLRNullString
		}
		if r.p.ClassNumber != nil {
			return r.p.ClassNumber(m, name)
		}
		if name == "childid" {
			return m.ParentID, nil
		}
		return 0, wapBookReplyPending("add class number " + name)
	})
}

func (r *wapBookReplyAddRun) bookText(name string, offset int) legacy.Text {
	m := r.s.Book
	return wapBookReplyAddOp(r, "getter", name, offset, []any{"book", m}, func() (legacy.Text, error) {
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		if r.p.BookText != nil {
			return r.p.BookText(m, name)
		}
		switch name {
		case "book_pub":
			return m.BookPub, nil
		case "book_title":
			return m.BookTitle, nil
		case "freeRule":
			return m.FreeRule, nil
		}
		return nil, wapBookReplyPending("add book text " + name)
	})
}

func (r *wapBookReplyAddRun) bookNumber(name string, offset int) int64 {
	return r.bookNumberFrom(r.s.Book, name, offset)
}

func (r *wapBookReplyAddRun) bookNumberFrom(m *WAPBBSModel, name string, offset int) int64 {
	return wapBookReplyAddOp(r, "getter", name, offset, []any{"book", m}, func() (int64, error) {
		if m == nil {
			return 0, legacy.ErrCLRNullString
		}
		if r.p.BookNumber != nil {
			return r.p.BookNumber(m, name)
		}
		switch name {
		case "id":
			return m.ID, nil
		case "book_classid":
			return m.BookClassID, nil
		case "ischeck":
			return m.IsCheck, nil
		case "islock":
			return m.IsLock, nil
		case "isdown":
			return m.IsDown, nil
		case "book_re":
			return m.BookRe, nil
		case "reShow":
			return m.ReShow, nil
		case "freeMoney":
			return m.FreeMoney, nil
		case "freeLeftMoney":
			return m.FreeLeftMoney, nil
		}
		return 0, wapBookReplyPending("add book number " + name)
	})
}

func (r *wapBookReplyAddRun) siteText(name string, offset int) legacy.Text {
	m := r.s.Site
	return wapBookReplyAddOp(r, "getter", name, offset, []any{"site", m}, func() (legacy.Text, error) {
		if wapNullModelReference(m) {
			return nil, legacy.ErrCLRNullString
		}
		if r.p.SiteText != nil {
			return r.p.SiteText(m, name)
		}
		return WAPUserModelAccessors().UserText(m, name)
	})
}

func (r *wapBookReplyAddRun) siteNumber(name string, offset int) int64 {
	m := r.s.Site
	return wapBookReplyAddOp(r, "getter", name, offset, []any{"site", m}, func() (int64, error) {
		if wapNullModelReference(m) {
			return 0, legacy.ErrCLRNullString
		}
		if r.p.SiteNumber != nil {
			return r.p.SiteNumber(m, name)
		}
		return WAPUserModelAccessors().UserNumber(m, name)
	})
}

func (r *wapBookReplyAddRun) userNumber(name string, offset int) int64 {
	m := r.s.User
	return wapBookReplyAddOp(r, "getter", name, offset, []any{"user", m}, func() (int64, error) {
		if wapNullModelReference(m) {
			return 0, legacy.ErrCLRNullString
		}
		if r.p.UserNumber != nil {
			return r.p.UserNumber(m, name)
		}
		return WAPUserModelAccessors().UserNumber(m, name)
	})
}

func (r *wapBookReplyAddRun) array(value legacy.Text, index, offset int) legacy.Text {
	return wapBookReplyAddOp(r, "array", "", offset, []any{value, uint16('|'), index}, func() (legacy.Text, error) {
		if r.p.ArrayPart != nil {
			return r.p.ArrayPart(value, '|', index)
		}
		return BasePageArrayPart(value, '|', index), nil
	})
}

func (r *wapBookReplyAddRun) siteDefault(value legacy.Text, index int32, offset int) legacy.Text {
	return wapBookReplyAddOp(r, "site-default", "", offset, []any{value, index}, func() (legacy.Text, error) {
		if r.p.SiteDefault != nil {
			return r.p.SiteDefault(value, index)
		}
		return legacy.WAPSiteDefault(value, index), nil
	})
}

func (r *wapBookReplyAddRun) request(name string, offset int) legacy.Text {
	key := legacy.TextFromString(name)
	return wapBookReplyAddOp(r, "request", name, offset, []any{key}, func() (legacy.Text, error) {
		if r.p.RequestValue == nil {
			return nil, wapBookReplyPending("add GetRequestValue")
		}
		return r.p.RequestValue(key)
	})
}

func (r *wapBookReplyAddRun) numeric(value legacy.Text, offset int) bool {
	return wapBookReplyAddOp(r, "numeric", "", offset, []any{value}, func() (bool, error) {
		if r.p.IsNumeric != nil {
			return r.p.IsNumeric(value)
		}
		return legacy.CLRIsNumericZhCN(value)
	})
}

func (r *wapBookReplyAddRun) parse(value legacy.Text, offset int) int64 {
	return wapBookReplyAddOp(r, "parse", "", offset, []any{value}, func() (int64, error) {
		if r.p.ParseInt64 != nil {
			return r.p.ParseInt64(value)
		}
		return legacy.ParseCLRInt64ZhCN(value)
	})
}

func (r *wapBookReplyAddRun) now(offset int) legacy.CLRDateTimeValue {
	return wapBookReplyAddOp(r, "now", "", offset, nil, func() (legacy.CLRDateTimeValue, error) {
		if r.p.Now == nil {
			return legacy.CLRDateTimeValue{}, wapBookReplyPending("add DateTime.Now")
		}
		return r.p.Now()
	})
}

func (r *wapBookReplyAddRun) boxes(values ...any) legacy.Text {
	if r.p.ConcatBoxes != nil {
		return wapBookReplyMust(r.p.ConcatBoxes(values))
	}
	return wapBookReplyMust(legacy.ConcatCLRVisitBoxesZhCN(values))
}

func (r *wapBookReplyAddRun) tip(message, back legacy.Text, offset int) {
	wapBookReplyAddOp(r, "tip", "", offset, []any{message, back}, func() (bool, error) {
		if r.p.ShowTip == nil {
			return false, wapBookReplyPending("add ShowTipInfo")
		}
		return true, r.p.ShowTip(message, back)
	})
}

func (r *wapBookReplyAddRun) hasToday(offset int) bool {
	args := []any{r.s.SiteID, r.s.UserID, r.s.ID}
	return wapBookReplyAddOp(r, "has-reply-today", "", offset, args, func() (bool, error) {
		if r.p.HasReplyToday == nil {
			return false, wapBookReplyPending("isHasReplyToday")
		}
		return r.p.HasReplyToday(args[0].(legacy.Text), args[1].(legacy.Text), args[2].(legacy.Text))
	})
}

func (r *wapBookReplyAddRun) replySet(m *WAPBBSReplyModel, name string, value any, offset int) {
	wapBookReplyAddOp(r, "setter", name, offset, []any{m, value}, func() (bool, error) {
		if m == nil {
			return false, legacy.ErrCLRNullString
		}
		if r.p.ReplySet != nil {
			return true, r.p.ReplySet(m, name, value)
		}
		switch name {
		case "devid":
			m.DevID = value.(legacy.Text)
		case "nickname":
			m.Nickname = value.(legacy.Text)
		case "content":
			m.Content = value.(legacy.Text)
		case "userid":
			m.UserID = value.(int64)
		case "classid":
			m.ClassID = value.(int64)
		case "bookid":
			m.BookID = value.(int64)
		case "redate":
			m.ReDate = value.(legacy.CLRDateTimeValue)
		case "ischeck":
			m.IsCheck = value.(int64)
		case "reply":
			m.Reply = value.(int64)
		case "myGetMoney":
			m.MyGetMoney = value.(int64)
		default:
			return false, wapBookReplyPending("add reply setter " + name)
		}
		return true, nil
	})
}

func (r *wapBookReplyAddRun) write(offset int, build func() legacy.Text) {
	main := r.s.BLL
	sql := build()
	wapBookReplyAddOp(r, "write-sql", "", offset, []any{main, sql}, func() (int64, error) {
		if wapNullModelReference(main) {
			return 0, legacy.ErrCLRNullString
		}
		if r.p.UpdateSQL == nil {
			return 0, wapBookReplyPending("add MainBll.UpdateSQL")
		}
		return r.p.UpdateSQL(main, sql)
	})
}

func (r *wapBookReplyAddRun) visit(value legacy.Text, offset int) {
	wapBookReplyAddOp(r, "visit", "", offset, []any{value}, func() (bool, error) {
		if r.p.Visit == nil {
			return false, wapBookReplyPending("add VisiteCount")
		}
		return true, r.p.Visit(value)
	})
}

func (r *wapBookReplyAddRun) tail() {
	s, t := r.s, legacy.TextFromString
	prefix := concatWAPGateText(t("\u56de\u590d\u4e86\u8d34\u5b50:<a href=\""), s.HTTPStart,
		t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;sid=[sid]\">"))
	title := r.bookText("book_title", 0x1867)
	image := wapBookReplyAddOp(r, "show-img", "", 0x1876, []any{title, t("200"), t("bbs")}, func() (legacy.Text, error) {
		if r.p.GetShowImg != nil {
			return r.p.GetShowImg(title, t("200"), t("bbs"))
		}
		return ShowWAPTitleImage(title, t("200"), t("bbs"), r.p.IndexOf, r.p.Lower)
	})
	r.visit(concatWAPGateText(prefix, image, t("</a>")), 0x188d)
	wapBookReplyAddOp(r, "showclass", "", 0x1894, []any{s}, func() (bool, error) {
		if r.p.ShowClass == nil {
			return false, wapBookReplyPending("add showclass")
		}
		return true, r.p.ShowClass(s)
	})
}

// Book_Re.add preserves its full original catch and independent write sequence.
// Production binds this only once every reached storage/helper domain is ready.
func LoadWAPBookReplyAdd(s *WAPBookReplyState, p WAPBookReplyAddSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookReplyFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := &wapBookReplyAddRun{s: s, p: p}, legacy.TextFromString
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookReplyFailure)
				if !ok || wapBookReplyAddPending(f.err, p) {
					panic(caught)
				}
				r.event("outer-catch", "", 0x18ae, f.err)
				if p.ExceptionString == nil || p.ErrorToString == nil {
					panic(wapBookReplyFailure{wapBookReplyPending("add Exception.ToString/ErrorToString")})
				}
				text := wapBookReplyMust(p.ExceptionString(f.err))
				s.ERROR = wapBookReplyAddOp(r, "error-formatter", "", 0x18b9, []any{text}, func() (legacy.Text, error) { return p.ErrorToString(text) })
				r.store("ERROR", 0x18be, s.ERROR)
			}
		}()
		if textEqual(r.array(r.classText("smallimg", 0x026f), 3, 0x0277), "1") {
			prefix := concatWAPGateText(t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid="))
			r.tip(t("\u56de\u8d34\u529f\u80fd\u5df2\u5173\u95ed\uff01\u3010\u7248\u52a1\u3011\u2192\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u3011\u4e2d\u8bbe\u7f6e\u3002"), concatWAPGateText(prefix, wapBookReplyAddNumber(r.classNumber("childid", 0x05e2))), 0x05f4)
		}
		bookBack := func(classOffset, idOffset int) legacy.Text {
			prefix := concatWAPGateText(t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="))
			class := wapBookReplyAddNumber(r.bookNumber("book_classid", classOffset))
			id := wapBookReplyAddNumber(r.bookNumber("id", idOffset))
			return concatWAPGateText(prefix, class, t("&amp;id="), id, t("&amp;lpage="), s.LPage)
		}
		switch {
		case s.Book == nil:
			r.tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""), 0x09e4)
		case r.bookNumber("ischeck", 0x0b25) == 1:
			r.tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), t(""), 0x1574)
		case !slices.Equal(wapBookReplyAddNumber(r.bookNumber("book_classid", 0x1267)), s.ClassID):
			r.tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""), 0x0ca2)
		case r.bookNumber("islock", 0x1594) == 1:
			r.tip(t("\u6b64\u8d34\u5df2\u9501\uff01"), bookBack(0x12e1, 0x12fe), 0x1323)
		case r.bookNumber("islock", 0x0f54) == 2:
			r.tip(t("\u6b64\u8d34\u5df2\u7ed3\uff01"), bookBack(0x0c08, 0x0c25), 0x0c4a)
		}
		content := r.request("content", 0x02b4)
		s.ContentMax = r.array(r.classText("smallimg", 0x02c1), 26, 0x02ca)
		r.store("contentmax", 0x02cf, s.ContentMax)
		if !r.numeric(s.ContentMax, 0x02e8) || textEqual(s.ContentMax, "0") {
			s.ContentMax = t("0")
			r.store("contentmax", 0x0cc2, s.ContentMax)
		}
		if textEqual(s.NeedPasswordFlag, "1") {
			wapBookReplyAddOp(r, "need-password", "", 0x0e06, nil, func() (bool, error) {
				if p.NeedPassword == nil {
					return false, wapBookReplyPending("add needPassWordToAdmin")
				}
				return true, p.NeedPassword()
			})
		}
		r.request("backurl", 0x083b)
		face, reply := r.request("face", 0x0847), r.request("reply", 0x0853)
		if !r.numeric(reply, 0x085a) {
			reply = t("0")
		}
		if !textEqual(r.array(r.classText("smallimg", 0x046b), 12, 0x0474), "1") {
			who := s.UserID
			prefix := concatWAPGateText(t("bbs/book_re.aspx?siteid="), s.SiteID, t("&amp;classid="))
			back := concatWAPGateText(prefix, wapBookReplyAddNumber(r.bookNumber("book_classid", 0x0694)), t("&amp;id="), wapBookReplyAddNumber(r.bookNumber("id", 0x06b1)), t("&amp;lpage="), s.LPage)
			wapBookReplyAddOp(r, "login", "", 0x06d6, []any{who, back}, func() (bool, error) {
				if p.IsLogin == nil {
					return false, wapBookReplyPending("add IsLogin")
				}
				return true, p.IsLogin(who, back)
			})
		}
		wait := r.siteDefault(r.siteText("Version", 0x0936), 15, 0x093d)
		if !r.numeric(wait, 0x0946) {
			wait = t("0")
		}
		minimum := wapBookReplyAddOp(r, "convert", "", 0x0b9a, []any{wait}, func() (int64, error) {
			if p.ConvertInt64 != nil {
				return p.ConvertInt64(wait)
			}
			if wait == nil {
				return 0, nil
			}
			return legacy.ParseCLRInt64ZhCN(wait)
		})
		if minimum > 0 {
			now := r.now(0x08e1)
			user := s.User
			reg := wapBookReplyAddOp(r, "getter", "RegTime", 0x08ec, []any{"user", user}, func() (legacy.CLRDateTimeValue, error) {
				if wapNullModelReference(user) {
					return legacy.CLRDateTimeValue{}, legacy.ErrCLRNullString
				}
				if p.UserDate != nil {
					return p.UserDate(user, "RegTime")
				}
				if model, ok := user.(*WAPUserModel); ok {
					return legacy.CLRBusinessDateTime(model.RegTime, 0)
				}
				return legacy.CLRDateTimeValue{}, wapBookReplyPending("add user RegTime")
			})
			elapsed := wapBookReplyAddOp(r, "date-diff", "", 0x08f6, []any{now, reg, t("MM")}, func() (int64, error) {
				if p.DateDiff != nil {
					return p.DateDiff(now, reg, t("MM"))
				}
				return legacy.WAPDateDiff(now, reg, t("MM"))
			})
			if elapsed < minimum {
				r.tip(concatWAPGateText(t("\u8bf7\u518d\u8fc7:"), wapBookReplyAddNumber(minimum-elapsed), t("\u5206\u949f\u624d\u80fd\u56de\u8d34\uff01")), concatWAPGateText(t("bbs/book_re.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID), 0x081b)
			}
		}
		if content == nil {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		if int64(len(content.Trim())) < r.parse(s.ContentMax, 0x1692) {
			s.INFO = t("NULL")
			r.store("INFO", 0x1649, s.INFO)
			r.tail()
			return
		}
		position := wapBookReplyAddOp(r, "index-of", "", 0x0a24, []any{content, t("$(")}, func() (int, error) {
			if p.IndexOf == nil {
				return 0, wapBookReplyPending("add CurrentCulture IndexOf")
			}
			return p.IndexOf(content, t("$("))
		})
		if position >= 0 {
			s.INFO = t("ERR_FORMAT")
			r.store("INFO", 0x13f2, s.INFO)
			r.tail()
			return
		}
		session := wapBookReplyAddOp(r, "session", "", 0x0a93, nil, func() (any, error) {
			if p.Session == nil {
				return nil, wapBookReplyPending("add Session")
			}
			return p.Session()
		})
		item := wapBookReplyAddOp(r, "session-get", "", 0x0a9d, []any{session, t("content")}, func() (any, error) {
			if wapNullModelReference(session) {
				return nil, legacy.ErrCLRNullString
			}
			if p.SessionGet == nil {
				return nil, wapBookReplyPending("add Session.Item")
			}
			return p.SessionGet(session, t("content"))
		})
		equal := wapBookReplyAddOp(r, "string-equals-object", "", 0x0aa2, []any{content, item}, func() (bool, error) {
			if p.StringEqualsObject != nil {
				return p.StringEqualsObject(content, item)
			}
			switch item := item.(type) {
			case legacy.Text:
				return item != nil && slices.Equal(content, item), nil
			case string:
				return slices.Equal(content, t(item)), nil
			}
			return false, nil
		})
		if equal {
			s.INFO = t("REPEAT")
			r.store("INFO", 0x071f, s.INFO)
			r.tail()
			return
		}
		iptime := r.parse(s.CheckIPTime, 0x073f)
		if wapBookReplyAddOp(r, "ip-time", "", 0x0744, []any{iptime}, func() (bool, error) {
			if p.IPTime == nil {
				return false, wapBookReplyPending("add isCheckIPTime")
			}
			return p.IPTime(iptime)
		}) {
			s.INFO = t("WAITING")
			r.store("INFO", 0x0ef6, s.INFO)
			r.tail()
			return
		}
		if !textEqual(s.CheckBBSReCount, "0") {
			args := []any{s.SiteID, s.UserID, s.CheckBBSReCount, t("bbsre")}
			if !wapBookReplyAddOp(r, "daily-count", "", 0x05a4, args, func() (bool, error) {
				if p.DailyCount == nil {
					return false, wapBookReplyPending("add CheckUserBBSCount")
				}
				return p.DailyCount(args[0].(legacy.Text), args[1].(legacy.Text), args[2].(legacy.Text), args[3].(legacy.Text))
			}) {
				s.INFO = t("MAX")
				r.store("INFO", 0x1393, s.INFO)
				r.tail()
				return
			}
		}
		args := []any{s.SiteID, s.UserID, s.ClassID}
		lock := wapBookReplyAddOp(r, "lock-user", "", 0x0fff, args, func() (int64, error) {
			if p.LockUser == nil {
				return 0, wapBookReplyPending("add isLockuser")
			}
			return p.LockUser(args[0].(legacy.Text), args[1].(legacy.Text), args[2].(legacy.Text))
		})
		if lock > -1 {
			s.INFO = t("LOCK")
			r.store("INFO", 0x0a05, s.INFO)
			r.tail()
			return
		}
		session = wapBookReplyAddOp(r, "session", "", 0x10bf, nil, func() (any, error) { return p.Session() })
		wapBookReplyAddOp(r, "session-set", "", 0x10ca, []any{session, t("content"), content}, func() (bool, error) {
			if wapNullModelReference(session) {
				return false, legacy.ErrCLRNullString
			}
			if p.SessionSet == nil {
				return false, wapBookReplyPending("add Session.Item set")
			}
			return true, p.SessionSet(session, t("content"), content)
		})
		if face == nil {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		face = face.Replace("\u8868\u60c5", "")
		if len(face.Trim()) > 3 {
			suffix := face[len(face)-3:]
			lower := wapBookReplyAddOp(r, "lower", "", 0x099c, []any{suffix}, func() (legacy.Text, error) {
				if p.Lower != nil {
					return p.Lower(suffix)
				}
				return legacy.CLRLowerZhCN(suffix)
			})
			if textEqual(lower, "gif") {
				content = concatWAPGateText(t("[img]face/"), face, t("[/img]"), content)
			}
		}
		if r.bookNumber("reShow", 0x103b) > 0 && !r.hasToday(0x0f22) {
			s.AllMoney = r.bookNumber("reShow", 0x0442)
			r.event("store-allMoney", "allMoney", 0x0447, s.AllMoney)
		}
		model := wapBookReplyAddOp(r, "reply-model-new", "", 0x0e20, nil, func() (*WAPBBSReplyModel, error) {
			if p.NewModel != nil {
				return p.NewModel()
			}
			return NewWAPBBSReplyModel(), nil
		})
		r.replySet(model, "devid", s.SiteID, 0x0e2f)
		r.replySet(model, "userid", r.parse(s.UserID, 0x0e3d), 0x0e42)
		r.replySet(model, "nickname", s.Nickname, 0x0e50)
		r.replySet(model, "classid", r.parse(s.ClassID, 0x0e5e), 0x0e63)
		r.replySet(model, "bookid", r.parse(s.ID, 0x0e71), 0x0e76)
		r.replySet(model, "content", content, 0x0e7f)
		r.replySet(model, "redate", r.now(0x0e87), 0x0e8c)
		r.replySet(model, "ischeck", r.siteNumber("isCheck", 0x0e9a), 0x0e9f)
		r.replySet(model, "reply", r.parse(reply, 0x0ea8), 0x0ead)
		if r.bookNumber("freeMoney", 0x0eb9) > 0 {
			r.reward(model)
		}
		// Missing implementation dependencies are not original runtime failures.
		// Reject them before the first INSERT, without altering NULL-BLL rules.
		if p.NewReplyBLL == nil || p.Add == nil || p.UpdateSQL == nil || p.ClearCache == nil || p.Visit == nil || p.ShowClass == nil {
			panic(wapBookReplyFailure{wapBookReplyPending("all reached add writes and continuation")})
		}
		instance := s.InstanceName
		bll := wapBookReplyAddOp(r, "reply-bll-new", "", 0x088f, []any{instance}, func() (any, error) { return p.NewReplyBLL(instance) })
		wapBookReplyAddOp(r, "reply-add", "", 0x089a, []any{bll, model}, func() (int64, error) {
			if wapNullModelReference(bll) {
				return 0, legacy.ErrCLRNullString
			}
			return p.Add(bll, model)
		})
		update := t("")
		if r.bookNumber("isdown", 0x08ad) != 2 {
			update = r.boxes(t(",reDate='"), r.now(0x0db0), t("'"))
		}
		if s.AllMoney > 0 {
			update = r.boxes(update, t(",freeleftmoney=freeleftmoney - "), s.AllMoney, t(" "))
		}
		r.write(0x04e9, func() legacy.Text {
			return r.boxes(t("update [wap_bbs] set book_re=book_re+1 "), update, t(" where id="), r.parse(s.ID, 0x04d7))
		})
		ordinary := textEqual(r.array(r.classText("smallimg", 0x0508), 9, 0x0511), "1") || r.bookNumber("book_re", 0x0ae8) != 0
		if !ordinary {
			r.message(false, 0x0420)
		} else if textEqual(s.SendMsg, "1") {
			r.message(true, 0x154e)
		}
		s.GetMoney = r.siteDefault(r.siteText("moneyregular", 0x1078), 1, 0x107e)
		r.store("getmoney", 0x1083, s.GetMoney)
		if !r.numeric(s.GetMoney, 0x108e) {
			s.GetMoney = t("0")
			r.store("getmoney", 0x1668, s.GetMoney)
		}
		s.GetExpr = r.siteDefault(r.siteText("lvlRegular", 0x053a), 1, 0x0540)
		r.store("getexpr", 0x0545, s.GetExpr)
		if !r.numeric(s.GetExpr, 0x0550) {
			s.GetExpr = t("0")
			r.store("getexpr", 0x1799, s.GetExpr)
		}
		s.AllMoney = r.parse(s.GetMoney, 0x16cd) + s.AllMoney
		r.event("store-allMoney", "allMoney", 0x16d9, s.AllMoney)
		r.write(0x173b, func() legacy.Text {
			return r.boxes(t("update [user] set [money]=([money]+"), s.AllMoney, t("),expR=expR+"), s.GetExpr, t(" where userid="), r.userNumber("userid", 0x1729))
		})
		book := s.Book
		number := r.bookNumberFrom(book, "book_re", 0x174d) + 1
		wapBookReplyAddOp(r, "setter", "book_re", 0x1755, []any{book, number}, func() (bool, error) {
			if book == nil {
				return false, legacy.ErrCLRNullString
			}
			if p.BookSetNumber != nil {
				return true, p.BookSetNumber(book, "book_re", number)
			}
			book.BookRe = number
			return true, nil
		})
		key := concatWAPGateText(t("bbsRe"), s.SiteID, s.ID)
		wapBookReplyAddOp(r, "clear-cache", "", 0x1771, []any{key}, func() (bool, error) { return true, p.ClearCache(key) })
		s.INFO = t("OK")
		r.store("INFO", 0x177d, s.INFO)
		r.tail()
	}()
	if p.AfterBusiness != nil {
		if err := p.AfterBusiness(s); err != nil {
			return err
		}
	}
	if textEqual(s.INFO, "WAITING") {
		r.visit(t("\u56de\u590d\u4e86\u8d34\u5b50\u3002"), 0x18d0)
	}
	return nil
}

func (r *wapBookReplyAddRun) reward(model *WAPBBSReplyModel) {
	text := r.bookText("freeRule", 0x11b1)
	if text == nil {
		panic(wapBookReplyFailure{legacy.ErrCLRNullString})
	}
	parts := splitUnits(text, '_')
	floors := splitUnits(parts[0], '|')
	if len(parts) < 2 {
		panic(wapBookReplyFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
	}
	amounts := splitUnits(parts[1], '|')
	amount := func(index int32) legacy.Text {
		if index < 0 || int64(index) >= int64(len(amounts)) {
			panic(wapBookReplyFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
		}
		return amounts[index]
	}
	if len(floors) == 1 {
		if r.bookNumber("freeLeftMoney", 0x0ce1) <= 0 || r.hasToday(0x0789) {
			return
		}
		if r.bookNumber("freeLeftMoney", 0x1159) <= r.parse(amount(0), 0x1162) {
			r.s.AllMoney += r.bookNumber("freeLeftMoney", 0x15d8)
			r.event("store-allMoney", "allMoney", 0x15de, r.s.AllMoney)
			r.replySet(model, "myGetMoney", r.bookNumber("freeLeftMoney", 0x15eb), 0x15f0)
		} else {
			r.s.AllMoney += r.parse(amount(0), 0x1417)
			r.event("store-allMoney", "allMoney", 0x141d, r.s.AllMoney)
			r.replySet(model, "myGetMoney", r.parse(amount(0), 0x1428), 0x142d)
		}
		return
	}
	for i := int32(0); int64(i) < int64(len(floors)); i++ {
		if r.bookNumber("book_re", 0x0d69)+1 == r.parse(floors[i], 0x0d76) {
			r.s.AllMoney += r.parse(amount(i), 0x0a60)
			r.event("store-allMoney", "allMoney", 0x0a66, r.s.AllMoney)
			r.replySet(model, "myGetMoney", r.parse(amount(i), 0x0a72), 0x0a77)
		}
	}
}

func (r *wapBookReplyAddRun) message(ordinary bool, offset int) {
	s, t := r.s, legacy.TextFromString
	r.write(offset, func() legacy.Text {
		label := "\u7b2c\u4e00\u4e2a\u56de\u590d\u4e86\u4f60\u7684\u8d34\u5b50"
		nowOffset, idOffset, classOffset, pubOffset := 0x0382, 0x03b6, 0x03ea, 0x0409
		if ordinary {
			label = "\u56de\u590d\u4e86\u4f60\u7684\u8d34\u5b50"
			nowOffset, idOffset, classOffset, pubOffset = 0x14b0, 0x14e4, 0x1518, 0x1537
		}
		values := []any{t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname, t("','"), s.Nickname, t(label + "','\u56de\u590d\u65f6\u95f4\uff1a"), r.now(nowOffset), t("\uff0c<a href=\""), s.HTTPStart, t("bbs/book_view.aspx?id="), r.bookNumber("id", idOffset), t("&amp;siteid="), s.SiteID, t("&amp;classid="), r.bookNumber("book_classid", classOffset), t("&amp;sid=[sid]\">\u67e5\u770b</a>',"), r.bookText("book_pub", pubOffset), t(",0)")}
		return r.boxes(values...)
	})
}
