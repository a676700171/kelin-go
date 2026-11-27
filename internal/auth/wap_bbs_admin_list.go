package auth

import (
	"errors"
	"fmt"
	"math"

	"kelin-go/internal/legacy"
)

var ErrWAPBBSAdminListPending = errors.New("original bbs/admin_userlistWAP dependency is pending")

func bbsAdminListPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSAdminListPending, stage)
}

type WAPBBSAdminListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, LinkTOP, Condition, ERROR, Key legacy.Text
	List                                                          *WAPBBSList
	HTML                                                          *legacy.Text
	KK, Index, Total, PageSize, CurrentPage                       int64
}

type wapBBSAdminListConstructorHooks struct {
	Config     func(legacy.Text) (legacy.Text, error)
	Store      func(*WAPBBSAdminListState, string, any) error
	NewBuilder func(*WAPBBSAdminListState) (*legacy.Text, error)
	Base       func(*WAPBBSAdminListState) (*WAPLoadBodyState, error)
}

func NewWAPBBSAdminListState(config func(legacy.Text) (legacy.Text, error)) (*WAPBBSAdminListState, error) {
	return newWAPBBSAdminListState(&wapBBSAdminListConstructorHooks{Config: config})
}

func newWAPBBSAdminListState(h *wapBBSAdminListConstructorHooks) (*WAPBBSAdminListState, error) {
	s := &WAPBBSAdminListState{}
	if h == nil || h.Config == nil {
		return s, bbsAdminListPending("constructor InstanceName")
	}
	var err error
	instance, err := h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = instance
	store := func(name string, value any) error {
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", s.InstanceName); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"linkTOP", &s.LinkTOP},
		{"condition", &s.Condition}, {"ERROR", &s.ERROR}, {"key", &s.Key},
	} {
		*field.out = legacy.Text{}
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	if err := store("listVo", s.List); err != nil {
		return s, err
	}
	if h.NewBuilder != nil {
		builder, err := h.NewBuilder(s)
		if err != nil {
			return s, err
		}
		s.HTML = builder
	} else {
		value := legacy.Text{}
		s.HTML = &value
	}
	if err := store("strhtml", s.HTML); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name  string
		out   *int64
		value int64
	}{
		{"kk", &s.KK, 1}, {"index", &s.Index, 0}, {"total", &s.Total, 0},
		{"pageSize", &s.PageSize, 10}, {"CurrentPage", &s.CurrentPage, 1},
	} {
		*field.out = field.value
		if err := store(field.name, field.value); err != nil {
			return s, err
		}
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPBBSAdminListPageSteps struct {
	RequestValue     func(legacy.Text) (legacy.Text, error)
	Query            func() (legacy.Text, error)
	CheckManager     func(legacy.Text, legacy.Text, legacy.Text) error
	ClassText        func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber      func(*WAPClassModel, string) (int64, error)
	SetClassText     func(*WAPClassModel, string, legacy.Text) error
	SetClassNumber   func(*WAPClassModel, string, int64) error
	SiteNumber       func(any, string) (int64, error)
	UserText         func(any, string) (legacy.Text, error)
	NewBLL           func(legacy.Text) (any, error)
	GetListCount     func(any, legacy.Text) (int32, error)
	GetListVo        func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error)
	MainBLL          func(*WAPBBSAdminListState) (any, error)
	UpdateSQL        func(any, legacy.Text) error
	ConvertInt32     func(int64) (int32, error)
	ParseInt64       func(legacy.Text) (int64, error)
	Int64Text        func(int64) (legacy.Text, error)
	CheckFunction    func(legacy.Text, int64) error
	CheckCurrentPage func(int64, int64, int64) (int64, error)
	LinkTOP, Link    func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	SetTotal         func(legacy.Text, legacy.Text, int64) error
	URLEncode        func(legacy.Text) (legacy.Text, error)
	ShowTip          func(legacy.Text, legacy.Text) error
	ExceptionText    func(error) (legacy.Text, error)
	ErrorToString    func(legacy.Text) (legacy.Text, error)
	IsPending        func(error) bool
}

func LoadWAPBBSAdminList(s *WAPBBSAdminListState, base WAPHomepageSteps, p WAPBBSAdminListPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBBSAdminListPage(s, p)
}

func LoadWAPBBSAdminListPage(s *WAPBBSAdminListState, p WAPBBSAdminListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapBBSAdminListRun{s, p}
	r.valid()
	s.Action = r.request("action")
	admin := r.classText(s.Class, "adminusername")
	back := r.query()
	r.need(p.CheckManager != nil, "CheckManagerLvl")
	r.call(p.CheckManager(legacy.TextFromString("03"), admin, back))
	switch s.Action.String() {
	case "godel":
		return nil
	case "gotop", "gogood", "gocheck", "gocheckall":
		return r.update(s.Action.String())
	default:
		return ShowWAPBBSAdminList(s, p)
	}
}

type wapBBSAdminListRun struct {
	s *WAPBBSAdminListState
	p WAPBBSAdminListPageSteps
}

func (r wapBBSAdminListRun) valid() {
	if r.s == nil || r.s.WAPLoadBodyState == nil || r.s.SIDReadState == nil {
		r.call(legacy.ErrCLRNullString)
	}
}

func (r wapBBSAdminListRun) need(ok bool, stage string) {
	if !ok {
		r.call(bbsAdminListPending(stage))
	}
}

func (r wapBBSAdminListRun) call(err error) {
	if err != nil {
		panic(wapBookActionFailure{err})
	}
}

func (r wapBBSAdminListRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue("+name+")")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}

func (r wapBBSAdminListRun) query() legacy.Text {
	r.need(r.p.Query != nil, "GetUrlQueryString")
	return wapBookActionMust(r.p.Query())
}

func (r wapBBSAdminListRun) classText(model *WAPClassModel, name string) legacy.Text {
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

func (r wapBBSAdminListRun) classNumber(model *WAPClassModel, name string) int64 {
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

func (r wapBBSAdminListRun) setClassText(model *WAPClassModel, name string, value legacy.Text) {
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
		r.call(bbsAdminListPending("class setter " + name))
	}
}

func (r wapBBSAdminListRun) setClassNumber(model *WAPClassModel, name string, value int64) {
	if model == nil {
		r.call(legacy.ErrCLRNullString)
	}
	if r.p.SetClassNumber != nil {
		r.call(r.p.SetClassNumber(model, name, value))
		return
	}
	if name != "classid" {
		r.call(bbsAdminListPending("class setter " + name))
	}
	model.ClassID = value
}

func (r wapBBSAdminListRun) siteNumber(name string) int64 {
	getter := r.p.SiteNumber
	if getter == nil {
		getter = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(getter(r.s.Site, name))
}

func (r wapBBSAdminListRun) parse(value legacy.Text) int64 {
	parse := r.p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(parse(value))
}

func (r wapBBSAdminListRun) number(value int64) legacy.Text {
	format := r.p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	return wapBookActionMust(format(value))
}

func (r wapBBSAdminListRun) caught(err error, sanitize bool) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPBBSAdminListPending) || r.p.IsPending != nil && r.p.IsPending(err) {
		return err
	}
	if r.p.ExceptionText == nil {
		return fmt.Errorf("%w: uncaptured Exception.ToString: %w", ErrWAPBBSAdminListPending, err)
	}
	value := wapBookActionMust(r.p.ExceptionText(err))
	if sanitize {
		r.need(r.p.ErrorToString != nil, "catch ErrorToString")
		value = wapBookActionMust(r.p.ErrorToString(value))
	}
	r.s.ERROR = value
	return nil
}

func ShowWAPBBSAdminList(s *WAPBBSAdminListState, p WAPBBSAdminListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapBBSAdminListRun{s, p}
	r.valid()
	s.Key = r.request("key")
	if textEqual(s.ClassID, "0") {
		s.Condition = concatWAPGateText(legacy.TextFromString(" userid="), s.SiteID)
		r.setClassNumber(s.Class, "classid", 0)
		r.setClassText(s.Class, "position", legacy.TextFromString("left"))
		r.setClassText(s.Class, "classname", concatWAPGateText(legacy.TextFromString("\u7ba1\u7406 \u6240\u6709\u8bba\u575b\u5185\u5bb9:"), s.Key))
		r.setClassText(s.Class, "siteimg", legacy.TextFromString("NetImages/no.gif"))
	} else {
		// The setter receiver is loaded before its RHS getter can replace Class.
		model := s.Class
		name := r.classText(s.Class, "classname")
		r.setClassText(model, "classname", concatWAPGateText(legacy.TextFromString("\u7ba1\u7406 "), name, legacy.TextFromString(":"), s.Key))
		s.Condition = concatWAPGateText(legacy.TextFromString(" userid="), s.SiteID, legacy.TextFromString(" and   book_classid="), s.ClassID, legacy.TextFromString(" "))
	}
	if s.Key == nil {
		return legacy.ErrCLRNullString
	}
	if !textEqual(s.Key.Trim(), "") {
		s.Condition = concatWAPGateText(s.Condition, legacy.TextFromString(" and book_title like '%"), s.Key, legacy.TextFromString("%' "))
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		max := r.siteNumber("MaxPerPage_Default")
		convert := p.ConvertInt32
		if convert == nil {
			convert = func(value int64) (int32, error) {
				if value < math.MinInt32 || value > math.MaxInt32 {
					return 0, legacy.ErrCLROverflow
				}
				return int32(value), nil
			}
		}
		s.PageSize = int64(wapBookActionMust(convert(max)))
		r.need(p.NewBLL != nil, "new wap_bbs_BLL")
		bll := wapBookActionMust(p.NewBLL(s.InstanceName))
		if !textEqual(r.request("getTotal"), "") {
			s.Total = r.parse(r.request("getTotal"))
		} else {
			if wapNullModelReference(bll) {
				return legacy.ErrCLRNullString
			}
			r.need(p.GetListCount != nil, "saved BBS GetListCount")
			s.Total = int64(wapBookActionMust(p.GetListCount(bll, s.Condition)))
		}
		if !textEqual(r.request("page"), "") {
			s.CurrentPage = r.parse(r.request("page"))
		}
		r.need(p.CheckFunction != nil, "CheckFunction(bbs)")
		r.call(p.CheckFunction(legacy.TextFromString("bbs"), s.CurrentPage))
		check := p.CheckCurrentPage
		if check == nil {
			check = WAPCheckCurrentPage
		}
		s.CurrentPage = wapBookActionMust(check(s.Total, s.PageSize, s.CurrentPage))
		s.Index = s.PageSize * (s.CurrentPage - 1)
		encode := p.URLEncode
		if encode == nil {
			encode = func(value legacy.Text) (legacy.Text, error) {
				return legacy.TextFromString(legacy.URLEncode(value)), nil
			}
		}
		// Snapshot operands in CLR order before callbacks can replace live fields.
		start, site, class := s.HTTPStart, s.SiteID, s.ClassID
		key := wapBookActionMust(encode(s.Key))
		totalValue, sid := s.Total, s.SID
		total := r.number(totalValue)
		s.LinkURL = concatWAPGateText(start, legacy.TextFromString("bbs/admin_userlistWAP.aspx?action=class&amp;siteid="), site,
			legacy.TextFromString("&amp;classid="), class, legacy.TextFromString("&amp;key="), key,
			legacy.TextFromString("&amp;getTotal="), total, legacy.TextFromString("&amp;sid="), sid)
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
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		r.need(p.GetListVo != nil, "saved BBS GetListVo")
		s.List = wapBookActionMust(p.GetListVo(bll, s.PageSize, s.CurrentPage, s.Condition, legacy.TextFromString("*"), legacy.TextFromString("id"), s.Total, 1))
		return nil
	}()
	return r.caught(inner, false)
}

func (r wapBBSAdminListRun) update(action string) (err error) {
	defer wapBookActionRecover(&err)
	s, p := r.s, r.p
	if action == "gocheck" || action == "gocheckall" {
		back := r.query()
		r.need(p.CheckManager != nil, "CheckManagerLvl(01)")
		r.call(p.CheckManager(legacy.TextFromString("01"), legacy.Text{}, back))
		getter := p.UserText
		if getter == nil {
			getter = WAPUserModelAccessors().UserText
		}
		level := wapBookActionMust(getter(s.User, "managerlvl"))
		if !textEqual(level, "00") && r.siteNumber("isCheckSite") == 1 {
			back = r.query()
			if back == nil {
				return legacy.ErrCLRNullString
			}
			back = replaceWAPMessageText(back, action, legacy.TextFromString("class"))
			r.need(p.ShowTip != nil, "ShowTipInfo")
			return p.ShowTip(legacy.TextFromString("\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbe\u7f6e\u60a8\u7f51\u7ad9\u5185\u5bb9\u9700\u8981\u5ba1\u6838\uff0c\u8bf7\u8054\u7cfb\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\uff01"), back)
		}
	}
	var id legacy.Text
	if action != "gocheckall" {
		id = r.request("id")
	}
	state := r.request("state")
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		bll := s.BLL
		if p.MainBLL != nil {
			bll = wapBookActionMust(p.MainBLL(s))
		}
		// Original IL fills Object[] (including both Parse calls) before Concat
		// invokes boxed Int64.ToString. Formatting cannot precede later operands.
		stateValue := r.parse(state)
		var sql legacy.Text
		switch action {
		case "gotop", "gogood":
			column := "book_top"
			if action == "gogood" {
				column = "book_good"
			}
			site := s.SiteID
			idValue := r.parse(id)
			value, parsedID := r.number(stateValue), r.number(idValue)
			sql = concatWAPGateText(legacy.TextFromString("update wap_bbs set "+column+"="), value, legacy.TextFromString(" where userid="), site, legacy.TextFromString(" and id="), parsedID)
		case "gocheck":
			idValue := r.parse(id)
			site := s.SiteID
			value, parsedID := r.number(stateValue), r.number(idValue)
			sql = concatWAPGateText(legacy.TextFromString("update wap_bbs set ischeck="), value, legacy.TextFromString("  where id="), parsedID, legacy.TextFromString(" and userid="), site)
		case "gocheckall":
			secondValue := r.parse(state)
			site := s.SiteID
			value, second := r.number(stateValue), r.number(secondValue)
			sql = concatWAPGateText(legacy.TextFromString("update wap_bbs set ischeck="), value, legacy.TextFromString("  where ischeck <>"), second, legacy.TextFromString(" and userid="), site)
		}
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		r.need(p.UpdateSQL != nil, "saved MainBll.UpdateSQL")
		return p.UpdateSQL(bll, sql)
	}()
	if err := r.caught(inner, true); err != nil {
		return err
	}
	return ShowWAPBBSAdminList(s, p)
}
