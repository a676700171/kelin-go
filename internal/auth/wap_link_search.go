package auth

import "kelin-go/internal/legacy"

type WAPLinkSearchState struct{ *WAPLoadBodyState }

func NewWAPLinkSearchState() *WAPLinkSearchState {
	return &WAPLinkSearchState{WAPLoadBodyState: newWAPBaseState()}
}

// Book_Search's Page_Load is empty; only the inherited PageWap lifecycle runs.
func LoadWAPLinkSearch(s *WAPLinkSearchState, base WAPHomepageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	_, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	return err
}
