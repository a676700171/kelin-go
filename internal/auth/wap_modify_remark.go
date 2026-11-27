package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyRemarkPending = errors.New("original bbs/ModifyRemark dependency is pending")

func wapModifyRemarkPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPModifyRemarkPending, name)
}

type WAPModifyRemarkState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR legacy.Text
}

type wapModifyRemarkConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPModifyRemarkState, string, legacy.Text) error
	Base   func(*WAPModifyRemarkState) (*WAPLoadBodyState, error)
}

func NewWAPModifyRemarkState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifyRemarkState, error) {
	return newWAPModifyRemarkState(&wapModifyRemarkConstructorHooks{Config: config})
}

func newWAPModifyRemarkState(h *wapModifyRemarkConstructorHooks) (*WAPModifyRemarkState, error) {
	s := &WAPModifyRemarkState{}
	if h == nil || h.Config == nil {
		return s, wapModifyRemarkPending("constructor GetAppString(InstanceName)")
	}
	value, err := h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = value
	if h.Store != nil {
		if err := h.Store(s, "a", value); err != nil {
			return s, err
		}
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}} {
		*field.out = legacy.Text{}
		if h.Store != nil {
			if err := h.Store(s, field.name, *field.out); err != nil {
				return s, err
			}
		}
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPModifyRemarkPageSteps struct {
	RequestValue        func(legacy.Text) (legacy.Text, error)
	IsLogin             func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin func() error
	UserText            func(any, string) (legacy.Text, error)
	SetText             func(any, string, legacy.Text) error
	UpdateUserWAP       func(any, any) error
	ExceptionText       func(error) (legacy.Text, error)
	ErrorToString       func(legacy.Text) (legacy.Text, error)
	IsPending           func(error) bool
}

func LoadWAPModifyRemark(s *WAPModifyRemarkState, base WAPHomepageSteps, page WAPModifyRemarkPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyRemarkPage(s, page)
}

func LoadWAPModifyRemarkPage(s *WAPModifyRemarkState, p WAPModifyRemarkPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.IsLogin == nil {
		return wapModifyRemarkPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, concatWAPGateText(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)); err != nil {
		return err
	}
	if p.NeedPasswordToAdmin == nil {
		return wapModifyRemarkPending("needPassWordToAdmin")
	}
	if err := p.NeedPasswordToAdmin(); err != nil {
		return err
	}
	if p.RequestValue == nil {
		return wapModifyRemarkPending("GetRequestValue(action)")
	}
	action, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	if !textEqual(action, "gomod") {
		return nil
	}
	err = submitWAPModifyRemark(s, p)
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPModifyRemarkPending) || (p.IsPending != nil && p.IsPending(err)) {
		return err
	}
	if p.ExceptionText == nil {
		return wapModifyRemarkPending("catch Exception.ToString")
	}
	value, err := p.ExceptionText(err)
	if err != nil {
		return err
	}
	if p.ErrorToString == nil {
		return wapModifyRemarkPending("catch WapTool.ErrorToString")
	}
	value, err = p.ErrorToString(value)
	if err != nil {
		return err
	}
	s.ERROR = value
	return nil
}

func submitWAPModifyRemark(s *WAPModifyRemarkState, p WAPModifyRemarkPageSteps) error {
	access := WAPUserModelAccessors()
	get, set := p.UserText, p.SetText
	if get == nil {
		get = access.UserText
	}
	if set == nil {
		set = access.SetText
	}
	model := s.User
	value, err := p.RequestValue(legacy.TextFromString("remark"))
	if err != nil {
		return err
	}
	if err := set(model, "remark", value); err != nil {
		return err
	}
	value, err = get(s.User, "remark")
	if err != nil {
		return err
	}
	if value == nil {
		return legacy.ErrCLRNullString
	}
	if len(value) > 50 {
		model = s.User
		value, err = get(s.User, "remark")
		if err != nil {
			return err
		}
		if value == nil {
			return legacy.ErrCLRNullString
		}
		if len(value) < 50 {
			return wapModifyRemarkPending("changed remark Substring length")
		}
		if err := set(model, "remark", append(legacy.Text{}, value[:50]...)); err != nil {
			return err
		}
	}
	bll, user := s.BLL, s.User
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateUserWAP == nil {
		return wapModifyRemarkPending("MainBll.UpdateUser_WAP")
	}
	if err := p.UpdateUserWAP(bll, user); err != nil {
		return err
	}
	s.INFO = legacy.TextFromString("OK")
	return nil
}
