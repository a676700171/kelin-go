package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBookLockPending = errors.New("original Book_View_lock dependency is pending")

func wapBookLockPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookLockPending, name)
}

type WAPBookLockState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, Tops, WhyLock legacy.Text
	Book                                                        *WAPBBSModel
}

type wapBookLockConstructorHooks struct {
	Store func(*WAPBookLockState, string, any) error
	Base  func(*WAPBookLockState) (*WAPLoadBodyState, error)
}

func NewWAPBookLockState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookLockState, error) {
	return newWAPBookLockState(config, nil)
}

func newWAPBookLockState(config func(legacy.Text) (legacy.Text, error), h *wapBookLockConstructorHooks) (*WAPBookLockState, error) {
	s := &WAPBookLockState{}
	if config == nil {
		return s, wapBookLockPending("GetAppString(InstanceName)")
	}
	instance, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = instance
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", instance); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"tops", &s.Tops}, {"whylock", &s.WhyLock}} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	s.Book = nil
	if err := store("bookVo", s.Book); err != nil {
		return s, err
	}
	if h != nil && h.Base != nil {
		base, err := h.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

type WAPBookLockPageSteps struct {
	RequestValue               func(legacy.Text) (legacy.Text, error)
	NewBLL                     func(legacy.Text) (any, error)
	GetModel                   func(any, int64) (*WAPBBSModel, error)
	Lower                      func(legacy.Text) (legacy.Text, error)
	ShowTip                    func(legacy.Text, legacy.Text) error
	CheckManager               func(legacy.Text, legacy.Text, legacy.Text) error
	ClearCache                 func(legacy.Text) error
	UpdateSQL                  func(any, legacy.Text) error
	Now                        func() (legacy.CLRDateTimeValue, error)
	FormatShort, FormatGeneral func(legacy.CLRDateTimeValue) (legacy.Text, error)
	UserText                   func(any, string) (legacy.Text, error)
	UserNumber                 func(any, string) (int64, error)
	ExceptionText              func(error) (legacy.Text, error)
	IsPending                  func(error) bool
	ClassText                  func(*WAPClassModel, string) (legacy.Text, error)
	BookText                   func(*WAPBBSModel, string) (legacy.Text, error)
	BookNumber                 func(*WAPBBSModel, string) (int64, error)
}

func LoadWAPBookLock(s *WAPBookLockState, base WAPHomepageSteps, page WAPBookLockPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookLockPage(s, page)
}

type wapBookLockFailure struct{ err error }

func wapBookLockMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookLockFailure{err})
	}
	return v
}

