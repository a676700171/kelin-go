package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

// This is the ordinary allow03 page, not admin_userlistWAP00 or the public list.
type WAPLinkAdminListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, LinkTOP, Condition, ERROR, Key, ToIsHidden legacy.Text
	List                                                                      []*WAPLinkModel
	HTML                                                                      *WAPTextBuffer
	KK, Index, Total, PageSize, CurrentPage                                   int64
}

func NewWAPLinkAdminListState(instance legacy.Text) *WAPLinkAdminListState {
	x := legacy.TextFromString
	return &WAPLinkAdminListState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), LinkURL: x(""), LinkTOP: x(""), Condition: x(""), ERROR: x(""), Key: x(""), ToIsHidden: x(""),
		HTML: &WAPTextBuffer{Text: x("")}, KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPLinkAdminListPageSteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	Manager               func(legacy.Text, legacy.Text, legacy.Text) error
	ClassText             func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber           func(*WAPClassModel, string) (int64, error)
	SetClassText          func(*WAPClassModel, string, legacy.Text) error
	SetClassNumber        func(*WAPClassModel, string, int64) error
	SiteNumber            func(any, string) (int64, error)
	Trim                  func(legacy.Text) (legacy.Text, error)
	NewLink               func(legacy.Text) (any, error)
	GetListCount          func(any, legacy.Text) (int32, error)
	ListVo                func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPLinkModel, error)
	MainBLL               func(*WAPLinkAdminListState) (any, error)
	UpdateSQL             func(any, legacy.Text) error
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

func LoadWAPLinkAdminList(s *WAPLinkAdminListState, base WAPHomepageSteps, p WAPLinkAdminListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkAdminListPage(s, p)
}

func LoadWAPLinkAdminListPage(s *WAPLinkAdminListState, p WAPLinkAdminListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapLinkAdminListRun{s, p}
	r.valid()
	s.Action = r.request("action")
	admin := r.classText(s.Class, "adminusername")
	back := r.query()
	r.need(p.Manager != nil, "CheckManagerLvl(03)")
	r.call(p.Manager(legacy.TextFromString("03"), admin, back))
	switch s.Action.String() {
	case "godel":
		return nil
	case "gocheck", "gotop", "gogood", "gocheckall":
		return r.update(s.Action.String())
	default:
		return ShowWAPLinkAdminList(s, p)
	}
}

type wapLinkAdminListRun struct {
	s *WAPLinkAdminListState
	p WAPLinkAdminListPageSteps
}

func (r wapLinkAdminListRun) valid() {
	if r.s == nil || r.s.WAPLoadBodyState == nil || r.s.SIDReadState == nil {
		r.call(legacy.ErrCLRNullString)
	}
}

func (r wapLinkAdminListRun) need(ok bool, stage string) {
	wapLinkNeed(ok, "admin_userlistWAP "+stage)
}

func (r wapLinkAdminListRun) call(err error) { wapBookActionMustError(err) }

