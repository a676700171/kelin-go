package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyPWPending = errors.New("original bbs/ModifyPW dependency is pending")

func wapModifyPWPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPModifyPWPending, name) }

type WAPModifyPWState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, OldPassword, NewPassword, NewRePassword legacy.Text
}

type wapModifyPWConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPModifyPWState, string, legacy.Text) error
	Base   func(*WAPModifyPWState) (*WAPLoadBodyState, error)
}

func NewWAPModifyPWState(config func(legacy.Text) (legacy.Text, error)) (*WAPModifyPWState, error) {
	return newWAPModifyPWState(&wapModifyPWConstructorHooks{Config: config})
}

func newWAPModifyPWState(h *wapModifyPWConstructorHooks) (*WAPModifyPWState, error) {
	s := &WAPModifyPWState{}
	if h == nil || h.Config == nil {
		return s, wapModifyPWPending("constructor GetAppString(InstanceName)")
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
	}{{"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"oldpassword", &s.OldPassword}, {"newpassword", &s.NewPassword}, {"newrepassword", &s.NewRePassword}} {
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

type WAPModifyPWPageSteps struct {
	RequestValue        func(legacy.Text) (legacy.Text, error)
	IsLogin             func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin func() error
	UserText            func(any, string) (legacy.Text, error)
	Trim, Lower, MD5    func(legacy.Text) (legacy.Text, error)
	UpdateSQL           func(any, legacy.Text) error
}

func LoadWAPModifyPW(s *WAPModifyPWState, base WAPHomepageSteps, page WAPModifyPWPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyPWPage(s, page)
}

func wapPersonalEditEqual(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func wapPersonalEditTrim(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	return value.Trim(), nil
}

func LoadWAPModifyPWPage(s *WAPModifyPWState, p WAPModifyPWPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapModifyPWPending("GetRequestValue(action)")
	}
	action, err := p.RequestValue(legacy.TextFromString("action"))
	if err != nil {
		return err
	}
	if p.IsLogin == nil {
		return wapModifyPWPending("IsLogin")
	}
	if err := p.IsLogin(s.UserID, concatWAPGateText(legacy.TextFromString("bbs/modifyuserinfo.aspx?siteid="), s.SiteID)); err != nil {
		return err
	}
	if p.NeedPasswordToAdmin == nil {
		return wapModifyPWPending("needPassWordToAdmin")
	}
	if err := p.NeedPasswordToAdmin(); err != nil {
		return err
	}
	if !textEqual(action, "gomod") {
		return nil
	}
	for _, field := range []struct {
		key string
		out *legacy.Text
	}{{"txtoldPW", &s.OldPassword}, {"txtnewPW", &s.NewPassword}, {"txtrePW", &s.NewRePassword}} {
		value, err := p.RequestValue(legacy.TextFromString(field.key))
		if err != nil {
			return err
		}
		*field.out = value
	}
	trim := p.Trim
	if trim == nil {
		trim = wapPersonalEditTrim
	}
	value, err := trim(s.NewPassword)
	if err != nil {
		return err
	}
	if textEqual(value, "") {
		s.INFO = legacy.TextFromString("NULL")
		return nil
	}
	first, err := trim(s.NewPassword)
	if err != nil {
		return err
	}
	second, err := trim(s.NewRePassword)
	if err != nil {
		return err
	}
	if !wapPersonalEditEqual(first, second) {
		s.INFO = legacy.TextFromString("TWOERR")
		return nil
	}
	userText := p.UserText
	if userText == nil {
		userText = WAPUserModelAccessors().UserText
	}
	password, err := userText(s.User, "password")
	if err != nil {
		return err
	}
	matched := wapPersonalEditEqual(password, s.OldPassword)
	md5 := p.MD5
	if md5 == nil {
		md5 = legacy.MD5Text
	}
	if !matched {
		password, err = userText(s.User, "password")
		if err != nil {
			return err
		}
		if password == nil {
			return legacy.ErrCLRNullString
		}
		lower := p.Lower
		if lower == nil {
			lower = legacy.CLRLowerZhCN
		}
		password, err = lower(password)
		if err != nil {
			return err
		}
		digest, err := md5(s.OldPassword)
		if err != nil {
			return err
		}
		if digest == nil {
			return legacy.ErrCLRNullString
		}
		digest, err = lower(digest)
		if err != nil {
			return err
		}
		matched = wapPersonalEditEqual(password, digest)
	}
	if !matched {
		s.INFO = legacy.TextFromString("OLDERR")
		return nil
	}
	// The receiver is saved before evaluating md5(newpassword); only validation
	// trims the submitted values. The original stores the hash of the raw value.
	bll := s.BLL
	digest, err := md5(s.NewPassword)
	if err != nil {
		return err
	}
	sql := concatWAPGateText(legacy.TextFromString("update [user] set password='"), digest, legacy.TextFromString("',sidtimeout=null where siteid="), s.SiteID, legacy.TextFromString(" and userid="), s.UserID)
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.UpdateSQL == nil {
		return wapModifyPWPending("MainBll.UpdateSQL")
	}
	if err := p.UpdateSQL(bll, sql); err != nil {
		return err
	}
	s.INFO = legacy.TextFromString("OK")
	return nil
}
