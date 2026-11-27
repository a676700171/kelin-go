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
	bookReDelNormalFlowVerified = false
	bookReModNormalFlowVerified = false
	bookReTopNormalFlowVerified = false
)

func (f WAPHomepageRuntime) ServeWAPBookReDel(c *gin.Context) error {
	s, err := auth.NewWAPBookReDelState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookReDelHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPBookReMod(c *gin.Context) error {
	s, err := auth.NewWAPBookReModState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookReModHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPBookReTop(c *gin.Context) error {
	s, err := auth.NewWAPBookReTopState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookReTopHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBookReDelHTTPHooks struct {
	Load   func(*auth.WAPBookReDelState, auth.WAPHomepageSteps, auth.WAPBookReDelPageSteps) error
	Render func(*auth.WAPBookReDelState, render.WAPBookReDelRenderSteps) (bool, error)
}
type wapBookReModHTTPHooks struct {
	Load   func(*auth.WAPBookReModState, auth.WAPHomepageSteps, auth.WAPBookReModPageSteps) error
	Render func(*auth.WAPBookReModState, render.WAPBookReModRenderSteps) (bool, error)
}
type wapBookReTopHTTPHooks struct {
	Load   func(*auth.WAPBookReTopState, auth.WAPHomepageSteps, auth.WAPBookReTopPageSteps) error
	Render func(*auth.WAPBookReTopState, render.WAPBookReTopRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookReDelHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookReDelState, hooks *wapBookReDelHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookReDel
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookReDelPage(ctx, s, h, base, auth.WAPBookReDelPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookReDel
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, render.WAPBookReDelRenderSteps{WAPBookLockRenderSteps: chrome})
		return err
	})
}

func (f LegacyFlow) loadBookReModHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookReModState, hooks *wapBookReModHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookReMod
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookReModPage(ctx, s, h, base, auth.WAPBookReModPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookReMod
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, render.WAPBookReModRenderSteps{WAPBookLockRenderSteps: chrome})
		return err
	})
}

func (f LegacyFlow) loadBookReTopHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookReTopState, hooks *wapBookReTopHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBookReTop
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBookReTopPage(ctx, s, h, base, auth.WAPBookReTopPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBookReTop
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

// Share only request/chrome leaves. The three reply actions own their original
// admission, lookup, cache and mutation order; no post-action lifecycle is used.
func (f LegacyFlow) bindBookRePage(ctx context.Context, frame *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookRePageSteps, pending error) auth.WAPBookRePageSteps {
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(any, legacy.Text) error {
			return fmt.Errorf("%w: independent reply management command storage acceptance", pending)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured original reply management exception: %w", pending, err)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPBBSReplyModelPending) || errors.Is(err, repository.ErrWAPBBSReplyUpdatePending) || errors.Is(err, auth.ErrWAPApplicationPending) || errors.Is(err, repository.ErrWAPAttachmentStoragePending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, auth.ErrWAPIndexPending) ||
			bookEndDownPending(err, pending, pending, prior)
	}
	p.WAPBookEndPageSteps = f.bindBookEndPage(ctx, &auth.WAPBookEndState{WAPLoadBodyState: frame}, h, base, p.WAPBookEndPageSteps)
	if p.NewReplyBLL == nil {
		p.NewReplyBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewBBSReplyBLL(ctx, instance) }
	}
	if p.GetReplyModel == nil {
		p.GetReplyModel = func(owner any, id int64) (*auth.WAPBBSReplyModel, error) {
			b, ok := owner.(*repository.WAPBBSReplyBLL)
			if !ok {
				return nil, repository.ErrWAPBBSReplyModelPending
			}
			return b.GetModel(id)
		}
	}
	if p.QueryURL == nil {
		p.QueryURL = func() (legacy.Text, error) {
			if frame == nil || frame.SIDReadState == nil {
				return nil, legacy.ErrCLRNullString
			}
			if h == nil {
				return nil, pending
			}
			return h.PageURL(frame.SiteID)
		}
	}
	if p.IsCheckManagerAction == nil {
		p.IsCheckManagerAction = func(allow, admin, back legacy.Text) error {
			return auth.RequireWAPIsCheckManager(frame, allow, admin, back, auth.WAPIsCheckManagerActionSteps{
				IsLogin: p.IsLogin, UserText: p.UserText, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
				Lang: func(value legacy.Text) (legacy.Text, error) {
					if frame == nil || frame.SIDReadState == nil {
						return nil, legacy.ErrCLRNullString
					}
					return auth.GetWAPLang(value, frame.Lang)
				}, ShowTip: p.ShowTip, NeedPassWordToAdmin: p.NeedPassWordToAdmin,
			})
		}
	}
	return p
}

