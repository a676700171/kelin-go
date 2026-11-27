package auth

import (
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

// The later public page reads fields absent from the first-package model.
// Keep those fields and its different nickname getter in this explicit profile.
type WAPReferenceUserInfoUser struct {
	*WAPUserModel
	BBSCount, BBSReplyCount, TJCount int64
	ActionTime                       time.Time
	ActionState                      legacy.Text
}

func NewWAPReferenceUserInfoUser() *WAPReferenceUserInfoUser {
	return &WAPReferenceUserInfoUser{WAPUserModel: NewWAPUserModel(), ActionTime: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
}

func ReadWAPReferenceUserInfoNickname(value *legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	if *value != nil {
		*value = value.Replace("&", "\uff06").Replace("/", "\uff5c").Replace("[", "\uff3b").Replace("]", "\uff3d").Replace("\u3000", "\u7a7a\u683c")
	}
	return *value, nil
}

func WAPReferenceUserInfoUserText(model any, property string) (legacy.Text, error) {
	if user, ok := model.(*WAPReferenceUserInfoUser); ok {
		if user == nil || user.WAPUserModel == nil {
			return nil, legacy.ErrCLRNullString
		}
		switch property {
		case "nickname":
			return ReadWAPReferenceUserInfoNickname(&user.Nickname)
		case "actionState":
			return user.ActionState, nil
		}
		model = user.WAPUserModel
	}
	return WAPUserModelAccessors().UserText(model, property)
}

func WAPReferenceUserInfoUserNumber(model any, property string) (int64, error) {
	if user, ok := model.(*WAPReferenceUserInfoUser); ok {
		if user == nil || user.WAPUserModel == nil {
			return 0, legacy.ErrCLRNullString
		}
		switch property {
		case "bbsCount":
			return user.BBSCount, nil
		case "bbsReCount":
			return user.BBSReplyCount, nil
		case "TJCount":
			return user.TJCount, nil
		}
		model = user.WAPUserModel
	}
	return WAPUserModelAccessors().UserNumber(model, property)
}

func WAPReferenceUserInfoMoneyActions(s *WAPReferenceUserInfoState) (legacy.Text, error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	t, cat := legacy.TextFromString, concatWAPGateText
	out := legacy.Text{}
	// The link condition is literal equality, unlike sensitive-field visibility.
	if (s.UserID == nil) == (s.ToUserID == nil) && slices.Equal(s.UserID, s.ToUserID) {
		back := t(legacy.URLEncode(cat(t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.ToUserID)))
		out = cat(t(" <a href=\""), s.HTTPStart, t("bbs/tomoney.aspx?siteid="), s.SiteID, t("&amp;backurl="), back, t("\">\u8f6c</a>/<a href=\""), s.HTTPStart, t("bbs/tomybankmoney.aspx?siteid="), s.SiteID, t("&amp;backurl="), back, t("\">\u5b58</a>"))
	}
	if s.IsAdmin {
		if len(out) > 0 {
			out = cat(out, t("/"))
		}
		out = cat(out, t("<a href=\""), s.HTTPStart, t("bbs/banklist.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;key="), s.ToUserID, t("\">\u660e\u7ec6</a>/<a href=\""), s.HTTPStart, t("chinabank_wap/banklist.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">RMB</a>"))
	}
	return out, nil
}
