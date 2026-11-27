package httpapp

import (
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapHomepageMessageResponse struct{ page *auth.WAPPageResponse }

func (r wapHomepageMessageResponse) WriteObject(value *auth.WAPTextBuffer) error {
	if value == nil {
		return r.WriteString(nil)
	}
	return r.WriteString(value.Text)
}

func (r wapHomepageMessageResponse) WriteString(value legacy.Text) error {
	if r.page == nil {
		return legacy.ErrCLRNullString
	}
	if r.page.Write == nil {
		return auth.ErrWAPMessagePending
	}
	return r.page.Write(value)
}

func (r wapHomepageMessageResponse) End() error {
	if r.page == nil {
		return legacy.ErrCLRNullString
	}
	if r.page.End == nil {
		return auth.ErrWAPMessagePending
	}
	return r.page.End()
}

func wapHomepageMessagePending(err error) bool {
	for _, pending := range []error{
		auth.ErrWAPMessagePending, ErrWAPHomepageHTTPPending, ErrWAPHomepageResponseEnded,
		auth.ErrWAPBootstrapPending, auth.ErrWAPLoadInputPending, auth.ErrWAPLoadBodyPending,
		auth.ErrWAPChromeDependencies, auth.ErrWAPToWMLPending, auth.ErrWAPStartInterceptPending,
		auth.ErrWAPMidPending, auth.ErrWAPTitlePending, auth.ErrWAPExtendPending,
		auth.ErrWAPUBBPending, auth.ErrWAPNavigationPending, auth.ErrWAPCountPending,
		auth.ErrWAPAllCountPending, auth.ErrWAPOnlineCountPending,
		auth.ErrWAPWebTemplatePending,
		auth.ErrWAPFcountSubMoneyFlagPending,
		auth.ErrWAPReferencePageModePending, auth.ErrWAPReferenceIncludePending,
	} {
		if errors.Is(err, pending) {
			return true
		}
	}
	return false
}

// Use the base ShowWEB_list, not the derived homepage template/charge entry.
// All reads happen at the reached boundary against the same live page frame.
func (f LegacyFlow) homepageMessageSteps(p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPMessageSteps {
	modelText := func(model any, property string) (legacy.Text, error) {
		if p.Body.User.UserText == nil {
			return nil, auth.ErrWAPMessagePending
		}
		return p.Body.User.UserText(model, property)
	}
	return auth.WAPMessageSteps{
		URL: func() (legacy.Text, error) {
			if h == nil || s == nil || s.SIDReadState == nil {
				return nil, auth.ErrWAPMessagePending
			}
			return h.PageURL(s.SiteID)
		},
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			if s == nil || s.SIDReadState == nil {
				return nil, auth.ErrWAPMessagePending
			}
			return auth.GetWAPLang(value, s.Lang)
		},
		Top: func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if p.Page.Top == nil {
				return nil, auth.ErrWAPMessagePending
			}
			value, err := p.Page.Top(title, w)
			return &auth.WAPTextBuffer{Text: value}, err
		},
		Down: func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if p.Page.Down == nil {
				return nil, auth.ErrWAPMessagePending
			}
			value, err := p.Page.Down(w)
			return &auth.WAPTextBuffer{Text: value}, err
		},
		ToWML: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if p.Page.Convert == nil {
				return nil, auth.ErrWAPMessagePending
			}
			return p.Page.Convert(value, w)
		},
		List: func(column legacy.Text) (legacy.Text, error) {
			if s == nil || s.SIDReadState == nil || p.Page.WebTemplate == nil || p.Page.WebTemplate.OpenWeb == nil {
				return nil, auth.ErrWAPMessagePending
			}
			web := p.Page.WebTemplate
			open, err := web.OpenWeb()
			if err != nil {
				return nil, err
			}
			return auth.ShowWAPWEBList(auth.WAPWebTemplateState{
				Open: open, Version: s.Ver, SiteID: s.SiteID, ClassID: column, CSS: s.CS,
			}, web.Template)
		},
		IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
		Response: func() (auth.WAPMessageResponse, error) {
			if h == nil {
				return nil, auth.ErrWAPMessagePending
			}
			page, err := h.Response()
			if err != nil {
				return nil, err
			}
			return wapHomepageMessageResponse{page: page}, nil
		},
		SiteName:     func(model any) (legacy.Text, error) { return modelText(model, "sitename") },
		ManagerLevel: func(model any) (legacy.Text, error) { return modelText(model, "managerlvl") },
		ExceptionText: func(err error) (legacy.Text, error) {
			// A Go/provider error has no verified CLR Exception.ToString/stack.
			return nil, fmt.Errorf("%w: CLR exception serialization: %w", auth.ErrWAPMessagePending, err)
		},
		Diagnose: func(value legacy.Text) (legacy.Text, error) {
			return auth.ErrorToWAPString(value, func(name legacy.Text) (legacy.Text, error) {
				if f.WAPSettings == nil {
					return nil, auth.ErrWAPMessagePending
				}
				return f.WAPSettings.GetAppString(name)
			})
		},
		IsPending: wapHomepageMessagePending,
	}
}

func (f LegacyFlow) bindHomepageMessage(p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPHomepageSteps {
	if p.Body.ShowTip == nil {
		message := f.homepageMessageSteps(p, s, h)
		p.Body.ShowTip = func(value, back legacy.Text) error { return auth.ShowWAPLiveTipInfo(s, value, back, message) }
	}
	return p
}
