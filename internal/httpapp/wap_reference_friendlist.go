package httpapp

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapReferenceFriendListHTTPHooks struct {
	Load   func(*auth.WAPReferenceFriendListState, auth.WAPHomepageSteps, auth.WAPReferenceFriendListPageSteps) error
	Render func(*auth.WAPReferenceFriendListState, render.WAPReferenceFriendListRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ReferenceFriendListEnabled() bool { return f.ReferencePostTemplate }

func (f WAPHomepageRuntime) ServeWAPReferenceFriendList(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPReferenceFriendListPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	limit, err := f.WAPSettings.GetAppString(legacy.TextFromString("KL_ADDFriendCount"))
	if err != nil {
		return err
	}
	s := auth.NewWAPReferenceFriendListState(instance, limit)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadReferenceFriendListHTTP(h, s, nil))
}

func (f LegacyFlow) loadReferenceFriendListHTTP(h *WAPHomepageHTTP, s *auth.WAPReferenceFriendListState, hooks *wapReferenceFriendListHTTPHooks) error {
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
		text := v.String()
		cookieValue = &text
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
	p := f.bindReferenceFriendListPage(r.Context(), s, h, base)
	p.Add = func(current *auth.WAPReferenceFriendListState) error {
		return auth.AddWAPReferenceFriend(current, f.bindReferenceFriendAddPage(r.Context(), current, h, base, session, frame, p))
	}
	load := auth.LoadWAPReferenceFriendList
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
	write := render.RenderWAPReferenceFriendList
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindReferenceFriendListRender(r.Context(), s, h, base, session)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindReferenceFriendListPage(ctx context.Context, s *auth.WAPReferenceFriendListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPReferenceFriendListPageSteps {
	collections := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	culture := auth.NewWAPCultureSteps(f.Culture)
	return auth.WAPReferenceFriendListPageSteps{
		RequestValue: h.RequestValue,
		RawRequestValue: func(name legacy.Text) (legacy.Text, error) {
			return auth.WAPReferenceFriendRawValue(name, collections.FormGet, collections.QueryGet)
		},
		ToHtm: f.privateMessageToHtm(h, s.WAPLoadBodyState), URLDecode: legacy.ReferenceURLDecode, URLtoWAP: auth.AdminLayoutURLtoWAP,
		LowerInvariant: legacy.CLRLowerInvariant, StartsWith: culture.StartsWith, IndexOf: culture.IndexOf,
		IsLogin: func(user, back legacy.Text) error {
			return auth.RequireWAPReferenceLogin(s.WAPLoadBodyState, user, back, auth.WAPReferenceRequireLoginSteps{
				WAPRequireLoginSteps: auth.WAPRequireLoginSteps{Response: h.Response, URLEncode: func(v legacy.Text) (legacy.Text, error) { return legacy.TextFromString(legacy.URLEncode(v)), nil }},
				Normalize:            auth.WAPReferenceBackURLSteps{StartsWith: culture.StartsWith}})
		},
		SiteNumber: base.Body.User.UserNumber,
		NewFriends: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewReferenceFriendListBLL(instance) },
		Count: func(owner any, condition legacy.Text, incoming bool) (int64, error) {
			b, ok := owner.(*repository.WAPReferenceFriendListBLL)
			if !ok || b == nil {
				return 0, auth.ErrWAPReferenceFriendListPending
			}
			return b.Count(ctx, condition, incoming)
		},
		List: func(owner any, q auth.WAPReferenceUserInfoListQuery, incoming bool) ([]*auth.WAPReferenceFriendListItem, error) {
			b, ok := owner.(*repository.WAPReferenceFriendListBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferenceFriendListPending
			}
			return b.List(ctx, q, incoming)
		},
		PageLinkTOP: auth.WAPReferenceFriendPageLinkTOP, PageLink: auth.WAPReferenceGetPageLink,
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPReferenceFriendListPending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err)
		},
	}
}

func (f LegacyFlow) bindReferenceFriendListRender(ctx context.Context, s *auth.WAPReferenceFriendListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession) render.WAPReferenceFriendListRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPReferenceFriendListRenderSteps{
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		HTMLText:               f.privateMessageToHtm(h, s.WAPLoadBodyState),
		GetAddFriendActionToken: func() (legacy.Text, error) {
			return auth.GetWAPReferenceActionToken(legacy.TextFromString("bbs_friend_add"), auth.WAPReferenceFriendAddObject(s), wapReferenceActionTokenSteps(session))
		},
		GetNickNameFromID: func(site, user legacy.Text) (legacy.Text, error) {
			numeric, err := auth.IsWAPReferenceMobileID(user)
			if err != nil || !numeric {
				return user, err
			}
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return nil, err
			}
			return c.ReferenceFriendNickname(ctx, site, user)
		},
		DateTimeText: legacy.FormatCLRVisitGeneralDateZhCN,
		URLEncode:    func(v legacy.Text) (legacy.Text, error) { return legacy.TextFromString(legacy.URLEncode(v)), nil },
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
	}
}
