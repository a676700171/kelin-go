package httpapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// Common literal/NULL writes have independent native and MySQL/page evidence.
const roleRightNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPModifyRight(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifyRightPending
	}
	s, err := auth.NewWAPModifyRightState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifyRightHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapModifyRightHTTPHooks struct {
	Load   func(*auth.WAPModifyRightState, auth.WAPHomepageSteps, auth.WAPModifyRightPageSteps) error
	Render func(*auth.WAPModifyRightState, render.WAPMobileAdminRenderSteps) (bool, error)
}

func (f LegacyFlow) loadModifyRightHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyRightState, hooks *wapModifyRightHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyRight
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifyRightPage(ctx, s, h, base, auth.WAPModifyRightPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyRight
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}))
		return err
	})
}

func updateModifyRightMainBLL(ctx context.Context, s *auth.WAPModifyRightState, raw legacy.Text) error {
	if s == nil || s.BLL == nil {
		return legacy.ErrCLRNullString
	}
	b, ok := s.BLL.(*repository.WAPUserBLL)
	if !ok {
		return repository.ErrWAPUserRoleRightPending
	}
	_, err := b.UpdateSQLRoleRight(ctx, raw)
	return err
}

func (f LegacyFlow) bindModifyRightPage(ctx context.Context, s *auth.WAPModifyRightState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifyRightPageSteps) auth.WAPModifyRightPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
		if p.UserText == nil {
			p.UserText = auth.WAPUserModelAccessors().UserText
		}
	}
	if p.UserNumber == nil {
		p.UserNumber = base.Body.User.UserNumber
		if p.UserNumber == nil {
			p.UserNumber = auth.WAPUserModelAccessors().UserNumber
		}
	}
	if p.IsCheckUserManager == nil {
		password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
		p.IsCheckUserManager = func(id, level, admin, back legacy.Text) error {
			return auth.IsWAPCheckUserManager(id, level, admin, back, auth.WAPCheckUserManagerSteps{
				IsLogin: personalLogin(s.WAPLoadBodyState, h), IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
				GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) },
				ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: password,
			})
		}
	}
	if p.CheckFunction == nil {
		p.CheckFunction = func(fun legacy.Text, page int64) error {
			link := "<a href=\"" + branding.URL(f.OfficialDomain) + "\">" + branding.Domain(f.OfficialDomain) + "</a>"
			return auth.CheckWAPSelfFunction(s.WAPLoadBodyState, fun, page, auth.WAPCheckFunctionSteps{
				IndexOf:      auth.NewWAPCultureSteps(f.Culture).IndexOf,
				Registration: func() (legacy.Text, error) { return auth.ReadWAPSelfRegistration(s.WAPLoadBodyState) },
				GetLang:      func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) }, ShowTip: base.Body.ShowTip,
				TrialMessage: legacy.TextFromString("\u8bf7\u767b\u5f55\u5b98\u65b9\u7f51\u7ad9\u83b7\u53d6\u6b63\u5f0f\u6388\u6743:" + link + "|" + link + "|" + link),
			})
		}
	}
	if p.KLVersion == nil {
		p.KLVersion = func() (legacy.Text, error) { return personalSelfVersion(s.WAPLoadBodyState) }
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.Redirect == nil {
		p.Redirect = h.Redirect
	}
	if p.End == nil {
		p.End = h.End
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(raw legacy.Text) error {
			if !roleRightNormalFlowVerified {
				return repository.ErrWAPUserRoleRightPending
			}
			return updateModifyRightMainBLL(ctx, s, raw)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured ModifyRight Exception.ToString: %w", auth.ErrWAPModifyRightPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPModifyRightPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPUserRoleRightPending) || errors.Is(err, auth.ErrWAPModifyRightPending) || errors.Is(err, auth.ErrWAPCheckFunctionPending) ||
			errors.Is(err, auth.ErrWAPMyFilePending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}
