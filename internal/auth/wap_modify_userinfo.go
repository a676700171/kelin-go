package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPModifyUserInfoPending = errors.New("original bbs/modifyuserinfo dependency is pending")

type WAPModifyUserInfoState struct {
	*WAPLoadBodyState
}

type wapModifyUserInfoConstructorHooks struct {
	Base func(*WAPModifyUserInfoState) (*WAPLoadBodyState, error)
}

func NewWAPModifyUserInfoState() (*WAPModifyUserInfoState, error) {
	return newWAPModifyUserInfoState(nil)
}

func newWAPModifyUserInfoState(h *wapModifyUserInfoConstructorHooks) (*WAPModifyUserInfoState, error) {
	s := &WAPModifyUserInfoState{}
	if h != nil && h.Base != nil {
		var err error
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

func LoadWAPModifyUserInfo(s *WAPModifyUserInfoState, base WAPHomepageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPModifyUserInfoPage(s)
}

// The original personal-settings menu has an empty Page_Load, not a login gate.
func LoadWAPModifyUserInfoPage(s *WAPModifyUserInfoState) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return nil
}
