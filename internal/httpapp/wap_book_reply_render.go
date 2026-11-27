package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) bindBookReplyRender(ctx context.Context, s *auth.WAPBookReplyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p render.WAPBookReplyRenderSteps) render.WAPBookReplyRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	if p.Response == nil {
		p.Response = func() (func(legacy.Text) error, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("Book_Re Response")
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
	if p.IndexOf == nil {
		p.IndexOf = culture.IndexOf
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
	if p.GetLang == nil {
		p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if s == nil || s.SIDReadState == nil {
				return nil, legacy.ErrCLRNullString
			}
			return auth.GetWAPLang(value, s.Lang)
		}
	}
	if p.SiteMoneyName == nil {
		p.SiteMoneyName = auth.WAPSiteMoneyName
	}
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
	}
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.ArrayPart == nil {
		p.ArrayPart = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageArrayPart(value, delimiter, index), nil
		}
	}
	if p.FormatDate == nil {
		p.FormatDate = func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), value)
		}
	}
	if p.CheckManager == nil {
		p.CheckManager = func(allow, admin legacy.Text) (bool, error) {
			if s == nil || s.WAPLoadBodyState == nil {
				return false, legacy.ErrCLRNullString
			}
			manager := auth.WAPInputManagerFromState(s.WAPLoadBodyState, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf})
			return auth.IsWAPCheckManagerLevel(allow, admin, manager)
		}
	}
	return p
}
