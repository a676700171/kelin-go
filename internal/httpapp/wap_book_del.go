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

const bookDelNormalFlowVerified = false

func (f WAPHomepageRuntime) ServeWAPBookDel(c *gin.Context) error {
	s, err := auth.NewWAPBookDelState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookDelHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookDelHTTPHooks struct {
	Load   func(*auth.WAPBookDelState, auth.WAPHomepageSteps, auth.WAPBookDelPageSteps) error
	Render func(*auth.WAPBookDelState, render.WAPBookDelRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookDelHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookDelState, hooks *wapBookDelHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookDel
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookDelPage(ctx, s, h, base, auth.WAPBookDelPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookDel
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, render.WAPBookDelRenderSteps{WAPBookLockRenderSteps: chrome})
		return err
	})
}

func (f LegacyFlow) bindBookDelPage(ctx context.Context, s *auth.WAPBookDelState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookDelPageSteps) auth.WAPBookDelPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if !bookDelNormalFlowVerified {
				return fmt.Errorf("%w: normal delete storage acceptance", auth.ErrWAPBookDelPending)
			}
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return repository.ErrWAPBookDelWritePending
			}
			_, err := bll.UpdateWAPBookDelSQL(ctx, source)
			return err
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original delete exception: %w", auth.ErrWAPBookDelPending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWapIndexEditPending) || bookEndDownPending(err, auth.ErrWAPBookDelPending, repository.ErrWAPBookDelWritePending, prior)
	}
	// End's binder supplies dependencies only; its lifecycle is never invoked.
	p.WAPBookEndPageSteps = f.bindBookEndPage(ctx, &auth.WAPBookEndState{WAPLoadBodyState: frame}, h, base, p.WAPBookEndPageSteps)
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
	}
	regular := func(value legacy.Text, key int32) (int64, error) {
		return legacy.CLRVisitLevelRegularZhCN(value, key), nil
	}
	if p.MoneyRegular == nil {
		p.MoneyRegular = regular
	}
	if p.LevelRegular == nil {
		p.LevelRegular = regular
	}
	if p.SiteDefault == nil {
		p.SiteDefault = func(value legacy.Text, key int32) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPBookDelPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, key), nil
		}
	}
	if p.ManagerAllowed == nil {
		p.ManagerAllowed = func(allow, admin legacy.Text) (bool, error) {
			culture := auth.NewWAPCultureSteps(f.Culture)
			return auth.CheckWAPBookDelManager(allow, admin, auth.WAPInputManagerFromState(frame, auth.WAPInputManagerSteps{
				IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith,
				RequestURL: func() (legacy.Text, error) {
					if h == nil {
						return nil, auth.ErrWAPBookDelPending
					}
					return h.ServerVariable(legacy.TextFromString("URL"))
				},
			}))
		}
	}
	if p.Lang == nil {
		p.Lang = func(value legacy.Text) (legacy.Text, error) {
			if frame == nil {
				return nil, legacy.ErrCLRNullString
			}
			return auth.GetWAPLang(value, frame.Lang)
		}
	}
	if p.ClearTemp == nil {
		p.ClearTemp = func(key legacy.Text) error {
			if f.WAPCache == nil {
				return auth.ErrWAPBookDelPending
			}
			return f.WAPCache.ClearText(auth.SIDCacheTemp, key)
		}
	}
	return p
}
