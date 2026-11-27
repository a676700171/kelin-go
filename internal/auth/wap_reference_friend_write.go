package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPReferenceFriendDeleteState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key legacy.Text
	FriendType, ID, BackURL, INFO, Page, StrHTML         legacy.Text
}

type WAPReferenceFriendModifyState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key   legacy.Text
	FriendType, ID, BackURL, INFO, Page, ToUserID, StrHTML legacy.Text
	Book                                                   *WAPReferenceFriendListItem
}

func NewWAPReferenceFriendDeleteState(instance legacy.Text) *WAPReferenceFriendDeleteState {
	t := legacy.TextFromString
	return &WAPReferenceFriendDeleteState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: t(""), LinkURL: t(""), Condition: t(""), ERROR: t(""), Key: t(""),
		FriendType: t(""), ID: t(""), BackURL: t(""), INFO: t(""), Page: t(""), StrHTML: t("")}
}

func NewWAPReferenceFriendModifyState(instance legacy.Text) *WAPReferenceFriendModifyState {
	t := legacy.TextFromString
	return &WAPReferenceFriendModifyState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: t(""), LinkURL: t(""), Condition: t(""), ERROR: t(""), Key: t(""),
		FriendType: t(""), ID: t(""), BackURL: t(""), INFO: t(""), Page: t(""), ToUserID: t(""), StrHTML: t("")}
}

func WAPReferenceFriendDeleteObject(s *WAPReferenceFriendDeleteState, action legacy.Text) legacy.Text {
	t := legacy.TextFromString(":")
	return concatWAPGateText(action, t, s.ID, t, s.FriendType, t, s.SiteID, t, s.ClassID)
}

func WAPReferenceFriendModifyObject(s *WAPReferenceFriendModifyState) legacy.Text {
	t := legacy.TextFromString(":")
	return concatWAPGateText(s.ID, t, s.SiteID, t, s.UserID, t, s.ClassID)
}

type WAPReferenceFriendWriteSteps struct {
	Request    WAPReferenceFriendListPageSteps
	IsPost     func() (bool, error)
	ValidToken func(legacy.Text, legacy.Text) (bool, error)
	ResetToken func(legacy.Text, legacy.Text) error
}

type WAPReferenceFriendDeletePageSteps struct {
	WAPReferenceFriendWriteSteps
	Delete func(int64, int64, int64, bool) error
}

type WAPReferenceFriendModifyPageSteps struct {
	WAPReferenceFriendWriteSteps
	GetModel         func(any, int64) (*WAPReferenceFriendListItem, error)
	GetModelByFriend func(any, int64, int64, int32, int64) (*WAPReferenceFriendListItem, error)
	ModelNumber      func(any, string) (int64, error)
	Left             func(legacy.Text, int) (legacy.Text, error)
	Update           func(any, *WAPReferenceFriendListItem) error
	ShowTip          func(legacy.Text, legacy.Text) error
}

func referenceFriendNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{referenceFriendListNeed(stage)})
	}
}

func referenceFriendPage(raw legacy.Text) legacy.Text {
	n, err := legacy.ParseCLRInt64ZhCN(raw.Trim())
	if err != nil || n <= 0 {
		n = 1
	}
	return legacy.TextFromString(strconv.FormatInt(min(n, 100), 10))
}

func referenceFriendAction(p WAPReferenceFriendListPageSteps) legacy.Text {
	referenceFriendNeed(p.RequestValue != nil, "action request")
	v := wapBookActionMust(p.RequestValue(legacy.TextFromString("action")))
	if v == nil {
		v = legacy.Text{}
	}
	lower := p.LowerInvariant
	if lower == nil {
		lower = legacy.CLRLowerInvariant
	}
	return wapBookActionMust(lower(v.Trim()))
}

func referenceFriendRaw(p WAPReferenceFriendListPageSteps, name string) legacy.Text {
	referenceFriendNeed(p.RawRequestValue != nil, "raw request")
	v := wapBookActionMust(p.RawRequestValue(legacy.TextFromString(name)))
	if v == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return v
}

func LoadWAPReferenceFriendDelete(s *WAPReferenceFriendDeleteState, base WAPHomepageSteps, p WAPReferenceFriendDeletePageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPReferenceFriendDeletePage(s, p)
}

