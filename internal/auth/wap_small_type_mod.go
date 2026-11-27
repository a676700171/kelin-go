package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPSmallTypeModState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, INFO, Key legacy.Text
	FriendType, BackURL, LinkTOP, FavTypeID, ID                legacy.Text
	BookVo                                                     *WAPSmallTypeModel
	BLL                                                        any
}

type wapSmallTypeModConstructorHooks struct {
	Config   func(legacy.Text) (legacy.Text, error)
	Store    func(*WAPSmallTypeModState, string, any) error
	NewModel func(*WAPSmallTypeModState) (*WAPSmallTypeModel, error)
	Base     func(*WAPSmallTypeModState) (*WAPLoadBodyState, error)
}

func NewWAPSmallTypeModState(config func(legacy.Text) (legacy.Text, error)) (*WAPSmallTypeModState, error) {
	return newWAPSmallTypeModState(&wapSmallTypeModConstructorHooks{Config: config})
}

func newWAPSmallTypeModState(h *wapSmallTypeModConstructorHooks) (*WAPSmallTypeModState, error) {
	s := &WAPSmallTypeModState{}
	if h == nil || h.Config == nil {
		return s, smallTypeListPending("Mod constructor InstanceName")
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	store := func(name string, value any) error {
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err = store("a", s.InstanceName); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"condition", &s.Condition},
		{"ERROR", &s.ERROR}, {"INFO", &s.INFO}, {"key", &s.Key}, {"friendtype", &s.FriendType},
		{"backurl", &s.BackURL}, {"linkTOP", &s.LinkTOP}, {"favtypeid", &s.FavTypeID}, {"id", &s.ID},
	} {
		*f.out = legacy.Text{}
		if err = store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	if h.NewModel != nil {
		s.BookVo, err = h.NewModel(s)
	} else {
		s.BookVo = &WAPSmallTypeModel{}
	}
	if err != nil {
		return s, err
	}
	if err = store("bookVo", s.BookVo); err != nil {
		return s, err
	}
	s.BLL = nil
	if err = store("bll", s.BLL); err != nil {
		return s, err
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPSmallTypeModPageSteps struct {
	WAPSmallTypeListPageSteps
	GetModel    func(any, int64) (*WAPSmallTypeModel, error)
	Update      func(any, *WAPSmallTypeModel) error
	ModelText   func(*WAPSmallTypeModel, string) (legacy.Text, error)
	ModelNumber func(*WAPSmallTypeModel, string) (int64, error)
	Int64Text   func(int64) (legacy.Text, error)
	End         func() error
}

func LoadWAPSmallTypeMod(s *WAPSmallTypeModState, base WAPHomepageSteps, p WAPSmallTypeModPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPSmallTypeModPage(s, p)
}

func LoadWAPSmallTypeModPage(s *WAPSmallTypeModState, p WAPSmallTypeModPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, stage string) {
		if !ok {
			wapBookActionMust(false, smallTypeListPending("Mod "+stage))
		}
	}
	need(p.RequestValue != nil, "GetRequestValue(action)")
	s.Action = wapBookActionMust(p.RequestValue(legacy.TextFromString("action")))
	need(p.QueryGet != nil, "QueryString.Get(backurl)")
	s.BackURL = wapBookActionMust(p.QueryGet(legacy.TextFromString("backurl")))
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		need(p.FormGet != nil, "Form.Get(backurl)")
		s.BackURL = wapBookActionMust(p.FormGet(legacy.TextFromString("backurl")))
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	}
	need(p.URLDecode != nil, "UrlDecode(backurl)")
	s.BackURL = wapBookActionMust(p.URLDecode(s.BackURL))
	need(p.URLtoWAP != nil, "URLtoWAP(backurl)")
	s.BackURL = wapBookActionMust(p.URLtoWAP(s.BackURL))
	s.ID = wapBookActionMust(p.RequestValue(legacy.TextFromString("id")))
	userText := p.UserText
	if userText == nil {
		userText = WAPUserModelAccessors().UserText
	}
	userID := s.UserID
	level := wapBookActionMust(userText(s.User, "managerlvl"))
	need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	wapBookActionMust(true, p.IsCheckUserManager(userID, level, legacy.Text{}, back))
	need(p.NewBLL != nil, "new smallType BLL")
	s.BLL = wapBookActionMust(p.NewBLL(s.InstanceName))
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	owner := s.BLL
	id := wapBookActionMust(parse(s.ID))
	need(p.GetModel != nil, "saved GetModel")
	s.BookVo = wapBookActionMust(p.GetModel(owner, id))
	number := p.ModelNumber
	if number == nil {
		number = func(m *WAPSmallTypeModel, name string) (int64, error) {
			if m == nil {
				return 0, legacy.ErrCLRNullString
			}
			switch name {
			case "siteid":
				return m.SiteID, nil
			case "id":
				return m.ID, nil
			case "maker":
				return m.Maker, nil
			case "rank":
				return m.Rank, nil
			default:
				return 0, smallTypeListPending("Mod numeric property " + name)
			}
		}
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	modelSite := wapBookActionMust(format(wapBookActionMust(number(s.BookVo, "siteid"))))
	if (modelSite == nil) != (s.SiteID == nil) || !slices.Equal(modelSite, s.SiteID) {
		need(p.End != nil, "Response.End")
		// Real End aborts; a controlled nonaborting receiver continues the source.
		wapBookActionMust(true, p.End())
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	model := s.BookVo
	subject := wapBookActionMust(p.RequestValue(legacy.TextFromString("subjectname")))
	if p.SetText != nil {
		wapBookActionMust(true, p.SetText(model, "subclassName", subject))
	} else {
		if model == nil {
			return legacy.ErrCLRNullString
		}
		model.SubclassName = subject
	}
	order := wapBookActionMust(p.RequestValue(legacy.TextFromString("ordernum")))
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if wapBookActionMust(numeric(order)) {
		model := s.BookVo
		rank := wapBookActionMust(parse(order))
		if p.SetNumber != nil {
			wapBookActionMust(true, p.SetNumber(model, "rank", rank))
		} else {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			model.Rank = rank
		}
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		text := p.ModelText
		if text == nil {
			text = func(m *WAPSmallTypeModel, name string) (legacy.Text, error) {
				if m == nil {
					return nil, legacy.ErrCLRNullString
				}
				if name == "subclassName" {
					return m.SubclassName, nil
				}
				return nil, smallTypeListPending("Mod text property " + name)
			}
		}
		trim := p.Trim
		if trim == nil {
			trim = func(v legacy.Text) (legacy.Text, error) {
				if v == nil {
					return nil, legacy.ErrCLRNullString
				}
				return v.Trim(), nil
			}
		}
		if textEqual(wapBookActionMust(trim(wapBookActionMust(text(s.BookVo, "subclassName")))), "") {
			s.INFO = legacy.TextFromString("NULL")
			return nil
		}
		need(p.Update != nil, "saved Update")
		wapBookActionMust(true, p.Update(s.BLL, s.BookVo))
		s.INFO = legacy.TextFromString("MODOK")
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPSmallTypeListPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	need(p.ExceptionText != nil, "catch Exception.ToString")
	value := wapBookActionMust(p.ExceptionText(inner))
	need(p.ErrorToString != nil, "catch ErrorToString")
	s.ERROR = wapBookActionMust(p.ErrorToString(value))
	return nil
}
