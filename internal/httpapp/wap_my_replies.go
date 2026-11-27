package httpapp

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type WAPMyRepliesFlow interface{ ServeWAPMyReplies(*gin.Context) error }

func wapMyRepliesHandler(login LoginFlow, unavailable gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		flow, ok := login.(WAPMyRepliesFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPMyReplies(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
}

func (f WAPHomepageRuntime) ServeWAPMyReplies(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPMyRepliesPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	s := auth.NewWAPMyRepliesState(instance)
	return f.loadMyRepliesHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s)
}

func (f LegacyFlow) loadMyRepliesHTTP(h *WAPHomepageHTTP, s *auth.WAPMyRepliesState) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	// Reuse only real request/session/lifecycle ownership, not another page's
	// result or a success callback. The actual saved reply BLL performs reads.
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		return auth.LoadWAPMyReplies(s, base, f.bindMyRepliesPage(ctx, h, base, auth.WAPMyRepliesPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		// The existing binding reads only the shared frame for chrome, date,
		// original manager-level predicate and response conversion.
		frame := &auth.WAPBookReplyState{WAPLoadBodyState: s.WAPLoadBodyState}
		chrome := f.bindBookReplyRender(ctx, frame, h, base, render.WAPBookReplyRenderSteps{})
		_, err := render.RenderWAPMyReplies(s, chrome)
		return err
	})
}

func (f LegacyFlow) bindMyRepliesPage(ctx context.Context, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPMyRepliesPageSteps) auth.WAPMyRepliesPageSteps {
	if f.WAPBLL != nil {
		p = f.WAPBLL.BindMyRepliesRead(ctx, p)
	}
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.LowerText == nil {
		p.LowerText = legacy.CLRLowerZhCN
	}
	if p.ShowTipInfo == nil {
		p.ShowTipInfo = base.Body.ShowTip
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(v legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPMyRepliesPending
			}
			return auth.ErrorToWAPString(v, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || errors.Is(err, repository.ErrWAPBBSReplyStoragePending) ||
			errors.Is(err, repository.ErrWAPBBSListStoragePending) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
	}
	// Never borrow Book_Re native frames for Book_Re_My. Ordinary successful
	// reads need no exception formatter; unknown error provenance stays Pending.
	return p
}
