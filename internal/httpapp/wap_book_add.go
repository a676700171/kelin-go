package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) bindBookAddPage(ctx context.Context, s *auth.WAPBookAddState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPBookAddPageSteps) auth.WAPBookAddPageSteps {
	p.User = base.Body.User
	culture := auth.NewWAPCultureSteps(f.Culture)
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.ShowTip == nil {
		p.ShowTip = base.Body.ShowTip
	}
	if p.Visit == nil {
		p.Visit = base.Page.Visit
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.IndexOf == nil {
		p.IndexOf = culture.IndexOf
	}
	if p.ArrayPart == nil {
		p.ArrayPart = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageArrayPart(value, delimiter, index), nil
		}
	}
	if p.SiteDefault == nil {
		p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, index), nil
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
	manager := func() auth.WAPInputManagerSteps {
		var state *auth.WAPLoadBodyState
		if s != nil {
			state = s.WAPLoadBodyState
		}
		return auth.WAPInputManagerFromState(state, auth.WAPInputManagerSteps{
			IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith,
			RequestURL: func() (legacy.Text, error) {
				if h == nil {
					return nil, wapHomepageHTTPPending("Book_View_add manager URL")
				}
				return h.ServerVariable(legacy.TextFromString("URL"))
			},
		})
	}
	if p.CheckManager == nil {
		p.CheckManager = func(allow, admin legacy.Text) (bool, error) {
			return auth.CheckWAPInputManager(allow, admin, manager())
		}
	}
	if p.IsCheckManager == nil {
		p.IsCheckManager = func(allow, admin legacy.Text) (bool, error) {
			return auth.IsWAPCheckManagerLevel(allow, admin, manager())
		}
	}
	if p.IsUserManager == nil {
		p.IsUserManager = func(user, level, admin legacy.Text) (bool, error) {
			return auth.IsWAPUserManager(user, level, admin, culture.IndexOf)
		}
	}
	if p.IsLogin == nil {
		p.IsLogin = func(user, back legacy.Text) error {
			if s == nil {
				return legacy.ErrCLRNullString
			}
			return auth.RequireWAPLogin(s.WAPLoadBodyState, user, back, auth.WAPRequireLoginSteps{
				Response: h.Response,
				URLEncode: func(value legacy.Text) (legacy.Text, error) {
					return legacy.TextFromString(legacy.URLEncode(value)), nil
				},
			})
		}
	}
	if p.MyID == nil {
		p.MyID = func(id, lang legacy.Text) (legacy.Text, error) {
			return auth.GetWAPMyID(id, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf})
		}
	}
	if p.CardIDNames == nil {
		p.CardIDNames = func(site, ids, lang legacy.Text) (legacy.Text, error) {
			return f.WAPCache.GetCardIDNames(ctx, site, ids, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf})
		}
	}
	if p.RegistrationMinutes == nil {
		p.RegistrationMinutes = func(current *auth.WAPBookAddState) (int64, error) {
			if base.Body.Clock == nil {
				return 0, auth.ErrWAPBookAddPending
			}
			now, err := base.Body.Clock()
			if err != nil {
				return 0, err
			}
			if current == nil || current.WAPLoadBodyState == nil {
				return 0, legacy.ErrCLRNullString
			}
			user, ok := current.User.(*auth.WAPUserModel)
			if !ok || user == nil {
				return 0, legacy.ErrCLRNullString
			}
			end, err := legacy.CLRBusinessDateTime(now, 0)
			if err != nil {
				return 0, err
			}
			start, err := legacy.CLRBusinessDateTime(user.RegTime, 0)
			if err != nil {
				return 0, err
			}
			return legacy.WAPDateDiff(end, start, legacy.TextFromString("MM"))
		}
	}
	if p.Friends == nil {
		p.Friends = func(current *auth.WAPBookAddState, userID, siteID int64) (legacy.Text, error) {
			return auth.GetWAPBookAddFriends(current, userID, siteID, auth.WAPBookAddFriendsSteps{
				NewBLL: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewUserInfoBLL(ctx, instance) },
				GetModel: func(owner any, user, site int64) (*auth.WAPUserInfoModel, error) {
					bll, ok := owner.(*repository.WAPUserInfoBLL)
					if !ok {
						return nil, auth.ErrWAPUserInfoPending
					}
					return bll.GetModel(user, site)
				},
				UserNumber: base.Body.User.UserNumber, UserText: base.Body.User.UserText, IndexOf: culture.IndexOf,
			})
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || prior != nil && prior(err)
	}
	return p
}
