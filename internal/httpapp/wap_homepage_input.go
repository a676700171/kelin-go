package httpapp

import (
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Supply this callback to WAPHomepageHTTPOptions.RequestValue. It retains the
// current page's live model/filter/tip state across all Load input intervals;
// no capture of a pre-load site or silent manager/tip fallback is permitted.
func WAPHomepageRequestValue(s *auth.WAPLoadBodyState, filter auth.WAPInputFilterSteps, request auth.WAPRequestValueSteps) func(legacy.RequestValues, legacy.Text) (legacy.Text, error) {
	filter = auth.WAPInputFilterFromState(s, filter)
	request.ToHtm = func(value legacy.Text) (legacy.Text, error) { return auth.FilterWAPRequest(value, filter) }
	return func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
		return auth.ReadWAPRequestValue(name, auth.WAPRequestValueFromValues(values, request))
	}
}

// Bind after the caller supplies the real ShowTip chain. No Request, model,
// settings or culture operation occurs while assembling this callback.
func (f LegacyFlow) bindHomepageRequestValue(h *WAPHomepageHTTP, s *auth.WAPLoadBodyState, p auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	manager := auth.WAPInputManagerFromState(s, auth.WAPInputManagerSteps{
		IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, Lower: legacy.CLRLowerZhCN,
		RequestURL: func() (legacy.Text, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("manager Request")
			}
			value, err := h.ServerVariable(legacy.TextFromString("URL"))
			if errors.Is(err, ErrWAPHomepageHTTPPending) {
				return nil, fmt.Errorf("%w: %w", auth.ErrWAPRequestValuePending, err)
			}
			return value, err
		},
	})
	filter := auth.WAPInputFilterSteps{
		Manager: func(allow, admin legacy.Text) (bool, error) { return auth.CheckWAPInputManager(allow, admin, manager) },
		Config: func(name legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPRequestValuePending
			}
			value, err := f.WAPSettings.GetAppString(name)
			if err != nil {
				return nil, err
			}
			return value, nil
		},
	}
	if h != nil {
		h.options.RequestValue = WAPHomepageRequestValue(s, filter, auth.WAPRequestValueSteps{
			Lower: legacy.CLRLowerZhCN, Numeric: auth.WAPRequestNumeric, ShowTip: p.Body.ShowTip,
		})
		p.Input.Source.RequestValue = h.RequestValue
		p.Body.RequestValue = h.RequestValue
	}
	return p
}