func LoadWAPReferenceFriendDeletePage(s *WAPReferenceFriendDeleteState, p WAPReferenceFriendDeletePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	q := p.Request
	s.Action = referenceFriendAction(q)
	s.BackURL = wapBookActionMust(normalizeReferenceFriendBackURL(&WAPReferenceFriendListState{WAPLoadBodyState: s.WAPLoadBodyState}, q))
	s.ID = referenceFriendRaw(q, "id").Trim()
	s.Page = referenceFriendPage(referenceFriendRaw(q, "page"))
	s.FriendType, _ = NormalizeWAPReferenceFriendType(referenceFriendRaw(q, "friendtype"), false)
	referenceFriendNeed(q.IsLogin != nil, "IsLogin")
	if err = q.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	all := textEqual(s.Action, "godelall")
	if !all && !textEqual(s.Action, "godel") {
		return nil
	}
	t := legacy.TextFromString
	object := WAPReferenceFriendDeleteObject(s, s.Action)
	referenceFriendNeed(p.IsPost != nil, "IsPost")
	valid := wapBookActionMust(p.IsPost())
	if valid {
		referenceFriendNeed(p.ValidToken != nil, "delete token")
		valid = wapBookActionMust(p.ValidToken(t("bbs_friend_delete"), object))
	}
	if !valid {
		s.ERROR = t("Invalid action request.")
		return nil
	}
	var id int64
	if !all {
		id, err = legacy.ParseCLRInt64ZhCN(s.ID.Trim())
		if err != nil || id <= 0 {
			s.INFO = t("Invalid parameter.")
			return nil
		}
	}
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	user := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
	if all {
		id = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.FriendType))
	}
	referenceFriendNeed(p.Delete != nil, "delete command")
	if err = p.Delete(site, user, id, all); err != nil {
		return err
	}
	referenceFriendNeed(p.ResetToken != nil, "delete token reset")
	if err = p.ResetToken(t("bbs_friend_delete"), object); err != nil {
		return err
	}
	s.INFO = t("OK")
	return nil
}

func LoadWAPReferenceFriendModify(s *WAPReferenceFriendModifyState, base WAPHomepageSteps, p WAPReferenceFriendModifyPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPReferenceFriendModifyPage(s, p)
}

func LoadWAPReferenceFriendModifyPage(s *WAPReferenceFriendModifyState, p WAPReferenceFriendModifyPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	q, t := p.Request, legacy.TextFromString
	s.Action = referenceFriendAction(q)
	s.ID = referenceFriendRaw(q, "id").Trim()
	s.ToUserID = referenceFriendRaw(q, "touserid").Trim()
	s.Page = referenceFriendPage(referenceFriendRaw(q, "page"))
	s.FriendType, _ = NormalizeWAPReferenceFriendType(referenceFriendRaw(q, "friendtype"), false)
	s.BackURL = wapBookActionMust(normalizeReferenceFriendBackURL(&WAPReferenceFriendListState{WAPLoadBodyState: s.WAPLoadBodyState}, q))
	referenceFriendNeed(q.IsLogin != nil, "IsLogin")
	if err = q.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	referenceFriendNeed(q.NewFriends != nil, "new wap_friends_BLL")
	owner := wapBookActionMust(q.NewFriends(s.InstanceName))
	tip := func(message string) error {
		referenceFriendNeed(p.ShowTip != nil, "modify ShowTipInfo")
		return p.ShowTip(t(message), s.BackURL)
	}
	id, parseErr := legacy.ParseCLRInt64ZhCN(s.ID.Trim())
	if parseErr == nil && id > 0 {
		referenceFriendNeed(!wapNullModelReference(owner) && p.GetModel != nil, "friends GetModel")
		s.Book = wapBookActionMust(p.GetModel(owner, id))
		s.ID = t(strconv.FormatInt(id, 10))
	} else if target, e := legacy.ParseCLRInt64ZhCN(s.ToUserID.Trim()); e == nil && target > 0 {
		site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
		user := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
		referenceFriendNeed(!wapNullModelReference(owner) && p.GetModelByFriend != nil, "friends GetModelBySiteUserFriend")
		s.Book = wapBookActionMust(p.GetModelByFriend(owner, site, user, 0, target))
		if s.Book != nil {
			s.ID = t(strconv.FormatInt(s.Book.ID, 10))
		}
	} else {
		return tip("Invalid parameter.")
	}
	const notFriend = "Ta\u8fd8\u4e0d\u662f\u6211\u7684\u597d\u53cb\uff0c\u8bf7\u5148\u6dfb\u52a0\u4e3a\u597d\u53cb\u3002"
	if s.Book == nil {
		return tip(notFriend)
	}
	number := p.ModelNumber
	if number == nil {
		number = WAPUserModelAccessors().UserNumber
	}
	if s.Book.SiteID != wapBookActionMust(number(s.Site, "siteid")) {
		return tip("\u975e\u672c\u7ad9\u8bb0\u5f55")
	}
	if s.Book.UserID != wapBookActionMust(number(s.User, "userid")) {
		return tip(notFriend)
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	referenceFriendNeed(p.IsPost != nil, "IsPost")
	valid := wapBookActionMust(p.IsPost())
	if valid {
		referenceFriendNeed(p.ValidToken != nil, "modify token")
		valid = wapBookActionMust(p.ValidToken(t("bbs_friend_modify"), WAPReferenceFriendModifyObject(s)))
	}
	if !valid {
		s.ERROR = t("Invalid action request.")
		return nil
	}
	referenceFriendNeed(p.Left != nil, "WapTool.left")
	s.Book.FriendUsername = wapBookActionMust(p.Left(wapBookActionMust(q.RequestValue(t("remark"))), 30))
	referenceFriendNeed(p.Update != nil, "friends Update")
	if err = p.Update(owner, s.Book); err != nil {
		return err
	}
	referenceFriendNeed(p.ResetToken != nil, "modify token reset")
	if err = p.ResetToken(t("bbs_friend_modify"), WAPReferenceFriendModifyObject(s)); err != nil {
		return err
	}
	s.INFO = t("OK")
	return nil
}
