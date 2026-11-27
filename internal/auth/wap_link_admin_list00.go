package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPLinkAdminList00State struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, LinkTOP, Condition, ERROR, Key, IsCheck, ToSiteID legacy.Text
	List                                                                             []*WAPLinkModel
	HTML                                                                             *WAPTextBuffer
	KK, Index, Total, PageSize, CurrentPage                                          int64
}

func NewWAPLinkAdminList00State(instance legacy.Text) *WAPLinkAdminList00State {
	x := legacy.TextFromString
	return &WAPLinkAdminList00State{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), LinkURL: x(""), LinkTOP: x(""), Condition: x(""), ERROR: x(""), Key: x(""), IsCheck: x(""), ToSiteID: x(""),
		HTML: &WAPTextBuffer{Text: x("")}, KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPLinkSuperAdminSteps struct {
	IsLogin           func(legacy.Text, legacy.Text) error
	URLtoWAP, GetLang func(legacy.Text) (legacy.Text, error)
	ShowTip           func(legacy.Text, legacy.Text) error
	NeedPassword      func() error
}

// A returning ShowTip still proceeds to the original password call.
func CheckWAPLinkSuperAdmin(userid, lvl, back legacy.Text, p WAPLinkSuperAdminSteps) (err error) {
	defer wapBookActionRecover(&err)
	wapLinkNeed(p.IsLogin != nil, "IsCheckSuperAdmin IsLogin")
	wapBookActionMustError(p.IsLogin(userid, back))
	if !textEqual(lvl, "00") {
		wapLinkNeed(p.URLtoWAP != nil, "IsCheckSuperAdmin URLtoWAP")
		back = wapBookActionMust(p.URLtoWAP(back))
		wapLinkNeed(p.GetLang != nil, "IsCheckSuperAdmin GetLang")
		message := wapBookActionMust(p.GetLang(legacy.TextFromString("\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!")))
		wapLinkNeed(p.ShowTip != nil, "IsCheckSuperAdmin ShowTipInfo")
		wapBookActionMustError(p.ShowTip(message, back))
	}
	wapLinkNeed(p.NeedPassword != nil, "IsCheckSuperAdmin needPassWordToAdmin")
	return p.NeedPassword()
}

type WAPLinkAdminList00PageSteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	UserText              func(any, string) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	SuperAdmin            func(legacy.Text, legacy.Text, legacy.Text) error
	ClassText             func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber           func(*WAPClassModel, string) (int64, error)
	SetClassText          func(*WAPClassModel, string, legacy.Text) error
	SetClassNumber        func(*WAPClassModel, string, int64) error
	SiteNumber            func(any, string) (int64, error)
	Trim                  func(legacy.Text) (legacy.Text, error)
	NewLink               func(legacy.Text) (any, error)
	GetListCount          func(any, legacy.Text) (int32, error)
	ListVo                func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPLinkModel, error)
	MainBLL               func(*WAPLinkAdminList00State) (any, error)
	UpdateSQL             func(any, legacy.Text) (int64, error)
	ParseInt64            func(legacy.Text) (int64, error)
	Int64Text             func(int64) (legacy.Text, error)
	ConvertInt32          func(int64) (int32, error)
	CheckFunction         func(legacy.Text, int64) error
	CheckCurrentPage      func(int64, int64, int64) (int64, error)
	LinkTOP, Link         func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	SetTotal              func(legacy.Text, legacy.Text, int64) error
	URLEncode             func(legacy.Text) (legacy.Text, error)
	ExceptionString       func(error) (legacy.Text, error)
	ErrorToString         func(legacy.Text) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
}

func LoadWAPLinkAdminList00(s *WAPLinkAdminList00State, base WAPHomepageSteps, p WAPLinkAdminList00PageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkAdminList00Page(s, p)
}

func LoadWAPLinkAdminList00Page(s *WAPLinkAdminList00State, p WAPLinkAdminList00PageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapLinkAdminList00Run{s, p}
	r.valid()
	s.Action = r.request("action")
	userid := s.UserID
	model := s.User
	if wapNullModelReference(model) {
		return legacy.ErrCLRNullString
	}
	getter := p.UserText
	if getter == nil {
		getter = WAPUserModelAccessors().UserText
	}
	lvl := wapBookActionMust(getter(model, "managerlvl"))
	r.need(p.Query != nil, "GetUrlQueryString")
	back := wapBookActionMust(p.Query())
	r.need(p.SuperAdmin != nil, "IsCheckSuperAdmin")
	r.call(p.SuperAdmin(userid, lvl, back))
	action := s.Action
	if textEqual(action, "gocheck") || textEqual(action, "gocheckall") {
		return r.update(textEqual(action, "gocheckall"))
	}
	return ShowWAPLinkAdminList00(s, p)
}

type wapLinkAdminList00Run struct {
	s *WAPLinkAdminList00State
	p WAPLinkAdminList00PageSteps
}

