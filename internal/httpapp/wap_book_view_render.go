package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Binding is lazy and does not execute Page_Load or register a success route.
// The caller renders only after the original lifecycle/outer catch has returned.
func (f LegacyFlow) bindBookViewRender(ctx context.Context, s *auth.WAPBookViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p render.WAPBookViewRenderSteps) render.WAPBookViewRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	response := func() (func(legacy.Text) error, error) {
		if h == nil {
			return nil, wapHomepageHTTPPending("Book_View render Response")
		}
		r, err := h.Response()
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, legacy.ErrCLRNullString
		}
		return r.Write, nil
	}
	if p.Begin.Response == nil {
		p.Begin.Response = response
	}
	if p.Begin.Top == nil {
		p.Begin.Top = base.Page.Top
	}
	if p.Upper.ShowWEBView == nil {
		p.Upper.ShowWEBView = func(column legacy.Text) (legacy.Text, error) {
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
	if p.Upper.GetLang == nil {
		p.Upper.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
				return nil, legacy.ErrCLRNullString
			}
			return auth.GetWAPLang(value, s.Lang)
		}
	}
	if p.Upper.Query == nil {
		p.Upper.Query = func() (legacy.Text, error) {
			if h == nil || s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
				return nil, wapHomepageHTTPPending("Book_View render GetUrlQueryString")
			}
			return h.PageURL(s.SiteID)
		}
	}
	if p.Upper.Handle == nil {
		p.Upper.Handle = func(level legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
			return auth.GetWAPProfileHandle(level, expr, money, typ)
		}
	}
	if p.Upper.Level == nil {
		p.Upper.Level = func(level legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
			return auth.GetWAPProfileLevel(level, expr, money, typ)
		}
	}
	if p.Upper.Medal == nil {
		p.Upper.Medal = func(name, start legacy.Text) (legacy.Text, error) {
			return auth.GetWAPProfileMedal(name, start, auth.WAPProfileMedalSteps{IndexOf: culture.IndexOf})
		}
	}
	if p.Upper.MyID == nil {
		p.Upper.MyID = func(id, lang legacy.Text) (legacy.Text, error) {
			return auth.GetWAPMyID(id, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf})
		}
	}
	if p.Upper.SmallType == nil {
		p.Upper.SmallType = func(site, id legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPSmallTypeNamePending
			}
			return f.WAPCache.GetSmallTypeName(ctx, site, id)
		}
	}
	if p.Replies.GetLang == nil {
		p.Replies.GetLang = p.Upper.GetLang
	}
	if p.Tail.IndexOf == nil {
		p.Tail.IndexOf = culture.IndexOf
	}
	if p.Tail.Convert == nil {
		p.Tail.Convert = base.Page.Convert
	}
	if p.Tail.Down == nil {
		p.Tail.Down = base.Page.Down
	}
	if p.Tail.GetVS == nil {
		p.Tail.GetVS = func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		}
	}
	if p.Tail.Write == nil {
		p.Tail.Write = func(value legacy.Text) error {
			if h == nil {
				return wapHomepageHTTPPending("Book_View literal output")
			}
			return h.Write(value)
		}
		if p.Tail.Response == nil {
			p.Tail.Response = response
		}
	}
	if p.Tail.Clear == nil {
		p.Tail.Clear = func() error {
			if h == nil {
				return wapHomepageHTTPPending("Book_View render Clear")
			}
			return h.Clear()
		}
	}
	if p.Tail.End == nil {
		p.Tail.End = func() error {
			if h == nil {
				return wapHomepageHTTPPending("Book_View render End")
			}
			return h.End()
		}
	}
	return p
}
