package httpapp

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

const bookTopAllNormalFlowVerified = false

func (f WAPHomepageRuntime) ServeWAPBookTopAll(c *gin.Context) error {
	s, err := auth.NewWAPBookTopAllState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookTopAllHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookTopAllHTTPHooks struct {
	Load   func(*auth.WAPBookTopAllState, auth.WAPHomepageSteps, auth.WAPBookTopAllPageSteps) error
	Render func(*auth.WAPBookTopAllState, render.WAPBookTopAllRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookTopAllHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookTopAllState, hooks *wapBookTopAllHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookTopAll
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookTopAllPage(ctx, s, h, base, auth.WAPBookTopAllPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookTopAll
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

func (f LegacyFlow) bindBookTopAllPage(ctx context.Context, s *auth.WAPBookTopAllState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookTopAllPageSteps) auth.WAPBookTopAllPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(any, legacy.Text) error {
			return fmt.Errorf("%w: normal TopAll state2 storage acceptance", auth.ErrWAPBookTopAllPending)
		}
	}
	// No TopAll writer is bound: the existing Top writer accepts state1, not state2.
	p.WAPBookRewardPageSteps = f.bindBookRewardPage(ctx, frame, h, base, p.WAPBookRewardPageSteps, bookTopAllNormalFlowVerified, auth.ErrWAPBookTopAllPending, auth.ErrWAPBookTopAllPending, nil)
	if p.Application == nil {
		p.Application = func() (any, error) { return f.WAPApplication, nil }
	}
	if p.ClearApplication == nil {
		p.ClearApplication = func(owner any) error {
			if owner == nil {
				return legacy.ErrCLRNullString
			}
			application, ok := owner.(*auth.WAPApplicationState)
			if !ok {
				return fmt.Errorf("%w: saved Application owner", auth.ErrWAPBookTopAllPending)
			}
			return application.Clear()
		}
	}
	return p
}
