package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f WAPHomepageRuntime) ServeWAPBookAdmin(c *gin.Context) error {
	s, err := auth.NewWAPBookAdminState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadBookAdminHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s)
}

type wapBookAdminHTTPHooks struct {
	Load   func(*auth.WAPBookAdminState, auth.WAPHomepageSteps, auth.WAPBookAdminPageSteps) error
	Render func(*auth.WAPBookAdminState, render.WAPBookAdminRenderSteps) (bool, error)
}

func (f LegacyFlow) loadBookAdminHTTP(h *WAPHomepageHTTP, s *auth.WAPBookAdminState) error {
	return f.loadBookAdminHTTPWithHooks(h, s, nil)
}

func (f LegacyFlow) loadBookAdminHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPBookAdminState, hooks *wapBookAdminHTTPHooks) error {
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
	page := f.bindBookAdminPage(r.Context(), h, base, auth.WAPBookAdminPageSteps{})
	load := auth.LoadWAPBookAdmin
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, page); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	writePage := render.RenderWAPBookAdmin
	if hooks != nil && hooks.Render != nil {
		writePage = hooks.Render
	}
	steps := f.bindBookAdminRender(r.Context(), s, h, base, render.WAPBookAdminRenderSteps{})
	if _, err := writePage(s, steps); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

// The original menu only reads a post. Its action destinations, not this
// page, own login, manager, password and write checks.
func (f LegacyFlow) bindBookAdminPage(ctx context.Context, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookAdminPageSteps) auth.WAPBookAdminPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("Book_View_admin Request")
			}
			return h.RequestValue(name)
		}
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.NewBLL == nil {
		p.NewBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewBBSListBLL(ctx, instance) }
	}
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPBBSModel, error) {
			bll, ok := owner.(*repository.WAPBBSListBLL)
			if !ok {
				return nil, auth.ErrWAPBookAdminPending
			}
			return bll.GetModel(id)
		}
	}
	if p.ShowImg == nil {
		p.ShowImg = func(title, size, module legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPTitleImage(title, size, module, auth.NewWAPCultureSteps(f.Culture).IndexOf, legacy.CLRLowerZhCN)
		}
	}
	return p
}

func (f LegacyFlow) bindBookAdminRender(ctx context.Context, s *auth.WAPBookAdminState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p render.WAPBookAdminRenderSteps) render.WAPBookAdminRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	if p.Response == nil {
		p.Response = func() (func(legacy.Text) error, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("Book_View_admin Response")
			}
			response, err := h.Response()
			if err != nil {
				return nil, err
			}
			if response == nil {
				return nil, legacy.ErrCLRNullString
			}
			return response.Write, nil
		}
	}
	if p.Write == nil {
		p.Write = h.Write
	}
	if p.Clear == nil {
		p.Clear = h.Clear
	}
	if p.End == nil {
		p.End = h.End
	}
	if p.Top == nil {
		p.Top = base.Page.Top
	}
	if p.Down == nil {
		p.Down = base.Page.Down
	}
	if p.Convert == nil {
		p.Convert = base.Page.Convert
	}
	if p.GetVS == nil {
		p.GetVS = func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		}
	}
	if p.GetLang == nil {
		p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if s == nil || s.SIDReadState == nil {
				return nil, legacy.ErrCLRNullString
			}
			return auth.GetWAPLang(value, s.Lang)
		}
	}
	if p.FormatDate == nil {
		p.FormatDate = legacy.FormatCLRVisitGeneralDateZhCN
	}
	if p.SmallType == nil {
		p.SmallType = func(site, id legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPSmallTypeNamePending
			}
			return f.WAPCache.GetSmallTypeName(ctx, site, id)
		}
	}
	if p.WEB == nil {
		p.WEB = func(column legacy.Text) (legacy.Text, error) {
			if s == nil || s.WAPLoadBodyState == nil || base.Page.WebTemplate == nil {
				return nil, auth.ErrWAPWebTemplatePending
			}
			web := *base.Page.WebTemplate
			if web.Template.IndexOf == nil {
				web.Template.IndexOf = culture.IndexOf
			}
			if web.Template.StartsWith == nil {
				web.Template.StartsWith = culture.StartsWith
			}
			return auth.ShowWAPLiveWEBView(s.WAPLoadBodyState, column, web)
		}
	}
	return p
}
