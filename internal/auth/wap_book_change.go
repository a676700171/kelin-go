package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookChangePending = errors.New("original Book_View_change dependency is pending")

func wapBookChangePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookChangePending, name)
}

// The otherwise unused original wap_book_Model still has its own constructor
// allocation and all twenty-one CLR-zero slots; it is not a BBS model.
type WAPBookChangeArticleModel struct {
	ID, UserID, BookClassID, BookRe, BookClick, SysID, IsCheck, Xi, Nu, Han, SmallType, HangBiaoShi int64
	BookTitle, BookAuthor, BookPub, BookContent, ClassName, MakerID, BookFile, BookFileINFO         legacy.Text
	BookDate                                                                                        legacy.CLRDateTimeValue
}

type WAPBookChangeState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, ToClassID, LPage, INFO, ERROR legacy.Text
	BookVo                                                  *WAPBookChangeArticleModel
	ClassList                                               *WAPClassList
	Book                                                    *WAPBBSModel
}

type wapBookChangeConstructorHooks struct {
	NewBook func() (*WAPBookChangeArticleModel, error)
	NewList func() (*WAPClassList, error)
	Store   func(*WAPBookChangeState, string, any) error
	Base    func(*WAPBookChangeState) (*WAPLoadBodyState, error)
}

func NewWAPBookChangeState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookChangeState, error) {
	return newWAPBookChangeState(config, nil)
}
func newWAPBookChangeState(config func(legacy.Text) (legacy.Text, error), h *wapBookChangeConstructorHooks) (*WAPBookChangeState, error) {
	s := &WAPBookChangeState{}
	if config == nil {
		return s, wapBookChangePending("GetAppString(InstanceName)")
	}
	value, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = value
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", value); err != nil {
		return s, err
	}
	book := &WAPBookChangeArticleModel{}
	if h != nil && h.NewBook != nil {
		book, err = h.NewBook()
		if err != nil {
			return s, err
		}
	}
	s.BookVo = book
	if err := store("bookVo", book); err != nil {
		return s, err
	}
	list := &WAPClassList{Rows: []*WAPClassModel{}}
	if h != nil && h.NewList != nil {
		list, err = h.NewList()
		if err != nil {
			return s, err
		}
	}
	s.ClassList = list
	if err := store("classList", list); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"toclassid", &s.ToClassID}, {"lpage", &s.LPage}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}} {
		*f.out = legacy.TextFromString("")
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	s.Book = nil
	if err := store("bbsVo", s.Book); err != nil {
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

type WAPBookChangePageSteps struct {
	WAPBookEndPageSteps
	NewClassBLL     func(legacy.Text) (any, error)
	GetFromPathList func(any, int64, legacy.Text) (*WAPClassList, error)
	ClearTemp       func(legacy.Text) error
}

func LoadWAPBookChange(s *WAPBookChangeState, base WAPHomepageSteps, page WAPBookChangePageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookChangePage(s, page)
}

func LoadWAPBookChangePage(s *WAPBookChangeState, p WAPBookChangePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBookActionRun{s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, WAPBookLockPageSteps{
		RequestValue: p.RequestValue, NewBLL: p.NewBLL, GetModel: p.GetModel, Lower: p.Lower, ShowTip: p.ShowTip,
		CheckManager: p.CheckManager, ClassText: p.ClassText, BookText: p.BookText, BookNumber: p.BookNumber,
		UserText: p.UserText, UserNumber: p.UserNumber, Now: p.Now, FormatShort: p.FormatShort, UpdateSQL: p.UpdateSQL,
	}, wapBookChangePending}
	t, cat := legacy.TextFromString, concatWAPGateText
	r.column()
	r.request("action", &s.Action)
	r.request("id", &s.ID)
	r.request("lpage", &s.LPage)
	s.ToClassID = s.ClassID
	r.manager()
	if p.NewClassBLL == nil {
		return wapBookChangePending("new class_BLL")
	}
	classBLL := wapBookActionMust(p.NewClassBLL(s.InstanceName))
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	if wapNullModelReference(classBLL) {
		return legacy.ErrCLRNullString
	}
	if p.GetFromPathList == nil {
		return wapBookChangePending("class_BLL.GetFromPathList")
	}
	s.ClassList = wapBookActionMust(p.GetFromPathList(classBLL, site, t("bbs/index.aspx")))
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	mutationErr := func() (err error) {
		defer wapBookActionRecover(&err)
		r.request("toclassid", &s.ToClassID)
		r.model(s.InstanceName)
		// Returning tips jump directly to the destination-empty decision.
		if s.Book == nil {
			r.tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""))
		} else if r.bookNumber("ischeck") == 1 {
			r.tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), t(""))
		} else if !slices.Equal(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
			r.tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""))
		} else if r.bookNumber("islock") == 1 {
			r.tip(t("\u6b64\u8d34\u5df2\u9501\uff01"), r.bookBack())
		} else if r.bookNumber("islock") == 2 {
			r.tip(t("\u6b64\u8d34\u5df2\u7ed3\uff01"), r.bookBack())
		}
		if textEqual(s.ToClassID, "") {
			s.INFO = t("SELECT")
			return nil
		}
		nickname := r.userText()
		userid := r.userID()
		prefix := cat(t("{"), nickname, t("(ID"), userid, t(")\u8f6c\u79fb("), s.ClassID, t("\u2192"), s.ToClassID, t(")"), r.date(true), t("}<br/>"))
		reason := cat(prefix, r.bookText("whylock"))
		r.write(func() legacy.Text {
			return cat(t("update wap_bbs set book_classid='"), s.ToClassID, t("',whylock='"), reason, t("'  where userid="), s.SiteID, t(" and id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))))
		})
		r.write(func() legacy.Text {
			return cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname, t("',0,'\u7528\u6237ID:"), s.UserID, t("\u8f6c\u79fb\u7528\u6237ID:"), r.bookText("book_pub"), t("\u53d1\u8868\u7684ID="), s.ID, t("\u4e3b\u9898:"), r.bookText("book_title"), t(" (\u539f\u680f\u76eeID:"), s.ClassID, t(")\u81f3\u680f\u76eeID:"), s.ToClassID, t("','"), s.IP, t("')"))
		})
		s.INFO = t("OK")
		for _, clear := range []struct {
			prefix string
			target *legacy.Text
			temp   bool
		}{
			{"bbs", &s.ClassID, false}, {"bbsTop", &s.ClassID, false}, {"bbsTotal", &s.ClassID, true},
			{"bbs", &s.ToClassID, false}, {"bbsTop", &s.ToClassID, false}, {"bbsTotal", &s.ToClassID, true},
		} {
			key := cat(t(clear.prefix), s.SiteID, *clear.target)
			if clear.temp {
				if p.ClearTemp == nil {
					return wapBookChangePending("ClearDataTemp")
				}
				wapBookActionMust(true, p.ClearTemp(key))
			} else {
				if p.ClearCache == nil {
					return wapBookChangePending("ClearDataBBS")
				}
				wapBookActionMust(true, p.ClearCache(key))
			}
		}
		return nil
	}()
	if mutationErr == nil {
		return nil
	}
	if errors.Is(mutationErr, ErrWAPBookChangePending) || errors.Is(mutationErr, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(mutationErr, p.IsPending) {
		return mutationErr
	}
	if p.ExceptionText == nil {
		return wapBookChangePending("Exception.ToString")
	}
	s.ERROR = wapBookActionMust(p.ExceptionText(mutationErr))
	return nil
}
