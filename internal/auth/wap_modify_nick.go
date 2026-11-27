package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyNickPending = errors.New("original bbs/ModifyNick dependency is pending")

func wapModifyNickPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPModifyNickPending, name)
}

type WAPModifyNickState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, ToNickname, BackURL legacy.Text
}

type wapModifyNickConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPModifyNickState, string, legacy.Text) error
	Base   func(*WAPModifyNickState) (*WAPLoadBodyState, error)
}

func NewWAPModifyNickState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifyNickState, error) {
	return newWAPModifyNickState(&wapModifyNickConstructorHooks{Config: config})
}

func newWAPModifyNickState(h *wapModifyNickConstructorHooks) (*WAPModifyNickState, error) {
	s := &WAPModifyNickState{}
	if h == nil || h.Config == nil {
		return s, wapModifyNickPending("constructor GetAppString(InstanceName)")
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
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"tonickname", &s.ToNickname}, {"backurl", &s.BackURL}} {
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

type WAPModifyNickPageSteps struct {
	RequestValue        func(legacy.Text) (legacy.Text, error)
	QueryGet            func(legacy.Text) (legacy.Text, error)
	FormGet             func(legacy.Text) (legacy.Text, error)
	URLDecode           func(legacy.Text) (legacy.Text, error)
	URLtoWAP            func(legacy.Text) (legacy.Text, error)
	IsLogin             func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin func() error
	UserText            func(any, string) (legacy.Text, error)
	Trim                func(legacy.Text) (legacy.Text, error)
	HasExistNickname    func(any, legacy.Text, legacy.Text) (bool, error)
	UpdateSQL           func(any, legacy.Text) error
}

func LoadWAPModifyNick(s *WAPModifyNickState, base WAPHomepageSteps, page WAPModifyNickPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyNickPage(s, page)
}

func LoadWAPModifyNickPage(s *WAPModifyNickState, p WAPModifyNickPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapModifyNickPending("GetRequestValue(action)")
	}
	action, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	if p.IsLogin == nil {
		return wapModifyNickPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, concatWAPGateText(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)); err != nil {
		return err
	}
	if p.NeedPasswordToAdmin == nil {
		return wapModifyNickPending("needPassWordToAdmin")
	}
	if err := p.NeedPasswordToAdmin(); err != nil {
		return err
	}
	key := legacy.TextFromString("backurl")
	if p.QueryGet == nil {
		return wapModifyNickPending("Request.QueryString.Get(backurl)")
	}
	value, err := p.QueryGet(key)
	if err != nil {
		return err
	}
	s.BackURL = value
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		if p.FormGet == nil {
			return wapModifyNickPending("Request.Form.Get(backurl)")
		}
		value, err = p.FormGet(key)
		if err != nil {
			return err
		}
		s.BackURL = value
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)
	}
	if p.URLDecode == nil {
		return wapModifyNickPending("HttpUtility.UrlDecode(string)")
	}
	value, err = p.URLDecode(s.BackURL)
	if err != nil {
		return err
	}
	s.BackURL = value
	if p.URLtoWAP == nil {
		return wapModifyNickPending("WapTool.URLtoWAP")
	}
	value, err = p.URLtoWAP(s.BackURL)
	if err != nil {
		return err
	}
	s.BackURL = value
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	value, err = get(s.User, "nickname")
	if err != nil {
		return err
	}
	s.ToNickname = value
	if !textEqual(action, "gomod") {
		return nil
	}
	value, err = p.RequestValue(legacy.TextFromString("tonickname"))
	if err != nil {
		return err
	}
	s.ToNickname = value
	if s.ToNickname == nil {
		return legacy.ErrCLRNullString
	}
	if len(s.ToNickname) > 15 {
		s.ToNickname = append(legacy.Text{}, s.ToNickname[:15]...)
	}
	trim := p.Trim
	if trim == nil {
		trim = wapPersonalEditTrim
	}
	value, err = trim(s.ToNickname)
	if err != nil {
		return err
	}
	if textEqual(value, "") {
		s.INFO = legacy.TextFromString("NULL")
		return nil
	}
	bll := s.BLL
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.HasExistNickname == nil {
		return wapModifyNickPending("MainBll.isHasExistNickname")
	}
	exists, err := p.HasExistNickname(bll, s.SiteID, s.ToNickname)
	if err != nil {
		return err
	}
	if exists {
		s.INFO = legacy.TextFromString("HASEXIST")
		return nil
	}
	bll = s.BLL
	sql := concatWAPGateText(legacy.TextFromString("update [user] set nickname='"), s.ToNickname, legacy.TextFromString("' where siteid="), s.SiteID, legacy.TextFromString(" and userid="), s.UserID)
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateSQL == nil {
		return wapModifyNickPending("MainBll.UpdateSQL")
	}
	if err := p.UpdateSQL(bll, sql); err != nil {
		return err
	}
	s.INFO = legacy.TextFromString("OK")
	return nil
}
