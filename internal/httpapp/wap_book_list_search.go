package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) bindBookListSearch(p auth.WAPBookListSearchSteps) auth.WAPBookListSearchSteps {
	if p.Config == nil {
		p.Config = func(name legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPBookListPending
			}
			return f.WAPSettings.GetAppString(name)
		}
	}
	if p.Numeric == nil {
		p.Numeric = func(value legacy.Text) (bool, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		}
	}
	return p
}
