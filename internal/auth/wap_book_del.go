package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookDelPending = errors.New("original Book_View_del dependency is pending")

func wapBookDelPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPBookDelPending, name) }

type WAPBookDelState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, Sub, Why legacy.Text
	Book                                                   *WAPBBSModel
}

type wapBookDelConstructorHooks struct {
	Store func(*WAPBookDelState, string, any) error
	Base  func(*WAPBookDelState) (*WAPLoadBodyState, error)
}

func NewWAPBookDelState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookDelState, error) {
	return newWAPBookDelState(config, nil)
}

func newWAPBookDelState(config func(legacy.Text) (legacy.Text, error), h *wapBookDelConstructorHooks) (*WAPBookDelState, error) {
	s := &WAPBookDelState{}
	if config == nil {
		return s, wapBookDelPending("GetAppString(InstanceName)")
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
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"sub", &s.Sub}, {"why", &s.Why}} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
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

type WAPBookDelPageSteps struct {
	WAPBookEndPageSteps
	SiteText                   func(any, string) (legacy.Text, error)
	MoneyRegular, LevelRegular func(legacy.Text, int32) (int64, error)
	SiteDefault                func(legacy.Text, int32) (legacy.Text, error)
	ManagerAllowed             func(legacy.Text, legacy.Text) (bool, error)
	Lang                       func(legacy.Text) (legacy.Text, error)
	ClearTemp                  func(legacy.Text) error
}

func LoadWAPBookDel(s *WAPBookDelState, base WAPHomepageSteps, page WAPBookDelPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookDelPage(s, page)
}

type wapBookDelRun struct {
	wapBookActionRun
	p WAPBookDelPageSteps
}

func (r wapBookDelRun) lower(value legacy.Text) legacy.Text {
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	fn := r.p.Lower
	if fn == nil {
		fn = legacy.CLRLowerZhCN
	}
	return wapBookActionMust(fn(value))
}

func (r wapBookDelRun) author() bool {
	user := r.base.UserID
	pub := r.bookText("book_pub")
	if pub == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return slices.Equal(user, pub)
}

func (r wapBookDelRun) siteText(name string) legacy.Text {
	model := r.base.Site
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.SiteText == nil {
		panic(wapBookActionFailure{r.pending("siteVo." + name)})
	}
	return wapBookActionMust(r.p.SiteText(model, name))
}

func (r wapBookDelRun) regular(level bool) int64 {
	name, read := "moneyregular", r.p.MoneyRegular
	if level {
		name, read = "lvlRegular", r.p.LevelRegular
	}
	value := r.siteText(name)
	if read == nil {
		panic(wapBookActionFailure{r.pending("WapTool regular " + name)})
	}
	return wapBookActionMust(read(value, 0))
}

func (r wapBookDelRun) managerAllowed() bool {
	model := r.base.User
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.UserText == nil {
		panic(wapBookActionFailure{r.pending("userVo.managerlvl")})
	}
	allow := wapBookActionMust(r.p.UserText(model, "managerlvl"))
	admin := r.classText("adminusername")
	if r.p.ManagerAllowed == nil {
		panic(wapBookActionFailure{r.pending("CheckManagerLvl(string,string)")})
	}
	return wapBookActionMust(r.p.ManagerAllowed(allow, admin))
}

