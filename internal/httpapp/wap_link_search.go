package httpapp

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPLinkSearch(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkSearchState()
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkSearchHTTP(h, s))
}

func (f LegacyFlow) loadLinkSearchHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkSearchState) error {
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
	if err := auth.LoadWAPLinkSearch(s, base); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	base = f.bindNativeWAPLinkChrome(base)
	p := render.WAPLinkSearchRenderSteps{
		WAPMobileAdminRenderSteps: f.bindMobileAdminRender(r.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
		Latest:                    f.LatestLayoutOnly && f.WAPLinkPaths.Search == NativeWAPLinkSearchPath,
	}
	ended, err := render.RenderWAPLinkSearch(s, p)
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}
