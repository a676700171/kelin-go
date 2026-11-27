package httpapp

import (
	"context"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func bindReferenceFriendWriteMethods(h *WAPHomepageHTTP, session *ASPNETSession, request auth.WAPReferenceFriendListPageSteps) auth.WAPReferenceFriendWriteSteps {
	return auth.WAPReferenceFriendWriteSteps{Request: request,
		IsPost: func() (bool, error) {
			r, err := h.incoming()
			if err != nil {
				return false, err
			}
			return strings.EqualFold(r.Method, "POST"), nil
		},
		ValidToken: func(action, object legacy.Text) (bool, error) {
			return auth.IsValidWAPReferenceActionToken(action, object, wapReferenceActionTokenSteps(session), wapReferenceActionTokenRequest(h))
		},
		ResetToken: func(action, object legacy.Text) error {
			return auth.ResetWAPReferenceActionToken(action, object, wapReferenceActionTokenSteps(session))
		},
	}
}

func referenceFriendHTTPIDs(s *auth.WAPLoadBodyState) (int64, int64, error) {
	site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
	if err != nil {
		return 0, 0, err
	}
	user, err := legacy.ParseCLRInt64ZhCN(s.UserID)
	return site, user, err
}

func (f LegacyFlow) bindReferenceFriendAddPage(ctx context.Context, s *auth.WAPReferenceFriendListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, session *ASPNETSession, frame *wapReferenceUserInfoFrame, request auth.WAPReferenceFriendListPageSteps) auth.WAPReferenceFriendAddSteps {
	return auth.WAPReferenceFriendAddSteps{
		WAPReferenceFriendWriteSteps: bindReferenceFriendWriteMethods(h, session, request),
		NewUser:                      func(instance legacy.Text) (any, error) { return f.WAPBLL.NewUserBLL(instance) },
		GetUser: func(owner any, user, site legacy.Text) (any, error) {
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferenceFriendListPending
			}
			return b.GetReferenceUserInfo(ctx, user, site)
		},
		UserText: auth.WAPReferenceUserInfoUserText,
		TodayCount: func() (int64, error) {
			site, user, err := referenceFriendHTTPIDs(s.WAPLoadBodyState)
			if err != nil {
				return 0, err
			}
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return 0, err
			}
			return c.ReferenceFriendTodayCount(ctx, site, user)
		},
		IsLockUser: func(site, user, class legacy.Text) (int64, error) {
			if f.WAPCache == nil {
				return 0, auth.ErrWAPReferenceFriendListPending
			}
			return auth.IsWAPLockUser(site, user, class, f.WAPCache.ReplyGuardSteps(ctx))
		},
		InsertFriend: func(target int64, nickname legacy.Text) (bool, error) {
			site, user, err := referenceFriendHTTPIDs(s.WAPLoadBodyState)
			if err != nil {
				return false, err
			}
			kind, err := legacy.ParseCLRInt64ZhCN(s.FriendType)
			if err != nil {
				return false, err
			}
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return false, err
			}
			return c.InsertReferenceFriend(ctx, site, user, target, nickname, kind)
		},
		GetLang: func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) },
		Now: func() (legacy.CLRDateTimeValue, error) {
			now, err := f.referenceUserInfoNow()
			if err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(now, 2)
		},
		DateTimeText: legacy.FormatCLRVisitGeneralDateZhCN,
		InsertMessage: func(target int64, title, content legacy.Text) error {
			site, user, err := referenceFriendHTTPIDs(s.WAPLoadBodyState)
			if err != nil {
				return err
			}
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return err
			}
			return c.InsertReferenceFriendMessage(ctx, site, user, s.Nickname, title, content, target)
		},
		ActionUserDo: f.bindReferenceUserInfoAction(ctx, frame, base.Body.ShowTip),
	}
}
