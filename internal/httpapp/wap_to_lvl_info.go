package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPToLvlInfo(c *gin.Context) error {
	return f.loadToLvlInfoHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPToLvlInfoState(), nil)
}

type wapToLvlInfoHTTPHooks struct {
	Load   func(*auth.WAPToLvlInfoState, auth.WAPHomepageSteps, auth.WAPToLvlInfoPageSteps) error
	Render func(*auth.WAPToLvlInfoState, render.WAPToLvlInfoRenderSteps) (bool, error)
}

func (f LegacyFlow) loadToLvlInfoHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPToLvlInfoState, hooks *wapToLvlInfoHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	regular := func(value legacy.Text, key int32) (int64, error) {
		return legacy.CLRVisitLevelRegularZhCN(value, key), nil
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(_ context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPToLvlInfo
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
		return load(s, base, auth.WAPToLvlInfoPageSteps{
			Query: collections.QueryGet, Form: collections.FormGet, URLDecode: collections.URLDecode, URLToWAP: collections.URLtoWAP,
			SiteText: base.Body.User.UserText, Regular: regular,
		})
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPToLvlInfo
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		culture := auth.NewWAPCultureSteps(f.Culture)
		_, err := write(s, render.WAPToLvlInfoRenderSteps{
			WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
			SiteText:                  base.Body.User.UserText,
			Regular:                   regular,
			Int64Text:                 legacy.FormatCLRMembershipInt64ZhCN,
			URLEncode:                 personalURLEncode,
			SiteDefault: func(value legacy.Text, key int32) (legacy.Text, error) {
				return legacy.WAPSiteDefault(value, key), nil
			},
			ToInt32: auth.ConvertWAPProfileOnlineInt32ZhCN,
			Format:  legacy.FormatCLRRuleCompositeZhCN,
			CheckStrCount: func(source, key legacy.Text) (int32, error) {
				return auth.CheckWAPStrCount(source, key, culture.IndexOfFrom)
			},
		})
		return err
	})
}
