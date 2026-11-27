package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type wapReferenceBookViewFrame struct {
	Preparation *auth.WAPReferenceBookViewPreparation
	Book        *auth.WAPReferenceBookModel
	ReplyUsers  *auth.WAPReferenceReplyUsers
}

// Prepare the reference-only display data inside the retained lifecycle. This
// binder performs no requests, queries, cache reads, or duplicate Page_Load.
func (f LegacyFlow) bindReferenceBookViewPage(ctx context.Context, frame *wapReferenceBookViewFrame, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookViewPageSteps) (auth.WAPBookViewPageSteps, error) {
	if frame == nil || frame.Preparation == nil || frame.Preparation.Page == nil {
		return p, auth.ErrWAPBookViewPending
	}
	s := frame.Preparation.Page
	p = f.bindReferenceBookNavigation(p)
	if p.Business.Charge.ToWML == nil {
		p.Business.Charge.ToWML = f.wapRendering(ctx).WithReferenceLoginHint().Convert
	}
	frame.ReplyUsers = &auth.WAPReferenceReplyUsers{Page: s}
	p.Business = f.WAPBLL.BindReferenceBookViewBody(ctx, p.Business, func(book *auth.WAPReferenceBookModel) error {
		if frame.Preparation == nil || frame.Preparation.Page != s {
			return auth.ErrWAPBookViewPending
		}
		frame.Book = book
		return nil
	})
	p.Business.Navigation.ReplyCache = f.WAPCache.BindReferenceBookViewReplyCache(p.Business.Navigation.ReplyCache)
	p.Business.Navigation.ReplyList = f.WAPCache.BindReferenceBookViewReplyList(p.Business.Navigation.ReplyList)
	p.Business.Navigation.LoadReplyList = func(current *auth.WAPBookViewState, user, ad, owner any, steps auth.WAPBookViewReplyListSteps) error {
		if current != s {
			return auth.ErrWAPBookViewPending
		}
		return auth.LoadWAPReferenceBookViewReplies(current, user, ad, owner, steps, func(saved any, where legacy.Text, direction int32) (*auth.WAPBBSReplyList, error) {
			bll, ok := saved.(*repository.WAPBBSReplyBLL)
			if !ok || bll == nil {
				return nil, auth.ErrWAPBookViewPending
			}
			return bll.GetReferenceListTopVo(where, direction)
		})
	}
	prior := p.Business.Navigation.Tail.BeforeVisit
	p.Business.Navigation.Tail.BeforeVisit = func(current *auth.WAPBookViewState) error {
		if current != s || frame.Preparation == nil || frame.Preparation.Page != s {
			return auth.ErrWAPBookViewPending
		}
		if prior != nil {
			if err := prior(current); err != nil {
				return err
			}
		}
		if frame.Preparation == nil || frame.Preparation.Page != s || frame.ReplyUsers == nil || frame.ReplyUsers.Page != s {
			return auth.ErrWAPBookViewPending
		}
		return frame.ReplyUsers.Prepare(auth.WAPReferenceReplyUserSteps{
			SiteDefault: p.SiteDefault,
			LoadUsers: func(owner any, site legacy.Text, ids []int64) ([]*auth.WAPUserModel, error) {
				if owner == nil {
					return nil, legacy.ErrCLRNullString
				}
				b, ok := owner.(*repository.WAPUserBLL)
				if !ok {
					return nil, auth.ErrWAPBookViewPending
				}
				return b.GetReferenceReplyUsers(ctx, site, ids)
			},
		})
	}
	// Install the tail before the retained body binder captures its continuations.
	p = f.bindBookViewPage(ctx, s, h, base, p)
	culture := auth.NewWAPCultureSteps(f.Culture)
	p = frame.Preparation.BindPage(p, auth.WAPReferenceBookPreparationSteps{
		ArrayPart: p.ArrayPart,
		CheckManager: func(allow, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(s.WAPLoadBodyState,
				auth.WAPInputManagerSteps{IndexOf: culture.IndexOf}))
		},
	})
	return p, nil
}
