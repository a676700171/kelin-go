package httpapp

import (
	"errors"
	"slices"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f WAPHomepageRuntime) ServeWAPBookView(c *gin.Context) error {
	return f.serveWAPBookViewHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}))
}

func (f WAPHomepageRuntime) serveWAPBookViewHTTP(h *WAPHomepageHTTP) error {
	if f.ReferencePostTemplate {
		preparation, err := auth.NewWAPReferenceBookViewPreparation(f.WAPSettings.GetAppString)
		if err != nil {
			return err
		}
		frame := &wapReferenceBookViewFrame{Preparation: preparation}
		return f.dispatchReferenceLayoutTransfer(h, f.loadBookViewHTTPProfile(h, preparation.Page, frame, nil))
	}
	// Both derived configuration reads precede request/session acquisition.
	s, err := auth.NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		return f.WAPSettings.GetAppString(name)
	})
	if err != nil {
		return err
	}
	return f.loadBookViewHTTP(h, s)
}

// Hooks are private test boundaries; production always runs Page_Load and then
// the ASPX renderer, outside the business continuation and its exception catch.
type wapBookViewHTTPHooks struct {
	Load            func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error
	Render          func(*auth.WAPBookViewState, render.WAPBookViewRenderSteps) (bool, error)
	ReferenceRender func(*auth.WAPBookViewState, render.WAPReferenceBookViewRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookViewHTTP(h *WAPHomepageHTTP, s *auth.WAPBookViewState) error {
	return f.loadBookViewHTTPWithHooks(h, s, nil)
}

func (f LegacyFlow) loadBookViewHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookViewState, hooks *wapBookViewHTTPHooks) error {
	return f.loadBookViewHTTPProfile(h, s, nil, hooks)
}

func (f LegacyFlow) loadBookViewHTTPProfile(h *WAPHomepageHTTP, s *auth.WAPBookViewState, reference *wapReferenceBookViewFrame, hooks *wapBookViewHTTPHooks) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if reference != nil && (reference.Preparation == nil || reference.Preparation.Page != s) {
		return auth.ErrWAPBookViewPending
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
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, reference != nil)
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
		h.context.Writer.Header().Add("Set-Cookie", value)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	var layout *wapReferenceLayoutFrame
	if reference != nil {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	page := f.bindBookViewPage(r.Context(), s, h, base, auth.WAPBookViewPageSteps{})
	load := auth.LoadWAPBookView
	if reference != nil {
		referencePage, err := f.bindReferenceBookViewPage(r.Context(), reference, h, base, auth.WAPBookViewPageSteps{})
		if err != nil {
			return err
		}
		load = func(s *auth.WAPBookViewState, base auth.WAPHomepageSteps, original auth.WAPBookViewPageSteps) error {
			return auth.LoadWAPBookViewSelected(s, base, original, func(s *auth.WAPBookViewState, original auth.WAPBookViewPageSteps) (auth.WAPBookViewPageSteps, error) {
				if slices.Equal(s.Ver, legacy.TextFromString("1")) {
					return original, nil
				}
				return referencePage, nil
			})
		}
	}
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, page); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if reference != nil && !slices.Equal(s.Ver, legacy.TextFromString("1")) {
		base = f.bindReferenceBookChrome(r.Context(), s.WAPLoadBodyState, base, layout)
		writePage := render.RenderWAPReferenceBookView
		if hooks != nil && hooks.ReferenceRender != nil {
			writePage = hooks.ReferenceRender
		}
		steps, err := f.bindReferenceBookViewRender(r.Context(), reference, h, session, base, render.WAPReferenceBookViewRenderSteps{})
		if err != nil {
			return err
		}
		if _, err := writePage(s, steps); err != nil {
			return bookViewHTTPError(h, err)
		}
	} else {
		writePage := render.RenderWAPBookView
		if hooks != nil && hooks.Render != nil {
			writePage = hooks.Render
		}
		steps := f.bindBookViewRender(r.Context(), s, h, base, render.WAPBookViewRenderSteps{})
		if _, err := writePage(s, steps); err != nil {
			return bookViewHTTPError(h, err)
		}
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func bookViewHTTPError(h *WAPHomepageHTTP, err error) error {
	if h != nil && h.ended && errors.Is(err, ErrWAPHomepageResponseEnded) {
		return nil
	}
	return err
}
