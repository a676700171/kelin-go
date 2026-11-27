package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPToTimeInfo(c *gin.Context) error {
	return f.loadToTimeInfoHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPToTimeInfoState(), nil)
}

type wapToTimeInfoHTTPHooks struct {
	Load   func(*auth.WAPToTimeInfoState, auth.WAPHomepageSteps, auth.WAPToTimeInfoPageSteps) error
	Render func(*auth.WAPToTimeInfoState, render.WAPToTimeInfoRenderSteps) (bool, error)
}

func (f LegacyFlow) loadToTimeInfoHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPToTimeInfoState, hooks *wapToTimeInfoHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(_ context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPToTimeInfo
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
		return load(s, base, auth.WAPToTimeInfoPageSteps{Query: collections.QueryGet, Form: collections.FormGet, URLDecode: collections.URLDecode, URLToWAP: collections.URLtoWAP})
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPToTimeInfo
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		culture := auth.NewWAPCultureSteps(f.Culture)
		_, err := write(s, render.WAPToTimeInfoRenderSteps{
			WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
			SiteText:                  base.Body.User.UserText,
			URLEncode:                 personalURLEncode,
			ToInt32:                   auth.ConvertWAPProfileOnlineInt32ZhCN,
			Format:                    legacy.FormatCLRRuleCompositeZhCN,
			CheckStrCount: func(source, key legacy.Text) (int32, error) {
				return auth.CheckWAPStrCount(source, key, culture.IndexOfFrom)
			},
		})
		return err
	})
}
