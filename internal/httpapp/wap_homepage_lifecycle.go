package httpapp

import (
	"errors"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Compose the full WapIndex endpoint separately from the other, distinct ASPX
// pages. Main must opt into this runtime after the native lifecycle acceptance.
type WAPHomepageRuntime struct{ LegacyFlow }

func (f WAPHomepageRuntime) ServeWAPHomepage(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.dispatchHomepageLinkIndexTransfer(h, f.loadHomepageHTTP(h, auth.NewWAPHomepageState()))
}

// The full request boundary is deliberately separate from the preview route.
// Activation still requires proving the reached native writes and permissions.
func (f LegacyFlow) loadHomepageHTTP(h *WAPHomepageHTTP, s *auth.WAPLoadBodyState) error {
	if s == nil || s.SIDReadState == nil {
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
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, f.ReferencePostTemplate)
	if err != nil {
		return err
	}
	if !h.linkReturnSessionLocked || h.referenceSession != session {
		defer session.LockRequest()()
	}
	if emitCookie {
		value, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		// Session cookies belong to the ASP.NET infrastructure, not the page's
		// Response.Cookies collection (which has different serialization).
		h.context.Writer.Header().Add("Set-Cookie", value)
	}
	p := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	p.Page.Convert = f.wapRendering(r.Context()).ForLayout().Convert
	p = f.bindHomepageRequest(p, s, h, session)
	p = f.bindReferenceHomepage(r.Context(), s, h, p)
	p = f.bindHomepageLinkIndexPath(p, s, h)
	return completeHomepageHTTP(h, s, p.Load(s))
}

func completeHomepageHTTP(h *WAPHomepageHTTP, s *auth.WAPLoadBodyState, loadErr error) error {
	if loadErr != nil {
		if h != nil && h.ended && errors.Is(loadErr, ErrWAPHomepageResponseEnded) {
			return nil
		}
		return loadErr
	}
	if h != nil && h.ended {
		return nil
	}
	if s == nil {
		return legacy.ErrCLRNullString
	}
	// WapIndex.aspx renders strShowHtml only after Page_Load returns normally.
	if err := h.Write(s.Output); err != nil {
		return err
	}
	return h.Complete()
}
