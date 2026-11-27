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

const domainNormalFlowVerified = false

func (f WAPHomepageRuntime) ServeWAPModifyDomain(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPModifyDomainPending
	}
	s, err := auth.NewWAPModifyDomainState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadModifyDomainHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapModifyDomainHTTPHooks struct {
	Load   func(*auth.WAPModifyDomainState, auth.WAPHomepageSteps, auth.WAPModifyDomainPageSteps) error
	Render func(*auth.WAPModifyDomainState, render.WAPMobileAdminRenderSteps) (bool, error)
}

func (f LegacyFlow) loadModifyDomainHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPModifyDomainState, hooks *wapModifyDomainHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPModifyDomain
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindModifyDomainPage(ctx, s, h, base, auth.WAPModifyDomainPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPModifyDomain
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}))
		return err
	})
}

func domainHTTPBLL(owner any) (*repository.WAPDomainBLL, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	b, ok := owner.(*repository.WAPDomainBLL)
	if !ok {
		return nil, repository.ErrWAPDomainStoragePending
	}
	return b, nil
}

func updateModifyDomainMainBLL(ctx context.Context, s *auth.WAPModifyDomainState, source legacy.Text) error {
	if s == nil || s.BLL == nil {
		return legacy.ErrCLRNullString
	}
	b, ok := s.BLL.(*repository.WAPUserBLL)
	if !ok {
		return repository.ErrWAPDomainStoragePending
	}
	_, err := b.UpdateSQLDomain(ctx, source)
	return err
}

func (f LegacyFlow) bindModifyDomainPage(ctx context.Context, s *auth.WAPModifyDomainState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPModifyDomainPageSteps) auth.WAPModifyDomainPageSteps {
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
		p.NewBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewDomainBLL(ctx, instance) }
	}
	if p.KLVersion == nil {
		p.KLVersion = func() (legacy.Text, error) { return personalSelfVersion(s.WAPLoadBodyState) }
	}
	if p.GetModelWhere == nil {
		p.GetModelWhere = func(owner any, where legacy.Text) (*auth.WAPAdminDomainModel, error) {
			b, err := domainHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModelWhere(where)
		}
	}
	if p.GetModelID == nil {
		p.GetModelID = func(owner any, id int64) (*auth.WAPAdminDomainModel, error) {
			b, err := domainHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModelID(id)
		}
	}
	if p.GetListCount == nil {
		p.GetListCount = func(owner any, where legacy.Text) (int32, error) {
			b, err := domainHTTPBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.GetListCount(where)
		}
	}
	if p.ResetDefaultDomain == nil {
		p.ResetDefaultDomain = f.resetWAPDefaultDomain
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
	if p.IndexOf == nil {
		p.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	}
	if p.IsExistString == nil {
		p.IsExistString = func(search, key legacy.Text) (bool, error) {
			return auth.WAPDomainIsExistString(search, key, p.IndexOf)
		}
	}
	if p.IsExistBinDomain == nil {
		p.IsExistBinDomain = func(site, domain legacy.Text) (bool, error) {
			return auth.WAPDomainIsExistBinDomain(site, domain, f.WAPCache.DomainConflictSteps(ctx))
		}
	}
	if p.ModelText == nil {
		p.ModelText = func(m *auth.WAPAdminDomainModel, name string) (legacy.Text, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			if name != "domain" {
				return nil, auth.ErrWAPModifyDomainPending
			}
			return m.Domain, nil
		}
	}
	if p.ModelNumber == nil {
		p.ModelNumber = func(m *auth.WAPAdminDomainModel, name string) (int64, error) {
			if m == nil {
				return 0, legacy.ErrCLRNullString
			}
			if name != "isUseDNS" {
				return 0, auth.ErrWAPModifyDomainPending
			}
			return m.IsUseDNS, nil
		}
	}
	if p.ParseInt64 == nil {
		p.ParseInt64 = legacy.ParseCLRInt64ZhCN
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(source legacy.Text) error {
			if !domainNormalFlowVerified {
				return repository.ErrWAPDomainStoragePending
			}
			// Original page ignores the result, but the saved DAL must still run
			// ExecuteQuery and its Int32-to-Int64 result path after the command.
			return updateModifyDomainMainBLL(ctx, s, source)
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured ModifyDomain Exception.ToString: %w", auth.ErrWAPModifyDomainPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPModifyDomainPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPDomainStoragePending) || errors.Is(err, auth.ErrWAPModifyDomainPending) || errors.Is(err, auth.ErrWAPPageDomainCachePending) ||
			errors.Is(err, auth.ErrWAPMyFilePending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}
