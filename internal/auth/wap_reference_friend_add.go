package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPReferenceFriendAddSteps struct {
	WAPReferenceFriendWriteSteps
	NewUser       func(legacy.Text) (any, error)
	GetUser       func(any, legacy.Text, legacy.Text) (any, error)
	UserText      func(any, string) (legacy.Text, error)
	TodayCount    func() (int64, error)
	IsLockUser    func(legacy.Text, legacy.Text, legacy.Text) (int64, error)
	InsertFriend  func(int64, legacy.Text) (bool, error)
	GetLang       func(legacy.Text) (legacy.Text, error)
	Now           func() (legacy.CLRDateTimeValue, error)
	DateTimeText  func(legacy.CLRDateTimeValue) (legacy.Text, error)
	InsertMessage func(int64, legacy.Text, legacy.Text) error
	ActionUserDo  func(int32) error
}

func WAPReferenceFriendAddObject(s *WAPReferenceFriendListState) legacy.Text {
	t := legacy.TextFromString(":")
	return concatWAPGateText(s.ToUserID, t, s.FriendType, t, s.SiteID, t, s.ClassID)
}

// The source only rewrites the configuration text when applying a fallback/cap.
func WAPReferenceFriendAddLimit(s *WAPReferenceFriendListState) int64 {
	n, err := legacy.ParseCLRInt64ZhCN(s.AddFriendCount)
	if err != nil || n <= 0 {
		n = 10
		s.AddFriendCount = legacy.TextFromString("10")
	}
	if n > 100 {
		n = 100
		s.AddFriendCount = legacy.TextFromString("100")
	}
	return n
}

func AddWAPReferenceFriend(s *WAPReferenceFriendListState, p WAPReferenceFriendAddSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	q, t := p.Request, legacy.TextFromString
	show := func() error { return ShowWAPReferenceFriendList(s, q) }
	s.ToUserID = referenceFriendRaw(q, "touserid").Trim()
	target, e := legacy.ParseCLRInt64ZhCN(s.ToUserID.Trim())
	if e != nil || target <= 0 {
		s.INFO = t("NOTUSER")
		return show()
	}
	s.ToUserID = t(strconv.FormatInt(target, 10))
	kind, valid := NormalizeWAPReferenceFriendType(referenceFriendRaw(q, "friendtype"), false)
	if !valid || textEqual(kind, "5") {
		s.INFO = t("INVALID")
		return show()
	}
	s.FriendType = kind
	referenceFriendNeed(p.IsPost != nil, "IsPost")
	if !wapBookActionMust(p.IsPost()) {
		s.INFO = t("CONFIRM")
		return show()
	}
	referenceFriendNeed(p.ValidToken != nil, "add token")
	if !wapBookActionMust(p.ValidToken(t("bbs_friend_add"), WAPReferenceFriendAddObject(s))) {
		s.ERROR = t("Invalid action request.")
		return show()
	}
	referenceFriendNeed(p.NewUser != nil, "new user_BLL")
	owner := wapBookActionMust(p.NewUser(s.InstanceName))
	referenceFriendNeed(!wapNullModelReference(owner) && p.GetUser != nil, "getUserInfo")
	user := wapBookActionMust(p.GetUser(owner, s.ToUserID, s.SiteID))
	referenceFriendNeed(q.NewFriends != nil, "new wap_friends_BLL")
	_ = wapBookActionMust(q.NewFriends(s.InstanceName))
	referenceFriendNeed(p.TodayCount != nil, "GetTodayAddFriendCount")
	count := wapBookActionMust(p.TodayCount())
	limit := WAPReferenceFriendAddLimit(s)
	switch {
	case wapNullModelReference(user):
		s.INFO = t("NOTUSER")
	case count >= limit:
		s.INFO = t("MAX")
	case textEqual(s.UserID, s.ToUserID.String()):
		s.INFO = t("MY")
	default:
		referenceFriendNeed(p.IsLockUser != nil, "isLockuser")
		if wapBookActionMust(p.IsLockUser(s.SiteID, s.UserID, t("0"))) > -1 {
			s.INFO = t("LOCK")
			return show()
		}
		reader := p.UserText
		if reader == nil {
			reader = WAPUserModelAccessors().UserText
		}
		nickname := wapBookActionMust(reader(user, "nickname"))
		referenceFriendNeed(p.InsertFriend != nil, "InsertFriendIfNotExists")
		if !wapBookActionMust(p.InsertFriend(target, nickname)) {
			s.INFO = t("HASEXIST")
			return show()
		}
		// Notification and action reward are later independent commits, not a transaction.
		if !textEqual(s.FriendType, "1") {
			title := t("")
			if textEqual(s.FriendType, "0") {
				title = t("TA???|TA???|his friend")
			} else if textEqual(s.FriendType, "2") {
				title = t("TA???|TA???|his love")
			}
			referenceFriendNeed(p.GetLang != nil, "GetLang")
			messageTitle := concatWAPGateText(s.Nickname, wapBookActionMust(p.GetLang(t("????|????|to"))), wapBookActionMust(p.GetLang(title)))
			messageContent := concatWAPGateText(wapBookActionMust(p.GetLang(t("????|????|Operation Time"))), t(":"))
			referenceFriendNeed(p.Now != nil && p.DateTimeText != nil, "message DateTime.Now")
			messageContent = concatWAPGateText(messageContent, wapBookActionMust(p.DateTimeText(wapBookActionMust(p.Now()))))
			referenceFriendNeed(p.InsertMessage != nil, "InsertFriendMessage")
			if err = p.InsertMessage(target, messageTitle, messageContent); err != nil {
				return err
			}
		}
		s.INFO = t("OK")
		referenceFriendNeed(p.ResetToken != nil, "add token reset")
		if err = p.ResetToken(t("bbs_friend_add"), WAPReferenceFriendAddObject(s)); err != nil {
			return err
		}
		referenceFriendNeed(p.ActionUserDo != nil, "Action_user_doit")
		if err = p.ActionUserDo(6); err != nil {
			return err
		}
	}
	return show()
}
