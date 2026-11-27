package auth

import (
	"strings"

	"kelin-go/internal/legacy"
)

// The base lifecycle already verified these self-owned signed claims. Never
// use posted features, vendor data or stale process-wide function-list caches.
func CheckWAPSelfFunction(s *WAPLoadBodyState, fun legacy.Text, page int64, p WAPCheckFunctionSteps) error {
	p.Function = func() (legacy.Text, error) {
		if s == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		if !s.SelfAuthorization.Active {
			return legacy.Text{}, nil
		}
		return legacy.CLRLowerZhCN(legacy.TextFromString(strings.Join(s.SelfAuthorization.Claims.Features, "|")))
	}
	return CheckWAPFunction(s, fun, page, p)
}

// The trial marker is independent of the original culture-substring feature
// check. It is read only at the original Registration edge on this base frame.
func ReadWAPSelfRegistration(s *WAPLoadBodyState) (legacy.Text, error) {
	if s == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	if !s.SelfAuthorization.Active || s.SelfAuthorization.Claims.HasFeature("trial") {
		return legacy.TextFromString("0"), nil
	}
	return legacy.TextFromString("1"), nil
}
