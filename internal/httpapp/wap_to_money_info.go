package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPToMoneyInfo(c *gin.Context) error {
	return f.loadToMoneyInfoHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPToMoneyInfoState(), nil)
}

type wapToMoneyInfoHTTPHooks struct {
	Load   func(*auth.WAPToMoneyInfoState, auth.WAPHomepageSteps, auth.WAPToMoneyInfoPageSteps) error
	Render func(*auth.WAPToMoneyInfoState, render.WAPToMoneyInfoRenderSteps) (bool, error)
}

func (f LegacyFlow) loadToMoneyInfoHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPToMoneyInfoState, hooks *wapToMoneyInfoHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(_ context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPToMoneyInfo
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
		return load(s, base, auth.WAPToMoneyInfoPageSteps{Query: collections.QueryGet, Form: collections.FormGet, URLDecode: collections.URLDecode, URLToWAP: collections.URLtoWAP})
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPToMoneyInfo
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, render.WAPToMoneyInfoRenderSteps{
			WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
			SiteText:                  base.Body.User.UserText, Int64Text: legacy.FormatCLRMembershipInt64ZhCN, URLEncode: personalURLEncode,
			Regular: func(value legacy.Text, key int32) (int64, error) {
				return legacy.CLRVisitLevelRegularZhCN(value, key), nil
			},
		})
		return err
	})
}
