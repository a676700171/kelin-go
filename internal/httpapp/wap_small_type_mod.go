package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

const smallTypeModNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPSmallTypeMod(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPSmallTypeListPending
	}
	s, err := auth.NewWAPSmallTypeModState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadSmallTypeModHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapSmallTypeModHTTPHooks struct {
	Load   func(*auth.WAPSmallTypeModState, auth.WAPHomepageSteps, auth.WAPSmallTypeModPageSteps) error
	Render func(*auth.WAPSmallTypeModState, render.WAPSmallTypeModRenderSteps) (bool, error)
}

func (f LegacyFlow) loadSmallTypeModHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPSmallTypeModState, hooks *wapSmallTypeModHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPSmallTypeMod
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindSmallTypeModPage(ctx, s, h, base, auth.WAPSmallTypeModPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPSmallTypeMod
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindSmallTypeModRender(ctx, s, h, base))
		return err
	})
}

func (f LegacyFlow) bindSmallTypeModPage(ctx context.Context, s *auth.WAPSmallTypeModState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPSmallTypeModPageSteps) auth.WAPSmallTypeModPageSteps {
	frame := &auth.WAPSmallTypeListState{WAPLoadBodyState: s.WAPLoadBodyState, InstanceName: s.InstanceName}
	p.WAPSmallTypeListPageSteps = f.bindSmallTypeListPage(ctx, frame, h, base, p.WAPSmallTypeListPageSteps)
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPSmallTypeModel, error) {
			b, err := smallTypeHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModel(id)
		}
	}
	if p.Update == nil {
		p.Update = func(owner any, model *auth.WAPSmallTypeModel) error {
			if !smallTypeModNormalFlowVerified {
				return auth.ErrWAPSmallTypeListPending
			}
			b, err := smallTypeHTTPBLL(owner)
			if err != nil {
				return err
			}
			return b.Update(model)
		}
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.End == nil {
		p.End = h.End
	}
	return p
}

func (f LegacyFlow) bindSmallTypeModRender(ctx context.Context, s *auth.WAPSmallTypeModState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPSmallTypeModRenderSteps {
	return render.WAPSmallTypeModRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		Int64Text:                 legacy.FormatCLRMembershipInt64ZhCN,
	}
}
