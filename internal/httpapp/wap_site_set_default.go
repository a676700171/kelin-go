package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type WAPSiteSetDefaultFlow interface {
	ServeWAPSiteSetDefault(*gin.Context) error
}

// Use the shared lifecycle and saved MainBll; do not create a second session core.
func (f *LegacySiteRuntime) ServeWAPSiteSetDefault(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPSiteSetDefaultPending
	}
	s, err := auth.NewWAPSiteSetDefaultState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		password := f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
		p := auth.WAPSiteSetDefaultPageSteps{
			RequestValue: h.RequestValue, UserText: base.Body.User.UserText, UserNumber: base.Body.User.UserNumber,
			// Select the first-package helpers corresponding to the pinned page.
			IsNumeric: legacy.CLRIsNumericZhCN,
			SiteDefault: func(value legacy.Text, slot int32) (legacy.Text, error) {
				return legacy.WAPSiteDefault(value, slot), nil
			},
			GetShowLink: func() (legacy.Text, error) {
				if s.WML == nil {
					return nil, legacy.ErrCLRNullString
				}
				return s.WML.ShowLink, nil
			},
			SetShowLink: func(value legacy.Text) error {
				if s.WML == nil {
					return legacy.ErrCLRNullString
				}
				s.WML.ShowLink = value
				return nil
			},
			IsCheckUserManager: func(id, level, admins, back legacy.Text) error {
				return auth.IsWAPCheckUserManager(id, level, admins, back, auth.WAPCheckUserManagerSteps{
					IsLogin: personalLogin(s.WAPLoadBodyState, h), IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
					GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) },
					ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: password,
				})
			},
			UpdateSQL: func(source legacy.Text) error {
				if s.BLL == nil {
					return legacy.ErrCLRNullString
				}
				bll, ok := s.BLL.(*repository.WAPUserBLL)
				if !ok {
					return repository.ErrWAPSiteSetDefaultStoragePending
				}
				_, err := bll.UpdateSQLSiteSetDefault(ctx, source)
				return err
			},
			ExceptionText: func(err error) (legacy.Text, error) {
				return nil, fmt.Errorf("%w: uncaptured SiteSetDefault Exception.ToString: %w", auth.ErrWAPSiteSetDefaultPending, err)
			},
			ErrorToString: func(value legacy.Text) (legacy.Text, error) {
				return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
			},
			IsPending: func(err error) bool {
				return errors.Is(err, repository.ErrWAPSiteSetDefaultStoragePending) || errors.Is(err, auth.ErrWAPSiteSetDefaultPending) ||
					errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err)
			},
		}
		return auth.LoadWAPSiteSetDefault(s, base, p)
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		_, err := render.RenderWAPSiteSetDefault(s, render.WAPSiteSetDefaultRenderSteps{
			WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
			UserText:                  base.Body.User.UserText,
		})
		return err
	})
}

func serveWAPSiteSetDefault(login LoginFlow, c *gin.Context) {
	flow, ok := login.(WAPSiteSetDefaultFlow)
	if !ok {
		unavailable(c)
		return
	}
	err := flow.ServeWAPSiteSetDefault(c)
	if !c.Writer.Written() {
		if err != nil {
			unavailable(c)
		} else {
			c.Status(http.StatusOK)
		}
	}
	c.Abort()
}

func registerWAPSiteSetDefault(r *gin.Engine, login LoginFlow) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Handle(method, "/admin/sitesetdefault.aspx", func(c *gin.Context) { serveWAPSiteSetDefault(login, c) })
	}
}

func serveWAPSiteSetDefaultAlias(login LoginFlow, c *gin.Context) bool {
	if !strings.EqualFold(c.Request.URL.Path, "/admin/sitesetdefault.aspx") ||
		(c.Request.Method != http.MethodGet && c.Request.Method != http.MethodPost) {
		return false
	}
	c.Status(http.StatusOK)
	serveWAPSiteSetDefault(login, c)
	return true
}
