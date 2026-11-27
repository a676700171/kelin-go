package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) bindBookReplyShowClass(ctx context.Context, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookReplyShowClassSteps) auth.WAPBookReplyShowClassSteps {
	p = f.WAPBLL.BindBookReplyShowClass(ctx, p)
	p = f.WAPCache.BindBookReplyShowClass(p)
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.GetPageLink == nil {
		p.GetPageLink = auth.WAPGetPageLink
	}
	if p.NewRandom == nil {
		p.NewRandom = f.newWAPRandom
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPBookReplyPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || errors.Is(err, repository.ErrWAPBBSReplyStoragePending) ||
			errors.Is(err, auth.ErrWAPBookViewPending) || prior != nil && prior(err)
	}
	return bindBookReplyShowClassNativeException(p)
}
