package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyHeadPending = errors.New("original bbs/ModifyHead dependency is pending")

func wapModifyHeadPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPModifyHeadPending, name)
}

type WAPModifyHeadState struct {
	*WAPLoadBodyState
	InstanceName, TxtPW, ToHead, SysImg, ToHeadImg, INFO, ERROR, ToNickname legacy.Text
}

type wapModifyHeadConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPModifyHeadState, string, legacy.Text) error
	Base   func(*WAPModifyHeadState) (*WAPLoadBodyState, error)
}

func NewWAPModifyHeadState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifyHeadState, error) {
	return newWAPModifyHeadState(&wapModifyHeadConstructorHooks{Config: config})
}

func newWAPModifyHeadState(h *wapModifyHeadConstructorHooks) (*WAPModifyHeadState, error) {
	s := &WAPModifyHeadState{}
	if h == nil || h.Config == nil {
		return s, wapModifyHeadPending("constructor GetAppString(InstanceName)")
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
	}{{"txtPW", &s.TxtPW}, {"tohead", &s.ToHead}, {"sysimg", &s.SysImg}, {"toheadimg", &s.ToHeadImg}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"tonickname", &s.ToNickname}} {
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

type WAPModifyHeadPageSteps struct {
	RequestValue        func(legacy.Text) (legacy.Text, error)
	IsLogin             func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin func() error
	UserText            func(any, string) (legacy.Text, error)
	UpdateSQL           func(any, legacy.Text) error
}

func LoadWAPModifyHead(s *WAPModifyHeadState, base WAPHomepageSteps, page WAPModifyHeadPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyHeadPage(s, page)
}

func LoadWAPModifyHeadPage(s *WAPModifyHeadState, p WAPModifyHeadPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.IsLogin == nil {
		return wapModifyHeadPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, concatWAPGateText(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)); err != nil {
		return err
	}
	if p.NeedPasswordToAdmin == nil {
		return wapModifyHeadPending("needPassWordToAdmin")
	}
	if err := p.NeedPasswordToAdmin(); err != nil {
		return err
	}
	if p.RequestValue == nil {
		return wapModifyHeadPending("GetRequestValue(action)")
	}
	action, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	value, err := p.RequestValue(legacy.TextFromString("sysimg"))
	if err != nil {
		return err
	}
	s.SysImg = value
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	value, err = get(s.User, "headimg")
	if err != nil {
		return err
	}
	s.ToHeadImg = value
	if !textEqual(action, "gomod") {
		return nil
	}
	value, err = p.RequestValue(legacy.TextFromString("toheadimg"))
	if err != nil {
		return err
	}
	s.ToHeadImg = value
	if textEqual(s.ToHeadImg, "") {
		s.ToHeadImg = concatWAPGateText(s.SysImg, legacy.TextFromString(".gif"))
	}
	bll := s.BLL
	sql := concatWAPGateText(legacy.TextFromString("update [user] set headimg='"), s.ToHeadImg, legacy.TextFromString("' where siteid="), s.SiteID, legacy.TextFromString(" and userid="), s.UserID)
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateSQL == nil {
		return wapModifyHeadPending("MainBll.UpdateSQL")
	}
	if err := p.UpdateSQL(bll, sql); err != nil {
		return err
	}
	s.INFO = legacy.TextFromString("OK")
	return nil
}
