package httpapp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
)

type NativeGroupInfoRoutes struct {
	Service NativeGroupInfoService
	Render  func(context.Context, NativeGroupInfoPageView) ([]byte, error)
}

var _ NativeRouteRegistrar = NativeGroupInfoRoutes{}

func (s NativeGroupInfoRoutes) RegisterNativeRoutes(engine *gin.Engine) error {
	if engine == nil || s.Render == nil || s.Service.Sessions == nil || s.Service.Storage == nil {
		return auth.ErrWAPToGroupInfoPending
	}
	for _, route := range engine.Routes() {
		if route.Path == NativeGroupInfoPath && (route.Method == http.MethodGet || route.Method == http.MethodPost) {
			return auth.ErrWAPToGroupInfoPending
		}
	}
	serve := func(c *gin.Context) {
		out, err := s.Service.ResolveGroupInfoPage(c.Request.Context(), c.Request)
		for _, cookie := range out.SetCookies {
			c.Writer.Header().Add("Set-Cookie", cookie)
		}
		if err != nil {
			c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("\u8eab\u4efd\u89c4\u5219\u8bfb\u53d6\u6682\u4e0d\u53ef\u7528\u3002"))
			return
		}
		body, err := s.Render(c.Request.Context(), out.View)
		if err != nil || len(body) == 0 {
			c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("\u9875\u9762\u663e\u793a\u6682\u4e0d\u53ef\u7528\u3002"))
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Data(out.Status, "text/html; charset=utf-8", body)
	}
	engine.GET(NativeGroupInfoPath, serve)
	engine.POST(NativeGroupInfoPath, serve)
	return nil
}
