package httpapp

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const bookCheckNormalFlowVerified = false

func (f WAPHomepageRuntime) ServeWAPBookCheck(c *gin.Context) error {
	s, err := auth.NewWAPBookCheckState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookCheckHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookCheckHTTPHooks struct {
	Load   func(*auth.WAPBookCheckState, auth.WAPHomepageSteps, auth.WAPBookCheckPageSteps) error
	Render func(*auth.WAPBookCheckState, render.WAPBookCheckRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookCheckHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookCheckState, hooks *wapBookCheckHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookCheck
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookCheckPage(ctx, s, h, base, auth.WAPBookCheckPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookCheck
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

func (f LegacyFlow) bindBookCheckPage(ctx context.Context, s *auth.WAPBookCheckState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookCheckPageSteps) auth.WAPBookCheckPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.Update == nil {
		p.Update = func(owner any, model *auth.WAPBBSModel) error {
			if !bookCheckNormalFlowVerified {
				return fmt.Errorf("%w: normal content checking full-model storage acceptance", auth.ErrWAPBookCheckPending)
			}
			bll, ok := owner.(*repository.WAPBBSListBLL)
			if !ok {
				return repository.ErrWAPBBSUpdateStoragePending
			}
			return bll.Update(model)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original content checking exception: %w", auth.ErrWAPBookCheckPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return bookEndDownPending(err, auth.ErrWAPBookCheckPending, repository.ErrWAPBBSUpdateStoragePending, prior)
	}
	// Reuse bindings, not End's lifecycle, Main UpdateSQL, or login admission.
	p.WAPBookEndPageSteps = f.bindBookEndPage(ctx, &auth.WAPBookEndState{WAPLoadBodyState: frame}, h, base, p.WAPBookEndPageSteps)
	return p
}
