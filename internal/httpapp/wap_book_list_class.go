package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) bindBookListClass(ctx context.Context, s *auth.WAPBookListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookListClassSteps) auth.WAPBookListClassSteps {
	p = f.WAPBLL.BindBookListClass(ctx, p)
	prior := p.Common.IsPending
	p.Common.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPCheckFunctionPending) || errors.Is(err, auth.ErrWAPSmallTypeNamePending) || prior != nil && prior(err)
	}
	if p.ShowTip == nil {
		p.ShowTip = func(message, back legacy.Text) error {
			if base.Body.ShowTip == nil {
				return auth.ErrWAPBookListPending
			}
			return base.Body.ShowTip(message, back)
		}
	}
	if p.Numeric == nil {
		p.Numeric = func(value legacy.Text) (bool, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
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
	if p.SmallTypeName == nil {
		p.SmallTypeName = func(site, id legacy.Text) (legacy.Text, error) { return f.WAPCache.GetSmallTypeName(ctx, site, id) }
	}
	if p.CheckFunction == nil {
		// Original function/trial branches now consume our verified authority.
		p.CheckFunction = func(fun legacy.Text, page int64) error {
			if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
				return legacy.ErrCLRNullString
			}
			link := "<a href=\"" + branding.URL(f.OfficialDomain) + "\">" + branding.Domain(f.OfficialDomain) + "</a>"
			return auth.CheckWAPSelfFunction(s.WAPLoadBodyState, fun, page, auth.WAPCheckFunctionSteps{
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
	if p.OpenCache == nil {
		p.OpenCache = func() (legacy.Text, error) { return f.WAPCache.Text("enabled") }
	}
	if p.TotalCache == nil {
		p.TotalCache = f.WAPCache.BookListTotalCache
	}
	if p.BBSCache == nil {
		p.BBSCache = f.WAPCache.BookListCache
	}
	return p
}
