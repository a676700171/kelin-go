package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type WAPShareSiteFlow interface{ ServeWAPShareSite(*gin.Context) error }

func (f WAPHomepageRuntime) ServeWAPShareSite(c *gin.Context) error {
	if f.WAPSettings == nil {
		observeWAPShareSiteError(context.Background(), "constructor", auth.ErrWAPShareSitePending)
		return auth.ErrWAPShareSitePending
	}
	s, err := auth.NewWAPShareSiteState(f.WAPSettings.GetAppString)
	if err != nil {
		observeWAPShareSiteError(context.Background(), "constructor", err)
		return err
	}
	return f.loadShareSiteHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapShareSiteHTTPHooks struct {
	Load   func(*auth.WAPShareSiteState, auth.WAPHomepageSteps, auth.WAPShareSitePageSteps) error
	Render func(*auth.WAPShareSiteState, render.WAPShareSiteRenderSteps) (bool, error)
}

type wapShareSiteConnection interface {
	QueryWAPShareSiteReferrer(context.Context, int32, legacy.Text) (*auth.WAPCountDataset, error)
}

func (f LegacyFlow) loadShareSiteHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPShareSiteState, hooks *wapShareSiteHTTPHooks) (err error) {
	stage := "transport"
	defer func() { observeWAPShareSiteError(context.Background(), stage, err) }()
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		stage = "lifecycle"
		load := auth.LoadWAPShareSite
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		p := f.bindShareSitePage(ctx, s, h)
		request, model, dataset := p.Request, p.GetModelID, p.ExecuteDataset
		p.Request = func() (*auth.WAPLoadInputRequest, error) { stage = "page"; return request() }
		p.GetModelID = func(owner any, id int64) (any, error) {
			stage = "domain-query"
			value, err := model(owner, id)
			if err == nil {
				stage = "page"
			}
			return value, err
		}
		p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
			stage = "referrer-query"
			value, err := dataset(owner, command, source)
			if err == nil {
				stage = "page"
			}
			return value, err
		}
		return load(s, base, p)
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		stage = "render"
		write := render.RenderWAPShareSite
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindShareSiteRender(ctx, s, h, base))
		return err
	})
}

func (f LegacyFlow) bindShareSitePage(ctx context.Context, s *auth.WAPShareSiteState, h *WAPHomepageHTTP) auth.WAPShareSitePageSteps {
	return auth.WAPShareSitePageSteps{
		Request: h.Request,
		NewBLL:  func(instance legacy.Text) (any, error) { return f.WAPBLL.NewDomainBLL(ctx, instance) },
		GetModelID: func(owner any, id int64) (any, error) {
			bll, err := domainHTTPBLL(owner)
			if err != nil {
				return nil, err
			}
			model, err := bll.GetModelID(id)
			if model == nil {
				return nil, err
			}
			return model, err
		},
		Connection: func() (any, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPShareSitePending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return f.WAPCache.ConnectionHandle()
		},
		ExecuteDataset: func(owner any, command int32, source legacy.Text) (any, error) {
			connection, ok := owner.(wapShareSiteConnection)
			if !ok {
				return nil, auth.ErrWAPShareSitePending
			}
			data, err := connection.QueryWAPShareSiteReferrer(ctx, command, source)
			if data == nil {
				return nil, err
			}
			return data, err
		},
		Dataset:   auth.WAPShareSiteDatasetSteps(legacy.FormatCLRMembershipInt64ZhCN),
		QueryURL:  func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
		URLEncode: personalURLEncode,
	}
}

func (f LegacyFlow) bindShareSiteRender(ctx context.Context, s *auth.WAPShareSiteState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPShareSiteRenderSteps {
	return render.WAPShareSiteRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		SiteText:                  base.Body.User.UserText,
		DomainText: func(value any) (legacy.Text, error) {
			if value == nil {
				return nil, legacy.ErrCLRNullString
			}
			model, ok := value.(*auth.WAPAdminDomainModel)
			if !ok {
				return nil, auth.ErrWAPShareSitePending
			}
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			return model.Domain, nil
		},
		Regular: func(value legacy.Text, key int32) (int64, error) {
			return legacy.CLRVisitLevelRegularZhCN(value, key), nil
		},
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		CheckManager: func(allowed, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allowed, admin, auth.WAPInputManagerFromState(s.WAPLoadBodyState,
				auth.WAPInputManagerSteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf}))
		},
	}
}
