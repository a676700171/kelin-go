package auth

import (
	"errors"
	"fmt"
	"kelin-go/internal/legacy"
	"strconv"
)

var ErrWAPBookAddPending = errors.New("original Book_View_add dependency is pending")

func wapBookAddPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPBookAddPending, name) }

func wapBookAddFacePending(err error) bool {
	return errors.Is(err, ErrWAPBookAddPending) || errors.Is(err, ErrWAPLoadInputPending) ||
		errors.Is(err, ErrWAPBootstrapPending) || errors.Is(err, ErrWAPLoadClassPending) ||
		errors.Is(err, ErrWAPLoadDefaultsPending) || errors.Is(err, ErrWAPLoadBodyPending) ||
		errors.Is(err, ErrWAPRequestValuePending)
}

type WAPBookAddState struct {
	*WAPLoadBodyState
	InstanceName, CheckBBSCount                                             legacy.Text
	BBS                                                                     *WAPBBSModel
	Action, Page, INFO, ERROR, BookTitle, BookContent                       legacy.Text
	Face, SType, ViewType, ViewMoney, ReShow, SendMoney                     legacy.Text
	Faces, FaceImages, Types                                                []legacy.Text
	IsAdmin                                                                 bool
	GetID                                                                   int64
	GetMoney, GetExpr, NeedPasswordFlag, NeedPassword, TitleMax, ContentMax legacy.Text
	HTML                                                                    *legacy.Text
}
type wapBookAddConstructorHooks struct {
	Store func(*WAPBookAddState, string, any) error
	Base  func(*WAPBookAddState) (*WAPLoadBodyState, error)
}

