package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only the new Del00/config pages share this natural Session and base lifecycle.
func (f LegacyFlow) loadLinkAdminPageHTTP(h *WAPHomepageHTTP, state *auth.WAPLoadBodyState, load func(auth.WAPHomepageSteps) error, draw func(auth.WAPHomepageSteps) (bool, error)) error {
	if h == nil || state == nil || load == nil || draw == nil {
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
		v := value.String()
		cookieValue = &v
	}
	session, emit, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	if !h.linkReturnSessionLocked || h.referenceSession != session {
		defer session.LockRequest()()
	}
	// Reject a replay/forged native modify form before lifecycle tail writes.
	if err := nativeWAPLinkModifyPreflight(h, session); err != nil {
		return err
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
	base = f.bindHomepageRequest(base, state, h, session)
	var layout *wapReferenceLayoutFrame
	if f.ReferencePostTemplate {
		base, layout = f.bindReferenceLayout(r.Context(), state, h, base)
	}
	if err := load(base); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		top, down := base.Page.Top, base.Page.Down
		base = f.bindReferencePageChrome(r.Context(), state, base, false, layout)
		base.Page.Top, base.Page.Down = top, down
	}
	ended, err := draw(base)
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}
