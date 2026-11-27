package httpapp

import (
	"errors"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type wapBookListRankHTTPHooks struct {
	Load   func(*auth.WAPBookListRankState, auth.WAPHomepageSteps, auth.WAPBookListRankSteps) error
	Render func(*auth.WAPBookListRankState, render.WAPBookListRankRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ServeWAPBookListRank(c *gin.Context) error {
	if !f.ReferencePostTemplate {
		return auth.ErrWAPBookListRankPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadBookListRankHTTP(h, auth.NewWAPBookListRankState(instance), nil))
}

func (f LegacyFlow) loadBookListRankHTTP(h *WAPHomepageHTTP, s *auth.WAPBookListRankState, hooks *wapBookListRankHTTPHooks) error {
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
	if f.ReferencePostTemplate {
		base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	}
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	var layout *wapReferenceLayoutFrame
	if f.ReferencePostTemplate {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	p := f.WAPBLL.BindBookListRank(r.Context(), auth.WAPBookListRankSteps{
		RequestValue: h.RequestValue, IsNumeric: legacy.CLRIsNumericZhCN, CheckCurrentPage: auth.WAPCheckCurrentPage,
		LinkTOP: auth.WAPGetPageLinkShowTOP, Link: auth.WAPGetPageLink,
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPBootstrapPending) || errors.Is(err, auth.ErrWAPCounterMapperPending) || errors.Is(err, auth.ErrWAPLayoutUserPending)
		},
	})
	load := auth.LoadWAPBookListRank
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, p); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	presentation := f.bindReferenceBookProfile(&auth.WAPBookViewState{WAPLoadBodyState: s.WAPLoadBodyState}, nil, render.WAPReferenceBookViewRenderSteps{})
	rp := render.WAPBookListRankRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(r.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		ReferenceTemplate:         f.ReferencePostTemplate, Query: func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
		URLEncode: favoritesURLEncode, ColorNickname: presentation.Author.ColorNickname,
	}
	// S PageWap.ShowWEB_list is the original empty method. Do not substitute
	// F's database-backed WEB view here or acquire a new template dependency.
	rp.WEB = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil }
	write := render.RenderWAPBookListRank
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, rp); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}
