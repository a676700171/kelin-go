package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The original password boundary includes its own visit, request and flag
// writes. Bind those edges without executing them or replacing the base view.
func (f LegacyFlow) bookViewAdminPassword(ctx context.Context, s *auth.WAPBookViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, body auth.WAPBookViewBodySteps) func() error {
	return func() error {
		if s == nil {
			return legacy.ErrCLRNullString
		}
		return f.wapPageAdminPassword(ctx, s.WAPLoadBodyState, h, base, body.RequestValue, body.FcountFlag, body.IndexOf)()
	}
}

// Both forum pages inherit this same PageWap password operation. Keep the
// base frame shared, including its Visit and online flag write boundaries.
func (f LegacyFlow) wapPageAdminPassword(ctx context.Context, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, request func(legacy.Text) (legacy.Text, error), flag func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error), index auth.WAPCultureIndexOf) func() error {
	return f.wapPageAdminPasswordWithTargets(ctx, s, h, base, request, flag, index, nil)
}

func (f LegacyFlow) wapPageAdminPasswordWithTargets(ctx context.Context, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, request func(legacy.Text) (legacy.Text, error), flag func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error), index auth.WAPCultureIndexOf, targets *auth.WAPNativePasswordTargets) func() error {
	update := f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).UpdateSQL
	return func() error {
		if s == nil {
			return legacy.ErrCLRNullString
		}
		message := f.homepageNeedPasswordSteps(base, s, h)
		message.NativePasswordTargets = targets
		p := auth.WAPNeedPasswordToAdminFromState(s, auth.WAPNeedPasswordToAdminSteps{
			Visit: func(action legacy.Text) error {
				if base.Page.Visit == nil {
					return auth.ErrWAPLiveVisitPending
				}
				return base.Page.Visit(action)
			},
			Request: request,
			Flag:    flag,
			CheckCode: func() (legacy.Text, error) {
				if s.PageStatics == nil {
					return nil, auth.ErrWAPRequestValuePending
				}
				return s.PageStatics.CheckCode, nil
			},
			MD5: legacy.MD5Text, Lower: legacy.CLRLowerZhCN,
			UpdateSQL: update,
			IndexOf:   index,
			URLQuery: func() (legacy.Text, error) {
				if targets != nil {
					return targets.SubmitURL(), nil
				}
				if h == nil {
					return nil, wapHomepageHTTPPending("Book_View admin password GetUrlQueryString")
				}
				if s.SIDReadState == nil {
					return nil, legacy.ErrCLRNullString
				}
				return h.PageURL(s.SiteID)
			},
			ShowNeedPassword: func(tip, back legacy.Text) error {
				return auth.ShowWAPLiveNeedPassword(s, tip, back, message)
			},
		})
		return auth.NeedWAPPasswordToAdmin(p)
	}
}
