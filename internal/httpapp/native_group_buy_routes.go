package httpapp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
)

// Frontend supplies its original-page renderer via this complete buffered
// adapter. A missing renderer fails registration; it is not a placeholder page.
type NativeGroupBuyRoutes struct {
	Service NativeGroupBuyService
	Render  func(context.Context, NativeGroupBuyPageView) ([]byte, error)
}

var _ NativeRouteRegistrar = NativeGroupBuyRoutes{}

func (s NativeGroupBuyRoutes) RegisterNativeRoutes(engine *gin.Engine) error {
	if engine == nil || s.Render == nil || s.Service.Sessions == nil || s.Service.Storage == nil || s.Service.Now == nil || s.Service.Visits == nil {
		return auth.ErrNativeGroupBuy
	}
	for _, r := range engine.Routes() {
		if r.Path == NativeGroupBuyPath && (r.Method == http.MethodGet || r.Method == http.MethodPost) {
			return auth.ErrNativeGroupBuy
		}
	}
	serve := func(c *gin.Context) {
		result, err := s.Service.ResolveGroupBuyPage(c.Request.Context(), c.Request)
		for _, cookie := range result.SetCookies {
			c.Writer.Header().Add("Set-Cookie", cookie)
		}
		if err != nil {
			c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("\u8d2d\u4e70\u5904\u7406\u672a\u5b8c\u6210\uff0c\u8bf7\u52ff\u91cd\u590d\u63d0\u4ea4\u3002"))
			return
		}
		if result.RedirectURL != "" {
			c.Redirect(result.Status, result.RedirectURL)
			return
		}
		body, err := s.Render(c.Request.Context(), result.View)
		if err != nil || len(body) == 0 {
			c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("\u9875\u9762\u663e\u793a\u6682\u4e0d\u53ef\u7528\u3002"))
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Data(result.Status, "text/html; charset=utf-8", body)
	}
	engine.GET(NativeGroupBuyPath, serve)
	engine.POST(NativeGroupBuyPath, serve)
	return nil
}