func (r wapLinkAdminList00Run) valid() {
	if r.s == nil || r.s.WAPLoadBodyState == nil || r.s.SIDReadState == nil {
		r.call(legacy.ErrCLRNullString)
	}
}
func (r wapLinkAdminList00Run) need(ok bool, stage string) {
	wapLinkNeed(ok, "admin_userlistWAP00 "+stage)
}
func (r wapLinkAdminList00Run) call(err error) { wapBookActionMustError(err) }
func (r wapLinkAdminList00Run) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue("+name+")")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}
func (r wapLinkAdminList00Run) parse(value legacy.Text) int64 {
	f := r.p.ParseInt64
	if f == nil {
		f = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(f(value))
}
func (r wapLinkAdminList00Run) number(value int64) legacy.Text {
	f := r.p.Int64Text
	if f == nil {
		f = legacy.FormatCLRMembershipInt64ZhCN
	}
	return wapBookActionMust(f(value))
}
func (r wapLinkAdminList00Run) trim(value legacy.Text) legacy.Text {
	if value == nil {
		r.call(legacy.ErrCLRNullString)
	}
	f := r.p.Trim
	if f == nil {
		f = TrimWAPLinkListText
	}
	return wapBookActionMust(f(value))
}
func (r wapLinkAdminList00Run) classText(model *WAPClassModel, name string) legacy.Text {
	if model == nil {
		r.call(legacy.ErrCLRNullString)
	}
	if r.p.ClassText != nil {
		return wapBookActionMust(r.p.ClassText(model, name))
	}
	return wapBookActionMust(wapIndexClassText(model, name))
}
func (r wapLinkAdminList00Run) classNumber(model *WAPClassModel, name string) int64 {
	if model == nil {
		r.call(legacy.ErrCLRNullString)
	}
	if r.p.ClassNumber != nil {
		return wapBookActionMust(r.p.ClassNumber(model, name))
	}
	if name == "total" {
		return model.Total
	}
	return wapBookActionMust(wapIndexClassNumber(model, name))
}
func (r wapLinkAdminList00Run) setText(model *WAPClassModel, name string, value legacy.Text) {
	if model == nil {
		r.call(legacy.ErrCLRNullString)
	}
	if r.p.SetClassText != nil {
		r.call(r.p.SetClassText(model, name, value))
		return
	}
	switch name {
	case "classname":
		model.Name = value
	case "position":
		model.Position = value
	case "siteimg":
		model.SiteImg = value
	default:
		r.need(false, "class setter "+name)
	}
}
func (r wapLinkAdminList00Run) setNumber(model *WAPClassModel, name string, value int64) {
	if model == nil {
		r.call(legacy.ErrCLRNullString)
	}
	if r.p.SetClassNumber != nil {
		r.call(r.p.SetClassNumber(model, name, value))
		return
	}
	r.need(name == "classid", "class setter "+name)
	model.ClassID = value
}
func (r wapLinkAdminList00Run) caught(err error) error {
	if err == nil || errors.Is(err, ErrWAPLinkPending) || errors.Is(err, ErrWAPClassTotalPending) || wapBookListUnfinished(err, r.p.IsPending) || r.p.IsTerminal != nil && r.p.IsTerminal(err) {
		return err
	}
	if r.p.ExceptionString == nil {
		return fmt.Errorf("%w: admin_userlistWAP00 uncaptured Exception.ToString: %w", ErrWAPLinkPending, err)
	}
	value := wapBookActionMust(r.p.ExceptionString(err))
	r.need(r.p.ErrorToString != nil, "catch ErrorToString")
	value = wapBookActionMust(r.p.ErrorToString(value))
	r.s.ERROR = value
	return nil
}

func ShowWAPLinkAdminList00(s *WAPLinkAdminList00State, p WAPLinkAdminList00PageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapLinkAdminList00Run{s, p}
	r.valid()
	x, cat := legacy.TextFromString, concatWAPGateText
	s.Key = r.request("key")
	s.IsCheck = r.request("ischeck")
	s.ToSiteID = r.request("tositeid")
	s.Condition = x(" 1=1 ")
	if textEqual(s.ToSiteID, "") || textEqual(s.ToSiteID, "0") {
		s.ToSiteID = x("0")
	} else {
		condition := s.Condition
		site := r.parse(s.ToSiteID)
		formatted := r.number(site)
		s.Condition = cat(condition, x(" and userid="), formatted)
	}
	if textEqual(s.ClassID, "0") {
		r.setNumber(s.Class, "classid", 0)
		r.setText(s.Class, "position", x("left"))
		model := s.Class
		name := cat(x("\u7ba1\u7406 \u6240\u6709\u94fe\u63a5\u5185\u5bb9:"), s.Key)
		r.setText(model, "classname", name)
		r.setText(s.Class, "siteimg", x("NetImages/no.gif"))
	} else {
		model := s.Class
		name := r.classText(s.Class, "classname")
		r.setText(model, "classname", cat(x("\u7ba1\u7406 "), name, x(":"), s.Key))
		condition := s.Condition
		class := r.parse(s.ClassID)
		formatted := r.number(class)
		s.Condition = cat(condition, x("  and   book_classid="), formatted, x(" "))
	}
	if !textEqual(r.trim(s.Key), "") {
		s.Condition = cat(s.Condition, x(" and book_title like '%"), s.Key, x("%' "))
	}
	if !textEqual(r.trim(s.IsCheck), "") {
		s.Condition = cat(s.Condition, x(" and ishidden="), s.IsCheck)
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		if wapNullModelReference(s.Site) {
			return legacy.ErrCLRNullString
		}
		getter := p.SiteNumber
		if getter == nil {
			getter = WAPUserModelAccessors().UserNumber
		}
		size := wapBookActionMust(getter(s.Site, "MaxPerPage_Default"))
		convert := p.ConvertInt32
		if convert == nil {
			convert = ConvertWAPLinkListInt32
		}
		s.PageSize = int64(wapBookActionMust(convert(size)))
		r.need(p.NewLink != nil, "new wap_link_BLL")
		owner := wapBookActionMust(p.NewLink(s.InstanceName))
		if !textEqual(r.request("getTotal"), "") {
			s.Total = r.parse(r.request("getTotal"))
		} else {
			if wapNullModelReference(owner) {
				return legacy.ErrCLRNullString
			}
			r.need(p.GetListCount != nil, "GetListCount")
			s.Total = int64(wapBookActionMust(p.GetListCount(owner, s.Condition)))
		}
		if !textEqual(r.request("page"), "") {
			s.CurrentPage = r.parse(r.request("page"))
		}
		r.need(p.CheckFunction != nil, "CheckFunction(lin)")
		r.call(p.CheckFunction(x("lin"), s.CurrentPage))
		check := p.CheckCurrentPage
		if check == nil {
			check = WAPCheckCurrentPage
		}
		s.CurrentPage = wapBookActionMust(check(s.Total, s.PageSize, s.CurrentPage))
		s.Index = s.PageSize * (s.CurrentPage - 1)
		start, site, class, status, destination := s.HTTPStart, s.SiteID, s.ClassID, s.IsCheck, s.ToSiteID
		encode := p.URLEncode
		if encode == nil {
			encode = func(v legacy.Text) (legacy.Text, error) { return x(legacy.URLEncode(v)), nil }
		}
		key := wapBookActionMust(encode(s.Key))
		totalValue, sid := s.Total, s.SID
		total := r.number(totalValue)
		s.LinkURL = cat(s.LinkPaths.URL(start, s.LinkPaths.AdminList00PagePath()), x("?action=class&amp;siteid="), site, x("&amp;classid="), class, x("&amp;ischeck="), status, x("&amp;tositeid="), destination, x("&amp;key="), key, x("&amp;getTotal="), total, x("&amp;sid="), sid)
		top, link := p.LinkTOP, p.Link
		if top == nil {
			top = WAPGetPageLinkShowTOP
		}
		if link == nil {
			link = WAPGetPageLink
		}
		s.LinkTOP = wapBookActionMust(top(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		s.LinkURL = wapBookActionMust(link(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		if s.CurrentPage == 1 {
			classTotal := r.classNumber(s.Class, "total")
			if classTotal != s.Total {
				r.need(p.SetTotal != nil, "WapTool.setTotal")
				r.call(p.SetTotal(s.SiteID, s.ClassID, s.Total))
			}
		}
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		r.need(p.ListVo != nil, "GetListVo")
		s.List = wapBookActionMust(p.ListVo(owner, s.PageSize, s.CurrentPage, s.Condition, x("*"), x("id"), s.Total, 1))
		return nil
	}()
	return r.caught(inner)
}

func (r wapLinkAdminList00Run) update(all bool) (err error) {
	defer wapBookActionRecover(&err)
	var id legacy.Text
	if !all {
		id = r.request("id")
	}
	state := r.request("state")
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		owner := r.s.BLL
		if r.p.MainBLL != nil {
			owner = wapBookActionMust(r.p.MainBLL(r.s))
		}
		first := r.parse(state)
		var second int64
		if all {
			second = r.parse(state)
		} else {
			second = r.parse(id)
		}
		left, right := r.number(first), r.number(second)
		x, cat := legacy.TextFromString, concatWAPGateText
		predicate := " where id="
		if all {
			predicate = " where ishidden <>"
		}
		sql := cat(x("update wap_link set ishidden="), left, x(predicate), right)
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		r.need(r.p.UpdateSQL != nil, "MainBll.UpdateSQL")
		wapBookActionMust(r.p.UpdateSQL(owner, sql))
		return nil
	}()
	if err := r.caught(inner); err != nil {
		return err
	}
	return ShowWAPLinkAdminList00(r.s, r.p)
}
