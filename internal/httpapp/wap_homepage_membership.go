package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// GetLang is a page method: read the live Lang when called, not the value at
// request assembly. Existing full-model DAL/accessor callbacks stay untouched.
func (f LegacyFlow) bindHomepageMembership(p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState) auth.WAPHomepageSteps {
	p.Body.User.GetLang = func(title legacy.Text) (legacy.Text, error) {
		if s == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		return auth.GetWAPLang(title, s.Lang)
	}
	return p
}
