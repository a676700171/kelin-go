package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPAdminWAPListPending = errors.New("original Admin/admin_waplist dependency is pending")

type WAPAdminWAPListState struct {
	*WAPLoadBodyState
}

type wapAdminWAPListConstructorHooks struct {
	Base func(*WAPAdminWAPListState) (*WAPLoadBodyState, error)
}

func NewWAPAdminWAPListState() (*WAPAdminWAPListState, error) {
	return newWAPAdminWAPListState(nil)
}

func newWAPAdminWAPListState(h *wapAdminWAPListConstructorHooks) (*WAPAdminWAPListState, error) {
	s := &WAPAdminWAPListState{}
	if h != nil && h.Base != nil {
		base, err := h.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

func LoadWAPAdminWAPList(s *WAPAdminWAPListState, base WAPHomepageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPAdminWAPListPage(s)
}

// The original derived Page_Load is empty; PageWap is its only load lifecycle.
func LoadWAPAdminWAPListPage(s *WAPAdminWAPListState) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return nil
}
