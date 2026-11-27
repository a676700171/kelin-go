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

const bookModNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPBookMod(c *gin.Context) error {
	s, err := auth.NewWAPBookModState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookModHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookModHTTPHooks struct {
	Load   func(*auth.WAPBookModState, auth.WAPHomepageSteps, auth.WAPBookModPageSteps) error
	Render func(*auth.WAPBookModState, render.WAPBookModRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookModHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookModState, hooks *wapBookModHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookMod
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookModPage(ctx, s, h, base, auth.WAPBookModPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookMod
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, render.WAPBookModRenderSteps{WAPBookLockRenderSteps: chrome, SiteText: base.Body.User.UserText})
		return err
	})
}

func (f LegacyFlow) bindBookModPage(ctx context.Context, s *auth.WAPBookModState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookModPageSteps) auth.WAPBookModPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.Update == nil {
		p.Update = func(owner any, model *auth.WAPBBSModel) error {
			if !bookModNormalFlowVerified {
				return fmt.Errorf("%w: normal full-model edit storage acceptance", auth.ErrWAPBookModPending)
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
			return nil, fmt.Errorf("%w: uncaptured original edit exception: %w", auth.ErrWAPBookModPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return bookEndDownPending(err, auth.ErrWAPBookModPending, repository.ErrWAPBBSUpdateStoragePending, prior)
	}
	// These bindings do not invoke End's lifecycle or its MainBLL UpdateSQL.
	p.WAPBookEndPageSteps = f.bindBookEndPage(ctx, &auth.WAPBookEndState{WAPLoadBodyState: frame}, h, base, p.WAPBookEndPageSteps)
	if p.End == nil {
		p.End = h.End
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = auth.AdminLayoutURLtoWAP
	}
	ensure := func() error {
		if f.WAPCache == nil {
			return auth.ErrWAPBookModPending
		}
		return f.WAPCache.Ensure()
	}
	if p.ArrayPart == nil {
		p.ArrayPart = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if err := ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageArrayPart(value, delimiter, index), nil
		}
	}
	if p.IsNumeric == nil {
		p.IsNumeric = func(value legacy.Text) (bool, error) {
			if err := ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		}
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	if p.IndexOf == nil {
		p.IndexOf = culture.IndexOf
	}
	if p.IsCheckManager == nil {
		p.IsCheckManager = func(allow, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(frame, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf}))
		}
	}
	return p
}
