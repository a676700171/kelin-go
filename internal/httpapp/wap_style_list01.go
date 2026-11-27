package httpapp

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type WAPStyleList01Flow interface {
	ServeWAPStyleList01(*gin.Context) error
}

func (f *LegacySiteRuntime) ServeWAPStyleList01(c *gin.Context) error {
	if f.WAPSettings == nil || f.styleBLL == nil {
		return auth.ErrWAPStyleList01Pending
	}
	s, err := auth.NewWAPStyleList01State(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
		p := auth.WAPStyleList01PageSteps{
			RequestValue: h.RequestValue, UserText: base.Body.User.UserText,
			URLQuery: func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
			IsCheckUserManager: func(id, level, admins, back legacy.Text) error {
				return auth.IsWAPCheckUserManager(id, level, admins, back, auth.WAPCheckUserManagerSteps{
					IsLogin: personalLogin(s.WAPLoadBodyState, h), IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
					GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) },
					ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: password,
				})
			},
			NewBLL: func(instance legacy.Text) (any, error) { return f.styleBLL.New(instance) },
			GetStyleList: func(owner any, model *auth.WAP2StyleModel) ([]*auth.WAP2StyleModel, error) {
				connection, ok := owner.(*repository.SitePreviewStyleConnection)
				if !ok || connection == nil {
					return nil, auth.ErrWAPStyleList01Pending
				}
				return connection.GetStyleList(ctx, model)
			},
			SetDefault: func(owner any, id, site int64) error {
				connection, ok := owner.(*repository.SitePreviewStyleConnection)
				if !ok || connection == nil {
					return auth.ErrWAPStyleList01Pending
				}
				// Reuse the saved BLL connection and the existing guarded two-call
				// executor; do not replace it with a transaction or a new SQL path.
				commandOwner := &repository.WAPBLLConnection{CommandDB: connection.DB, Identity: connection.Identity}
				return auth.RunWapIndexEditStyle(connection.Identity, id, site, auth.WapIndexEditStyleSteps{
					Execute: func(command auth.WapIndexEditStyleCommand) (int, error) {
						return commandOwner.ExecuteWAPStyleList01Default(ctx, command)
					},
				})
			},
		}
		return auth.LoadWAPStyleList01(s, base, p)
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		_, err := render.RenderWAPStyleList01(s, f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}))
		return err
	})
}

func serveWAPStyleList01(login LoginFlow, c *gin.Context) {
	flow, ok := login.(WAPStyleList01Flow)
	if !ok {
		unavailable(c)
		return
	}
	err := flow.ServeWAPStyleList01(c)
	if !c.Writer.Written() {
		if err != nil {
			unavailable(c)
		} else {
			c.Status(http.StatusOK)
		}
	}
	c.Abort()
}

func registerWAPStyleList01(r *gin.Engine, login LoginFlow) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Handle(method, "/wapstyle/style_list01.aspx", func(c *gin.Context) { serveWAPStyleList01(login, c) })
	}
}

func serveWAPStyleList01Alias(login LoginFlow, c *gin.Context) bool {
	if !strings.EqualFold(c.Request.URL.Path, "/wapstyle/style_list01.aspx") ||
		(c.Request.Method != http.MethodGet && c.Request.Method != http.MethodPost) {
		return false
	}
	c.Status(http.StatusOK)
	serveWAPStyleList01(login, c)
	return true
}
