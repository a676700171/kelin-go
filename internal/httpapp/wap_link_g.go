package httpapp

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPLinkG(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkGHTTP(h, auth.NewWAPLinkGoState()))
}

func (f LegacyFlow) loadLinkGHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkGoState) error {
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
	page := auth.WAPLinkGoSteps{
		QueryString: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("QUERY_STRING")) },
		IndexOf:     auth.NewWAPCultureSteps(f.Culture).IndexOf,
		Trim:        auth.TrimWAPLinkListText,
		URLtoWAP:    auth.AdminLayoutURLtoWAP,
	}
	if err := auth.LoadWAPLinkGo(s, base, page); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		// Keep g's F chrome: only case-sensitive http:// suppresses the SID tail.
		top, down := base.Page.Top, base.Page.Down
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
		base.Page.Top, base.Page.Down = top, down
	}
	base = f.bindNativeWAPLinkChrome(base)
	message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
	p := render.WAPLinkGRenderSteps{
		Top: message.Top, Down: message.Down, Response: message.Response,
	}
	ended, err := render.RenderWAPLinkG(s, p)
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}
