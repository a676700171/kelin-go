package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) bindLoginRender(_ context.Context, s *auth.WAPLoginState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPLoginRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPLoginRenderSteps{
		Touch: false,
		Response: func() (func(legacy.Text) error, error) {
			response, err := h.Response()
			if err != nil {
				return nil, err
			}
			if response == nil {
				return nil, legacy.ErrCLRNullString
			}
			return response.Write, nil
		},
		Write: h.Write, Clear: h.Clear, End: h.End,
		Top: base.Page.Top, Down: base.Page.Down, Convert: base.Page.Convert,
		GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) },
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
		WEB: func(column legacy.Text) (legacy.Text, error) {
			if base.Page.WebTemplate == nil {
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
		},
	}
}
