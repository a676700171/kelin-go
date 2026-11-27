package httpapp

import (
	"context"
	"slices"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) bindBookReplyPage(ctx context.Context, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookReplyPageSteps) auth.WAPBookReplyPageSteps {
	p.Model = base.Body.User
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.ArrayPart == nil {
		p.ArrayPart = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageArrayPart(value, delimiter, index), nil
		}
	}
	if p.IsNumeric == nil {
		p.IsNumeric = func(value legacy.Text) (bool, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		}
	}
	if p.ShowClass == nil {
		steps := f.bindBookReplyShowClass(ctx, h, base, auth.WAPBookReplyShowClassSteps{
			ClassText: p.ClassText, BookNumber: p.BookNumber, RequestValue: p.RequestValue, Observe: p.Observe,
		})
		p.ShowClass = func(s *auth.WAPBookReplyState) error { return auth.LoadWAPBookReplyShowClass(s, steps) }
	}
	return f.WAPBLL.BindBookReplyPage(ctx, p)
}

func (f WAPHomepageRuntime) ServeWAPBookReply(c *gin.Context) error {
	return f.serveWAPBookReplyHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}))
}

func (f WAPHomepageRuntime) serveWAPBookReplyHTTP(h *WAPHomepageHTTP) error {
	if f.ReferencePostTemplate {
		s, err := auth.NewWAPReferenceBookReplyState(f.WAPSettings.GetAppString)
		if err != nil {
			return err
		}
		return f.dispatchReferenceLayoutTransfer(h, f.loadBookReplyHTTPProfile(h, s.Page, s, nil))
	}
	s, err := auth.NewWAPBookReplyState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookReplyHTTP(h, s)
}

func (f LegacyFlow) loadBookReplyHTTP(h *WAPHomepageHTTP, s *auth.WAPBookReplyState) error {
	return f.loadBookReplyHTTPWithHooks(h, s, nil)
}

// Production always runs the original lifecycle; this private boundary lets
// transport tests stop at Page_Load without inventing a reply or database write.
type wapBookReplyHTTPHooks struct {
	Load            func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error
	Render          func(*auth.WAPBookReplyState, render.WAPBookReplyRenderSteps) (bool, error)
	ReferenceRender func(*auth.WAPBookReplyState, render.WAPReferenceBookReplyRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookReplyHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookReplyState, hooks *wapBookReplyHTTPHooks) error {
	return f.loadBookReplyHTTPProfile(h, s, nil, hooks)
}

func (f LegacyFlow) loadBookReplyHTTPProfile(h *WAPHomepageHTTP, s *auth.WAPBookReplyState, reference *auth.WAPReferenceBookReplyState, hooks *wapBookReplyHTTPHooks) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if reference != nil && reference.Page != s {
		return auth.ErrWAPBookReplyPending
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
	page := f.bindBookReplyPage(r.Context(), h, base, auth.WAPBookReplyPageSteps{})
	if bookReplyNormalFlowVerified {
		add := f.bindBookReplyAdd(r.Context(), s, h, base, session, auth.WAPBookReplyAddSteps{})
		page.Add = func(current *auth.WAPBookReplyState) error {
			if f.ReferencePostTemplate && !slices.Equal(current.Ver, legacy.TextFromString("1")) {
				return auth.LoadWAPReferenceBookReplySubmission(current, f.bindReferenceBookReplySubmission(h, session, page.ShowClass, add))
			}
			return auth.LoadWAPBookReplyAdd(current, add)
		}
	}
	load := auth.LoadWAPBookReply
	if reference != nil {
		load = func(current *auth.WAPBookReplyState, base auth.WAPHomepageSteps, old auth.WAPBookReplyPageSteps) error {
			return auth.LoadWAPBookReplySelected(current, base, old, func(selected *auth.WAPBookReplyState) (bool, error) {
				if selected != reference.Page {
					return true, auth.ErrWAPBookReplyPending
				}
				if slices.Equal(selected.Ver, legacy.TextFromString("1")) {
					// Only the retained WML fallback reads these Int32 defaults.
					// Reference rendering always uses its independent Int64 owner.
					selected.K, selected.PageSize, selected.CurrentPage = 1, 10, 1
					return false, nil
				}
				p := f.bindReferenceBookReplyPage(r.Context(), reference, h, session, base, auth.WAPReferenceBookReplyPageSteps{})
				return true, auth.LoadWAPReferenceBookReplyPage(reference, p)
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
		writePage := render.RenderWAPReferenceBookReply
		if hooks != nil && hooks.ReferenceRender != nil {
			writePage = hooks.ReferenceRender
		}
		steps, err := f.bindReferenceBookReplyRender(r.Context(), reference, h, session, base, render.WAPReferenceBookReplyRenderSteps{})
		if err != nil {
			return err
		}
		if _, err := writePage(s, steps); err != nil {
			return bookViewHTTPError(h, err)
		}
	} else {
		writePage := render.RenderWAPBookReply
		if hooks != nil && hooks.Render != nil {
			writePage = hooks.Render
		}
		steps := f.bindBookReplyRender(r.Context(), s, h, base, render.WAPBookReplyRenderSteps{})
		if _, err := writePage(s, steps); err != nil {
			return bookViewHTTPError(h, err)
		}
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}