func (f LegacyFlow) bindBookReCache(p *auth.WAPBookRePageSteps, pending error) {
	if p.ClearCache == nil {
		p.ClearCache = func(key legacy.Text) error {
			if f.WAPCache == nil {
				return pending
			}
			return f.WAPCache.ClearText(auth.SIDCacheBBSRe, key)
		}
	}
}

func (f LegacyFlow) bindBookReModPage(ctx context.Context, s *auth.WAPBookReModState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookReModPageSteps) auth.WAPBookReModPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	f.bindBookReCache(&p.WAPBookRePageSteps, auth.ErrWAPBookReModPending)
	p.WAPBookRePageSteps = f.bindBookRePage(ctx, frame, h, base, p.WAPBookRePageSteps, auth.ErrWAPBookReModPending)
	if p.Update == nil {
		p.Update = func(owner any, model *auth.WAPBBSReplyModel) error {
			if !bookReModNormalFlowVerified {
				return fmt.Errorf("%w: normal full reply Update acceptance", auth.ErrWAPBookReModPending)
			}
			b, ok := owner.(*repository.WAPBBSReplyBLL)
			if !ok {
				return repository.ErrWAPBBSReplyUpdatePending
			}
			return b.Update(model)
		}
	}
	if p.ApplicationSet == nil {
		p.ApplicationSet = func(key legacy.Text, value any) error { return f.WAPApplication.Set(key, value) }
	}
	return p
}

func (f LegacyFlow) bindBookReTopPage(ctx context.Context, s *auth.WAPBookReTopState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookReTopPageSteps) auth.WAPBookReTopPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	f.bindBookReCache(&p.WAPBookRePageSteps, auth.ErrWAPBookReTopPending)
	p.WAPBookRePageSteps = f.bindBookRePage(ctx, frame, h, base, p.WAPBookRePageSteps, auth.ErrWAPBookReTopPending)
	return p
}

func (f LegacyFlow) bindBookReDelPage(ctx context.Context, s *auth.WAPBookReDelState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookReDelPageSteps) auth.WAPBookReDelPageSteps {
	var frame *auth.WAPLoadBodyState
	if s != nil {
		frame = s.WAPLoadBodyState
	}
	f.bindBookReCache(&p.WAPBookRePageSteps, auth.ErrWAPBookReDelPending)
	p.WAPBookRePageSteps = f.bindBookRePage(ctx, frame, h, base, p.WAPBookRePageSteps, auth.ErrWAPBookReDelPending)
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
	}
	regular := func(value legacy.Text, index int32) (int64, error) {
		return legacy.CLRVisitLevelRegularZhCN(value, index), nil
	}
	if p.MoneyRegular == nil {
		p.MoneyRegular = regular
	}
	if p.LevelRegular == nil {
		p.LevelRegular = regular
	}
	if p.SiteDefault == nil {
		p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPBookReDelPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, index), nil
		}
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	managerSteps := func() auth.WAPInputManagerSteps {
		return auth.WAPInputManagerFromState(frame, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith, RequestURL: func() (legacy.Text, error) {
			if h == nil {
				return nil, auth.ErrWAPBookReDelPending
			}
			return h.ServerVariable(legacy.TextFromString("URL"))
		}})
	}
	if p.ManagerAllowed == nil {
		p.ManagerAllowed = func(allow, admin legacy.Text) (bool, error) {
			return auth.CheckWAPManagerLevel(allow, admin, managerSteps())
		}
	}
	if p.IsCheckManager == nil {
		p.IsCheckManager = func(allow, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allow, admin, managerSteps())
		}
	}
	if p.NewAttachmentBLL == nil {
		p.NewAttachmentBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewAttachmentBLL(ctx, instance) }
	}
	if p.GetAttachmentList == nil {
		p.GetAttachmentList = func(owner any, where legacy.Text) (*auth.WAPAttachmentList, error) {
			b, ok := owner.(*repository.WAPAttachmentBLL)
			if !ok {
				return nil, repository.ErrWAPAttachmentStoragePending
			}
			return b.GetReplyListVo(where)
		}
	}
	if p.DeleteFile == nil {
		p.DeleteFile = func(legacy.Text, legacy.Text, legacy.Text) error {
			return fmt.Errorf("%w: original DeleteFile filesystem acceptance", auth.ErrWAPBookReDelPending)
		}
	}
	if p.DeleteReply == nil {
		p.DeleteReply = func(any, int64, int64) error {
			return fmt.Errorf("%w: saved typed Delete devid NVARCHAR-to-BIGINT compatibility", auth.ErrWAPBookReDelPending)
		}
	}
	return p
}
