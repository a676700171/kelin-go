package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) bindReferenceGuestbookAdd(ctx context.Context, s *auth.WAPReferenceGuestbookState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession, frame *wapReferenceUserInfoFrame, request auth.WAPReferenceGuestbookPageSteps) auth.WAPReferenceGuestbookAddSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return auth.WAPReferenceGuestbookAddSteps{
		Request: request,
		IsLogin: func(user, back legacy.Text) error {
			return auth.RequireWAPReferenceLogin(s.WAPLoadBodyState, user, back, auth.WAPReferenceRequireLoginSteps{
				WAPRequireLoginSteps: auth.WAPRequireLoginSteps{Response: h.Response, URLEncode: func(v legacy.Text) (legacy.Text, error) { return legacy.TextFromString(legacy.URLEncode(v)), nil }},
				Normalize:            auth.WAPReferenceBackURLSteps{StartsWith: culture.StartsWith},
			})
		},
		URLQuery: func() (legacy.Text, error) { return h.PageURL(s.SiteID) },
		ValidToken: func(action, object legacy.Text) (bool, error) {
			return auth.IsValidWAPReferenceActionToken(action, object, wapReferenceActionTokenSteps(session), wapReferenceActionTokenRequest(h))
		},
		ResetToken: func(action, object legacy.Text) error {
			return auth.ResetWAPReferenceActionToken(action, object, wapReferenceActionTokenSteps(session))
		},
		NewBLL: func(instance legacy.Text) (any, error) { return f.WAPBLL.NewReferenceGuestbookBLL(instance) },
		TodayCount: func(owner any, site, user int64) (int64, error) {
			b, ok := owner.(*repository.WAPReferenceGuestbookBLL)
			if !ok || b == nil {
				return 0, auth.ErrWAPReferenceGuestbookPending
			}
			return b.TodayCount(ctx, site, user)
		},
		ModelNumber: base.Body.User.UserNumber,
		ModelText:   base.Body.User.UserText,
		SessionGet: func(key legacy.Text) (any, error) {
			if session == nil || key.String() != "content" {
				return nil, auth.ErrWAPReferenceGuestbookPending
			}
			v, exists := session.GetText("content")
			if !exists {
				return nil, nil
			}
			return v, nil
		},
		SessionSet: func(key, value legacy.Text) error {
			if session == nil || key.String() != "content" || !session.SetText("content", value) {
				return auth.ErrWAPReferenceGuestbookPending
			}
			return nil
		},
		CheckIPTime: func(interval int64) (bool, error) {
			elapsed := f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).Elapsed
			return auth.IsWAPCheckIPTime(interval, auth.WAPCheckIPTimeSteps{
				MainBLL: func() (any, error) { return s.BLL, nil },
				Text: func(name string) (legacy.Text, error) {
					switch name {
					case "siteid":
						return s.SiteID, nil
					case "userid":
						return s.UserID, nil
					case "IP":
						return s.IP, nil
					}
					return nil, auth.ErrWAPReplyGuardPending
				},
				UserActionTime: elapsed,
			})
		},
		IsLockUser: func(site, user, class legacy.Text) (int64, error) {
			if f.WAPCache == nil {
				return 0, auth.ErrWAPReferenceGuestbookPending
			}
			return auth.IsWAPLockUser(site, user, class, f.WAPCache.ReplyGuardSteps(ctx))
		},
		Lower:   legacy.CLRLowerZhCN,
		IndexOf: culture.IndexOf,
		IsUserManager: func(user, level, admin legacy.Text) (bool, error) {
			return auth.IsWAPUserManager(user, level, admin, culture.IndexOf)
		},
		Now: f.referenceGuestbookNow,
		DateText: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			return legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), value)
		},
		Insert: func(owner any, item *auth.WAPReferenceGuestbookItem) (int32, error) {
			b, ok := owner.(*repository.WAPReferenceGuestbookBLL)
			if !ok || b == nil {
				return 0, auth.ErrWAPReferenceGuestbookPending
			}
			return b.Add(ctx, item)
		},
		InsertMessage: func(target int64, title, content legacy.Text) error {
			site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
			if err != nil {
				return err
			}
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return err
			}
			return c.InsertReferenceGuestbookMessage(ctx, site, target, title, content)
		},
		Visit:        base.Page.Visit,
		ActionUserDo: f.bindReferenceUserInfoAction(ctx, frame, base.Body.ShowTip),
	}
}
