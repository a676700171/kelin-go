package httpapp

import (
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) referenceDelOnlineSteps(tail auth.WAPLoadTailSteps) auth.WAPReferenceDelOnlineSteps {
	return auth.WAPReferenceDelOnlineSteps{
		Get: func(key legacy.Text) (any, error) {
			if f.WAPApplication == nil {
				return nil, auth.ErrWAPReferenceDelOnlinePending
			}
			value, _, err := f.WAPApplication.Get(key)
			return value, err
		},
		Set: func(key legacy.Text, value any) error {
			if f.WAPApplication == nil {
				return auth.ErrWAPReferenceDelOnlinePending
			}
			return f.WAPApplication.Set(key, value)
		},
		ToString: func(value any) (legacy.Text, error) { return legacy.ConcatCLRVisitBoxesZhCN([]any{value}) },
		Parse:    legacy.ParseCLRVisitGeneralDateZhCN,
		Now: func() (legacy.CLRDateTimeValue, error) {
			if tail.Now == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPReferenceDelOnlinePending
			}
			now, err := tail.Now()
			if err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(now, 2)
		},
		Format: legacy.FormatCLRVisitGeneralDateZhCN,
		Delete: tail.DelOnline,
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPLoadTailPending) || errors.Is(err, auth.ErrWAPApplicationPending) || errors.Is(err, legacy.ErrCLRVisitFormatPending)
		},
	}
}
