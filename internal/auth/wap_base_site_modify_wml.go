package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPBaseSiteModifyWMLPending = errors.New("original Admin/BaseSiteModifyWML dependency is pending")

func wapBaseSiteModifyWMLPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBaseSiteModifyWMLPending, name)
}

type WAPBaseSiteModifyWMLState struct {
	*WAPLoadBodyState
	StrTitle2, StrHTML, StrHTML1, StrHTML2, CName, Msg legacy.Text
}

type wapBaseSiteModifyWMLConstructorHooks struct {
	Store func(*WAPBaseSiteModifyWMLState, string, legacy.Text) error
	Base  func(*WAPBaseSiteModifyWMLState) (*WAPLoadBodyState, error)
}

func NewWAPBaseSiteModifyWMLState() (*WAPBaseSiteModifyWMLState, error) {
	return newWAPBaseSiteModifyWMLState(nil)
}

func newWAPBaseSiteModifyWMLState(h *wapBaseSiteModifyWMLConstructorHooks) (*WAPBaseSiteModifyWMLState, error) {
	s := &WAPBaseSiteModifyWMLState{}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"strTitle2", &s.StrTitle2}, {"strHtml", &s.StrHTML}, {"strHtml1", &s.StrHTML1}, {"strHtml2", &s.StrHTML2}, {"cname", &s.CName}, {"msg", &s.Msg}} {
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

type WAPBaseSiteModifyWMLPageSteps struct {
	UserText           func(any, string) (legacy.Text, error)
	ClassAdmin         func(*WAPClassModel) (legacy.Text, error)
	URLQuery           func() (legacy.Text, error)
	IsCheckUserManager func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
}

func LoadWAPBaseSiteModifyWML(s *WAPBaseSiteModifyWMLState, base WAPHomepageSteps, page WAPBaseSiteModifyWMLPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBaseSiteModifyWMLPage(s, page)
}

func LoadWAPBaseSiteModifyWMLPage(s *WAPBaseSiteModifyWMLState, p WAPBaseSiteModifyWMLPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	id := s.UserID
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	level, err := get(s.User, "managerlvl")
	if err != nil {
		return err
	}
	classAdmin := p.ClassAdmin
	if classAdmin == nil {
		classAdmin = func(m *WAPClassModel) (legacy.Text, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			return m.Admin, nil
		}
	}
	admin, err := classAdmin(s.Class)
	if err != nil {
		return err
	}
	if p.URLQuery == nil {
		return wapBaseSiteModifyWMLPending("GetUrlQueryString")
	}
	back, err := p.URLQuery()
	if err != nil {
		return err
	}
	if p.IsCheckUserManager == nil {
		return wapBaseSiteModifyWMLPending("IsCheckUserManager")
	}
	return p.IsCheckUserManager(id, level, admin, back)
}
