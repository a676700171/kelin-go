package auth

import (
	"errors"
	"fmt"
	"math"

	"kelin-go/internal/legacy"
)

var ErrWAPToGroupViewPending = errors.New("original bbs/toGroupView dependency is pending")

func toGroupViewPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPToGroupViewPending, stage)
}

type WAPToGroupViewState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, LinkTOP, Condition, ERROR, Key, ToIDName, ToID legacy.Text
	List                                                                          *WAPClassList
	SmallTypes                                                                    *WAPSmallTypeList
	HTML                                                                          legacy.Text
	KK, Index, Total, PageSize, CurrentPage                                       int64
}

type wapToGroupViewConstructorHooks struct {
	Config     func(legacy.Text) (legacy.Text, error)
	Store      func(*WAPToGroupViewState, string, any) error
	NewBuilder func(*WAPToGroupViewState) (legacy.Text, error)
	Base       func(*WAPToGroupViewState) (*WAPLoadBodyState, error)
}

func NewWAPToGroupViewState(config func(legacy.Text) (legacy.Text, error)) (*WAPToGroupViewState, error) {
	return newWAPToGroupViewState(&wapToGroupViewConstructorHooks{Config: config})
}

func newWAPToGroupViewState(h *wapToGroupViewConstructorHooks) (*WAPToGroupViewState, error) {
	s := &WAPToGroupViewState{}
	if h == nil || h.Config == nil {
		return s, toGroupViewPending("constructor InstanceName")
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	store := func(name string, v any) error {
		if h.Store != nil {
			return h.Store(s, name, v)
		}
		return nil
	}
	if err := store("a", s.InstanceName); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"linkTOP", &s.LinkTOP},
		{"condition", &s.Condition}, {"ERROR", &s.ERROR}, {"key", &s.Key},
		{"toidname", &s.ToIDName}, {"toid", &s.ToID},
	} {
		*f.out = legacy.Text{}
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	if err := store("listVo", s.List); err != nil {
		return s, err
	}
	s.HTML = legacy.Text{}
	if h.NewBuilder != nil {
		s.HTML, err = h.NewBuilder(s)
		if err != nil {
			return s, err
		}
	}
	if err := store("strhtml", s.HTML); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *int64
		v    int64
	}{
		{"kk", &s.KK, 1}, {"index", &s.Index, 0}, {"total", &s.Total, 0},
		{"pageSize", &s.PageSize, 10}, {"CurrentPage", &s.CurrentPage, 1},
	} {
		*f.out = f.v
		if err := store(f.name, f.v); err != nil {
			return s, err
		}
	}
	if err := store("sublistVo", s.SmallTypes); err != nil {
		return s, err
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPToGroupViewPageSteps struct {
	RequestValue                 func(legacy.Text) (legacy.Text, error)
	NewSmallTypeBLL, NewClassBLL func(legacy.Text) (any, error)
	GetSmallTypes                func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error)
	SmallCount                   func(*WAPSmallTypeList) (int, error)
	SmallItem                    func(*WAPSmallTypeList, int) (*WAPSmallTypeModel, error)
	SmallNumber                  func(*WAPSmallTypeModel, string) (int64, error)
	SmallText                    func(*WAPSmallTypeModel, string) (legacy.Text, error)
	SiteNumber                   func(any, string) (int64, error)
	ConvertInt32                 func(int64) (int32, error)
	GetListCount                 func(any, legacy.Text) (int32, error)
	GetListVo                    func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPClassList, error)
	ParseInt64                   func(legacy.Text) (int64, error)
	Int64Text                    func(int64) (legacy.Text, error)
	CheckCurrentPage             func(int64, int64, int64) (int64, error)
	LinkTOP, Link                func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	ExceptionText                func(error) (legacy.Text, error)
	ErrorToString                func(legacy.Text) (legacy.Text, error)
	IsPending                    func(error) bool
}

func LoadWAPToGroupView(s *WAPToGroupViewState, base WAPHomepageSteps, p WAPToGroupViewPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPToGroupViewPage(s, p)
}

