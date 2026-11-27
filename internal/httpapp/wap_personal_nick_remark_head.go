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

// New raw leaves are enabled only after this batch's owned database acceptance.
const personalNickHeadNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPModifyNick(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifyNickPending
	}
	s, err := auth.NewWAPModifyNickState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifyNickHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPModifyRemark(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifyRemarkPending
	}
	s, err := auth.NewWAPModifyRemarkState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifyRemarkHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPModifyHead(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifyHeadPending
	}
	s, err := auth.NewWAPModifyHeadState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifyHeadHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapModifyNickHTTPHooks struct {
	Load   func(*auth.WAPModifyNickState, auth.WAPHomepageSteps, auth.WAPModifyNickPageSteps) error
	Render func(*auth.WAPModifyNickState, render.WAPModifyNickRenderSteps) (bool, error)
}
type wapModifyRemarkHTTPHooks struct {
	Load   func(*auth.WAPModifyRemarkState, auth.WAPHomepageSteps, auth.WAPModifyRemarkPageSteps) error
	Render func(*auth.WAPModifyRemarkState, render.WAPModifyRemarkRenderSteps) (bool, error)
}
type wapModifyHeadHTTPHooks struct {
	Load   func(*auth.WAPModifyHeadState, auth.WAPHomepageSteps, auth.WAPModifyHeadPageSteps) error
	Render func(*auth.WAPModifyHeadState, render.WAPModifyHeadRenderSteps) (bool, error)
}

func (f LegacyFlow) loadModifyNickHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyNickState, hooks *wapModifyNickHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyNick
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifyNickPage(ctx, s, h, base, auth.WAPModifyNickPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyNick
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}))
		return err
	})
}

func (f LegacyFlow) loadModifyRemarkHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyRemarkState, hooks *wapModifyRemarkHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyRemark
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifyRemarkPage(ctx, s, h, base, auth.WAPModifyRemarkPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyRemark
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPModifyRemarkRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}), UserText: base.Body.User.UserText}
		_, err := write(s, p)
		return err
	})
}

func (f LegacyFlow) loadModifyHeadHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyHeadState, hooks *wapModifyHeadHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyHead
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifyHeadPage(ctx, s, h, base, auth.WAPModifyHeadPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyHead
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPModifyHeadRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}), IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, ConvertInt64: personalConvertInt64, Int64Text: legacy.FormatCLRMembershipInt64ZhCN}
		_, err := write(s, p)
		return err
	})
}

func personalConvertInt64(value legacy.Text) (int64, error) {
	if value == nil {
		return 0, nil
	}
	return legacy.ParseCLRInt64ZhCN(value)
}

func (f LegacyFlow) bindModifyNickPage(ctx context.Context, s *auth.WAPModifyNickState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifyNickPageSteps) auth.WAPModifyNickPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.NeedPasswordToAdmin == nil {
		p.NeedPasswordToAdmin = f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.QueryGet == nil {
		p.QueryGet = collections.QueryGet
	}
	if p.FormGet == nil {
		p.FormGet = collections.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collections.URLDecode
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = collections.URLtoWAP
	}
	if p.HasExistNickname == nil {
		p.HasExistNickname = func(owner any, site, nickname legacy.Text) (bool, error) {
			b, err := personalUserBLL(owner)
			if err != nil {
				return false, err
			}
			return b.HasExistPersonalNickname(ctx, site, nickname)
		}
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, q legacy.Text) error {
			if !personalNickHeadNormalFlowVerified {
				return repository.ErrWAPUserPersonalWritePending
			}
			b, err := personalUserBLL(owner)
			if err != nil {
				return err
			}
			return b.UpdateSQLPersonalNickname(ctx, q)
		}
	}
	return p
}

func (f LegacyFlow) bindModifyHeadPage(ctx context.Context, s *auth.WAPModifyHeadState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifyHeadPageSteps) auth.WAPModifyHeadPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.NeedPasswordToAdmin == nil {
		p.NeedPasswordToAdmin = f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, q legacy.Text) error {
			if !personalNickHeadNormalFlowVerified {
				return repository.ErrWAPUserPersonalWritePending
			}
			b, err := personalUserBLL(owner)
			if err != nil {
				return err
			}
			return b.UpdateSQLPersonalHead(ctx, q)
		}
	}
	return p
}

func (f LegacyFlow) bindModifyRemarkPage(ctx context.Context, s *auth.WAPModifyRemarkState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifyRemarkPageSteps) auth.WAPModifyRemarkPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.NeedPasswordToAdmin == nil {
		p.NeedPasswordToAdmin = f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.SetText == nil {
		p.SetText = base.Body.User.SetText
	}
	if p.UpdateUserWAP == nil {
		p.UpdateUserWAP = func(owner, model any) error {
			if !personalUserNormalFlowVerified {
				return repository.ErrWAPUserPersonalWritePending
			}
			b, err := personalUserBLL(owner)
			if err != nil {
				return err
			}
			m, ok := model.(*auth.WAPUserModel)
			if !ok {
				return repository.ErrWAPUserPersonalWritePending
			}
			return b.UpdateUserWAP(ctx, m)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured ModifyRemark exception: %w", auth.ErrWAPModifyRemarkPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPModifyRemarkPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageErrorToString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPUserPersonalWritePending) || errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, auth.ErrWAPModifyRemarkPending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
	}
	return p
}
