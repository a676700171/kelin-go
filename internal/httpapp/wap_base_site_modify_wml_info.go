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

// Two-mode owned storage acceptance covers this page's normal save flow.
const baseSiteInfoNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPBaseSiteModifyWMLInfo(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPBaseSiteModifyWMLInfoPending
	}
	s, err := auth.NewWAPBaseSiteModifyWMLInfoState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBaseSiteInfoHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBaseSiteInfoHTTPHooks struct {
	Load   func(*auth.WAPBaseSiteModifyWMLInfoState, auth.WAPHomepageSteps, auth.WAPBaseSiteModifyWMLInfoPageSteps) error
	Render func(*auth.WAPBaseSiteModifyWMLInfoState, render.WAPBaseSiteModifyWMLInfoRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBaseSiteInfoHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBaseSiteModifyWMLInfoState, hooks *wapBaseSiteInfoHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBaseSiteModifyWMLInfo
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindBaseSiteInfoPage(ctx, s, h, base, auth.WAPBaseSiteModifyWMLInfoPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBaseSiteModifyWMLInfo
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPBaseSiteModifyWMLInfoRenderSteps{
			WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
			UserText:                  base.Body.User.UserText, UserNumber: base.Body.User.UserNumber,
			SiteVIP: baseSiteInfoVIP, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		}
		_, err := write(s, p)
		return err
	})
}

func baseSiteInfoVIP(flag legacy.Text) (legacy.Text, error) {
	if flag.String() == "1" {
		return legacy.TextFromString("<img src=\"/NetImages/vip.gif\" alt=\"VIP\"/>"), nil
	}
	return legacy.Text{}, nil
}

func (f LegacyFlow) bindBaseSiteInfoPage(ctx context.Context, s *auth.WAPBaseSiteModifyWMLInfoState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBaseSiteModifyWMLInfoPageSteps) auth.WAPBaseSiteModifyWMLInfoPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.UserNumber == nil {
		p.UserNumber = base.Body.User.UserNumber
	}
	if p.UserDate == nil {
		p.UserDate = personalModelDate
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.DateText == nil {
		p.DateText = func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.FormatCLRMembershipDateZhCN(legacy.TextFromString("{0:yyyy-MM-dd}"), value)
		}
	}
	if p.IndexOf == nil {
		p.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	}
	if p.GetLang == nil {
		p.GetLang = func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) }
	}
	if p.IsCheckUserManager == nil {
		password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
		p.IsCheckUserManager = func(id, level, admin, back legacy.Text) error {
			return auth.IsWAPCheckUserManager(id, level, admin, back, auth.WAPCheckUserManagerSteps{
				IsLogin: personalLogin(s.WAPLoadBodyState, h), IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
				GetLang: p.GetLang, ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: password,
			})
		}
	}
	if p.NewStringParameter == nil {
		p.NewStringParameter = func(name, value legacy.Text) (*auth.WAPBaseSiteModifyWMLInfoParameter, error) {
			return &auth.WAPBaseSiteModifyWMLInfoParameter{Name: name, Value: value}, nil
		}
	}
	if p.Config == nil {
		p.Config = func(name legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPBaseSiteModifyWMLInfoPending
			}
			return f.WAPSettings.GetAppString(name)
		}
	}
	if p.GetConnectionString == nil {
		p.GetConnectionString = func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil || f.WAPBLL.Resolve == nil {
				return nil, repository.ErrWAPBaseSiteInfoStoragePending
			}
			return f.WAPBLL.Resolve(instance)
		}
	}
	if p.ExecuteNonQuery == nil {
		p.ExecuteNonQuery = func(owner any, command int32, source legacy.Text, parameters []*auth.WAPBaseSiteModifyWMLInfoParameter) (int64, error) {
			if !baseSiteInfoNormalFlowVerified {
				return 0, repository.ErrWAPBaseSiteInfoStoragePending
			}
			if owner == nil {
				return 0, legacy.ErrCLRNullString
			}
			c, ok := owner.(*repository.WAPBLLConnection)
			if !ok {
				return 0, repository.ErrWAPBaseSiteInfoStoragePending
			}
			return c.ExecuteWAPBaseSiteModifyWMLInfo(ctx, command, source, parameters)
		}
	}
	if p.NewSiteTypeBLL == nil {
		p.NewSiteTypeBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewSiteTypeBLL(ctx, instance) }
	}
	if p.GetSiteTypes == nil {
		p.GetSiteTypes = func(owner any) (*auth.WAPSiteTypeList, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := owner.(*repository.WAPSiteTypeBLL)
			if !ok {
				return nil, repository.ErrWAPBaseSiteInfoStoragePending
			}
			return b.GetListVoALL()
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured BaseSiteModifyWMLInfo Exception.ToString: %w", auth.ErrWAPBaseSiteModifyWMLInfoPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPBaseSiteModifyWMLInfoPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPBaseSiteInfoStoragePending) || errors.Is(err, auth.ErrWAPBaseSiteModifyWMLInfoPending) ||
			errors.Is(err, auth.ErrWAPMyFilePending) || errors.Is(err, auth.ErrWAPRequestValuePending) ||
			errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}
