package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyDomainPending = errors.New("original bbs/ModifyDomain dependency is pending")
var ErrWAPDomainStringSplitIndex = errors.New("original WapTool.isExistString array index out of range")

func wapModifyDomainPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPModifyDomainPending, stage)
}

type WAPModifyDomainState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, Action, Domain, SQL, HostIP legacy.Text
	UnusedFlag, PD                                         bool
}

type wapModifyDomainConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPModifyDomainState, string, legacy.Text) error
	Bool   func(*WAPModifyDomainState, string, bool) error
	Base   func(*WAPModifyDomainState) (*WAPLoadBodyState, error)
}

func NewWAPModifyDomainState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifyDomainState, error) {
	return newWAPModifyDomainState(&wapModifyDomainConstructorHooks{Config: config})
}

func newWAPModifyDomainState(h *wapModifyDomainConstructorHooks) (*WAPModifyDomainState, error) {
	s := &WAPModifyDomainState{}
	if h == nil || h.Config == nil {
		return s, wapModifyDomainPending("constructor GetAppString(InstanceName)")
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	if h.Store != nil {
		if err := h.Store(s, "a", s.InstanceName); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"action", &s.Action}, {"domain", &s.Domain}, {"c", &s.SQL}, {"hostIP", &s.HostIP}} {
		*f.out = legacy.Text{}
		if h.Store != nil {
			if err := h.Store(s, f.name, *f.out); err != nil {
				return s, err
			}
		}
	}
	if h.Bool != nil {
		if err := h.Bool(s, "pd", false); err != nil {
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

type WAPModifyDomainPageSteps struct {
	RequestValue       func(legacy.Text) (legacy.Text, error)
	UserText           func(any, string) (legacy.Text, error)
	IsCheckUserManager func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	NewBLL             func(legacy.Text) (any, error)
	ServerVariable     func(legacy.Text) (legacy.Text, error)
	KLVersion          func() (legacy.Text, error)
	GetModelWhere      func(any, legacy.Text) (*WAPAdminDomainModel, error)
	GetModelID         func(any, int64) (*WAPAdminDomainModel, error)
	ResetDefaultDomain func() error
	Trim               func(legacy.Text) (legacy.Text, error)
	Lower              func(legacy.Text) (legacy.Text, error)
	IndexOf            WAPCultureIndexOf
	IsExistString      func(legacy.Text, legacy.Text) (bool, error)
	IsExistBinDomain   func(legacy.Text, legacy.Text) (bool, error)
	ModelText          func(*WAPAdminDomainModel, string) (legacy.Text, error)
	ModelNumber        func(*WAPAdminDomainModel, string) (int64, error)
	ParseInt64         func(legacy.Text) (int64, error)
	Int64Text          func(int64) (legacy.Text, error)
	GetListCount       func(any, legacy.Text) (int32, error)
	UpdateSQL          func(legacy.Text) error
	ExceptionText      func(error) (legacy.Text, error)
	ErrorToString      func(legacy.Text) (legacy.Text, error)
	IsPending          func(error) bool
}

func LoadWAPModifyDomain(s *WAPModifyDomainState, base WAPHomepageSteps, p WAPModifyDomainPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyDomainPage(s, p)
}

type wapDomainRun struct{ p WAPModifyDomainPageSteps }

func (r wapDomainRun) need(ok bool, stage string) {
	if !ok {
		wapBookActionMust(false, wapModifyDomainPending(stage))
	}
}

func (r wapDomainRun) request(key string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue("+key+")")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(key)))
}

func (r wapDomainRun) text(m *WAPAdminDomainModel) legacy.Text {
	if r.p.ModelText != nil {
		return wapBookActionMust(r.p.ModelText(m, "domain"))
	}
	if m == nil {
		wapBookActionMust(false, legacy.ErrCLRNullString)
	}
	return m.Domain
}

func (r wapDomainRun) parse(v legacy.Text) int64 {
	parse := r.p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(parse(v))
}

func LoadWAPModifyDomainPage(s *WAPModifyDomainState, p WAPModifyDomainPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapDomainRun{p}
	s.Action = r.request("action")
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	level := wapBookActionMust(get(s.User, "managerlvl"))
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	r.need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	wapBookActionMust(true, p.IsCheckUserManager(s.UserID, level, legacy.Text{}, back))
	r.need(p.NewBLL != nil, "new DomainName_BLL(saved a)")
	owner := wapBookActionMust(p.NewBLL(s.InstanceName))
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	r.need(p.ServerVariable != nil, "ServerVariables(LOCAL_ADDR)")
	s.HostIP = wapBookActionMust(p.ServerVariable(legacy.TextFromString("LOCAL_ADDR")))
	r.need(p.KLVersion != nil, "live KL_VERSION")
	if !textEqual(wapBookActionMust(p.KLVersion()), "2") && !textEqual(wapBookActionMust(p.KLVersion()), "3") {
		s.PD = true
	}
	if textEqual(s.Action, "gomod") {
		inner := submitWAPModifyDomain(s, p, owner)
		if inner != nil {
			if errors.Is(inner, ErrWAPModifyDomainPending) || p.IsPending != nil && p.IsPending(inner) {
				return inner
			}
			r.need(p.ExceptionText != nil, "catch Exception.ToString")
			value := wapBookActionMust(p.ExceptionText(inner))
			r.need(p.ErrorToString != nil, "catch WapTool.ErrorToString")
			s.ERROR = wapBookActionMust(p.ErrorToString(value))
		}
	}
	// This page reloads even after a caught failed save; SMS pages do not.
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	predicate := concatWAPGateText(legacy.TextFromString(" id<>1 and  siteid="), wapBookActionMust(format(r.parse(s.SiteID))))
	r.need(p.GetModelWhere != nil, "saved DomainName.GetModel(site predicate)")
	m := wapBookActionMust(p.GetModelWhere(owner, predicate))
	if m != nil {
		s.Domain = r.text(m)
	}
	return nil
}

func submitWAPModifyDomain(s *WAPModifyDomainState, p WAPModifyDomainPageSteps, owner any) (err error) {
	defer wapBookActionRecover(&err)
	r := wapDomainRun{p}
	r.need(p.ResetDefaultDomain != nil, "PageWap.setDefaultdn cache reset")
	wapBookActionMust(true, p.ResetDefaultDomain())
	s.Domain = r.request("domain")
	trim := p.Trim
	if trim == nil {
		trim = func(v legacy.Text) (legacy.Text, error) {
			if v == nil {
				return nil, legacy.ErrCLRNullString
			}
			return v.Trim(), nil
		}
	}
	lower := p.Lower
	if lower == nil {
		lower = legacy.CLRLowerZhCN
	}
	s.Domain = wapBookActionMust(lower(wapBookActionMust(trim(s.Domain))))
	r.need(p.GetModelID != nil, "saved DomainName.GetModel(1L)")
	m := wapBookActionMust(p.GetModelID(owner, 1))
	exists := p.IsExistString
	if exists == nil {
		exists = func(search, key legacy.Text) (bool, error) { return WAPDomainIsExistString(search, key, p.IndexOf) }
	}
	if wapBookActionMust(exists(s.Domain, r.text(m))) {
		s.INFO = legacy.TextFromString("HASEXIST")
		return nil
	}
	r.need(p.IndexOf != nil, "domain.IndexOf(root.domain)")
	if wapBookActionMust(p.IndexOf(s.Domain, r.text(m))) >= 0 {
		s.INFO = legacy.TextFromString("HASEXIST")
		return nil
	}
	r.need(p.IsExistBinDomain != nil, "static WapTool.isExistBinDomain")
	if wapBookActionMust(p.IsExistBinDomain(s.SiteID, s.Domain)) {
		s.INFO = legacy.TextFromString("HASEXIST")
		return nil
	}
	var enabled int64
	if p.ModelNumber != nil {
		enabled = wapBookActionMust(p.ModelNumber(m, "isUseDNS"))
	} else {
		if m == nil {
			return legacy.ErrCLRNullString
		}
		enabled = m.IsUseDNS
	}
	if enabled != 1 {
		s.INFO = legacy.TextFromString("CLOSE")
		return nil
	}
	x := legacy.TextFromString
	if textEqual(s.Domain, "") {
		s.SQL = concatWAPGateText(x("delete from  [domainname]  where id<>1 and  siteid="), s.SiteID)
		r.need(p.UpdateSQL != nil, "MainBll.UpdateSQL(delete)")
		wapBookActionMust(true, p.UpdateSQL(s.SQL))
		s.INFO = x("UPOK")
		return nil
	}
	r.need(p.GetListCount != nil, "saved DomainName.GetListCount(site)")
	count := wapBookActionMust(p.GetListCount(owner, concatWAPGateText(x(" id<>1 and siteid="), s.SiteID)))
	if count > 0 {
		s.SQL = concatWAPGateText(x("Update [domainname] set domain='"), s.Domain, x("',realpath='http://"), s.Domain, x("/wapindex.aspx?siteid="), s.SiteID, x("',title='"), s.UserID, x("' where id<>1 and siteid="), s.SiteID)
	} else {
		s.SQL = concatWAPGateText(x("insert into [domainname] (domain,realpath,title,siteimg,siteid) values ('"), s.Domain, x("','http://"), s.Domain, x("/wapindex.aspx?siteid="), s.SiteID, x("','"), s.UserID, x("',getdate(),"), s.SiteID, x(")"))
	}
	r.need(p.UpdateSQL != nil, "MainBll.UpdateSQL(saved raw command)")
	wapBookActionMust(true, p.UpdateSQL(s.SQL))
	if count > 0 {
		s.INFO = x("UPOK")
	} else {
		s.INFO = x("ADDOK")
	}
	return nil
}

// The original helper inspects only two split entries, and only when | is
// after position zero. Its searches retain the supplied CLR culture semantics.
func WAPDomainIsExistString(search, key legacy.Text, index WAPCultureIndexOf) (exists bool, err error) {
	defer wapBookActionRecover(&err)
	r := wapDomainRun{}
	r.need(index != nil, "WapTool.isExistString CLR IndexOf")
	if wapBookActionMust(index(key, legacy.TextFromString("|"))) <= 0 {
		return wapBookActionMust(index(search, key)) >= 0, nil
	}
	if key == nil {
		return false, legacy.ErrCLRNullString
	}
	parts := []legacy.Text{}
	start := 0
	for i := 0; i <= len(key); i++ {
		if i == len(key) || key[i] == '|' {
			parts = append(parts, key[start:i])
			start = i + 1
		}
	}
	for i := 0; i < 2; i++ {
		if i >= len(parts) {
			return false, ErrWAPDomainStringSplitIndex
		}
		if wapBookActionMust(index(search, parts[i])) >= 0 {
			return true, nil
		}
	}
	return false, nil
}