func LoadWAPToGroupViewPage(s *WAPToGroupViewState, p WAPToGroupViewPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return toGroupViewPending("Page_Load GetRequestValue")
	}
	s.Action = wapBookActionMust(p.RequestValue(legacy.TextFromString("action")))
	s.ToID = wapBookActionMust(p.RequestValue(legacy.TextFromString("toid")))
	if textEqual(s.ToID, "") {
		s.ToID = legacy.TextFromString("0")
	}
	if p.NewSmallTypeBLL == nil {
		return toGroupViewPending("Page_Load new smallType BLL")
	}
	b := wapBookActionMust(p.NewSmallTypeBLL(s.InstanceName))
	where := concatWAPGateText(legacy.TextFromString(" siteid = "), s.SiteID, legacy.TextFromString(" and systype='card'"))
	if p.GetSmallTypes == nil {
		return toGroupViewPending("saved smallType list")
	}
	s.SmallTypes = wapBookActionMust(p.GetSmallTypes(b, 100, 1, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 100, 0))
	if textEqual(s.ToID, "0") {
		s.ToIDName = legacy.TextFromString("\u6240\u6709\u8eab\u4efd(\u9664\u666e\u901a)")
	} else {
		for i := 0; s.SmallTypes != nil; i++ {
			count := len(s.SmallTypes.Rows)
			if p.SmallCount != nil {
				count = wapBookActionMust(p.SmallCount(s.SmallTypes))
			}
			if i >= count {
				break
			}
			item := func() *WAPSmallTypeModel {
				if p.SmallItem != nil {
					return wapBookActionMust(p.SmallItem(s.SmallTypes, i))
				}
				return s.SmallTypes.Rows[i]
			}
			model := item()
			if model == nil && p.SmallNumber == nil {
				return legacy.ErrCLRNullString
			}
			var id int64
			if p.SmallNumber != nil {
				id = wapBookActionMust(p.SmallNumber(model, "id"))
			} else {
				id = model.ID
			}
			format := p.Int64Text
			if format == nil {
				format = legacy.FormatCLRMembershipInt64ZhCN
			}
			if wapBookModTextEqual(s.ToID, wapBookActionMust(format(id))) {
				model = item()
				if model == nil && p.SmallText == nil {
					return legacy.ErrCLRNullString
				}
				if p.SmallText != nil {
					s.ToIDName = wapBookActionMust(p.SmallText(model, "subclassName"))
				} else {
					s.ToIDName = model.SubclassName
				}
				break
			}
		}
	}
	// Every original action reaches showclass; it rereads toid, not the default.
	return ShowWAPToGroupView(s, p)
}

func ShowWAPToGroupView(s *WAPToGroupViewState, p WAPToGroupViewPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return toGroupViewPending("showclass GetRequestValue(toid)")
	}
	s.ToID = wapBookActionMust(p.RequestValue(legacy.TextFromString("toid")))
	s.Condition = concatWAPGateText(legacy.TextFromString(" userid="), s.SiteID, legacy.TextFromString(" and allowuser is not null and allowuser<>'' "))
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	if !textEqual(s.ToID, "") && !textEqual(s.ToID, "0") {
		id := wapBookActionMust(parse(s.ToID))
		s.Condition = concatWAPGateText(s.Condition, legacy.TextFromString(" and '|'+allowuser+'|' like '%|"), wapBookActionMust(format(id)), legacy.TextFromString("|%'"))
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		getter := p.SiteNumber
		if getter == nil {
			getter = WAPUserModelAccessors().UserNumber
		}
		max := wapBookActionMust(getter(s.Site, "MaxPerPage_Default"))
		convert := p.ConvertInt32
		if convert == nil {
			convert = func(v int64) (int32, error) {
				if v < math.MinInt32 || v > math.MaxInt32 {
					return 0, legacy.ErrCLROverflow
				}
				return int32(v), nil
			}
		}
		s.PageSize = int64(wapBookActionMust(convert(max)))
		if p.NewClassBLL == nil {
			return toGroupViewPending("new class BLL")
		}
		b := wapBookActionMust(p.NewClassBLL(s.InstanceName))
		if p.GetListCount == nil {
			return toGroupViewPending("saved class count")
		}
		s.Total = int64(wapBookActionMust(p.GetListCount(b, s.Condition)))
		if !textEqual(wapBookActionMust(p.RequestValue(legacy.TextFromString("page"))), "") {
			s.CurrentPage = wapBookActionMust(parse(wapBookActionMust(p.RequestValue(legacy.TextFromString("page")))))
		}
		check := p.CheckCurrentPage
		if check == nil {
			check = WAPCheckCurrentPage
		}
		s.CurrentPage = wapBookActionMust(check(s.Total, s.PageSize, s.CurrentPage))
		s.Index = s.PageSize * (s.CurrentPage - 1)
		s.LinkURL = concatWAPGateText(s.HTTPStart, legacy.TextFromString("bbs/toGroupView.aspx?siteid="), s.SiteID,
			legacy.TextFromString("&amp;classid="), s.ClassID, legacy.TextFromString("&amp;toid="), s.ToID,
			legacy.TextFromString("&amp;getTotal="), wapBookActionMust(format(s.Total)), legacy.TextFromString("&amp;sid="), s.SID)
		top, link := p.LinkTOP, p.Link
		if top == nil {
			top = WAPGetPageLinkShowTOP
		}
		if link == nil {
			link = WAPGetPageLink
		}
		s.LinkTOP = wapBookActionMust(top(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		s.LinkURL = wapBookActionMust(link(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		if p.GetListVo == nil {
			return toGroupViewPending("saved class view GetListVo")
		}
		s.List = wapBookActionMust(p.GetListVo(b, s.PageSize, s.CurrentPage, s.Condition, legacy.TextFromString("*"), legacy.TextFromString("classid"), s.Total, 1))
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPToGroupViewPending) || errors.Is(inner, ErrWAPToGroupViewClassPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	if p.ExceptionText == nil {
		return fmt.Errorf("%w: uncaptured showclass exception: %w", ErrWAPToGroupViewPending, inner)
	}
	text := wapBookActionMust(p.ExceptionText(inner))
	if p.ErrorToString == nil {
		return toGroupViewPending("catch ErrorToString")
	}
	s.ERROR = wapBookActionMust(p.ErrorToString(text))
	return nil
}
