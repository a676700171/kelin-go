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

func (f WAPHomepageRuntime) ServeWAPLinkAdvertise(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkAdvertiseState(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkAdvertiseHTTP(h, s))
}

func (f LegacyFlow) loadLinkAdvertiseHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkAdvertiseState) error {
	if h == nil || s == nil {
		return legacy.ErrCLRNullString
	}
	r, err := h.incoming()
	if err != nil {
		return err
	}
	cookie, err := h.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return err
	}
	var cookieValue *string
	if cookie != nil {
		if cookie.Value == nil {
			return auth.ErrWAPLinkPending
		}
		value, err := cookie.Value()
		if err != nil {
			return err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emit, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	if !h.linkReturnSessionLocked || h.referenceSession != session {
		defer session.LockRequest()()
	}
	if emit {
		header, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", header)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	if f.ReferencePostTemplate {
		base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	}
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	var layout *wapReferenceLayoutFrame
	if f.ReferencePostTemplate {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	if err := auth.LoadWAPLinkAdvertise(s, base, f.bindLinkAdvertisePage(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		top, down := base.Page.Top, base.Page.Down
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
		base.Page.Top, base.Page.Down = top, down
	}
	message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
	chrome := f.bindMobileAdminRender(r.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})
	ended, err := render.RenderWAPLinkAdvertise(s, render.WAPLinkAdvertiseRenderSteps{
		Top: message.Top, Down: message.Down, Response: message.Response, GetLang: message.GetLang, GetVS: chrome.VS,
	})
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindLinkAdvertisePage(ctx context.Context, s *auth.WAPLinkAdvertiseState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkAdvertiseSteps {
	return auth.WAPLinkAdvertiseSteps{
		RequestValue: h.RequestValue,
		Query:        func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
		Manager: func(allow, admin, back legacy.Text) error {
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
		NewAd: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, repository.ErrWAPAdShowStoragePending
			}
			return f.WAPBLL.NewAdShowBLL(ctx, instance)
		},
		GetModel: func(owner any, site int64, systype legacy.Text) (*auth.WAPAdShowModel, error) {
			b, ok := owner.(*repository.WAPAdShowBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetModel(site, systype)
		},
		Add: func(owner any, model *auth.WAPAdShowModel) (int32, error) {
			b, ok := owner.(*repository.WAPAdShowBLL)
			if !ok || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			return b.Add(model)
		},
		Update: func(owner any, model *auth.WAPAdShowModel) (int64, error) {
			b, ok := owner.(*repository.WAPAdShowBLL)
			if !ok || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			return 0, b.Update(model)
		},
		ParseInt64: legacy.ParseCLRInt64ZhCN,
		IsPending: func(err error) bool {
			return errors.Is(err, repository.ErrWAPAdShowStoragePending) || errors.Is(err, auth.ErrWAPAdShowDatasetPending) || errors.Is(err, auth.ErrWAPAdShowWritePending) || linkListPagePending(err)
		},
		IsTerminal: func(err error) bool { return errors.Is(err, ErrWAPHomepageResponseEnded) },
		ExceptionString: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured admin_WAPadvertise Exception.ToString: %w", auth.ErrWAPLinkPending, err)
		},
	}
}