func LoadWAPBookDelPage(s *WAPBookDelState, p WAPBookDelPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	common := WAPBookLockPageSteps{
		RequestValue: p.RequestValue, NewBLL: p.NewBLL, GetModel: p.GetModel, Lower: p.Lower, ShowTip: p.ShowTip,
		CheckManager: p.CheckManager, ClearCache: p.ClearCache, UpdateSQL: p.UpdateSQL, Now: p.Now,
		FormatShort: p.FormatShort, FormatGeneral: p.FormatGeneral, UserText: p.UserText, UserNumber: p.UserNumber,
		ExceptionText: p.ExceptionText, ClassText: p.ClassText, BookText: p.BookText, BookNumber: p.BookNumber,
	}
	common.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPBookDelPending) || p.IsPending != nil && p.IsPending(err)
	}
	r := wapBookDelRun{wapBookActionRun{s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, common, wapBookDelPending}, p}
	t, cat := legacy.TextFromString, concatWAPGateText
	r.column()
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"sub", &s.Sub}, {"why", &s.Why}} {
		r.request(field.name, field.out)
	}
	if textEqual(r.lower(s.Action), "del_1") {
		s.Action, s.Sub = t("godel"), t("1")
	} else if textEqual(r.lower(s.Action), "del_2") {
		s.Action, s.Sub = t("godel"), t("2")
	} else if textEqual(r.lower(s.Action), "del_3") {
		s.Action, s.Sub = t("godel"), t("0")
	}
	user := s.UserID
	back := cat(t("bbs/book_view_admin.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage)
	if p.IsLogin == nil {
		return wapBookDelPending("IsLogin")
	}
	wapBookActionMust(true, p.IsLogin(user, back))
	if p.NeedPassWordToAdmin == nil {
		return wapBookDelPending("needPassWordToAdmin")
	}
	wapBookActionMust(true, p.NeedPassWordToAdmin())
	r.model(s.InstanceName)
	// All initial returning tips jump to the final existence branch. Ended
	// posts and the model's site userid have no admission check on this page.
	if s.Book == nil {
		r.tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""))
	} else if r.bookNumber("ischeck") == 1 {
		r.tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), t(""))
	} else if !slices.Equal(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
		r.tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""))
	} else if r.bookNumber("islock") == 1 {
		r.tip(t("\u6b64\u8d34\u5df2\u9501\uff01"), r.bookBack())
	}
	notDeleted := false
	if s.Book != nil {
		notDeleted = s.Book == nil || r.bookNumber("ischeck") != 2
	}
	if !notDeleted {
		if p.Lang == nil {
			return wapBookDelPending("GetLang")
		}
		message := wapBookActionMust(p.Lang(t("\u5df2\u5220\u9664|\u5df2\u5220\u9664|Not Exist")))
		r.tip(message, cat(t("bbs/book_list.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage))
	}
	if !r.author() {
		r.manager()
	} else if !r.managerAllowed() {
		version := r.siteText("Version")
		if p.SiteDefault == nil {
			return wapBookDelPending("WapTool.GetSiteDefault")
		}
		if textEqual(wapBookActionMust(p.SiteDefault(version, 26)), "1") {
			r.tip(t("\u7ad9\u957f\u5df2\u5173\u95ed\u6b64\u529f\u80fd\uff01"), r.adminBack())
		}
	}
	if !textEqual(s.Action, "godel") {
		return nil
	}
	return r.mutation(func() {
		r.write(func() legacy.Text {
			return cat(t("update wap_bbs set ischeck=2 where userid="), s.SiteID, t(" and id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))))
		})
		r.write(func() legacy.Text {
			return cat(t("update [class] set total=total-1 where classid="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ClassID))))
		})
		money, level := r.regular(false), r.regular(true)
		if r.author() {
			money *= 2
			level *= 2
		} else if textEqual(s.Sub, "2") {
			money *= 2
			level *= 2
		} else if textEqual(s.Sub, "0") {
			money, level = 0, 0
		}
		// The normalized local title is unused by the original notification and
		// log, but its null/Replace exception still precedes the user UPDATE.
		title := r.bookText("book_title")
		if title == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		_ = title.Replace("[", "\uff3b").Replace("]", "\uff3d")
		r.write(func() legacy.Text {
			return cat(t("update [user] set money=money -"), wapBookActionNumber(money), t(",expR=expR-"), wapBookActionNumber(level), t(" where siteid="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))), t(" and userid="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(r.bookText("book_pub")))))
		})
		text := t("")
		if r.author() {
			s.Why = t("\u81ea\u5df1\u5220\u9664\u81ea\u5df1\u8d34\u5b50\uff01")
			text = s.Why
		}
		r.write(func() legacy.Text {
			return cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname, t("','\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u5220\u9664\uff0c\u6263\u9664:"), wapBookActionNumber(money), t("\u4e2a\u5e01\uff0c\u6263\u9664:"), wapBookActionNumber(level), t("\u4e2a\u7ecf\u9a8c','"), text, t("[br]\u5220\u9664\u65f6\u95f4\uff1a"), r.date(false), t("[br]\u8bba\u575b\u4e3b\u9898:"), r.bookText("book_title"), t("[br]\u5220\u8d34\u7406\u7531:"), s.Why, t("',"), r.bookText("book_pub"), t(",0)"))
		})
		r.write(func() legacy.Text {
			return cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname, t("',0,'\u7528\u6237ID:"), s.UserID, t("\u5220\u9664\u7528\u6237ID:"), r.bookText("book_pub"), t("\u53d1\u8868\u7684ID="), s.ID, t("\u4e3b\u9898:"), r.bookText("book_title"), t("','"), s.IP, t("')"))
		})
		s.INFO = t("OK")
		r.clear()
		key := cat(t("bbsTotal"), s.SiteID, s.ClassID)
		if p.ClearTemp == nil {
			panic(wapBookActionFailure{wapBookDelPending("WapTool.ClearDataTemp")})
		}
		wapBookActionMust(true, p.ClearTemp(key))
	}, &s.ERROR)
}
