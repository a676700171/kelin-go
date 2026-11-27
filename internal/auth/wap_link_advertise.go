package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPLinkAdvertiseState struct {
	*WAPLoadBodyState
	InstanceName, Action, Page, INFO, ERROR legacy.Text
	Ad                                      *WAPAdShowModel
	BLL                                     any
}

func NewWAPLinkAdvertiseState(instance legacy.Text) *WAPLinkAdvertiseState {
	x := legacy.TextFromString
	return &WAPLinkAdvertiseState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), Page: x(""), INFO: x(""), ERROR: x("")}
}

type WAPLinkAdvertiseSteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	Manager               func(legacy.Text, legacy.Text, legacy.Text) error
	NewAd                 func(legacy.Text) (any, error)
	GetModel              func(any, int64, legacy.Text) (*WAPAdShowModel, error)
	NewModel              func() (*WAPAdShowModel, error)
	ParseInt64            func(legacy.Text) (int64, error)
	Add                   func(any, *WAPAdShowModel) (int32, error)
	Update                func(any, *WAPAdShowModel) (int64, error)
	ExceptionString       func(error) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
}

func LoadWAPLinkAdvertise(s *WAPLinkAdvertiseState, base WAPHomepageSteps, p WAPLinkAdvertiseSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkAdvertisePage(s, p)
}

// The two-argument lookup and null-model initialization precede the only
// original catch. A returning manager seam does not add a second permission gate.
func LoadWAPLinkAdvertisePage(s *WAPLinkAdvertiseState, p WAPLinkAdvertiseSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	s.Action = wapLinkAdvertiseRequest(p, "action")
	s.Page = wapLinkAdvertiseRequest(p, "page")
	wapLinkNeed(p.Query != nil, "admin_WAPadvertise GetUrlQueryString")
	back := wapBookActionMust(p.Query())
	wapLinkNeed(p.Manager != nil, "admin_WAPadvertise CheckManagerLvl(01)")
	wapBookActionMustError(p.Manager(x("01"), x(""), back))
	wapLinkNeed(p.NewAd != nil, "admin_WAPadvertise new sys_ad_show_BLL")
	owner := wapBookActionMust(p.NewAd(s.InstanceName))
	s.BLL = owner
	receiver := owner
	site := wapLinkAdvertiseParse(p, s.SiteID)
	if wapNullModelReference(receiver) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.GetModel != nil, "admin_WAPadvertise GetModel(siteid,link)")
	s.Ad = wapBookActionMust(p.GetModel(receiver, site, x("link")))
	if s.Ad == nil {
		create := p.NewModel
		if create == nil {
			create = func() (*WAPAdShowModel, error) { return NewWAPAdShowModel(), nil }
		}
		s.Ad = wapBookActionMust(create())
		if s.Ad == nil {
			return legacy.ErrCLRNullString
		}
		s.Ad.SecondShowTop = x("")
		s.Ad.SecondShowDown = x("")
		s.Ad.ThreeShowTop = x("")
		s.Ad.ThreeShowDown = x("")
		s.Ad.ID = 0
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	inner := loadWAPLinkAdvertiseWrite(s, p, owner)
	if inner == nil || errors.Is(inner, ErrWAPLinkPending) || wapBookListUnfinished(inner, p.IsPending) ||
		p.IsTerminal != nil && p.IsTerminal(inner) {
		return inner
	}
	wapLinkNeed(p.ExceptionString != nil, "admin_WAPadvertise Exception.ToString")
	s.ERROR = wapBookActionMust(p.ExceptionString(inner))
	return nil
}

func wapLinkAdvertiseRequest(p WAPLinkAdvertiseSteps, name string) legacy.Text {
	wapLinkNeed(p.RequestValue != nil, "admin_WAPadvertise GetRequestValue("+name+")")
	return wapBookActionMust(p.RequestValue(legacy.TextFromString(name)))
}

func wapLinkAdvertiseParse(p WAPLinkAdvertiseSteps, value legacy.Text) int64 {
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(parse(value))
}

func loadWAPLinkAdvertiseWrite(s *WAPLinkAdvertiseState, p WAPLinkAdvertiseSteps, owner any) (err error) {
	defer wapBookActionRecover(&err)
	text := func(name string, set func(*WAPAdShowModel, legacy.Text)) {
		model := s.Ad
		value := wapLinkAdvertiseRequest(p, name)
		if model == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		set(model, value)
	}
	text("secondShowTop", func(m *WAPAdShowModel, v legacy.Text) { m.SecondShowTop = v })
	text("secondShowDown", func(m *WAPAdShowModel, v legacy.Text) { m.SecondShowDown = v })
	text("threeShowTop", func(m *WAPAdShowModel, v legacy.Text) { m.ThreeShowTop = v })
	text("threeShowDown", func(m *WAPAdShowModel, v legacy.Text) { m.ThreeShowDown = v })
	model := s.Ad
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.SysType = legacy.TextFromString("link")
	model = s.Ad
	maker := wapLinkAdvertiseParse(p, s.UserID)
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.MakerID = maker
	model = s.Ad
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.HangBiaoShi = 0
	model = s.Ad
	site := wapLinkAdvertiseParse(p, s.SiteID)
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.SiteID = site
	model = s.Ad
	if model == nil {
		return legacy.ErrCLRNullString
	}
	insert := model.ID == 0
	receiver, ad := owner, s.Ad
	if wapNullModelReference(receiver) {
		return legacy.ErrCLRNullString
	}
	if insert {
		wapLinkNeed(p.Add != nil, "admin_WAPadvertise sys_ad_show_BLL.Add")
		wapBookActionMust(p.Add(receiver, ad))
	} else {
		wapLinkNeed(p.Update != nil, "admin_WAPadvertise sys_ad_show_BLL.Update")
		wapBookActionMust(p.Update(receiver, ad))
	}
	// Add's Int32 identity and Update's affected count are both ignored.
	s.INFO = legacy.TextFromString("OK")
	return nil
}
