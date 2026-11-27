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

func (f WAPHomepageRuntime) ServeWAPLinkAdminDel00(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	s, err := auth.NewWAPLinkAdminDel00State(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkAdminDel00HTTP(h, s))
}

func (f LegacyFlow) loadLinkAdminDel00HTTP(h *WAPHomepageHTTP, s *auth.WAPLinkAdminDel00State) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadLinkAdminPageHTTP(h, s.WAPLoadBodyState, func(base auth.WAPHomepageSteps) error {
		return auth.LoadWAPLinkAdminDel00(s, base, f.bindLinkAdminDel00Page(h.context.Request.Context(), s, h, base))
	}, func(base auth.WAPHomepageSteps) (bool, error) {
		message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
		return render.RenderWAPLinkAdminDel00(s, render.WAPLinkAdminDel00RenderSteps{
			Top: message.Top, Down: message.Down, Response: message.Response, GetLang: message.GetLang,
		})
	})
}

func (f LegacyFlow) bindLinkAdminDel00Page(ctx context.Context, s *auth.WAPLinkAdminDel00State, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkAdminDel00PageSteps {
	return auth.WAPLinkAdminDel00PageSteps{
		RequestValue: h.RequestValue,
		Query:        func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
		SuperAdmin: func(userid, level, back legacy.Text) error {
			return auth.CheckWAPLinkSuperAdmin(userid, level, back, auth.WAPLinkSuperAdminSteps{
				IsLogin: personalLogin(s.WAPLoadBodyState, h), URLtoWAP: auth.AdminLayoutURLtoWAP,
				GetLang: func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) },
				ShowTip: base.Body.ShowTip, NeedPassword: f.personalPassword(ctx, s.WAPLoadBodyState, h, base),
			})
		},
		UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return 0, repository.ErrWAPLinkAdminDel00WritePending
			}
			return b.UpdateWAPLinkAdminDel00SQL(ctx, source)
		},
		IsPending: linkListPagePending, IsTerminal: func(err error) bool { return errors.Is(err, ErrWAPHomepageResponseEnded) },
		ExceptionString: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured admin_WAPdel00 Exception.ToString: %w", auth.ErrWAPLinkPending, err)
		},
	}
}
