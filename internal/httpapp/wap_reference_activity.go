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

type wapReferenceActivityHTTPHooks struct {
	Load   func(*auth.WAPReferenceActivityState, auth.WAPHomepageSteps, auth.WAPReferenceActivityPageSteps) error
	Render func(*auth.WAPReferenceActivityState, render.WAPReferenceActivityRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ReferenceActivityEnabled() bool { return f.ReferencePostTemplate }

func (f WAPHomepageRuntime) ServeWAPReferenceActivity(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPReferenceActivityPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPReferenceActivityState(instance)
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceActivityHTTP(h, s, nil))
}

func (f LegacyFlow) loadReferenceActivityHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceActivityState, hooks *wapReferenceActivityHTTPHooks) error {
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
		value, err := cookie.Value()
		if err != nil {
			return err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emitCookie {
		value, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", value)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	// Reuse only the reference base viewer snapshot, not UserInfo's target,
	// zone visit, task reward, or three-row summary lifecycle.
	base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	base, layout := f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	p := f.bindReferenceActivityPage(r.Context(), s, h, base)
	load := auth.LoadWAPReferenceActivity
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
	write := render.RenderWAPReferenceActivity
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindReferenceActivityRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindReferenceActivityPage(ctx context.Context, s *auth.WAPReferenceActivityState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPReferenceActivityPageSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return auth.WAPReferenceActivityPageSteps{
		RequestValue: h.RequestValue,
		ToHtm:        f.privateMessageToHtm(h, s.WAPLoadBodyState),
		URLDecode:    legacy.ReferenceURLDecode, URLtoWAP: auth.AdminLayoutURLtoWAP,
		IsLogin: func(user, back legacy.Text) error {
			return auth.RequireWAPReferenceLogin(s.WAPLoadBodyState, user, back, auth.WAPReferenceRequireLoginSteps{
				WAPRequireLoginSteps: auth.WAPRequireLoginSteps{Response: h.Response, URLEncode: func(v legacy.Text) (legacy.Text, error) {
					return legacy.TextFromString(legacy.URLEncode(v)), nil
				}},
				Normalize: auth.WAPReferenceBackURLSteps{StartsWith: culture.StartsWith},
			})
		},
		ShowTip:    base.Body.ShowTip,
		SiteNumber: base.Body.User.UserNumber,
		NewLog: func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewReferenceActivityBLL(instance)
		},
		Count: func(owner any, where legacy.Text) (int32, error) {
			b, ok := owner.(*repository.WAPReferenceActivityBLL)
			if !ok || b == nil {
				return 0, auth.ErrWAPReferenceActivityPending
			}
			return b.Count(ctx, where)
		},
		List: func(owner any, q auth.WAPReferenceUserInfoListQuery) ([]*auth.WAPReferenceActivityItem, error) {
			b, ok := owner.(*repository.WAPReferenceActivityBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferenceActivityPending
			}
			return b.List(ctx, q)
		},
		PageLink: auth.WAPReferenceGetPageLink,
		ExceptionText: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured activity exception: %w", auth.ErrWAPReferenceActivityPending, err)
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPReferenceActivityPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		},
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPReferenceActivityPending) || errors.Is(err, ErrWAPHomepageResponseEnded) ||
				wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
		},
	}
}

func (f LegacyFlow) bindReferenceActivityRender(ctx context.Context, s *auth.WAPReferenceActivityState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPReferenceActivityRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPReferenceActivityRenderSteps{
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		ClassText: func(class *auth.WAPClassModel, name string) (legacy.Text, error) {
			return referenceLayoutClassText(class, name)
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
		DateText: func(date legacy.CLRDateTimeValue, lang legacy.Text, mode int32) (legacy.Text, error) {
			now, err := f.referenceLayoutNow()
			if err != nil {
				return nil, err
			}
			civil, err := legacy.CLRBusinessDateTime(now, 2)
			if err != nil {
				return nil, err
			}
			return auth.WAPReferenceDateText(date, civil, lang, mode)
		},
	}
}