func (r wapLinkAdminListRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue("+name+")")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}

func (r wapLinkAdminListRun) query() legacy.Text {
	r.need(r.p.Query != nil, "GetUrlQueryString")
	return wapBookActionMust(r.p.Query())
}

func (r wapLinkAdminListRun) classText(model *WAPClassModel, name string) legacy.Text {
	if model == nil {
		r.call(legacy.ErrCLRNullString)
	}
	if r.p.ClassText != nil {
		return wapBookActionMust(r.p.ClassText(model, name))
	}
	if name == "adminusername" {
		return model.Admin
	}
	return wapBookActionMust(wapIndexClassText(model, name))
}

func (r wapLinkAdminListRun) classNumber(model *WAPClassModel, name string) int64 {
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

func (r wapLinkAdminListRun) setClassText(model *WAPClassModel, name string, value legacy.Text) {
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

func (r wapLinkAdminListRun) setClassNumber(model *WAPClassModel, name string, value int64) {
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

func (r wapLinkAdminListRun) siteNumber(name string) int64 {
	getter := r.p.SiteNumber
	if getter == nil {
		getter = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(getter(r.s.Site, name))
}

func (r wapLinkAdminListRun) trim(value legacy.Text) legacy.Text {
	if value == nil {
		r.call(legacy.ErrCLRNullString)
	}
	trim := r.p.Trim
	if trim == nil {
		trim = TrimWAPLinkListText
	}
	return wapBookActionMust(trim(value))
}

func (r wapLinkAdminListRun) parse(value legacy.Text) int64 {
	parse := r.p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(parse(value))
}

func (r wapLinkAdminListRun) number(value int64) legacy.Text {
	format := r.p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	return wapBookActionMust(format(value))
}

func (r wapLinkAdminListRun) caught(err error, sanitize bool) error {
	if err == nil || errors.Is(err, ErrWAPLinkPending) || errors.Is(err, ErrWAPClassTotalPending) || wapBookListUnfinished(err, r.p.IsPending) ||
		r.p.IsTerminal != nil && r.p.IsTerminal(err) {
		return err
	}
	if r.p.ExceptionString == nil {
		return fmt.Errorf("%w: admin_userlistWAP uncaptured Exception.ToString: %w", ErrWAPLinkPending, err)
	}
	value := wapBookActionMust(r.p.ExceptionString(err))
	if sanitize {
		r.need(r.p.ErrorToString != nil, "catch ErrorToString")
		value = wapBookActionMust(r.p.ErrorToString(value))
	}
	r.s.ERROR = value
	return nil
}

func ShowWAPLinkAdminList(s *WAPLinkAdminListState, p WAPLinkAdminListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapLinkAdminListRun{s, p}
	r.valid()
	x, cat := legacy.TextFromString, concatWAPGateText
	s.Key = r.request("key")
	s.ToIsHidden = r.request("toishidden")
	if textEqual(s.ClassID, "0") {
		s.Condition = cat(x(" userid="), s.SiteID)
		r.setClassNumber(s.Class, "classid", 0)
		r.setClassText(s.Class, "position", x("left"))
		model := s.Class
		value := cat(x("\u7ba1\u7406 \u6240\u6709\u53cb\u94fe\u5185\u5bb9:"), s.Key)
		r.setClassText(model, "classname", value)
		r.setClassText(s.Class, "siteimg", x("NetImages/no.gif"))
	} else {
		// Load the setter receiver before the RHS getter can replace Class.
		model := s.Class
		name := r.classText(s.Class, "classname")
		r.setClassText(model, "classname", cat(x("\u7ba1\u7406 "), name, x(":"), s.Key))
		s.Condition = cat(x(" userid="), s.SiteID, x(" and   book_classid="), s.ClassID, x(" "))
	}
	if !textEqual(r.trim(s.Key), "") {
		s.Condition = cat(s.Condition, x(" and book_title like '%"), s.Key, x("%' "))
	}
	if !textEqual(r.trim(s.ToIsHidden), "") {
		s.Condition = cat(s.Condition, x(" and ishidden="), s.ToIsHidden)
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		convert := p.ConvertInt32
		if convert == nil {
			convert = ConvertWAPLinkListInt32
		}
		s.PageSize = int64(wapBookActionMust(convert(r.siteNumber("MaxPerPage_Default"))))
		r.need(p.NewLink != nil, "new wap_link_BLL")
		bll := wapBookActionMust(p.NewLink(s.InstanceName))
		if !textEqual(r.request("getTotal"), "") {
			s.Total = r.parse(r.request("getTotal"))
		} else {
			if wapNullModelReference(bll) {
				return legacy.ErrCLRNullString
			}
			r.need(p.GetListCount != nil, "GetListCount")
			s.Total = int64(wapBookActionMust(p.GetListCount(bll, s.Condition)))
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
		encode := p.URLEncode
		if encode == nil {
			encode = func(value legacy.Text) (legacy.Text, error) { return x(legacy.URLEncode(value)), nil }
		}
		start, site, class := s.HTTPStart, s.SiteID, s.ClassID
		key := wapBookActionMust(encode(s.Key))
		hidden, totalValue, sid := s.ToIsHidden, s.Total, s.SID
		total := r.number(totalValue)
		s.LinkURL = cat(s.LinkPaths.URL(start, s.LinkPaths.AdminListPagePath()), x("?action=class&amp;siteid="), site,
			x("&amp;classid="), class, x("&amp;key="), key, x("&amp;toishidden="), hidden,
			x("&amp;getTotal="), total, x("&amp;sid="), sid)
		top, link := p.LinkTOP, p.Link
		if top == nil {
			top = WAPGetPageLinkShowTOP
		}
		if link == nil {
			link = WAPGetPageLink
		}
		s.LinkTOP = wapBookActionMust(top(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		s.LinkURL = wapBookActionMust(link(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		if s.CurrentPage == 1 && r.classNumber(s.Class, "total") != s.Total {
			r.need(p.SetTotal != nil, "WapTool.setTotal")
			r.call(p.SetTotal(s.SiteID, s.ClassID, s.Total))
		}
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		r.need(p.ListVo != nil, "GetListVo")
		s.List = wapBookActionMust(p.ListVo(bll, s.PageSize, s.CurrentPage, s.Condition, x("*"), x("id"), s.Total, 1))
		return nil
	}()
	return r.caught(inner, false)
}

func (r wapLinkAdminListRun) update(action string) (err error) {
	defer wapBookActionRecover(&err)
	s, p := r.s, r.p
	var id legacy.Text
	if action != "gocheckall" {
		id = r.request("id")
	}
	state := r.request("state")
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		owner := s.BLL
		if p.MainBLL != nil {
			owner = wapBookActionMust(p.MainBLL(s))
		}
		// Object[] operands are evaluated before boxed Int64 formatting.
		stateValue := r.parse(state)
		site := s.SiteID
		var sql legacy.Text
		x, cat := legacy.TextFromString, concatWAPGateText
		if action == "gocheckall" {
			secondValue := r.parse(state)
			value, second := r.number(stateValue), r.number(secondValue)
			sql = cat(x("update wap_link set ishidden="), value, x(" where userid="), site, x(" and ishidden <>"), second)
		} else {
			idValue := r.parse(id)
			value, parsedID := r.number(stateValue), r.number(idValue)
			column := "ishidden"
			if action == "gotop" {
				column = "book_top"
			} else if action == "gogood" {
				column = "book_good"
			}
			sql = cat(x("update wap_link set "+column+"="), value, x(" where userid="), site, x(" and id="), parsedID)
		}
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		r.need(p.UpdateSQL != nil, "MainBll.UpdateSQL")
		return p.UpdateSQL(owner, sql)
	}()
	if err := r.caught(inner, true); err != nil {
		return err
	}
	return ShowWAPLinkAdminList(s, p)
}
