package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
)

// Bind original preparation dependencies lazily. Remaining purchase edges
// stay explicitly pending rather than performing a partial purchase.
func (f LegacyFlow) bindBookViewPage(ctx context.Context, s *auth.WAPBookViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookViewPageSteps) auth.WAPBookViewPageSteps {
	p.Model = base.Body.User
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.SiteDefault == nil {
		p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, index), nil
		}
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
	if p.RequestValue == nil {
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("Book_View Request")
			}
			return h.RequestValue(name)
		}
	}
	if p.Query == nil {
		p.Query = func() (legacy.Text, error) {
			if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
				return nil, legacy.ErrCLRNullString
			}
			if h == nil {
				return nil, wapHomepageHTTPPending("Book_View GetUrlQueryString Request")
			}
			return h.PageURL(s.SiteID)
		}
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.CheckViewSubMoney == nil {
		p.CheckViewSubMoney = base.Page.Charge
	}
	if p.CheckFunction == nil {
		p.CheckFunction = func(feature legacy.Text, page int64) error {
			if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
				return legacy.ErrCLRNullString
			}
			link := "<a href=\"" + branding.URL(f.OfficialDomain) + "\">" + branding.Domain(f.OfficialDomain) + "</a>"
			return auth.CheckWAPSelfFunction(s.WAPLoadBodyState, feature, page, auth.WAPCheckFunctionSteps{
				IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
				Registration: func() (legacy.Text, error) {
					return auth.ReadWAPSelfRegistration(s.WAPLoadBodyState)
				},
				GetLang:      func(message legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(message, s.Lang) },
				ShowTip:      p.ShowTip,
				TrialMessage: legacy.TextFromString("\u8bf7\u767b\u5f55\u5b98\u65b9\u7f51\u7ad9\u83b7\u53d6\u6b63\u5f0f\u6388\u6743:" + link + "|" + link + "|" + link),
			})
		}
	}
	if p.Business.RequestValue == nil {
		p.Business.RequestValue = p.RequestValue
	}
	if p.Business.ShowTip == nil {
		p.Business.ShowTip = p.ShowTip
	}
	p.Business = f.bindBookViewBody(ctx, s, h, base, p.Business)
	return p
}

func (f LegacyFlow) bindBookViewBody(ctx context.Context, s *auth.WAPBookViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookViewBodySteps) auth.WAPBookViewBodySteps {
	p = f.WAPBLL.BindBookViewBody(ctx, p)
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) ||
			wapHomepageMessagePending(err) || errors.Is(err, auth.ErrWAPRequestValuePending) ||
			errors.Is(err, auth.ErrWAPBBSAccessPending) ||
			prior != nil && prior(err)
	}
	if p.RequestValue == nil {
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if h == nil {
				return nil, wapHomepageHTTPPending("Book_View business Request")
			}
			return h.RequestValue(name)
		}
	}
	if p.FcountFlag == nil {
		p.FcountFlag = func(site, user, ip legacy.Text) (legacy.Text, error) {
			return f.homepageFcountFlag(ctx, site, user, ip)
		}
	}
	if p.IndexOf == nil {
		p.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.GetShowImg == nil {
		p.GetShowImg = func(title, size, module legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPTitleImage(title, size, module, auth.NewWAPCultureSteps(f.Culture).IndexOf, legacy.CLRLowerZhCN)
		}
	}
	if p.CheckManagerLvl == nil {
		p.CheckManagerLvl = f.bookViewManagerAction(s, h, p.ShowTip, f.bookViewAdminPassword(ctx, s, h, base, p))
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			return auth.ErrorToWAPString(value, func(name legacy.Text) (legacy.Text, error) {
				if f.WAPSettings == nil {
					return nil, auth.ErrWAPBookViewPending
				}
				return f.WAPSettings.GetAppString(name)
			})
		}
	}
	if p.Next == nil {
		title := p.TitleAuthor
		if title.BookText == nil {
			title.BookText = p.BookText
		}
		if title.BookNumber == nil {
			title.BookNumber = p.BookNumber
		}
		if title.Observe == nil {
			title.Observe = p.Observe
		}
		p.Next = func(frame *auth.WAPBookViewState, bbs any) error {
			callTitle := title
			if callTitle.Next == nil {
				content := p.Content
				if content.BookText == nil {
					content.BookText = p.BookText
				}
				if content.IndexOf == nil {
					content.IndexOf = p.IndexOf
				}
				if content.ExceptionString == nil {
					content.ExceptionString = p.ExceptionString
				}
				if content.ErrorToString == nil {
					content.ErrorToString = p.ErrorToString
				}
				if content.Observe == nil {
					content.Observe = p.Observe
				}
				prior := content.IsPending
				content.IsPending = func(err error) bool {
					return p.IsPending != nil && p.IsPending(err) || prior != nil && prior(err)
				}
				if content.Next == nil {
					charge := f.bindBookViewCharge(ctx, frame, bbs, h, base, p, p.Charge)
					content.Next = func(frame *auth.WAPBookViewState, user, ad any) error {
						return auth.LoadWAPBookViewChargeGate(frame, user, ad, charge)
					}
				}
				callTitle.Next = func(frame *auth.WAPBookViewState, user, ad any) error {
					return auth.LoadWAPBookViewContent(frame, user, ad, content)
				}
			}
			return auth.LoadWAPBookViewTitleAuthor(frame, callTitle)
		}
	}
	return p
}

func (f LegacyFlow) bookViewManagerAction(s *auth.WAPBookViewState, h *WAPHomepageHTTP, showTip func(legacy.Text, legacy.Text) error, password func() error) func(legacy.Text, legacy.Text, legacy.Text) error {
	return func(allow, admin, back legacy.Text) error {
		if s == nil {
			return legacy.ErrCLRNullString
		}
		culture := auth.NewWAPCultureSteps(f.Culture)
		action := auth.WAPInputManagerActionFromState(s.WAPLoadBodyState, auth.WAPInputManagerActionSteps{
			WAPInputManagerSteps: auth.WAPInputManagerSteps{
				IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith,
				RequestURL: func() (legacy.Text, error) {
					if h == nil {
						return nil, wapHomepageHTTPPending("Book_View manager Request URL")
					}
					return h.ServerVariable(legacy.TextFromString("URL"))
				},
			},
			IsLogin: func(user, url legacy.Text) error {
				return auth.RequireWAPLogin(s.WAPLoadBodyState, user, url, auth.WAPRequireLoginSteps{
					Response: func() (*auth.WAPPageResponse, error) {
						if h == nil {
							return nil, wapHomepageHTTPPending("Book_View manager Response")
						}
						return h.Response()
					},
					URLEncode: func(value legacy.Text) (legacy.Text, error) {
						return legacy.TextFromString(legacy.URLEncode(value)), nil
					},
				})
			},
			GetLang: func(value legacy.Text) (legacy.Text, error) {
				if s.WAPLoadBodyState == nil || s.SIDReadState == nil {
					return nil, legacy.ErrCLRNullString
				}
				return auth.GetWAPLang(value, s.Lang)
			},
			ShowTip: showTip, NeedPasswordToAdmin: password,
		})
		return auth.CheckWAPInputManagerAction(allow, admin, back, action)
	}
}
