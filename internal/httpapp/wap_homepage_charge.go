package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Page and WEB template call the same original method independently. Binding
// does not read a model, redirect a guest, or execute any payment statements.
func (f LegacyFlow) bindHomepageCharge(ctx context.Context, p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPHomepageSteps {
	if p.Page.Charge == nil {
		charge := f.homepageChargeSteps(ctx, p, s, h)
		p.Page.Charge = func(key, back, preURL legacy.Text) error {
			return auth.CheckWAPUserViewSubMoney(s, key, back, preURL, charge)
		}
	}
	if p.Page.WebTemplate != nil && p.Page.WebTemplate.Charge == nil {
		web := *p.Page.WebTemplate
		web.Charge = p.Page.Charge
		p.Page.WebTemplate = &web
	}
	return p
}

func (f LegacyFlow) homepageChargeSteps(ctx context.Context, p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPCheckUserViewSubMoneySteps {
	login := auth.WAPRequireLoginSteps{
		Response: h.Response,
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString(legacy.URLEncode(value)), nil
		},
	}
	return auth.WAPCheckUserViewSubMoneySteps{
		ClassText: func(model *auth.WAPClassModel, property string) (legacy.Text, error) {
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			if property != "subMoney" {
				return nil, auth.ErrWAPCheckUserViewSubMoneyPending
			}
			return model.SubMoney, nil
		},
		UserNumber:  p.Body.User.UserNumber,
		Numeric:     legacy.CLRIsNumericZhCN,
		Parse:       legacy.ParseCLRInt64ZhCN,
		BoxedConcat: legacy.ConcatCLRVisitBoxesZhCN,
		IsLogin: func(user, back legacy.Text) error {
			return auth.RequireWAPLogin(s, user, back, login)
		},
		Flag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			return f.homepageFcountFlag(ctx, site, user, ip)
		},
		IndexOf:   auth.NewWAPCultureSteps(f.Culture).IndexOf,
		UpdateSQL: f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).UpdateSQL,
		ShowTip:   p.Body.ShowTip,
	}
}
