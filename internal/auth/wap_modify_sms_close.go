package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifySMSClosePending = errors.New("original bbs/ModifySMS_close dependency is pending")

func wapModifySMSClosePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPModifySMSClosePending, stage)
}

type WAPModifySMSCloseState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, Action, IsClose, Remark legacy.Text
	StrHTML                                            *legacy.Text
}

type wapModifySMSCloseConstructorHooks struct {
	Config  func(legacy.Text) (legacy.Text, error)
	Store   func(*WAPModifySMSCloseState, string, legacy.Text) error
	Builder func(*WAPModifySMSCloseState) (*legacy.Text, error)
	Base    func(*WAPModifySMSCloseState) (*WAPLoadBodyState, error)
}

func NewWAPModifySMSCloseState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifySMSCloseState, error) {
	return newWAPModifySMSCloseState(&wapModifySMSCloseConstructorHooks{Config: config})
}

func newWAPModifySMSCloseState(h *wapModifySMSCloseConstructorHooks) (*WAPModifySMSCloseState, error) {
	s := &WAPModifySMSCloseState{}
	if h == nil || h.Config == nil {
		return s, wapModifySMSClosePending("constructor GetAppString(InstanceName)")
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	store := func(name string, out *legacy.Text, value string) error {
		*out = legacy.TextFromString(value)
		if h.Store != nil {
			return h.Store(s, name, *out)
		}
		return nil
	}
	if h.Store != nil {
		if err := h.Store(s, "a", s.InstanceName); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}} {
		if err := store(f.name, f.out, ""); err != nil {
			return s, err
		}
	}
	if h.Builder != nil {
		s.StrHTML, err = h.Builder(s)
		if err != nil {
			return s, err
		}
	} else {
		b := legacy.Text{}
		s.StrHTML = &b
	}
	for _, f := range []struct {
		name  string
		out   *legacy.Text
		value string
	}{{"action", &s.Action, ""}, {"strisclose", &s.IsClose, "0"}, {"strremark", &s.Remark, ""}} {
		if err := store(f.name, f.out, f.value); err != nil {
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

type WAPModifySMSClosePageSteps struct {
	RequestValue       func(legacy.Text) (legacy.Text, error)
	UserText           func(any, string) (legacy.Text, error)
	IsCheckUserManager func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	NewBLL             func(legacy.Text) (any, error)
	GetModel           func(any, legacy.Text) (*WAPSMSRegModel, error)
	NewModel           func() (*WAPSMSRegModel, error)
	ModelNumber        func(*WAPSMSRegModel, string) (int64, error)
	ModelText          func(*WAPSMSRegModel, string) (legacy.Text, error)
	SetModel           func(*WAPSMSRegModel, string, any) error
	ParseInt64         func(legacy.Text) (int64, error)
	Int64Text          func(int64) (legacy.Text, error)
	Add                func(any, *WAPSMSRegModel) (int32, error)
	Update             func(any, *WAPSMSRegModel) error
	ExceptionText      func(error) (legacy.Text, error)
	ErrorToString      func(legacy.Text) (legacy.Text, error)
	IsPending          func(error) bool
}

func LoadWAPModifySMSClose(s *WAPModifySMSCloseState, base WAPHomepageSteps, p WAPModifySMSClosePageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifySMSClosePage(s, p)
}

type wapSMSCloseRun struct{ p WAPModifySMSClosePageSteps }

func (r wapSMSCloseRun) need(ok bool, stage string) {
	if !ok {
		wapBookActionMust(false, wapModifySMSClosePending(stage))
	}
}

func (r wapSMSCloseRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue("+name+")")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}

func (r wapSMSCloseRun) lookup(s *WAPModifySMSCloseState) (any, *WAPSMSRegModel) {
	r.need(r.p.NewBLL != nil, "new wap_sms_reg_BLL(saved a)")
	owner := wapBookActionMust(r.p.NewBLL(s.InstanceName))
	if wapNullModelReference(owner) {
		wapBookActionMust(false, legacy.ErrCLRNullString)
	}
	r.need(r.p.GetModel != nil, "saved BLL.GetModel(siteid string)")
	return owner, wapBookActionMust(r.p.GetModel(owner, s.SiteID))
}

func LoadWAPModifySMSClosePage(s *WAPModifySMSCloseState, p WAPModifySMSClosePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapSMSCloseRun{p}
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	id := s.UserID
	level := wapBookActionMust(get(s.User, "managerlvl"))
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	r.need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	// Unlike the basic-info page, admission precedes even the action read.
	wapBookActionMust(true, p.IsCheckUserManager(id, level, legacy.Text{}, back))
	s.Action = r.request("action")
	if !textEqual(s.Action, "edit") {
		_, m := r.lookup(s)
		if m == nil {
			return nil
		}
		getNumber := p.ModelNumber
		if getNumber == nil {
			getNumber = func(m *WAPSMSRegModel, name string) (int64, error) {
				v, e := m.Get(name)
				if e != nil {
					return 0, e
				}
				return v.(int64), nil
			}
		}
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		s.IsClose = wapBookActionMust(format(wapBookActionMust(getNumber(m, "isClose"))))
		getText := p.ModelText
		if getText == nil {
			getText = func(m *WAPSMSRegModel, name string) (legacy.Text, error) {
				v, e := m.Get(name)
				if e != nil {
					return nil, e
				}
				return v.(legacy.Text), nil
			}
		}
		s.Remark = wapBookActionMust(getText(m, "remark"))
		return nil
	}
	// Request reads, BLL construction and lookup are outside DoSave's catch.
	s.IsClose = r.request("isclose")
	s.Remark = r.request("remark")
	owner, m := r.lookup(s)
	inner := submitWAPModifySMSClose(s, p, owner, m)
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPModifySMSClosePending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	r.need(p.ExceptionText != nil, "catch Exception.ToString")
	v := wapBookActionMust(p.ExceptionText(inner))
	r.need(p.ErrorToString != nil, "catch WapTool.ErrorToString")
	s.ERROR = wapBookActionMust(p.ErrorToString(v))
	return nil
}

func submitWAPModifySMSClose(s *WAPModifySMSCloseState, p WAPModifySMSClosePageSteps, owner any, m *WAPSMSRegModel) (err error) {
	defer wapBookActionRecover(&err)
	r := wapSMSCloseRun{p}
	add := m == nil
	if add {
		m = &WAPSMSRegModel{}
		if p.NewModel != nil {
			m = wapBookActionMust(p.NewModel())
		}
	}
	set := p.SetModel
	if set == nil {
		set = (*WAPSMSRegModel).Set
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	assign := func(name string, v any) { wapBookActionMust(true, set(m, name, v)) }
	assign("siteid", wapBookActionMust(parse(s.SiteID)))
	if add {
		assign("myorder", legacy.Text{})
		assign("myorderid", int64(0))
	}
	assign("isClose", wapBookActionMust(parse(s.IsClose)))
	if add {
		assign("checkCode", legacy.Text{})
	}
	assign("remark", s.Remark)
	if add {
		assign("firstname", legacy.Text{})
		assign("HangBiaoShi", int64(0))
		r.need(p.Add != nil, "saved BLL.Add including identity conversion")
		wapBookActionMust(p.Add(owner, m))
		s.INFO = legacy.TextFromString("ADDOK")
	} else {
		r.need(p.Update != nil, "saved BLL.Update complete model")
		wapBookActionMust(true, p.Update(owner, m))
		s.INFO = legacy.TextFromString("UPOK")
	}
	return nil
}
