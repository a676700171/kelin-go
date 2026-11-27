package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPBaseSiteModifyWML(c *gin.Context) error {
	s, err := auth.NewWAPBaseSiteModifyWMLState()
	if err != nil {
		return err
	}
	return f.loadBaseSiteWMLHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}
func (f WAPHomepageRuntime) ServeWAPBaseSiteModifyWML00(c *gin.Context) error {
	s, err := auth.NewWAPBaseSiteModifyWML00State()
	if err != nil {
		return err
	}
	return f.loadBaseSiteWML00HTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapBaseSiteWMLHTTPHooks struct {
	Load   func(*auth.WAPBaseSiteModifyWMLState, auth.WAPHomepageSteps, auth.WAPBaseSiteModifyWMLPageSteps) error
	Render func(*auth.WAPBaseSiteModifyWMLState, render.WAPBaseSiteModifyWMLRenderSteps) (bool, error)
}
type wapBaseSiteWML00HTTPHooks struct {
	Load   func(*auth.WAPBaseSiteModifyWML00State, auth.WAPHomepageSteps, auth.WAPBaseSiteModifyWML00PageSteps) error
	Render func(*auth.WAPBaseSiteModifyWML00State, render.WAPBaseSiteModifyWML00RenderSteps) (bool, error)
}

func (f LegacyFlow) loadBaseSiteWMLHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBaseSiteModifyWMLState, hooks *wapBaseSiteWMLHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBaseSiteModifyWML
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		p := auth.WAPBaseSiteModifyWMLPageSteps{UserText: base.Body.User.UserText, ClassAdmin: func(m *auth.WAPClassModel) (legacy.Text, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			return m.Admin, nil
		}, URLQuery: func() (legacy.Text, error) { return h.PageURL(s.SiteID) }}
		password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
		p.IsCheckUserManager = func(id, level, admin, back legacy.Text) error {
			return auth.IsWAPCheckUserManager(id, level, admin, back, auth.WAPCheckUserManagerSteps{IsLogin: personalLogin(s.WAPLoadBodyState, h), IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) }, ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: password})
		}
		return load(s, base, p)
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBaseSiteModifyWML
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, render.WAPBaseSiteModifyWMLRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}), URLEncode: personalURLEncode})
		return err
	})
}
func (f LegacyFlow) loadBaseSiteWML00HTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBaseSiteModifyWML00State, hooks *wapBaseSiteWML00HTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPBaseSiteModifyWML00
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
		// Reuse the actual PageWap CheckManagerLvl action, with its distinct
		// level00 gate and live request/model reads, not the owner allow helper.
		manager := f.bookViewManagerAction(&auth.WAPBookViewState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base.Body.ShowTip, password)
		p := auth.WAPBaseSiteModifyWML00PageSteps{URLQuery: func() (legacy.Text, error) { return h.PageURL(s.SiteID) }, CheckManager: manager, KLVersion: func() (legacy.Text, error) { return personalSelfVersion(s.WAPLoadBodyState) }, KLIsReg: func() (legacy.Text, error) { return auth.ReadWAPSelfRegistration(s.WAPLoadBodyState) }, SystemVersion: personalSystemVersion, GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) }}
		return load(s, base, p)
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPBaseSiteModifyWML00
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, render.WAPBaseSiteModifyWML00RenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}), URLEncode: personalURLEncode})
		return err
	})
}

func personalSelfVersion(s *auth.WAPLoadBodyState) (legacy.Text, error) {
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	if !s.SelfAuthorization.Active {
		return legacy.TextFromString("0"), nil
	}
	return legacy.TextFromString(s.SelfAuthorization.Claims.Version), nil
}
func personalSystemVersion(id, lang legacy.Text) (legacy.Text, error) {
	name := ""
	switch id.String() {
	case "0":
		name = "\u4f01\u4e1a\u7248"
	case "1":
		name = "\u6807\u51c6\u7248"
	case "2":
		name = "\u4e2a\u4eba\u7248"
	case "3":
		name = "DIY\u7248"
	default:
		return legacy.Text{}, nil
	}
	return auth.GetWAPLang(legacy.TextFromString(name+"|"+name+"|"+name), lang)
}
