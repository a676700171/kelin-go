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

func (f WAPHomepageRuntime) ServeWAPModifyUserInfo(c *gin.Context) error {
	s, err := auth.NewWAPModifyUserInfoState()
	if err != nil {
		return err
	}
	return f.loadModifyUserInfoHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPModifyPW(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifyPWPending
	}
	s, err := auth.NewWAPModifyPWState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifyPWHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPModifyInfo(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifyInfoPending
	}
	s, err := auth.NewWAPModifyInfoState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifyInfoHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapModifyUserInfoHTTPHooks struct {
	Load   func(*auth.WAPModifyUserInfoState, auth.WAPHomepageSteps) error
	Render func(*auth.WAPModifyUserInfoState, render.WAPModifyUserInfoRenderSteps) (bool, error)
}
type wapModifyPWHTTPHooks struct {
	Load   func(*auth.WAPModifyPWState, auth.WAPHomepageSteps, auth.WAPModifyPWPageSteps) error
	Render func(*auth.WAPModifyPWState, render.WAPModifyPWRenderSteps) (bool, error)
}
type wapModifyInfoHTTPHooks struct {
	Load   func(*auth.WAPModifyInfoState, auth.WAPHomepageSteps, auth.WAPModifyInfoPageSteps) error
	Render func(*auth.WAPModifyInfoState, render.WAPModifyInfoRenderSteps) (bool, error)
}

func (f LegacyFlow) loadModifyUserInfoHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyUserInfoState, hooks *wapModifyUserInfoHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyUserInfo
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base)
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyUserInfo
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPModifyUserInfoRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}), LatestLayoutOnly: f.LatestLayoutOnly, URLEncode: personalURLEncode, UA: f.wapUserAgent(ctx)}
		_, err := write(s, p)
		return err
	})
}

func (f LegacyFlow) loadModifyPWHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyPWState, hooks *wapModifyPWHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyPW
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifyPWPage(ctx, s, h, base, auth.WAPModifyPWPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyPW
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}))
		return err
	})
}

func (f LegacyFlow) loadModifyInfoHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyInfoState, hooks *wapModifyInfoHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyInfo
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifyInfoPage(ctx, s, h, base, auth.WAPModifyInfoPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyInfo
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPModifyInfoRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}), UserText: base.Body.User.UserText, UserNumber: base.Body.User.UserNumber, Int64Text: legacy.FormatCLRMembershipInt64ZhCN}
		_, err := write(s, p)
		return err
	})
}

func personalURLEncode(value legacy.Text) (legacy.Text, error) {
	return legacy.TextFromString(legacy.URLEncode(value)), nil
}

func (f LegacyFlow) personalPassword(ctx context.Context, frame *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) func() error {
	return f.wapPageAdminPassword(ctx, frame, h, base, h.RequestValue, func(site, user, ip legacy.Text) (legacy.Text, error) {
		return f.homepageFcountFlag(ctx, site, user, ip)
	}, auth.NewWAPCultureSteps(f.Culture).IndexOf)
}

func personalUserBLL(owner any) (*repository.WAPUserBLL, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*repository.WAPUserBLL)
	if !ok {
		return nil, repository.ErrWAPUserPersonalWritePending
	}
	return b, nil
}

// Enabled only after this batch's independent normal storage acceptance.
const personalUserNormalFlowVerified = true

func (f LegacyFlow) bindModifyPWPage(ctx context.Context, s *auth.WAPModifyPWState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifyPWPageSteps) auth.WAPModifyPWPageSteps {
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
	if p.Trim == nil {
		p.Trim = func(value legacy.Text) (legacy.Text, error) {
			if value == nil {
				return nil, legacy.ErrCLRNullString
			}
			return value.Trim(), nil
		}
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.MD5 == nil {
		p.MD5 = legacy.MD5Text
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, q legacy.Text) error {
			if !personalUserNormalFlowVerified {
				return repository.ErrWAPUserPersonalWritePending
			}
			b, err := personalUserBLL(owner)
			if err != nil {
				return err
			}
			return b.UpdateSQLPersonalPassword(ctx, q)
		}
	}
	return p
}

func (f LegacyFlow) bindModifyInfoPage(ctx context.Context, s *auth.WAPModifyInfoState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifyInfoPageSteps) auth.WAPModifyInfoPageSteps {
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
	if p.SetNumber == nil {
		p.SetNumber = base.Body.User.SetNumber
	}
	if p.ParseInt64 == nil {
		p.ParseInt64 = legacy.ParseCLRInt64ZhCN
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
			return nil, fmt.Errorf("%w: uncaptured ModifyInfo exception: %w", auth.ErrWAPModifyInfoPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPModifyInfoPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageErrorToString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPUserPersonalWritePending) || errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, auth.ErrWAPModifyInfoPending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
	}
	return p
}
