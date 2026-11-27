package httpapp

import (
	"context"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type wapReferenceGuestbookHTTPHooks struct {
	Load   func(*auth.WAPReferenceGuestbookState, auth.WAPHomepageSteps, auth.WAPReferenceGuestbookPageSteps) error
	Render func(*auth.WAPReferenceGuestbookState, render.WAPReferenceGuestbookRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ReferenceGuestbookEnabled() bool { return f.ReferencePostTemplate }

func (f WAPHomepageRuntime) ServeWAPReferenceGuestbook(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPReferenceGuestbookPending
	}
	t := legacy.TextFromString
	instance, err := f.WAPSettings.GetAppString(t("InstanceName"))
	if err != nil {
		return err
	}
	ip, err := f.WAPSettings.GetAppString(t("KL_CheckIPTime"))
	if err != nil {
		return err
	}
	limit, err := f.WAPSettings.GetAppString(t("KL_CheckZoneReCount"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPReferenceGuestbookState(instance, ip, limit)
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceGuestbookHTTP(h, s, nil))
}

func (f LegacyFlow) loadReferenceGuestbookHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceGuestbookState, hooks *wapReferenceGuestbookHTTPHooks) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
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
			return wapHomepageHTTPPending("Session Cookie.Value")
		}
		v, err := cookie.Value()
		if err != nil {
			return err
		}
		value := v.String()
		cookieValue = &value
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emitCookie {
		v, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", v)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	frame := &wapReferenceUserInfoFrame{page: &auth.WAPReferenceUserInfoState{WAPLoadBodyState: s.WAPLoadBodyState}}
	base = f.bindReferenceUserInfoViewer(r.Context(), frame, base)
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	base, layout := f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	p := f.bindReferenceGuestbookPage(r.Context(), s, h, base)
	p.Add = func(current *auth.WAPReferenceGuestbookState) error {
		return auth.AddWAPReferenceGuestbook(current, f.bindReferenceGuestbookAdd(r.Context(), current, h, base, session, frame, p))
	}
	load := auth.LoadWAPReferenceGuestbook
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, p); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	write := render.RenderWAPReferenceGuestbook
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindReferenceGuestbookRender(r.Context(), s, h, base, session)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) referenceGuestbookNow() (legacy.CLRDateTimeValue, error) {
	now, err := f.referenceUserInfoNow()
	if err != nil {
		return legacy.CLRDateTimeValue{}, err
	}
	return legacy.CLRBusinessDateTime(now, 2)
}

func (f LegacyFlow) bindReferenceGuestbookPage(ctx context.Context, s *auth.WAPReferenceGuestbookState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPReferenceGuestbookPageSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return auth.WAPReferenceGuestbookPageSteps{
		IsPost: func() (bool, error) {
			r, err := h.incoming()
			if err != nil {
				return false, err
			}
			return strings.EqualFold(r.Method, "POST"), nil
		},
		RequestValue: h.RequestValue,
		FormValue:    wapReferenceActionTokenRequest(h).Form,
		ShowTip:      base.Body.ShowTip,
		SiteNumber:   base.Body.User.UserNumber,
		List: func(site, target, size, page int64, order int32) ([]*auth.WAPReferenceGuestbookItem, error) {
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return nil, err
			}
			return c.ReferenceGuestbookPage(ctx, site, target, size, page, order, f.referenceGuestbookNow)
		},
		PageLinkTOP: auth.WAPReferenceFriendPageLinkTOP,
		PageLink: func(in auth.WAPLayoutPaginationInput) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPLayoutPaginationPending
			}
			return auth.RenderWAPLayoutPagination(in, auth.WAPLayoutPaginationSteps{AppString: f.WAPSettings.GetAppString, IndexOf: culture.IndexOf})
		},
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPReferenceGuestbookPending) || errors.Is(err, auth.ErrWAPLayoutPaginationPending) ||
				errors.Is(err, auth.ErrWAPReferenceUserInfoPending) || errors.Is(err, auth.ErrWAPReferenceIncludePending) ||
				errors.Is(err, auth.ErrWAPReplyGuardPending) || errors.Is(err, ErrWAPHomepageResponseEnded) ||
				wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
		},
	}
}

func (f LegacyFlow) bindReferenceGuestbookRender(ctx context.Context, s *auth.WAPReferenceGuestbookState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession) render.WAPReferenceGuestbookRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPReferenceGuestbookRenderSteps{
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		ModelText: func(model any, field string) (legacy.Text, error) {
			if class, ok := model.(*auth.WAPClassModel); ok {
				if class == nil {
					return nil, legacy.ErrCLRNullString
				}
				if field == "position" {
					return class.Position, nil
				}
				return referenceLayoutClassText(class, field)
			}
			return auth.WAPReferenceUserInfoUserText(model, field)
		},
		ModelNumber: auth.WAPReferenceUserInfoUserNumber,
		IsUserManager: func(user, level, admin legacy.Text) (bool, error) {
			return auth.IsWAPUserManager(user, level, admin, culture.IndexOf)
		},
		GetGuestbookActionToken: func() (legacy.Text, error) {
			return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_guestbook_add"), auth.WAPReferenceGuestbookActionObject(s), wapReferenceActionTokenSteps(session))
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
	}
}
