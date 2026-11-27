package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func basePageInputResponse(h *WAPHomepageHTTP) func() (*auth.BasePageInputResponse, error) {
	return func() (*auth.BasePageInputResponse, error) {
		response, err := h.Response()
		if err != nil {
			return nil, err
		}
		return &auth.BasePageInputResponse{Write: response.Write, End: response.End, Redirect: response.Redirect}, nil
	}
}

func (f LegacyFlow) basePageRequestValue(h *WAPHomepageHTTP) func(legacy.Text) (legacy.Text, error) {
	steps := auth.BasePageInputSteps{
		Lower: legacy.CLRLowerZhCN, Numeric: legacy.CLRIsNumericZhCN,
		Response: basePageInputResponse(h),
		Request: func() (*auth.WAPValueRequest, error) {
			values, err := h.Values()
			if err != nil {
				return nil, err
			}
			// Reuse only the observed System.Web collection adapter, not the
			// PageWap numeric rejection or WAP site/member filtering chain.
			request := auth.WAPRequestValueFromValues(values, auth.WAPRequestValueSteps{})
			return request.Request()
		},
		ToHtm: func(value legacy.Text) (legacy.Text, error) {
			if len(value) == 0 {
				return value, nil
			}
			if f.WAPSettings == nil {
				return nil, auth.ErrBasePageInputPending
			}
			patterns, err := f.WAPSettings.GetAppString(legacy.TextFromString("KL_In"))
			if err != nil {
				return nil, err
			}
			return (legacy.InputFilter{KLIn: patterns.String()}).Admin(value)
		},
	}
	return func(name legacy.Text) (legacy.Text, error) {
		return auth.ReadBasePageRequestValue(name, steps)
	}
}

func basePageManagerSteps(h *WAPHomepageHTTP, session *ASPNETSession, httpStart func() (legacy.Text, error)) auth.BasePageManagerSteps {
	return auth.BasePageManagerSteps{
		HTTPStart: httpStart, Response: basePageInputResponse(h),
		Session: func() (*auth.BasePageInputSession, error) {
			if session == nil {
				return nil, auth.ErrBasePageInputPending
			}
			return &auth.BasePageInputSession{Get: func(key legacy.Text) (*auth.BasePageSessionBox, error) {
				// All property keys in this original leaf are fixed ASCII keys;
				// do not flatten the repeated Session/object reads into a role.
				value, exists := session.GetText(key.String())
				if !exists || value == nil {
					return nil, nil
				}
				return &auth.BasePageSessionBox{ToString: func() (legacy.Text, error) { return value, nil }}, nil
			}}, nil
		},
	}
}
