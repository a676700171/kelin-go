package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPBookSearchPending = errors.New("original bbs/Book_Search dependency is pending")

type WAPBookSearchState struct{ *WAPLoadBodyState }

func NewWAPBookSearchState() *WAPBookSearchState {
	return &WAPBookSearchState{WAPLoadBodyState: newWAPBaseState()}
}

// Both original Page_Load methods are empty. Search remains the destination
// Book_List form action, not an invented query or redirect on this page.
func LoadWAPBookSearch(s *WAPBookSearchState, base WAPHomepageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	_, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	return err
}
