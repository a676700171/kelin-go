package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyRightPending = errors.New("original bbs/ModifyRight dependency is pending")

type WAPModifyRightState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, Action, SiteRight legacy.Text
	StrHTML                                      *legacy.Text
}

type wapModifyRightConstructorHooks struct {
	Config  func(legacy.Text) (legacy.Text, error)
	Store   func(*WAPModifyRightState, string, legacy.Text) error
	Builder func(*WAPModifyRightState) (*legacy.Text, error)
	Base    func(*WAPModifyRightState) (*WAPLoadBodyState, error)
}

func NewWAPModifyRightState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifyRightState, error) {
	return newWAPModifyRightState(&wapModifyRightConstructorHooks{Config: config})
}

func newWAPModifyRightState(h *wapModifyRightConstructorHooks) (*WAPModifyRightState, error) {
	s := &WAPModifyRightState{}
	if h == nil || h.Config == nil {
		return s, fmt.Errorf("%w: constructor GetAppString(InstanceName)", ErrWAPModifyRightPending)
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	store := func(name string, out *legacy.Text, value legacy.Text) error {
		*out = value
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err = store("a", &s.InstanceName, s.InstanceName); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}} {
		if err = store(f.name, f.out, legacy.Text{}); err != nil {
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
	if err = store("action", &s.Action, legacy.Text{}); err != nil {
		return s, err
	}
	if err = store("siteright", &s.SiteRight, legacy.TextFromString("0")); err != nil {
		return s, err
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPModifyRightPageSteps struct {
	RequestValue       func(legacy.Text) (legacy.Text, error)
	UserText           func(any, string) (legacy.Text, error)
	UserNumber         func(any, string) (int64, error)
	IsCheckUserManager func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	CheckFunction      func(legacy.Text, int64) error
	KLVersion          func() (legacy.Text, error)
	Int64Text          func(int64) (legacy.Text, error)
	Redirect           func(legacy.Text) error
	End                func() error
	UpdateSQL          func(legacy.Text) error
	ExceptionText      func(error) (legacy.Text, error)
	ErrorToString      func(legacy.Text) (legacy.Text, error)
	IsPending          func(error) bool
}

func LoadWAPModifyRight(s *WAPModifyRightState, base WAPHomepageSteps, p WAPModifyRightPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyRightPage(s, p)
}

func LoadWAPModifyRightPage(s *WAPModifyRightState, p WAPModifyRightPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, name string) {
		if !ok {
			wapBookActionMust(false, fmt.Errorf("%w: %s", ErrWAPModifyRightPending, name))
		}
	}
	text := p.UserText
	if text == nil {
		text = WAPUserModelAccessors().UserText
	}
	id := s.UserID
	level := wapBookActionMust(text(s.User, "managerlvl"))
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	wapBookActionMust(true, p.IsCheckUserManager(id, level, legacy.Text{}, back))
	need(p.CheckFunction != nil, "CheckFunction(rol,3)")
	wapBookActionMust(true, p.CheckFunction(legacy.TextFromString("rol"), 3))
	need(p.RequestValue != nil, "GetRequestValue(action)")
	s.Action = wapBookActionMust(p.RequestValue(legacy.TextFromString("action")))
	number := p.UserNumber
	if number == nil {
		number = WAPUserModelAccessors().UserNumber
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	s.SiteRight = wapBookActionMust(format(wapBookActionMust(number(s.Site, "siteRight"))))
	need(p.KLVersion != nil, "live KL_VERSION")
	if textEqual(wapBookActionMust(p.KLVersion()), "2") || textEqual(wapBookActionMust(p.KLVersion()), "3") {
		need(p.Redirect != nil, "Response.Redirect(role list)")
		url := concatWAPGateText(s.HTTPStart, legacy.TextFromString("bbs/smalltypelist.aspx?siteid="), s.SiteID, legacy.TextFromString("&systype=card&sid="), s.SID)
		wapBookActionMust(true, p.Redirect(url))
		need(p.End != nil, "Response.End")
		// Real Redirect aborts first; controlled nonaborting receivers reach End.
		wapBookActionMust(true, p.End())
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	// The request read is outside the original save try/catch.
	s.SiteRight = wapBookActionMust(p.RequestValue(legacy.TextFromString("siteright")))
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		need(p.UpdateSQL != nil, "saved MainBll.UpdateSQL")
		sql := concatWAPGateText(legacy.TextFromString("update [user] set siteright="), s.SiteRight, legacy.TextFromString(" where siteid="), s.SiteID)
		return p.UpdateSQL(sql)
	}()
	if inner == nil {
		s.INFO = legacy.TextFromString("OK")
		return nil
	}
	if errors.Is(inner, ErrWAPModifyRightPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	need(p.ExceptionText != nil, "catch Exception.ToString")
	value := wapBookActionMust(p.ExceptionText(inner))
	need(p.ErrorToString != nil, "catch WapTool.ErrorToString")
	s.ERROR = wapBookActionMust(p.ErrorToString(value))
	return nil
}
