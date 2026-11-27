package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const smallTypeDeleteNormalFlowVerified = false

func (f WAPHomepageRuntime) ServeWAPSmallTypeDel(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPSmallTypeListPending
	}
	s, err := auth.NewWAPSmallTypeDelState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadSmallTypeDelHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapSmallTypeDelHTTPHooks struct {
	Load   func(*auth.WAPSmallTypeDelState, auth.WAPHomepageSteps, auth.WAPSmallTypeDelPageSteps) error
	Render func(*auth.WAPSmallTypeDelState, render.WAPSmallTypeDelRenderSteps) (bool, error)
}

func (f LegacyFlow) loadSmallTypeDelHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPSmallTypeDelState, hooks *wapSmallTypeDelHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPSmallTypeDel
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindSmallTypeDelPage(ctx, s, h, base, auth.WAPSmallTypeDelPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPSmallTypeDel
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindSmallTypeDelRender(ctx, s, h, base))
		return err
	})
}

func (f LegacyFlow) bindSmallTypeDelPage(ctx context.Context, s *auth.WAPSmallTypeDelState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPSmallTypeDelPageSteps) auth.WAPSmallTypeDelPageSteps {
	frame := &auth.WAPSmallTypeListState{WAPLoadBodyState: s.WAPLoadBodyState, InstanceName: s.InstanceName}
	p.WAPSmallTypeListPageSteps = f.bindSmallTypeListPage(ctx, frame, h, base, p.WAPSmallTypeListPageSteps)
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, raw legacy.Text) error {
			if !smallTypeDeleteNormalFlowVerified {
				return auth.ErrWAPSmallTypeListPending
			}
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return auth.ErrWAPSmallTypeListPending
			}
			_, err := b.UpdateSQLSmallTypeDelete(ctx, raw)
			return err
		}
	}
	return p
}

func (f LegacyFlow) bindSmallTypeDelRender(ctx context.Context, s *auth.WAPSmallTypeDelState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPSmallTypeDelRenderSteps {
	return render.WAPSmallTypeDelRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		URLEncode:                 personalURLEncode,
	}
}
