package httpapp

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type wapGamesIndexHTTPHooks struct {
	Load   func(*auth.WAPGamesIndexState, auth.WAPHomepageSteps, auth.WAPGamesIndexSteps) error
	Render func(*auth.WAPGamesIndexState, render.WAPGamesIndexRenderSteps) (bool, error)
}

func (f WAPHomepageRuntime) ServeWAPGamesIndex(c *gin.Context) error {
	if !f.ReferencePostTemplate {
		return auth.ErrWAPGamesIndexPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadGamesIndexHTTP(h, auth.NewWAPGamesIndexState(instance), nil))
}

func (f LegacyFlow) loadGamesIndexHTTP(h *WAPHomepageHTTP, s *auth.WAPGamesIndexState, hooks *wapGamesIndexHTTPHooks) error {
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
	p := f.WAPBLL.BindGamesIndex(r.Context(), auth.WAPGamesIndexSteps{})
	load := auth.LoadWAPGamesIndex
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
	rp := render.WAPGamesIndexRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(r.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		ReferenceTemplate:         f.ReferencePostTemplate,
		IsCheckManager: func(allow, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(s.WAPLoadBodyState, auth.WAPInputManagerSteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf}))
		},
	}
	write := render.RenderWAPGamesIndex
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
