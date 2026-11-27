package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) bindReferenceBookReplySubmission(h *WAPHomepageHTTP, session *ASPNETSession, showClass func(*auth.WAPBookReplyState) error, business auth.WAPBookReplyAddSteps) auth.WAPReferenceBookReplySubmissionSteps {
	return auth.WAPReferenceBookReplySubmissionSteps{
		Method: func() (legacy.Text, error) {
			r, err := h.incoming()
			if err != nil {
				return nil, err
			}
			return legacy.TextFromString(r.Method), nil
		},
		Token: wapReferenceActionTokenSteps(session), Request: wapReferenceActionTokenRequest(h),
		ShowClass: showClass, Business: business,
	}
}
