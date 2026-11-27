package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPReferenceGuestbookAddSteps struct {
	Request       WAPReferenceGuestbookPageSteps
	IsLogin       func(legacy.Text, legacy.Text) error
	URLQuery      func() (legacy.Text, error)
	ValidToken    func(legacy.Text, legacy.Text) (bool, error)
	ResetToken    func(legacy.Text, legacy.Text) error
	NewBLL        func(legacy.Text) (any, error)
	TodayCount    func(any, int64, int64) (int64, error)
	ModelNumber   func(any, string) (int64, error)
	ModelText     func(any, string) (legacy.Text, error)
	SessionGet    func(legacy.Text) (any, error)
	SessionSet    func(legacy.Text, legacy.Text) error
	CheckIPTime   func(int64) (bool, error)
	IsLockUser    func(legacy.Text, legacy.Text, legacy.Text) (int64, error)
	Lower         func(legacy.Text) (legacy.Text, error)
	IndexOf       WAPCultureIndexOf
	IsUserManager func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	Now           func() (legacy.CLRDateTimeValue, error)
	DateText      func(legacy.CLRDateTimeValue) (legacy.Text, error)
	Insert        func(any, *WAPReferenceGuestbookItem) (int32, error)
	InsertMessage func(target int64, title, content legacy.Text) error
	Visit         func(legacy.Text) error
	ActionUserDo  func(int32) error
}

func AddWAPReferenceGuestbook(s *WAPReferenceGuestbookState, p WAPReferenceGuestbookAddSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t, cat, q := legacy.TextFromString, concatWAPGateText, p.Request
	referenceGuestbookNeed(p.IsLogin != nil && p.URLQuery != nil, "initial IsLogin")
	if err = p.IsLogin(s.UserID, wapBookActionMust(p.URLQuery())); err != nil {
		return err
	}
	object := WAPReferenceGuestbookActionObject(s)
	referenceGuestbookNeed(q.IsPost != nil, "add HttpMethod")
	valid := wapBookActionMust(q.IsPost())
	if valid {
		referenceGuestbookNeed(p.ValidToken != nil, "add token")
		valid = wapBookActionMust(p.ValidToken(t("bbs_guestbook_add"), object))
	}
	if !valid {
		s.ERROR = t("Invalid action request.")
		return ShowWAPReferenceGuestbook(s, q)
	}
	referenceGuestbookNeed(q.RequestValue != nil, "add content")
	content := wapBookActionMust(q.RequestValue(t("content")))
	if content == nil {
		content = t("")
	}
	if len(content) > 1000 {
		content = slices.Clone(content[:1000])
	}
	back := cat(t("bbs/userguessbook.aspx?action=class&siteid="), s.SiteID, t("&classid="), s.ClassID, t("&touserid="), s.ToUserID)
	face := WAPReferenceGuestbookFace(wapBookActionMust(q.RequestValue(t("face"))))
	if err = p.IsLogin(s.UserID, back); err != nil {
		return err
	}
	if !wapBookActionMust(legacy.CLRIsNumericZhCN(s.CheckZoneReCount)) {
		s.CheckZoneReCount = t("20")
	}
	referenceGuestbookNeed(p.NewBLL != nil, "new guestbook BLL")
	owner := wapBookActionMust(p.NewBLL(s.InstanceName))
	referenceGuestbookNeed(p.ModelNumber != nil && p.TodayCount != nil && !wapNullModelReference(owner), "today count")
	site := wapBookActionMust(p.ModelNumber(s.Site, "siteid"))
	user := wapBookActionMust(p.ModelNumber(s.User, "userid"))
	count := wapBookActionMust(p.TodayCount(owner, site, user))
	if len(content.Trim()) < 2 {
		s.INFO = t("NULL")
	} else if count > wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.CheckZoneReCount)) {
		s.INFO = t("MAX")
	} else {
		referenceGuestbookNeed(p.SessionGet != nil, "Session content")
		prior := wapBookActionMust(p.SessionGet(t("content")))
		repeat := false
		switch prior := prior.(type) {
		case legacy.Text:
			repeat = prior != nil && slices.Equal(content, prior)
		case string:
			repeat = slices.Equal(content, t(prior))
		}
		if repeat {
			s.INFO = t("REPEAT")
		} else {
			delay := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.CheckIPTime))
			referenceGuestbookNeed(p.CheckIPTime != nil, "isCheckIPTime")
			if wapBookActionMust(p.CheckIPTime(delay)) {
				s.INFO = t("WAITING")
			} else {
				referenceGuestbookNeed(p.IsLockUser != nil, "isLockuser")
				if wapBookActionMust(p.IsLockUser(s.SiteID, s.UserID, s.ClassID)) > -1 {
					s.INFO = t("LOCK")
				} else if err = writeWAPReferenceGuestbook(s, p, owner, content, face); err != nil {
					return err
				}
			}
		}
	}
	// Business rejection and caught write exceptions consume this token too.
	// Earlier login/count/parse exceptions never reach this reset in the source.
	referenceGuestbookNeed(p.ResetToken != nil, "guestbook token reset")
	if err = p.ResetToken(t("bbs_guestbook_add"), object); err != nil {
		return err
	}
	if textEqual(s.INFO, "OK") {
		referenceGuestbookNeed(p.Visit != nil, "VisiteCount")
		if err = p.Visit(cat(t("\u5728<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("\">\u4e2a\u4eba\u7a7a\u95f4</a>\u7559\u8a00\u4e86\u3002"))); err != nil {
			return err
		}
		referenceGuestbookNeed(p.ActionUserDo != nil, "Action_user_doit")
		if err = p.ActionUserDo(5); err != nil {
			return err
		}
	}
	return ShowWAPReferenceGuestbook(s, q)
}