func NewWAPBookAddState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookAddState, error) {
	return newWAPBookAddState(config, nil)
}
func newWAPBookAddState(config func(legacy.Text) (legacy.Text, error), h *wapBookAddConstructorHooks) (*WAPBookAddState, error) {
	s := &WAPBookAddState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}}
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	for _, v := range []struct {
		name, key string
		out       *legacy.Text
	}{{"a", "InstanceName", &s.InstanceName}, {"KL_CheckBBSCount", "KL_CheckBBSCount", &s.CheckBBSCount}} {
		if config == nil {
			return s, wapBookAddPending("GetAppString")
		}
		value, err := config(legacy.TextFromString(v.key))
		if err != nil {
			return s, err
		}
		*v.out = value
		if err := store(v.name, value); err != nil {
			return s, err
		}
	}
	s.BBS = NewWAPBBSModel()
	if err := store("bbsVo", s.BBS); err != nil {
		return s, err
	}
	for _, v := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"page", &s.Page}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"book_title", &s.BookTitle}, {"book_content", &s.BookContent}, {"face", &s.Face}, {"stype", &s.SType}, {"viewtype", &s.ViewType}, {"viewmoney", &s.ViewMoney}, {"reshow", &s.ReShow}, {"sendmoney", &s.SendMoney}} {
		*v.out = legacy.TextFromString("")
		if err := store(v.name, *v.out); err != nil {
			return s, err
		}
	}
	s.IsAdmin = false
	if err := store("isadmin", false); err != nil {
		return s, err
	}
	for _, v := range []struct {
		name, value string
		out         *legacy.Text
	}{{"getmoney", "0", &s.GetMoney}, {"getexpr", "0", &s.GetExpr}, {"needpwFlag", "", &s.NeedPasswordFlag}, {"needpw", "", &s.NeedPassword}, {"titlemax", "0", &s.TitleMax}, {"contentmax", "0", &s.ContentMax}} {
		*v.out = legacy.TextFromString(v.value)
		if err := store(v.name, *v.out); err != nil {
			return s, err
		}
	}
	empty := legacy.TextFromString("")
	s.HTML = &empty
	if err := store("strhtml", s.HTML); err != nil {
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

type WAPBookAddPageSteps struct {
	RequestValue                 func(legacy.Text) (legacy.Text, error)
	ArrayPart                    func(legacy.Text, uint16, int) (legacy.Text, error)
	Lower                        func(legacy.Text) (legacy.Text, error)
	IndexOf                      WAPCultureIndexOf
	IsNumeric                    func(legacy.Text) (bool, error)
	SiteDefault                  func(legacy.Text, int32) (legacy.Text, error)
	ShowTip, IsLogin             func(legacy.Text, legacy.Text) error
	CheckManager, IsCheckManager func(legacy.Text, legacy.Text) (bool, error)
	IsUserManager                func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	MyID                         func(legacy.Text, legacy.Text) (legacy.Text, error)
	CardIDNames                  func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	RegistrationMinutes          func(*WAPBookAddState) (int64, error)
	Friends                      func(*WAPBookAddState, int64, int64) (legacy.Text, error)
	// This callback is the earliest GetRequestValue(book_title) boundary,
	// not a completed submit. Missing implementation stays explicit pending.
	Submit       func(*WAPBookAddState) error
	Visit        func(legacy.Text) error
	ClassText    func(*WAPClassModel, string) (legacy.Text, error)
	ClassSetText func(*WAPClassModel, string, legacy.Text) error
	User         WAPBodyUserSteps
	IsPending    func(error) bool
}

func LoadWAPBookAdd(s *WAPBookAddState, base WAPHomepageSteps, page WAPBookAddPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	page.User = base.Body.User
	return LoadWAPBookAddPage(s, page)
}

type wapBookAddFailure struct{ err error }

func addMust[T any](value T, err error) T {
	if err != nil {
		panic(wapBookAddFailure{err})
	}
	return value
}
func addCall(err error) {
	if err != nil {
		panic(wapBookAddFailure{err})
	}
}
func LoadWAPBookAddPage(s *WAPBookAddState, p WAPBookAddPageSteps) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(wapBookAddFailure); ok {
				err = f.err
			} else {
				panic(r)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	ct := func(name string) legacy.Text {
		if s.Class == nil {
			panic(wapBookAddFailure{legacy.ErrCLRNullString})
		}
		if p.ClassText != nil {
			return addMust(p.ClassText(s.Class, name))
		}
		switch name {
		case "typePath":
			return s.Class.TypePath
		case "smallimg":
			return s.Class.SmallImg
		case "adminusername":
			return s.Class.Admin
		case "bbsFace":
			return s.Class.BBSFace
		case "bbsType":
			return s.Class.BBSType
		}
		panic(wapBookAddFailure{wapBookAddPending("class property " + name)})
	}
	ut := func(model any, name string) legacy.Text {
		if p.User.UserText == nil {
			panic(wapBookAddFailure{wapBookAddPending("user/site property " + name)})
		}
		return addMust(p.User.UserText(model, name))
	}
	array := func(v legacy.Text, n int) legacy.Text {
		if p.ArrayPart == nil {
			panic(wapBookAddFailure{wapBookAddPending("getArryString")})
		}
		return addMust(p.ArrayPart(v, '|', n))
	}
	tip := func(message, url legacy.Text) {
		if p.ShowTip == nil {
			panic(wapBookAddFailure{wapBookAddPending("ShowTipInfo")})
		}
		addCall(p.ShowTip(message, url))
	}
	index := func(v, q legacy.Text) int {
		if p.IndexOf == nil {
			panic(wapBookAddFailure{wapBookAddPending("String.IndexOf")})
		}
		return addMust(p.IndexOf(v, q))
	}
	manager := func(check func(legacy.Text, legacy.Text) (bool, error), allow legacy.Text) bool {
		if check == nil {
			panic(wapBookAddFailure{wapBookAddPending("manager helper")})
		}
		return addMust(check(allow, ct("adminusername")))
	}
	back := func(path string) legacy.Text {
		return concatWAPGateText(t(path+"?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page)
	}
	if !textEqual(s.ClassID, "0") {
		if p.Lower == nil {
			return wapBookAddPending("ToLower")
		}
		if !textEqual(addMust(p.Lower(ct("typePath"))), "bbs/index.aspx") {
			tip(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t(""))
		}
	}
	if p.RequestValue == nil {
		return wapBookAddPending("GetRequestValue")
	}
	s.Action = addMust(p.RequestValue(t("action")))
	s.Page = addMust(p.RequestValue(t("page")))
	s.NeedPasswordFlag = array(ut(s.Site, "Version"), 31)
	if textEqual(array(ct("smallimg"), 2), "1") && !manager(p.CheckManager, t("04")) {
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		tip(t("\u53d1\u8d34\u529f\u80fd\u5df2\u5173\u95ed\uff01\u3010\u7248\u52a1\u3011\u2192\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u3011\u4e2d\u8bbe\u7f6e\u3002"), concatWAPGateText(t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid="), t(strconv.FormatInt(s.Class.ParentID, 10))))
	}
	// This catch encloses only the original face/type parsing. Completed model
	// and array stores survive CLR failures; migration dependencies do not hide.
	faceErr := func() (e error) {
		defer func() {
			if r := recover(); r != nil {
				if f, ok := r.(wapBookAddFailure); ok {
					e = f.err
				} else {
					panic(r)
				}
			}
		}()
		set := func(name string, v legacy.Text) {
			if p.ClassSetText != nil {
				addCall(p.ClassSetText(s.Class, name, v))
				return
			}
			if name == "bbsFace" {
				s.Class.BBSFace = v
			} else {
				s.Class.BBSType = v
			}
		}
		ensure := func(name string) {
			v := ct(name)
			if v == nil {
				panic(wapBookAddFailure{legacy.ErrCLRNullString})
			}
			found := false
			for _, unit := range v {
				found = found || unit == '_'
			}
			if !found {
				set(name, t("_"))
			}
		}
		part := func(name string, at int) legacy.Text {
			v := ct(name)
			if v == nil {
				panic(wapBookAddFailure{legacy.ErrCLRNullString})
			}
			parts := splitUnits(v, '_')
			if at >= len(parts) {
				panic(wapBookAddFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
			}
			return parts[at]
		}
		ensure("bbsFace")
		s.Faces = splitUnits(part("bbsFace", 0), '|')
		s.FaceImages = splitUnits(part("bbsFace", 1), '|')
		ensure("bbsType")
		s.Types = splitUnits(part("bbsType", 0), '|')
		return nil
	}()
	if faceErr != nil && (wapBookAddFacePending(faceErr) || p.IsPending != nil && p.IsPending(faceErr)) {
		return faceErr
	}
	if !textEqual(array(ct("smallimg"), 11), "1") {
		if p.IsLogin == nil {
			return wapBookAddPending("IsLogin")
		}
		addCall(p.IsLogin(s.UserID, back("bbs/book_view_add.aspx")))
	}
	levels := array(ct("smallimg"), 27)
	if levels == nil {
		return legacy.ErrCLRNullString
	}
	if len(levels.Trim()) != 0 {
		levels = concatWAPGateText(t("|"), levels, t("|"))
		if !manager(p.IsCheckManager, t("|00|01|03|04|")) {
			if p.User.UserNumber == nil {
				return wapBookAddPending("SessionTimeout")
			}
			id := addMust(p.User.UserNumber(s.User, "SessionTimeout"))
			if index(levels, t("|"+strconv.FormatInt(id, 10)+"|")) < 0 {
				if p.MyID == nil || p.CardIDNames == nil {
					return wapBookAddPending("membership level names")
				}
				message := concatWAPGateText(t("\u6211\u5f53\u524d\u7684\u7528\u6237\u7ea7\u522b\uff1a"), addMust(p.MyID(ut(s.User, "idname"), s.Lang)), t(" \u4e0d\u5141\u8bb8\u53d1\u8d34\u3002<br/>\u5141\u8bb8\u53d1\u8d34\u7528\u6237\u7ea7\u522b\u4e3a\uff1a"), addMust(p.CardIDNames(s.SiteID, levels, s.Lang)))
				tip(message, back("bbs/book_list.aspx"))
			}
		}
	}
	if p.SiteDefault == nil || p.IsNumeric == nil {
		return wapBookAddPending("site registration setting")
	}
	wait := addMust(p.SiteDefault(ut(s.Site, "Version"), 14))
	if !addMust(p.IsNumeric(wait)) {
		wait = t("0")
	}
	minutes := addMust(legacy.ParseCLRInt64ZhCN(wait))
	if minutes > 0 {
		if p.RegistrationMinutes == nil {
			return wapBookAddPending("WapTool.DateDiff MM")
		}
		elapsed := addMust(p.RegistrationMinutes(s))
		if elapsed < minutes {
			tip(t("\u8bf7\u518d\u8fc7:"+strconv.FormatInt(minutes-elapsed, 10)+"\u5206\u949f\u624d\u80fd\u53d1\u8d34\uff01"), back("bbs/book_list.aspx"))
		}
	}
	if textEqual(s.ClassID, "0") {
		tip(t("\u65e0\u6b64\u680f\u76eeID"), t(""))
	}
	if p.IsUserManager == nil {
		return wapBookAddPending("IsUserManager")
	}
	s.IsAdmin = addMust(p.IsUserManager(s.UserID, ut(s.User, "managerlvl"), ct("adminusername")))
	if textEqual(s.Action, "friends") {
		if p.Friends == nil || p.User.UserNumber == nil {
			return wapBookAddPending("getUserInfoFriends")
		}
		u := addMust(p.User.UserNumber(s.User, "userid"))
		site := addMust(p.User.UserNumber(s.Site, "siteid"))
		s.BookContent = addMust(p.Friends(s, u, site))
		if textEqual(s.Ver, "1") {
			if s.BookContent == nil {
				return legacy.ErrCLRNullString
			}
			s.BookContent = s.BookContent.Replace("\n", "[br]")
		}
	}
	if textEqual(s.Action, "gomod") {
		if p.Submit == nil {
			return wapBookAddPending("GetRequestValue(book_title) submit continuation")
		}
		return p.Submit(s)
	}
	if textEqual(s.INFO, "WAITING") {
		if p.Visit == nil {
			return wapBookAddPending("VisiteCount")
		}
		return p.Visit(t("\u53d1\u8868\u65b0\u8d34\u3002"))
	}
	return nil
}
