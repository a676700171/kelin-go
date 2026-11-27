package httpapp

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapHomepageVisitPending(err error) bool {
	for _, pending := range []error{
		auth.ErrWAPLiveVisitPending, auth.ErrWAPUserVisitBLLPending, auth.ErrWAPUserVisitDALPending,
		auth.ErrWAPCounterConstructorPending, auth.ErrWAPCounterMapperPending,
		auth.ErrWAPBootstrapPending, auth.ErrWAPLoadBodyPending,
		ErrWAPHomepageHTTPPending, legacy.ErrAppSettingsPending,
		legacy.ErrCLRVisitFormatPending, legacy.ErrCLRVisitAgentCulturePending,
	} {
		if errors.Is(err, pending) {
			return true
		}
	}
	return false
}

func wapHomepageVisitCultureIndexOf(index auth.WAPCultureIndexOf) auth.WAPCultureIndexOf {
	if index == nil {
		return nil
	}
	return func(source, value legacy.Text) (int, error) {
		result, err := index(source, value)
		if err != nil && !errors.Is(err, legacy.ErrCLRNullString) && !errors.Is(err, auth.ErrWAPCultureValueNull) && !errors.Is(err, auth.ErrWAPCultureStartIndex) {
			// An internal NLS adapter fault is not a witnessed CLR exception to
			// swallow in VisiteCount's original catch(Exception).
			return 0, fmt.Errorf("%w: culture search: %w", auth.ErrWAPLiveVisitPending, err)
		}
		return result, err
	}
}

// Bind the original method lazily to this page, before CheckView captures it.
// Reached migration gaps remain errors; merely binding does not execute writes.
func (f LegacyFlow) bindHomepageVisit(ctx context.Context, p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPHomepageSteps {
	if p.Page.Visit != nil {
		return p
	}
	visit := f.homepageVisitSteps(ctx, p, h)
	p.Page.Visit = func(action legacy.Text) error {
		return auth.RunWAPLiveVisit(s, action, visit)
	}
	return p
}

// Compose dependencies without reading requests/models or opening connections.
func (f LegacyFlow) homepageVisitSteps(ctx context.Context, p auth.WAPHomepageSteps, h *WAPHomepageHTTP) auth.WAPLiveVisitSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	index := wapHomepageVisitCultureIndexOf(culture.IndexOf)
	visit := auth.WAPLiveVisitSteps{
		Now: func() (legacy.CLRDateTimeValue, error) {
			if p.Body.Clock != nil {
				now, err := p.Body.Clock()
				if err != nil {
					return legacy.CLRDateTimeValue{}, err
				}
				return legacy.CLRBusinessDateTime(now, 2)
			}
			if f.Now == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPLiveVisitPending
			}
			return legacy.CLRBusinessDateTime(f.Now(), 2)
		},
		Browser: legacy.BrowserCLRVisit,
		OS: func(value legacy.Text) (legacy.Text, error) {
			return legacy.OsystemCLRVisit(value, index)
		},
		DayOfWeekText: legacy.FormatCLRVisitDayOfWeekZhCN,
		ParseInt32:    legacy.ParseCLRVisitDayOfWeekZhCN,
		DateFormat:    legacy.FormatCLRVisitDateZhCN,
		Int32Text:     legacy.FormatCLRVisitInt32ZhCN,
		BoxedConcat:   legacy.ConcatCLRVisitBoxesZhCN,
		Week:          legacy.CLRVisitWeek,
		IndexOf:       index,
		SiteText: func(model any, property string) (legacy.Text, error) {
			if p.Body.User.UserText == nil {
				return nil, auth.ErrWAPLiveVisitPending
			}
			return p.Body.User.UserText(model, property)
		},
		Regular: func(value legacy.Text, key int32) (int64, error) {
			return legacy.CLRVisitLevelRegularZhCN(value, key), nil
		},
		Config:    f.WAPSettings.GetAppString,
		IsPending: wapHomepageVisitPending,
		Request: func() (*auth.WAPVisitRequest, error) {
			request, err := h.Request()
			if request == nil || err != nil {
				return nil, err
			}
			return &auth.WAPVisitRequest{ServerVariables: func() (*auth.WAPVisitServerVariables, error) {
				if request.ServerVariables == nil {
					return nil, auth.ErrWAPLiveVisitPending
				}
				variables, err := request.ServerVariables()
				if variables == nil || err != nil {
					return nil, err
				}
				return &auth.WAPVisitServerVariables{Get: func(name legacy.Text) (legacy.Text, error) {
					if variables.Get == nil {
						return nil, auth.ErrWAPLiveVisitPending
					}
					return variables.Get(name)
				}}, nil
			}}, nil
		},
	}
	visit = f.WAPBLL.BindUserVisit(ctx, visit)
	return f.WAPBLL.BindCounter(ctx, visit, auth.WAPCounterFormattingZhCN())
}
