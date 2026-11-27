package httpapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const (
	bookModAddNormalFlowVerified = true
	bookChangeNormalFlowVerified = false
)

func (f WAPHomepageRuntime) ServeWAPBookModAdd(c *gin.Context) error {
	s, err := auth.NewWAPBookModAddState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookModAddHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPBookChange(c *gin.Context) error {
	s, err := auth.NewWAPBookChangeState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookChangeHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookModAddHTTPHooks struct {
	Load   func(*auth.WAPBookModAddState, auth.WAPHomepageSteps, auth.WAPBookModAddPageSteps) error
	Render func(*auth.WAPBookModAddState, render.WAPBookModAddRenderSteps) (bool, error)
}

type wapBookChangeHTTPHooks struct {
	Load   func(*auth.WAPBookChangeState, auth.WAPHomepageSteps, auth.WAPBookChangePageSteps) error
	Render func(*auth.WAPBookChangeState, render.WAPBookChangeRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookModAddHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookModAddState, hooks *wapBookModAddHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookModAdd
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookModAddPage(ctx, s, h, base, auth.WAPBookModAddPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookModAdd
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, render.WAPBookModAddRenderSteps{WAPBookLockRenderSteps: chrome})
		return err
	})
}

func (f LegacyFlow) loadBookChangeHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookChangeState, hooks *wapBookChangeHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookChange
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookChangePage(ctx, s, h, base, auth.WAPBookChangePageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookChange
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, render.WAPBookChangeRenderSteps{WAPBookLockRenderSteps: chrome})
		return err
	})
}

func (f LegacyFlow) bindBookModAddPage(ctx context.Context, s *auth.WAPBookModAddState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookModAddPageSteps) auth.WAPBookModAddPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.Update == nil {
		p.Update = func(owner any, model *auth.WAPBBSModel) error {
			if !bookModAddNormalFlowVerified {
				return fmt.Errorf("%w: normal continued-post full-model storage acceptance", auth.ErrWAPBookModAddPending)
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
			return nil, fmt.Errorf("%w: uncaptured original continued-post exception: %w", auth.ErrWAPBookModAddPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPIsUserManagerPending) ||
			bookEndDownPending(err, auth.ErrWAPBookModAddPending, repository.ErrWAPBBSUpdateStoragePending, prior)
	}
	// Share HTTP leaves only; ModAdd retains its independent login and mutation.
	p.WAPBookEndPageSteps = f.bindBookEndPage(ctx, &auth.WAPBookEndState{WAPLoadBodyState: frame}, h, base, p.WAPBookEndPageSteps)
	if p.End == nil {
		p.End = h.End
	}
	ensure := func() error {
		if f.WAPCache == nil {
			return auth.ErrWAPBookModAddPending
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
	if p.IsUserManager == nil {
		p.IsUserManager = func(user, level, admin legacy.Text) (bool, error) {
			return auth.IsWAPUserManager(user, level, admin, culture.IndexOf)
		}
	}
	return p
}

func (f LegacyFlow) bindBookChangePage(ctx context.Context, s *auth.WAPBookChangeState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookChangePageSteps) auth.WAPBookChangePageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if !bookChangeNormalFlowVerified {
				return fmt.Errorf("%w: normal transfer storage acceptance", auth.ErrWAPBookChangePending)
			}
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return repository.ErrWAPBookChangeWritePending
			}
			_, err := bll.UpdateWAPBookChangeSQL(ctx, source)
			return err
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original transfer exception: %w", auth.ErrWAPBookChangePending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return bookEndDownPending(err, auth.ErrWAPBookChangePending, repository.ErrWAPBookChangeWritePending, prior)
	}
	p.WAPBookEndPageSteps = f.bindBookEndPage(ctx, &auth.WAPBookEndState{WAPLoadBodyState: frame}, h, base, p.WAPBookEndPageSteps)
	if p.NewClassBLL == nil {
		p.NewClassBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewClassBLL(ctx, instance) }
	}
	if p.GetFromPathList == nil {
		p.GetFromPathList = func(owner any, site int64, path legacy.Text) (*auth.WAPClassList, error) {
			bll, ok := owner.(*repository.WAPClassBLL)
			if !ok {
				return nil, repository.ErrWAPClassPathPending
			}
			return bll.GetFromPathList(site, path)
		}
	}
	if p.ClearTemp == nil {
		p.ClearTemp = func(key legacy.Text) error {
			if f.WAPCache == nil {
				return auth.ErrWAPBookChangePending
			}
			return f.WAPCache.ClearText(auth.SIDCacheTemp, key)
		}
	}
	return p
}
