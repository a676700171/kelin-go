package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPBaseSiteModifyWML00Pending = errors.New("original Admin/BaseSiteModifyWML00 dependency is pending")

func wapBaseSiteModifyWML00Pending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBaseSiteModifyWML00Pending, name)
}

type WAPBaseSiteModifyWML00State struct {
	*WAPLoadBodyState
	StrTitle2, StrHTML, StrHTML1, StrHTML2, CName, Msg, RegCode, IsReg legacy.Text
}

type wapBaseSiteModifyWML00ConstructorHooks struct {
	Store func(*WAPBaseSiteModifyWML00State, string, legacy.Text) error
	Base  func(*WAPBaseSiteModifyWML00State) (*WAPLoadBodyState, error)
}

func NewWAPBaseSiteModifyWML00State() (*WAPBaseSiteModifyWML00State, error) {
	return newWAPBaseSiteModifyWML00State(nil)
}

func newWAPBaseSiteModifyWML00State(h *wapBaseSiteModifyWML00ConstructorHooks) (*WAPBaseSiteModifyWML00State, error) {
	s := &WAPBaseSiteModifyWML00State{}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"strTitle2", &s.StrTitle2}, {"strHtml", &s.StrHTML}, {"strHtml1", &s.StrHTML1}, {"strHtml2", &s.StrHTML2}, {"cname", &s.CName}, {"msg", &s.Msg}, {"regcode", &s.RegCode}, {"isReg", &s.IsReg}} {
		*field.out = legacy.Text{}
		if h != nil && h.Store != nil {
			if err := h.Store(s, field.name, *field.out); err != nil {
				return s, err
			}
		}
	}
	if h != nil && h.Base != nil {
		var err error
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPBaseSiteModifyWML00PageSteps struct {
	URLQuery      func() (legacy.Text, error)
	CheckManager  func(legacy.Text, legacy.Text, legacy.Text) error
	KLVersion     func() (legacy.Text, error)
	KLIsReg       func() (legacy.Text, error)
	SystemVersion func(legacy.Text, legacy.Text) (legacy.Text, error)
	GetLang       func(legacy.Text) (legacy.Text, error)
}

func LoadWAPBaseSiteModifyWML00(s *WAPBaseSiteModifyWML00State, base WAPHomepageSteps, page WAPBaseSiteModifyWML00PageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBaseSiteModifyWML00Page(s, page)
}

func LoadWAPBaseSiteModifyWML00Page(s *WAPBaseSiteModifyWML00State, p WAPBaseSiteModifyWML00PageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.URLQuery == nil {
		return wapBaseSiteModifyWML00Pending("GetUrlQueryString")
	}
	back, err := p.URLQuery()
	if err != nil {
		return err
	}
	if p.CheckManager == nil {
		return wapBaseSiteModifyWML00Pending("CheckManagerLvl(00)")
	}
	if err := p.CheckManager(legacy.TextFromString("00"), legacy.Text{}, back); err != nil {
		return err
	}
	if p.KLVersion == nil {
		return wapBaseSiteModifyWML00Pending("live KL_VERSION")
	}
	version, err := p.KLVersion()
	if err != nil {
		return err
	}
	if p.SystemVersion == nil {
		return wapBaseSiteModifyWML00Pending("GetSystemVersion")
	}
	value, err := p.SystemVersion(version, legacy.TextFromString("0"))
	if err != nil {
		return err
	}
	s.IsReg = value
	if p.KLIsReg == nil {
		return wapBaseSiteModifyWML00Pending("live KL_ISREG")
	}
	registered, err := p.KLIsReg()
	if err != nil {
		return err
	}
	if p.GetLang == nil {
		return wapBaseSiteModifyWML00Pending("GetLang")
	}
	prefix := s.IsReg
	if textEqual(registered, "1") {
		value, err = p.GetLang(legacy.TextFromString("\u5df2\u6ce8\u518c|\u5df2\u6ce8\u518c|\u5df2\u6ce8\u518c"))
		if err != nil {
			return err
		}
		s.IsReg = concatWAPGateText(prefix, legacy.TextFromString("-["), value, legacy.TextFromString("]"))
	} else {
		value, err = p.GetLang(legacy.TextFromString("\u672a\u6ce8\u518c\uff0c\u8bf7\u8054\u7cfb|\u672a\u6ce8\u518c\uff0c\u8bf7\u8054\u7cfb|\u672a\u6ce8\u518c\uff0c\u8bf7\u8054\u7cfb"))
		if err != nil {
			return err
		}
		s.IsReg = concatWAPGateText(prefix, legacy.TextFromString("-["), value, legacy.TextFromString("<a href=\"http://kelink.com\">Kelink.Com</a>]"))
	}
	return nil
}
