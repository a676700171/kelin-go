package httpapp

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPBookAdd(c *gin.Context) error {
	s, err := auth.NewWAPBookAddState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookAddHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s)
}

type wapBookAddHTTPHooks struct {
	Load   func(*auth.WAPBookAddState, auth.WAPHomepageSteps, auth.WAPBookAddPageSteps) error
	Render func(*auth.WAPBookAddState, render.WAPBookAddRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookAddHTTP(h *WAPHomepageHTTP, s *auth.WAPBookAddState) error {
	return f.loadBookAddHTTPWithHooks(h, s, nil)
}

func (f LegacyFlow) loadBookAddHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookAddState, hooks *wapBookAddHTTPHooks) error {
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
	session, emitCookie, err := f.Sessions.Open(cookieValue)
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
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	page := f.bindBookAddPage(r.Context(), s, h, base, auth.WAPBookAddPageSteps{})
	page.Submit = func(current *auth.WAPBookAddState) error {
		steps := f.bindBookAddSubmit(r.Context(), current, h, base, session, auth.WAPBookAddSubmitSteps{})
		return auth.LoadWAPBookAddSubmit(current, steps)
	}
	load := auth.LoadWAPBookAdd
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, page); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	writePage := render.RenderWAPBookAdd
	if hooks != nil && hooks.Render != nil {
		writePage = hooks.Render
	}
	steps := f.bindBookAddRender(r.Context(), s, h, base, render.WAPBookAddRenderSteps{})
	if _, err := writePage(s, steps); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}
