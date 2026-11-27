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

const (
	bookTopNormalFlowVerified  = true
	bookGoodNormalFlowVerified = true
)

func (f WAPHomepageRuntime) ServeWAPBookTop(c *gin.Context) error {
	s, err := auth.NewWAPBookTopState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookTopHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPBookGood(c *gin.Context) error {
	s, err := auth.NewWAPBookGoodState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookGoodHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookTopHTTPHooks struct {
	Load   func(*auth.WAPBookTopState, auth.WAPHomepageSteps, auth.WAPBookTopPageSteps) error
	Render func(*auth.WAPBookTopState, render.WAPBookTopRenderSteps) (bool, error)
}

type wapBookGoodHTTPHooks struct {
	Load   func(*auth.WAPBookGoodState, auth.WAPHomepageSteps, auth.WAPBookGoodPageSteps) error
	Render func(*auth.WAPBookGoodState, render.WAPBookGoodRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookTopHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookTopState, hooks *wapBookTopHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookTop
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookTopPage(ctx, s, h, base, auth.WAPBookTopPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookTop
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

func (f LegacyFlow) loadBookGoodHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookGoodState, hooks *wapBookGoodHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookGood
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookGoodPage(ctx, s, h, base, auth.WAPBookGoodPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookGood
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

func (f LegacyFlow) bindBookTopPage(ctx context.Context, s *auth.WAPBookTopState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookTopPageSteps) auth.WAPBookTopPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	return f.bindBookRewardPage(ctx, frame, h, base, p, bookTopNormalFlowVerified, auth.ErrWAPBookTopPending, repository.ErrWAPBookTopWritePending, (*repository.WAPUserBLL).UpdateWAPBookTopSQL)
}

func (f LegacyFlow) bindBookGoodPage(ctx context.Context, s *auth.WAPBookGoodState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookGoodPageSteps) auth.WAPBookGoodPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	return f.bindBookRewardPage(ctx, frame, h, base, p, bookGoodNormalFlowVerified, auth.ErrWAPBookGoodPending, repository.ErrWAPBookGoodWritePending, (*repository.WAPUserBLL).UpdateWAPBookGoodSQL)
}

// Only dependency bindings are shared; loaders retain their original cache,
// reward, notification, duplicate-marker and cancellation branches.
func (f LegacyFlow) bindBookRewardPage(ctx context.Context, frame *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookRewardPageSteps, proven bool, pending, storage error, write func(*repository.WAPUserBLL, context.Context, legacy.Text) (int64, error)) auth.WAPBookRewardPageSteps {
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if !proven {
				return fmt.Errorf("%w: normal reward management storage acceptance", pending)
			}
			bll, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return storage
			}
			_, err := write(bll, ctx, source)
			return err
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original reward management exception: %w", pending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool { return bookEndDownPending(err, pending, storage, prior) }
	p.WAPBookLockPageSteps = f.bindBookLockPage(ctx, &auth.WAPBookLockState{WAPLoadBodyState: frame}, h, base, p.WAPBookLockPageSteps)
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
	}
	if p.FcountFlag == nil {
		p.FcountFlag = func(site, user, ip legacy.Text) (legacy.Text, error) {
			return f.homepageFcountFlag(ctx, site, user, ip)
		}
	}
	if p.IndexOf == nil {
		p.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	}
	// Original getMoneyRegular and getLvLRegular both Split('|')[key], Int64.Parse,
	// and independently catch Exception to zero. Preserve the raw UTF16 parser.
	regular := func(value legacy.Text, key int32) (int64, error) {
		return legacy.CLRVisitLevelRegularZhCN(value, key), nil
	}
	if p.MoneyRegular == nil {
		p.MoneyRegular = regular
	}
	if p.LevelRegular == nil {
		p.LevelRegular = regular
	}
	if p.ClearTemp == nil {
		p.ClearTemp = func(key legacy.Text) error {
			if f.WAPCache == nil {
				return pending
			}
			return f.WAPCache.ClearText(auth.SIDCacheTemp, key)
		}
	}
	return p
}
