package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Reuse the complete base-page dependencies without running its derived index,
// copying the page frame, replacing the WML owner, or registering a route.
func (f LegacyFlow) bindBookListRender(ctx context.Context, s *auth.WAPBookListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookListRenderSteps) auth.WAPBookListRenderSteps {
	if p.WebList == nil {
		p.WebList = func(column legacy.Text) (legacy.Text, error) {
			if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
				return nil, legacy.ErrCLRNullString
			}
			if base.Page.WebTemplate == nil {
				return nil, auth.ErrWAPWebTemplatePending
			}
			return auth.ShowWAPLiveWEBList(s.WAPLoadBodyState, column, *base.Page.WebTemplate)
		}
	}
	if p.Top == nil {
		p.Top = func(title legacy.Text, w *auth.WAPWMLContext) (*legacy.Text, error) {
			if base.Page.Top == nil {
				return nil, auth.ErrWAPChromeDependencies
			}
			value, err := base.Page.Top(title, w)
			if err != nil {
				return nil, err
			}
			if value == nil {
				value = legacy.Text{}
			}
			return &value, nil
		}
	}
	if p.Down == nil {
		p.Down = func(w *auth.WAPWMLContext) (*legacy.Text, error) {
			if base.Page.Down == nil {
				return nil, auth.ErrWAPChromeDependencies
			}
			value, err := base.Page.Down(w)
			if err != nil {
				return nil, err
			}
			if value == nil {
				value = legacy.Text{}
			}
			return &value, nil
		}
	}
	if p.Convert == nil {
		p.Convert = func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if base.Page.Convert == nil {
				return nil, auth.ErrWAPChromeDependencies
			}
			return base.Page.Convert(value, w)
		}
	}
	if p.Model.LookupUser == nil {
		p.Model.LookupUser = base.Body.User.LookupUser
	}
	if p.Model.UserText == nil {
		p.Model.UserText = base.Body.User.UserText
	}
	if p.Model.UserNumber == nil {
		p.Model.UserNumber = base.Body.User.UserNumber
	}
	if p.Model.SetText == nil {
		p.Model.SetText = base.Body.User.SetText
	}
	if p.Model.SetNumber == nil {
		p.Model.SetNumber = base.Body.User.SetNumber
	}
	if p.Model.GetLang == nil {
		p.Model.GetLang = base.Body.User.GetLang
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	if p.VS == nil {
		p.VS = func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		}
	}
	if p.WMLManager == nil {
		var frame *auth.WAPLoadBodyState
		if s != nil {
			frame = s.WAPLoadBodyState
		}
		manager := auth.WAPInputManagerFromState(frame, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, Lower: legacy.CLRLowerZhCN})
		if p.Model.UserText != nil {
			manager.ManagerLevel = func(v any) (legacy.Text, error) { return p.Model.UserText(v, "managerlvl") }
		}
		manager.RequestURL = func() (legacy.Text, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("forum manager Request.ServerVariables[URL]")
			}
			return h.ServerVariable(legacy.TextFromString("URL"))
		}
		p.WMLManager = func(allow, admin legacy.Text) (bool, error) { return auth.CheckWAPInputManager(allow, admin, manager) }
	}
	if p.HTMLManager == nil {
		p.HTMLManager = func(userID, level, admin legacy.Text) (bool, error) {
			return auth.IsWAPUserManager(userID, level, admin, culture.IndexOf)
		}
	}
	if p.Response == nil {
		var response *auth.WAPBookListResponse
		if h != nil {
			response = &auth.WAPBookListResponse{Write: h.Write, Clear: h.Clear, End: h.End,
				WriteBuilder: func(value *legacy.Text) error {
					if value == nil {
						return h.Write(nil)
					}
					return h.Write(*value)
				},
			}
		}
		p.Response = func() (*auth.WAPBookListResponse, error) {
			if response == nil {
				return nil, wapHomepageHTTPPending("forum Response")
			}
			return response, nil
		}
	}
	if p.LiteralWrite == nil {
		p.LiteralWrite = func(value legacy.Text) error {
			if h == nil {
				return wapHomepageHTTPPending("forum ASPX literal tail")
			}
			return h.Write(value)
		}
	}
	return p
}
