package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifySMSPending = errors.New("original bbs/ModifySMS dependency is pending")

func wapModifySMSPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPModifySMSPending, stage)
}

type WAPModifySMSState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, Action                                   legacy.Text
	MyOrder, MyOrderID, CheckCode, IsClose, Remark, FirstName, ToMyLink legacy.Text
	StrHTML                                                             *legacy.Text
}

type wapModifySMSConstructorHooks struct {
	Config  func(legacy.Text) (legacy.Text, error)
	Store   func(*WAPModifySMSState, string, legacy.Text) error
	Builder func(*WAPModifySMSState) (*legacy.Text, error)
	Base    func(*WAPModifySMSState) (*WAPLoadBodyState, error)
}

func NewWAPModifySMSState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifySMSState, error) {
	return newWAPModifySMSState(&wapModifySMSConstructorHooks{Config: config})
}

func newWAPModifySMSState(h *wapModifySMSConstructorHooks) (*WAPModifySMSState, error) {
	s := &WAPModifySMSState{}
	if h == nil || h.Config == nil {
		return s, wapModifySMSPending("constructor GetAppString(InstanceName)")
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
	}{{"action", &s.Action, ""}, {"strmyorder", &s.MyOrder, ""}, {"strmyorderid", &s.MyOrderID, ""}, {"strcheckcode", &s.CheckCode, ""}, {"strisclose", &s.IsClose, "0"}, {"strremark", &s.Remark, ""}, {"firstname", &s.FirstName, ""}, {"toMylink", &s.ToMyLink, ""}} {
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

type WAPModifySMSPageSteps struct {
	RequestValue       func(legacy.Text) (legacy.Text, error)
	ServerVariable     func(legacy.Text) (legacy.Text, error)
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

func LoadWAPModifySMS(s *WAPModifySMSState, base WAPHomepageSteps, p WAPModifySMSPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifySMSPage(s, p)
}

type wapSMSRun struct{ p WAPModifySMSPageSteps }

func (r wapSMSRun) need(ok bool, stage string) {
	if !ok {
		wapBookActionMust(false, wapModifySMSPending(stage))
	}
}

func (r wapSMSRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue("+name+")")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}

func (r wapSMSRun) lookup(s *WAPModifySMSState) (any, *WAPSMSRegModel) {
	r.need(r.p.NewBLL != nil, "new wap_sms_reg_BLL(saved a)")
	owner := wapBookActionMust(r.p.NewBLL(s.InstanceName))
	if wapNullModelReference(owner) {
		wapBookActionMust(false, legacy.ErrCLRNullString)
	}
	r.need(r.p.GetModel != nil, "saved BLL.GetModel(siteid string)")
	return owner, wapBookActionMust(r.p.GetModel(owner, s.SiteID))
}

func LoadWAPModifySMSPage(s *WAPModifySMSState, p WAPModifySMSPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapSMSRun{p}
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	id := s.UserID
	level := wapBookActionMust(get(s.User, "managerlvl"))
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	r.need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	// Admission precedes the original host read and action selection.
	wapBookActionMust(true, p.IsCheckUserManager(id, level, legacy.Text{}, back))
	r.need(p.ServerVariable != nil, "Request.ServerVariables(HTTP_HOST)")
	host := wapBookActionMust(p.ServerVariable(legacy.TextFromString("HTTP_HOST")))
	s.ToMyLink = concatWAPGateText(legacy.TextFromString("http://"), host, legacy.TextFromString("/"))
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
		s.MyOrder = wapBookActionMust(getText(m, "myorder"))
		s.MyOrderID = wapBookActionMust(format(wapBookActionMust(getNumber(m, "myorderid"))))
		s.CheckCode = wapBookActionMust(getText(m, "checkCode"))
		s.IsClose = wapBookActionMust(format(wapBookActionMust(getNumber(m, "isClose"))))
		s.Remark = wapBookActionMust(getText(m, "remark"))
		s.FirstName = wapBookActionMust(getText(m, "firstname"))
		return nil
	}
	// Request reads, BLL construction and lookup are outside DoSave's catch.
	s.MyOrder = r.request("myorder")
	s.MyOrderID = r.request("myorderid")
	s.CheckCode = r.request("checkcode")
	s.IsClose = r.request("isclose")
	s.Remark = r.request("remark")
	s.FirstName = r.request("firstname")
	owner, m := r.lookup(s)
	inner := submitWAPModifySMS(s, p, owner, m)
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPModifySMSPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	r.need(p.ExceptionText != nil, "catch Exception.ToString")
	v := wapBookActionMust(p.ExceptionText(inner))
	r.need(p.ErrorToString != nil, "catch WapTool.ErrorToString")
	s.ERROR = wapBookActionMust(p.ErrorToString(v))
	return nil
}

func submitWAPModifySMS(s *WAPModifySMSState, p WAPModifySMSPageSteps, owner any, m *WAPSMSRegModel) (err error) {
	defer wapBookActionRecover(&err)
	r := wapSMSRun{p}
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
	assign("myorder", s.MyOrder)
	assign("myorderid", wapBookActionMust(parse(s.MyOrderID)))
	assign("isClose", wapBookActionMust(parse(s.IsClose)))
	assign("checkCode", s.CheckCode)
	assign("remark", s.Remark)
	assign("firstname", s.FirstName)
	if add {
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
