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

// A table permission grant is not the separately required write acceptance.
const smsSettingsNormalFlowVerified = false

func (f WAPHomepageRuntime) ServeWAPModifySMS(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifySMSPending
	}
	s, err := auth.NewWAPModifySMSState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifySMSHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapModifySMSHTTPHooks struct {
	Load   func(*auth.WAPModifySMSState, auth.WAPHomepageSteps, auth.WAPModifySMSPageSteps) error
	Render func(*auth.WAPModifySMSState, render.WAPMobileAdminRenderSteps) (bool, error)
}

func (f LegacyFlow) loadModifySMSHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifySMSState, hooks *wapModifySMSHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifySMS
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifySMSPage(ctx, s, h, base, auth.WAPModifySMSPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifySMS
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}))
		return err
	})
}

func smsSettingsHTTPBLL(owner any) (*repository.WAPSMSRegBLL, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*repository.WAPSMSRegBLL)
	if !ok {
		return nil, repository.ErrWAPSMSRegStoragePending
	}
	return b, nil
}

func (f LegacyFlow) bindModifySMSPage(ctx context.Context, s *auth.WAPModifySMSState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifySMSPageSteps) auth.WAPModifySMSPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.ServerVariable == nil {
		p.ServerVariable = h.ServerVariable
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
		if p.UserText == nil {
			p.UserText = auth.WAPUserModelAccessors().UserText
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
	if p.NewBLL == nil {
		p.NewBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewSMSRegBLL(ctx, instance) }
	}
	if p.GetModel == nil {
		p.GetModel = func(owner any, site legacy.Text) (*auth.WAPSMSRegModel, error) {
			b, err := smsSettingsHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModel(site)
		}
	}
	if p.NewModel == nil {
		p.NewModel = func() (*auth.WAPSMSRegModel, error) { return &auth.WAPSMSRegModel{}, nil }
	}
	if p.ModelNumber == nil {
		p.ModelNumber = func(m *auth.WAPSMSRegModel, name string) (int64, error) {
			v, err := m.Get(name)
			if err != nil {
				return 0, err
			}
			n, ok := v.(int64)
			if !ok {
				return 0, auth.ErrWAPModifySMSPending
			}
			return n, nil
		}
	}
	if p.ModelText == nil {
		p.ModelText = func(m *auth.WAPSMSRegModel, name string) (legacy.Text, error) {
			v, err := m.Get(name)
			if err != nil {
				return nil, err
			}
			text, ok := v.(legacy.Text)
			if !ok {
				return nil, auth.ErrWAPModifySMSPending
			}
			return text, nil
		}
	}
	if p.SetModel == nil {
		p.SetModel = (*auth.WAPSMSRegModel).Set
	}
	if p.ParseInt64 == nil {
		p.ParseInt64 = legacy.ParseCLRInt64ZhCN
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.Add == nil {
		p.Add = func(owner any, m *auth.WAPSMSRegModel) (int32, error) {
			if !smsSettingsNormalFlowVerified {
				return 0, repository.ErrWAPSMSRegStoragePending
			}
			b, err := smsSettingsHTTPBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.Add(m)
		}
	}
	if p.Update == nil {
		p.Update = func(owner any, m *auth.WAPSMSRegModel) error {
			if !smsSettingsNormalFlowVerified {
				return repository.ErrWAPSMSRegStoragePending
			}
			b, err := smsSettingsHTTPBLL(owner)
			if err != nil {
				return err
			}
			return b.Update(m)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured ModifySMS Exception.ToString: %w", auth.ErrWAPModifySMSPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPModifySMSPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPSMSRegStoragePending) || errors.Is(err, auth.ErrWAPModifySMSPending) ||
			errors.Is(err, auth.ErrWAPMyFilePending) || errors.Is(err, auth.ErrWAPRequestValuePending) ||
			errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}
