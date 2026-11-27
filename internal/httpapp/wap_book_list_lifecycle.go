package httpapp

import (
	"errors"
	"slices"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f WAPHomepageRuntime) ServeWAPBookList(c *gin.Context) error {
	// Original derived configuration/fields precede PageWap construction and
	// ASP.NET's request-session acquisition.
	s, err := auth.NewWAPBookListState(func() (legacy.Text, error) {
		return f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	})
	if err != nil {
		return err
	}
	if f.ReferencePostTemplate {
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		return f.dispatchReferenceLayoutTransfer(h, f.loadBookListHTTPProfile(h, s, auth.NewWAPReferenceBookListPresentation(s), nil))
	}
	return f.loadBookListHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s)
}

// Private execution hooks observe the request/session and derived-page
// boundaries in tests. Production always uses the real Load and ASPX render.
type wapBookListHTTPHooks struct {
	Load              func(*auth.WAPBookListState, auth.WAPHomepageSteps, auth.WAPBookListPageSteps) error
	Render            func(*auth.WAPBookListState, auth.WAPBookListRenderSteps) error
	ReferenceRender   func(*auth.WAPBookListState, auth.WAPReferenceBookListRenderSteps) error
	ReferenceReRender func(*auth.WAPBookListReState, auth.WAPBookListReRenderSteps) error
}

func (f LegacyFlow) loadBookListHTTP(h *WAPHomepageHTTP, s *auth.WAPBookListState) error {
	return f.loadBookListHTTPWithHooks(h, s, nil)
}

func (f LegacyFlow) loadBookListHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookListState, hooks *wapBookListHTTPHooks) error {
	return f.loadBookListHTTPProfile(h, s, nil, hooks)
}

func (f LegacyFlow) loadBookListHTTPProfile(h *WAPHomepageHTTP, s *auth.WAPBookListState, reference *auth.WAPReferenceBookListPresentation, hooks *wapBookListHTTPHooks) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if reference != nil && reference.Page != s {
		return auth.ErrWAPBookListPending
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
	var layout *wapReferenceLayoutFrame
	if reference != nil {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	page := f.bindBookListPage(r.Context(), s, h, base, auth.WAPBookListPageSteps{})
	load := auth.LoadWAPBookList
	if reference != nil {
		load = func(current *auth.WAPBookListState, base auth.WAPHomepageSteps, original auth.WAPBookListPageSteps) error {
			return auth.LoadWAPBookListSelected(current, base, original, func(current *auth.WAPBookListState, old auth.WAPBookListPageSteps) (auth.WAPBookListPageSteps, error) {
				if slices.Equal(current.Ver, legacy.TextFromString("1")) {
					return old, nil
				}
				return f.bindReferenceBookListPage(r.Context(), current, reference, base, old)
			})
		}
	}
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, page); err != nil {
		return bookListHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if reference != nil && !slices.Equal(s.Ver, legacy.TextFromString("1")) {
		base = f.bindReferenceBookChrome(r.Context(), s.WAPLoadBodyState, base, layout)
		render := auth.RenderWAPReferenceBookList
		if hooks != nil && hooks.ReferenceRender != nil {
			render = hooks.ReferenceRender
		}
		steps, err := f.bindReferenceBookListRender(r.Context(), s, reference, h, base)
		if err != nil {
			return err
		}
		var renderErr error
		if reference.ReplyRanking != nil {
			if reference.ReplyRanking.WAPBookListState != s {
				return auth.ErrWAPBookListPending
			}
			reRender := auth.RenderWAPBookListRe
			if hooks != nil && hooks.ReferenceReRender != nil {
				reRender = hooks.ReferenceReRender
			}
			renderErr = reRender(reference.ReplyRanking, auth.WAPBookListReRenderSteps{
				Common: steps.Common, Hots: steps.Hots, Rewrite: steps.Rewrite,
				Title: steps.Title, ShowTime: steps.ShowTime, Nickname: steps.Nickname,
			})
		} else {
			renderErr = render(s, steps)
		}
		if renderErr != nil {
			return bookListHTTPError(h, renderErr)
		}
	} else {
		render := auth.RenderWAPBookList
		if hooks != nil && hooks.Render != nil {
			render = hooks.Render
		}
		steps := f.bindBookListRender(r.Context(), s, h, base, auth.WAPBookListRenderSteps{})
		if err := render(s, steps); err != nil {
			return bookListHTTPError(h, err)
		}
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func bookListHTTPError(h *WAPHomepageHTTP, err error) error {
	if h != nil && h.ended && errors.Is(err, ErrWAPHomepageResponseEnded) {
		return nil
	}
	return err
}