func LoadWAPBookLockPage(s *WAPBookLockState, p WAPBookLockPageSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookLockFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	classText := func(name string) legacy.Text {
		model := s.Class
		if model == nil {
			panic(wapBookLockFailure{legacy.ErrCLRNullString})
		}
		if p.ClassText != nil {
			return wapBookLockMust(p.ClassText(model, name))
		}
		if name == "typePath" {
			return model.TypePath
		}
		return model.Admin
	}
	if !textEqual(s.ClassID, "0") {
		path := classText("typePath")
		if path == nil {
			return legacy.ErrCLRNullString
		}
		lower := p.Lower
		if lower == nil {
			lower = legacy.CLRLowerZhCN
		}
		if !textEqual(wapBookLockMust(lower(path)), "bbs/index.aspx") {
			if p.ShowTip == nil {
				return wapBookLockPending("ShowTipInfo")
			}
			if err := p.ShowTip(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t("")); err != nil {
				return err
			}
		}
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"tops", &s.Tops}, {"whylock", &s.WhyLock}} {
		if p.RequestValue == nil {
			return wapBookLockPending("GetRequestValue")
		}
		*field.out = wapBookLockMust(p.RequestValue(t(field.name)))
	}
	if s.WhyLock == nil {
		return legacy.ErrCLRNullString
	}
	s.WhyLock = s.WhyLock.Replace("|", "")
	admin := classText("adminusername")
	back := concatWAPGateText(t("bbs/book_view_admin.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID)
	if p.CheckManager == nil {
		return wapBookLockPending("CheckManagerLvl(string,string,string)")
	}
	if err := p.CheckManager(t("04"), admin, back); err != nil {
		return err
	}
	if p.NewBLL == nil {
		return wapBookLockPending("new wap_bbs_BLL")
	}
	bll := wapBookLockMust(p.NewBLL(s.InstanceName))
	id := wapBookLockMust(legacy.ParseCLRInt64ZhCN(s.ID))
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetModel == nil {
		return wapBookLockPending("wap_bbs_BLL.GetModel")
	}
	s.Book = wapBookLockMust(p.GetModel(bll, id))
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	// Both original cache invalidations occur before the business try/catch.
	for _, prefix := range []string{"bbs", "bbsTop"} {
		key := concatWAPGateText(t(prefix), s.SiteID, s.ClassID)
		if p.ClearCache == nil {
			return wapBookLockPending("WapTool.ClearDataBBS")
		}
		if err := p.ClearCache(key); err != nil {
			return err
		}
	}
	mutationErr := loadWAPBookLockMutation(s, p)
	if mutationErr == nil {
		return nil
	}
	if errors.Is(mutationErr, ErrWAPBookLockPending) || errors.Is(mutationErr, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(mutationErr, p.IsPending) {
		return mutationErr
	}
	if p.ExceptionText == nil {
		return wapBookLockPending("Exception.ToString")
	}
	errorText, err := p.ExceptionText(mutationErr)
	if err != nil {
		return err
	}
	s.ERROR = errorText
	return nil
}

func loadWAPBookLockMutation(s *WAPBookLockState, p WAPBookLockPageSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookLockFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	t, cat := legacy.TextFromString, concatWAPGateText
	bookNumber := func(name string) int64 {
		model := s.Book
		if model == nil {
			panic(wapBookLockFailure{legacy.ErrCLRNullString})
		}
		if p.BookNumber != nil {
			return wapBookLockMust(p.BookNumber(model, name))
		}
		if name == "islock" {
			return model.IsLock
		}
		return model.BookClassID
	}
	bookText := func(name string) legacy.Text {
		model := s.Book
		if model == nil {
			panic(wapBookLockFailure{legacy.ErrCLRNullString})
		}
		if p.BookText != nil {
			return wapBookLockMust(p.BookText(model, name))
		}
		switch name {
		case "whylock":
			return model.WhyLock
		case "book_title":
			return model.BookTitle
		}
		return model.BookPub
	}
	userText := func() legacy.Text {
		model := s.User
		if wapNullModelReference(model) {
			panic(wapBookLockFailure{legacy.ErrCLRNullString})
		}
		if p.UserText == nil {
			panic(wapBookLockFailure{wapBookLockPending("userVo.nickname")})
		}
		return wapBookLockMust(p.UserText(model, "nickname"))
	}
	userID := func() legacy.Text {
		model := s.User
		if wapNullModelReference(model) {
			panic(wapBookLockFailure{legacy.ErrCLRNullString})
		}
		if p.UserNumber == nil {
			panic(wapBookLockFailure{wapBookLockPending("userVo.userid")})
		}
		return t(strconv.FormatInt(wapBookLockMust(p.UserNumber(model, "userid")), 10))
	}
	date := func(short bool) legacy.Text {
		if p.Now == nil {
			panic(wapBookLockFailure{wapBookLockPending("DateTime.Now")})
		}
		now := wapBookLockMust(p.Now())
		format := p.FormatGeneral
		if short {
			format = p.FormatShort
		}
		if format == nil {
			panic(wapBookLockFailure{wapBookLockPending("DateTime formatting")})
		}
		return wapBookLockMust(format(now))
	}
	write := func(build func() legacy.Text) {
		main := s.BLL
		sql := build()
		if wapNullModelReference(main) {
			panic(wapBookLockFailure{legacy.ErrCLRNullString})
		}
		if p.UpdateSQL == nil {
			panic(wapBookLockFailure{wapBookLockPending("MainBll.UpdateSQL")})
		}
		wapBookLockMust(true, p.UpdateSQL(main, sql))
	}
	locking := textEqual(s.Tops, "1")
	current := bookNumber("islock")
	if locking && current == 1 || !locking && current == 0 {
		s.INFO = t("ERR")
		return nil
	}
	if locking {
		s.WhyLock = cat(t("{"), userText(), t("(ID"), userID(), t(")\u9501\u5b9a\u539f\u56e0:"), s.WhyLock, date(true), t("}<br/>"))
	} else {
		s.WhyLock = cat(t("{"), userText(), t("(ID"), userID(), t(")\u89e3\u9501\u8d34\u5b50"), date(true), t("}<br/>"))
	}
	s.WhyLock = cat(s.WhyLock, bookText("whylock"))
	value := "0"
	if locking {
		value = "1"
	}
	write(func() legacy.Text {
		return cat(t("update wap_bbs set islock="+value+",whylock='"), s.WhyLock, t("' where userid="), s.SiteID, t(" and  id="),
			t(strconv.FormatInt(wapBookLockMust(legacy.ParseCLRInt64ZhCN(s.ID)), 10)))
	})
	title := bookText("book_title")
	if title == nil {
		return legacy.ErrCLRNullString
	}
	title = title.Replace("[", "\uff3b").Replace("]", "\uff3d")
	messageTitle, operation := "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u9501\u5b9a!", "\u53d6\u6d88\u9501\u5b9a"
	if locking {
		messageTitle, operation = "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u88ab\u9501\u5b9a", "\u9501\u5b9a"
	}
	write(func() legacy.Text {
		return cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
			t("','"+messageTitle+"','\u8bbe\u7f6e\u65f6\u95f4\uff1a"), date(false), t("[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid="), s.SiteID,
			t("&amp;classid="), t(strconv.FormatInt(bookNumber("book_classid"), 10)), t("&amp;id="), s.ID, t("&amp;sid=[sid]]"), title, t("[/url]',"), bookText("book_pub"), t(",0)"))
	})
	write(func() legacy.Text {
		log := cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
			t("',0,'\u7528\u6237ID:"), s.UserID, t(operation+"\u7528\u6237ID:"), bookText("book_pub"), t("\u53d1\u8868\u7684ID="), s.ID, t("\u4e3b\u9898:"), title)
		if locking {
			log = cat(log, t("  \u539f\u56e0:"), s.WhyLock)
		}
		return cat(log, t("','"), s.IP, t("')"))
	})
	s.INFO = t("OK")
	return nil
}
