package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Assemble the derived page on the already-bound base frame. This does not
// register a route, acquire a session, read form values, or execute statistics.
// Original Exception.ToString remains an explicit dependency, not Go's Error.
func (f LegacyFlow) bindBookListNew(ctx context.Context, s *auth.WAPBookListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookListNewSteps) auth.WAPBookListNewSteps {
	p = f.WAPBLL.BindBookListNew(ctx, p)
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || errors.Is(err, auth.ErrWAPRequestValuePending) ||
			errors.Is(err, legacy.ErrWAPPageURLSearchPending) || prior != nil && prior(err)
	}
	p.Model, p.ObserveSet = base.Body.User, base.Class.ObserveSet
	p.CheckCurrentPage, p.LinkTOP, p.Link = auth.WAPCheckCurrentPage, auth.WAPGetPageLinkShowTOP, auth.WAPGetPageLink
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if h == nil {
			return nil, wapHomepageHTTPPending("forum Request")
		}
		return h.RequestValue(name)
	}
	p.Query = func() (legacy.Text, error) {
		if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		if h == nil {
			return nil, wapHomepageHTTPPending("forum GetUrlQueryString Request")
		}
		return h.PageURL(s.SiteID)
	}
	p.Visit = func(action legacy.Text) error {
		if base.Page.Visit == nil {
			return auth.ErrWAPLiveVisitPending
		}
		return base.Page.Visit(action)
	}
	return p
}

func (f LegacyFlow) bindBookListPage(ctx context.Context, s *auth.WAPBookListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookListPageSteps) auth.WAPBookListPageSteps {
	p.New = f.bindBookListNew(ctx, s, h, base, p.New)
	prior := p.New.IsPending
	p.New.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPCheckFunctionPending) || errors.Is(err, auth.ErrWAPSmallTypeNamePending) || prior != nil && prior(err)
	}
	p.ClassSteps = f.bindBookListClass(ctx, s, h, base, p.ClassSteps)
	p.SearchSteps = f.bindBookListSearch(p.SearchSteps)
	p.Lower, p.ShowTip = legacy.CLRLowerZhCN, base.Body.ShowTip
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	manager := auth.WAPInputManagerFromState(frame, auth.WAPInputManagerSteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf})
	p.IsManager = func(allow, admin legacy.Text) (bool, error) {
		return auth.IsWAPCheckManagerLevel(allow, admin, manager)
	}
	return p
}
