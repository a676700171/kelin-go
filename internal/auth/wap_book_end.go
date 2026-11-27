package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBookEndPending = errors.New("original Book_View_end dependency is pending")

func wapBookEndPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPBookEndPending, name) }

type WAPBookEndState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, Tops, WhyLock legacy.Text
	Book                                                        *WAPBBSModel
}

type wapBookEndConstructorHooks struct {
	Store func(*WAPBookEndState, string, any) error
	Base  func(*WAPBookEndState) (*WAPLoadBodyState, error)
}

func NewWAPBookEndState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookEndState, error) {
	return newWAPBookEndState(config, nil)
}

func newWAPBookEndState(config func(legacy.Text) (legacy.Text, error), h *wapBookEndConstructorHooks) (*WAPBookEndState, error) {
	s := &WAPBookEndState{}
	if config == nil {
		return s, wapBookEndPending("GetAppString(InstanceName)")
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

type WAPBookEndPageSteps struct {
	RequestValue               func(legacy.Text) (legacy.Text, error)
	NewBLL                     func(legacy.Text) (any, error)
	GetModel                   func(any, int64) (*WAPBBSModel, error)
	Lower                      func(legacy.Text) (legacy.Text, error)
	ShowTip, IsLogin           func(legacy.Text, legacy.Text) error
	NeedPassWordToAdmin        func() error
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

func LoadWAPBookEnd(s *WAPBookEndState, base WAPHomepageSteps, page WAPBookEndPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookEndPage(s, page)
}

// The shared runner contains dependency mechanics only. Each original page
// below keeps its own validation jumps, action branches and independent SQL.
type wapBookActionRun struct {
	base      *WAPLoadBodyState
	id, lpage *legacy.Text
	book      **WAPBBSModel
	p         WAPBookLockPageSteps
	pending   func(string) error
}

type wapBookActionFailure struct{ err error }

func wapBookActionMust[T any](value T, err error) T {
	if err != nil {
		panic(wapBookActionFailure{err})
	}
	return value
}

func wapBookActionRecover(out *error) {
	if caught := recover(); caught != nil {
		if f, ok := caught.(wapBookActionFailure); ok {
			*out = f.err
		} else {
			panic(caught)
		}
	}
}

func (r wapBookActionRun) classText(name string) legacy.Text {
	model := r.base.Class
	if model == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.ClassText != nil {
		return wapBookActionMust(r.p.ClassText(model, name))
	}
	if name == "typePath" {
		return model.TypePath
	}
	return model.Admin
}

func (r wapBookActionRun) bookText(name string) legacy.Text {
	model := *r.book
	if model == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.BookText != nil {
		return wapBookActionMust(r.p.BookText(model, name))
	}
	switch name {
	case "book_title":
		return model.BookTitle
	case "whylock":
		return model.WhyLock
	default:
		return model.BookPub
	}
}

func (r wapBookActionRun) bookNumber(name string) int64 {
	model := *r.book
	if model == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.BookNumber != nil {
		return wapBookActionMust(r.p.BookNumber(model, name))
	}
	switch name {
	case "id":
		return model.ID
	case "ischeck":
		return model.IsCheck
	case "islock":
		return model.IsLock
	case "isdown":
		return model.IsDown
	default:
		return model.BookClassID
	}
}

func wapBookActionNumber(value int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(value, 10))
}

func (r wapBookActionRun) request(name string, out *legacy.Text) {
	if r.p.RequestValue == nil {
		panic(wapBookActionFailure{r.pending("GetRequestValue")})
	}
	*out = wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}

func (r wapBookActionRun) tip(message, back legacy.Text) {
	if r.p.ShowTip == nil {
		panic(wapBookActionFailure{r.pending("ShowTipInfo")})
	}
	wapBookActionMust(true, r.p.ShowTip(message, back))
}

func (r wapBookActionRun) column() {
	if textEqual(r.base.ClassID, "0") {
		return
	}
	path := r.classText("typePath")
	if path == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	lower := r.p.Lower
	if lower == nil {
		lower = legacy.CLRLowerZhCN
	}
	if !textEqual(wapBookActionMust(lower(path)), "bbs/index.aspx") {
		r.tip(legacy.TextFromString("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), legacy.TextFromString(""))
	}
}

func (r wapBookActionRun) adminBack() legacy.Text {
	t := legacy.TextFromString
	return concatWAPGateText(t("bbs/book_view_admin.aspx?siteid="), r.base.SiteID, t("&amp;classid="), r.base.ClassID, t("&amp;lpage="), *r.lpage, t("&amp;id="), *r.id)
}

func (r wapBookActionRun) bookBack() legacy.Text {
	t := legacy.TextFromString
	return concatWAPGateText(t("bbs/book_view.aspx?siteid="), r.base.SiteID, t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")), t("&amp;id="), wapBookActionNumber(r.bookNumber("id")), t("&amp;lpage="), *r.lpage)
}

func (r wapBookActionRun) manager() {
	admin, back := r.classText("adminusername"), r.adminBack()
	if r.p.CheckManager == nil {
		panic(wapBookActionFailure{r.pending("CheckManagerLvl(string,string,string)")})
	}
	wapBookActionMust(true, r.p.CheckManager(legacy.TextFromString("04"), admin, back))
}

func (r wapBookActionRun) model(instance legacy.Text) {
	if r.p.NewBLL == nil {
		panic(wapBookActionFailure{r.pending("new wap_bbs_BLL")})
	}
	bll := wapBookActionMust(r.p.NewBLL(instance))
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(*r.id))
	if wapNullModelReference(bll) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.GetModel == nil {
		panic(wapBookActionFailure{r.pending("wap_bbs_BLL.GetModel")})
	}
	*r.book = wapBookActionMust(r.p.GetModel(bll, id))
}

func (r wapBookActionRun) clear() {
	for _, prefix := range []string{"bbs", "bbsTop"} {
		key := concatWAPGateText(legacy.TextFromString(prefix), r.base.SiteID, r.base.ClassID)
		if r.p.ClearCache == nil {
			panic(wapBookActionFailure{r.pending("WapTool.ClearDataBBS")})
		}
		wapBookActionMust(true, r.p.ClearCache(key))
	}
}

func (r wapBookActionRun) userText() legacy.Text {
	model := r.base.User
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.UserText == nil {
		panic(wapBookActionFailure{r.pending("userVo.nickname")})
	}
	return wapBookActionMust(r.p.UserText(model, "nickname"))
}

func (r wapBookActionRun) userID() legacy.Text {
	model := r.base.User
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.UserNumber == nil {
		panic(wapBookActionFailure{r.pending("userVo.userid")})
	}
	return wapBookActionNumber(wapBookActionMust(r.p.UserNumber(model, "userid")))
}

func (r wapBookActionRun) date(short bool) legacy.Text {
	if r.p.Now == nil {
		panic(wapBookActionFailure{r.pending("DateTime.Now")})
	}
	now := wapBookActionMust(r.p.Now())
	format := r.p.FormatGeneral
	if short {
		format = r.p.FormatShort
	}
	if format == nil {
		panic(wapBookActionFailure{r.pending("DateTime formatting")})
	}
	return wapBookActionMust(format(now))
}

func (r wapBookActionRun) write(build func() legacy.Text) {
	owner := r.base.BLL
	source := build()
	if wapNullModelReference(owner) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.UpdateSQL == nil {
		panic(wapBookActionFailure{r.pending("MainBll.UpdateSQL")})
	}
	wapBookActionMust(true, r.p.UpdateSQL(owner, source))
}

func (r wapBookActionRun) mutation(action func(), errorOut *legacy.Text) error {
	mutationErr := func() (err error) {
		defer wapBookActionRecover(&err)
		action()
		return nil
	}()
	if mutationErr == nil {
		return nil
	}
	if errors.Is(mutationErr, ErrWAPBookEndPending) || errors.Is(mutationErr, ErrWAPBookDownPending) || errors.Is(mutationErr, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(mutationErr, r.p.IsPending) {
		return mutationErr
	}
	if r.p.ExceptionText == nil {
		return r.pending("Exception.ToString")
	}
	value, err := r.p.ExceptionText(mutationErr)
	if err != nil {
		return err
	}
	*errorOut = value
	return nil
}

func LoadWAPBookEndPage(s *WAPBookEndState, p WAPBookEndPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBookActionRun{s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, WAPBookLockPageSteps{
		RequestValue: p.RequestValue, NewBLL: p.NewBLL, GetModel: p.GetModel, Lower: p.Lower, ShowTip: p.ShowTip,
		CheckManager: p.CheckManager, ClearCache: p.ClearCache, UpdateSQL: p.UpdateSQL, Now: p.Now,
		FormatShort: p.FormatShort, FormatGeneral: p.FormatGeneral, UserText: p.UserText, UserNumber: p.UserNumber,
		ExceptionText: p.ExceptionText, IsPending: p.IsPending, ClassText: p.ClassText, BookText: p.BookText, BookNumber: p.BookNumber,
	}, wapBookEndPending}
	t, cat := legacy.TextFromString, concatWAPGateText
	r.column()
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"tops", &s.Tops}, {"whylock", &s.WhyLock}} {
		r.request(field.name, field.out)
	}
	if s.WhyLock == nil {
		return legacy.ErrCLRNullString
	}
	s.WhyLock = s.WhyLock.Replace("|", "")
	user := s.UserID
	back := cat(t("bbs/book_view_admin.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage)
	if p.IsLogin == nil {
		return wapBookEndPending("IsLogin")
	}
	wapBookActionMust(true, p.IsLogin(user, back))
	if p.NeedPassWordToAdmin == nil {
		return wapBookEndPending("needPassWordToAdmin")
	}
	wapBookActionMust(true, p.NeedPassWordToAdmin())
	r.model(s.InstanceName)
	// Returning tips jump straight to author/manager checking. They do not
	// fall through to the subsequent validation branches in the original CFG.
	if s.Book == nil {
		r.tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""))
	} else if r.bookNumber("ischeck") == 1 {
		r.tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), t(""))
	} else if !slices.Equal(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
		r.tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""))
	} else if r.bookNumber("islock") == 1 {
		r.tip(t("\u6b64\u8d34\u5df2\u9501\uff01"), r.bookBack())
	}
	user = s.UserID
	pub := r.bookText("book_pub")
	if pub == nil {
		return legacy.ErrCLRNullString // Original book_pub.ToString().
	}
	if !slices.Equal(user, pub) {
		r.manager()
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	r.clear()
	return r.mutation(func() {
		setting := textEqual(s.Tops, "2")
		if !setting {
			r.manager() // Original repeats this inside try, including for authors.
		}
		current := r.bookNumber("islock")
		if setting && current == 2 || !setting && current == 0 {
			s.INFO = t("ERR")
			return
		}
		if setting {
			s.WhyLock = cat(t("{"), r.userText(), t("(ID"), r.userID(), t(")\u7ed3\u675f\u539f\u56e0:"), s.WhyLock, r.date(true), t("}<br/>"))
		} else {
			s.WhyLock = cat(t("{"), r.userText(), t("(ID"), r.userID(), t(")\u89e3\u9664\u7ed3\u675f\u8d34\u5b50"), r.date(true), t("}<br/>"))
		}
		s.WhyLock = cat(s.WhyLock, r.bookText("whylock"))
		value := "0"
		if setting {
			value = "2"
		}
		r.write(func() legacy.Text {
			return cat(t("update wap_bbs set islock="+value+",whylock='"), s.WhyLock, t("' where userid="), s.SiteID, t(" and  id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))))
		})
		title := r.bookText("book_title")
		if title == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		title = title.Replace("[", "\uff3b").Replace("]", "\uff3d")
		message, operation := "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7ed3\u675f!", "\u53d6\u6d88\u7ed3\u675f"
		if setting {
			message, operation = "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u88ab\u7ed3\u675f", "\u7ed3\u675f"
		}
		r.write(func() legacy.Text {
			return cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
				t("','"+message+"','\u8bbe\u7f6e\u65f6\u95f4\uff1a"), r.date(false), t("[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid="), s.SiteID,
				t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")), t("&amp;id="), s.ID, t("&amp;sid=[sid]]"), title, t("[/url]',"), r.bookText("book_pub"), t(",0)"))
		})
		r.write(func() legacy.Text {
			log := cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
				t("',0,'\u7528\u6237ID:"), s.UserID, t(operation+"\u7528\u6237ID:"), r.bookText("book_pub"), t("\u53d1\u8868\u7684ID="), s.ID, t("\u4e3b\u9898:"), title)
			if setting {
				log = cat(log, t("  \u539f\u56e0:"), s.WhyLock)
			}
			return cat(log, t("','"), s.IP, t("')"))
		})
		s.INFO = t("OK")
	}, &s.ERROR)
}