func writeWAPReferenceGuestbook(s *WAPReferenceGuestbookState, p WAPReferenceGuestbookAddSteps, owner any, content, face legacy.Text) (err error) {
	t, cat := legacy.TextFromString, concatWAPGateText
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(wapBookActionFailure)
			if !ok {
				panic(v)
			}
			err = f.err
		}
		if err != nil && !errors.Is(err, ErrWAPReferenceGuestbookPending) && (p.Request.IsPending == nil || !p.Request.IsPending(err)) {
			s.ERROR, err = t("Operation failed."), nil
		}
	}()
	referenceGuestbookNeed(p.SessionSet != nil, "Session content assignment")
	if err = p.SessionSet(t("content"), content); err != nil {
		return err
	}
	referenceGuestbookNeed(p.Lower != nil && p.IndexOf != nil, "content culture helpers")
	lower := wapBookActionMust(p.Lower(content))
	if wapBookActionMust(p.IndexOf(lower, t("[sid]"))) > 0 {
		referenceGuestbookNeed(p.ModelText != nil && p.IsUserManager != nil, "IsUserManager")
		user := s.UserID
		level := wapBookActionMust(p.ModelText(s.User, "managerlvl"))
		if !wapBookActionMust(p.IsUserManager(user, level, t(""))) {
			content = wapBookActionMust(p.Lower(content)).Replace("[sid]", "[sid2]")
			content = wapBookActionMust(p.Lower(content)).Replace("[sid1]", "[sid2]")
		}
	}
	if !textEqual(face.Trim(), "") && !textEqual(face.Trim(), "face") {
		content = cat(t("[img]face/"), face, t(".gif[/img]"), content)
	}
	referenceGuestbookNeed(p.Now != nil && p.DateText != nil, "content DateTime.Now")
	prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.UserID,
		t("\">"), s.Nickname, t("</a> <span class=\"right\">"))
	stamp := wapBookActionMust(p.DateText(wapBookActionMust(p.Now())))
	content = cat(prefix, stamp, t("</span><br/>"), content)
	item := &WAPReferenceGuestbookItem{}
	item.SiteID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	item.UserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToUserID))
	item.FromUserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
	item.FromNickname, item.Content = s.Nickname, content
	item.AddTime = wapBookActionMust(p.Now())
	referenceGuestbookNeed(p.ModelNumber != nil, "site isCheck")
	item.IsCheck = wapBookActionMust(p.ModelNumber(s.Site, "isCheck"))
	referenceGuestbookNeed(p.Insert != nil, "guestbook Add")
	_ = wapBookActionMust(p.Insert(owner, item))
	if !slices.Equal(s.UserID, s.ToUserID) {
		referenceGuestbookNeed(p.InsertMessage != nil, "system message")
		if err = p.InsertMessage(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToUserID)),
			cat(s.Nickname, t("\u5728\u60a8\u7684\u7a7a\u95f4\u7559\u8a00\u4e86")),
			cat(t("[url=/bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.ToUserID, t("]\u5feb\u53bb\u770b\u770b\u5427\uff01[/url]"))); err != nil {
			return err
		}
	}
	s.INFO = t("OK")
	return nil
}
