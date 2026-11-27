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

func (f WAPHomepageRuntime) ServeWAPLinkClassConfigAll(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	s, err := auth.NewWAPLinkClassConfigAllState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkClassConfigAllHTTP(h, s))
}

func (f LegacyFlow) loadLinkClassConfigAllHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkClassConfigAllState) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadLinkAdminPageHTTP(h, s.WAPLoadBodyState, func(base auth.WAPHomepageSteps) error {
		return auth.LoadWAPLinkClassConfigAll(s, base, f.bindLinkClassConfigAllPage(h.context.Request.Context(), s, h, base))
	}, func(base auth.WAPHomepageSteps) (bool, error) {
		message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
		chrome := f.bindMobileAdminRender(h.context.Request.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})
		return render.RenderWAPLinkClassConfigAll(s, render.WAPLinkClassConfigAllRenderSteps{
			Top: message.Top, Down: message.Down, Response: message.Response, GetLang: message.GetLang, VS: chrome.VS,
		})
	})
}

func (f LegacyFlow) bindLinkClassConfigAllPage(ctx context.Context, s *auth.WAPLinkClassConfigAllState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkClassConfigAllPageSteps {
	return auth.WAPLinkClassConfigAllPageSteps{
		RequestValue: h.RequestValue,
		Query:        func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
		CheckManager: func(allow, admin, back legacy.Text) error {
			culture := auth.NewWAPCultureSteps(f.Culture)
			return auth.CheckWAPInputManagerAction(allow, admin, back, auth.WAPInputManagerActionFromState(s.WAPLoadBodyState, auth.WAPInputManagerActionSteps{
				WAPInputManagerSteps: auth.WAPInputManagerSteps{
					IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith,
					RequestURL: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("URL")) },
				},
				IsLogin: personalLogin(s.WAPLoadBodyState, h),
				GetLang: func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) },
				ShowTip: base.Body.ShowTip, NeedPasswordToAdmin: f.personalPassword(ctx, s.WAPLoadBodyState, h, base),
			}))
		},
		UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok {
				return 0, repository.ErrWAPLinkClassConfigAllWritePending
			}
			return b.UpdateWAPLinkClassConfigAllSQL(ctx, source)
		},
		IsPending: linkListPagePending, IsTerminal: func(err error) bool { return errors.Is(err, ErrWAPHomepageResponseEnded) },
		ExceptionString: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured Link classconfigall Exception.ToString: %w", auth.ErrWAPLinkPending, err)
		},
	}
}
