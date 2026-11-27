package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceUserInfoPending = errors.New("reference UserInfo dependency is pending")

func referenceUserInfoPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPReferenceUserInfoPending, name)
}

// This is the public member-space page, not MyFile or ModifyUserInfo. Its
// reference profile must not change the retained first-package account pages.
type WAPReferenceUserInfoState struct {
	*WAPLoadBodyState
	InstanceName, ToUserID, INFO, ERROR, BackURL legacy.Text
	IDType, MyMobile, AdminClass, Type           legacy.Text
	StrHTML, ToUserIDRemark                      legacy.Text
	Target, Remark                               any
	IsAdmin, CanViewSensitiveInfo                bool
	TodayZoneCount                               int64
	Summary                                      *WAPReferenceUserInfoSummary
}

func NewWAPReferenceUserInfoState(config func(legacy.Text) (legacy.Text, error)) (*WAPReferenceUserInfoState, error) {
	s := &WAPReferenceUserInfoState{}
	if config == nil {
		return s, referenceUserInfoPending("GetAppString(InstanceName)")
	}
	var err error
	s.InstanceName, err = config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	for _, field := range []*legacy.Text{&s.ToUserID, &s.INFO, &s.ERROR, &s.BackURL, &s.IDType, &s.MyMobile, &s.AdminClass, &s.Type, &s.StrHTML, &s.ToUserIDRemark} {
		*field = legacy.Text{}
	}
	s.Target = NewWAPUserModel()
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPReferenceUserInfoPageSteps struct {
	Query, Form, ToHtm, URLDecode, URLtoWAP func(legacy.Text) (legacy.Text, error)
	LowerInvariant, GetLang                 func(legacy.Text) (legacy.Text, error)
	StartsWith                              WAPCultureStartsWith
	IndexOf                                 WAPCultureIndexOf
	SiteDefault                             func(legacy.Text, int32) (legacy.Text, error)
	UserText                                func(any, string) (legacy.Text, error)
	UserNumber                              func(any, string) (int64, error)
	IsCheckManager                          func(legacy.Text, legacy.Text) (bool, error)
	NewUser, NewFriends                     func(legacy.Text) (any, error)
	GetUser                                 func(any, legacy.Text, legacy.Text) (any, error)
	IDName                                  func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	LoadSummary                             func(*WAPReferenceUserInfoState, int64, int64) error
	ClassAdmin                              func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	SaveVisitZone                           func(int64, int64) error
	TodayZoneCount                          func(int64, int64) (int64, error)
	FcountFlag                              func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	UpdateZoneCount                         func(legacy.Text) error
	GetFriend                               func(any, int64, int64, int32, int64) (any, error)
	FriendUsername                          func(any) (legacy.Text, error)
	Left                                    func(legacy.Text, int32) (legacy.Text, error)
	Visit                                   func(legacy.Text) error
	ActionUserDo                            func(int32) error
	ShowTip                                 func(legacy.Text, legacy.Text) error
}

type referenceUserInfoRun struct{ p WAPReferenceUserInfoPageSteps }

func (r referenceUserInfoRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookActionFailure{referenceUserInfoPending(name)})
	}
}

func (r referenceUserInfoRun) text(model any, name string) legacy.Text {
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	read := r.p.UserText
	if read == nil {
		read = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(read(model, name))
}

func (r referenceUserInfoRun) number(model any, name string) int64 {
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	read := r.p.UserNumber
	if read == nil {
		read = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(read(model, name))
}

func (r referenceUserInfoRun) lang(value legacy.Text) legacy.Text {
	r.need(r.p.GetLang != nil, "GetLang")
	return wapBookActionMust(r.p.GetLang(value))
}

func (r referenceUserInfoRun) unsafeBackURL(value legacy.Text) bool {
	if value == nil {
		return true
	}
	value = wapBookActionMust(TrimWAPVersionAuto(value))
	if len(value) == 0 {
		return true
	}
	r.need(r.p.LowerInvariant != nil, "backurl.ToLowerInvariant")
	lower := wapBookActionMust(r.p.LowerInvariant(value))
	if lower == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	for _, prefix := range []string{"javascript:", "vbscript:", "data:", "//"} {
		r.need(r.p.StartsWith != nil, "backurl.StartsWith")
		if wapBookActionMust(r.p.StartsWith(lower, legacy.TextFromString(prefix))) {
			return true
		}
	}
	for _, line := range []string{"\r", "\n"} {
		r.need(r.p.IndexOf != nil, "backurl.IndexOf")
		if wapBookActionMust(r.p.IndexOf(lower, legacy.TextFromString(line))) >= 0 {
			return true
		}
	}
	return false
}

func (r referenceUserInfoRun) backURL(fallback legacy.Text) legacy.Text {
	t := legacy.TextFromString
	r.need(r.p.Query != nil, "Request.QueryString(backurl)")
	value := wapBookActionMust(r.p.Query(t("backurl")))
	if len(value) == 0 {
		r.need(r.p.Form != nil, "Request.Form(backurl)")
		value = wapBookActionMust(r.p.Form(t("backurl")))
	}
	if len(value) == 0 {
		value = fallback
	}
	r.need(r.p.ToHtm != nil, "ToHtm(backurl)")
	value = wapBookActionMust(r.p.ToHtm(value))
	r.need(r.p.URLDecode != nil, "UrlDecode(backurl)")
	value = wapBookActionMust(r.p.URLDecode(value))
	r.need(r.p.URLtoWAP != nil, "URLtoWAP(backurl)")
	value = wapBookActionMust(r.p.URLtoWAP(value))
	if r.unsafeBackURL(value) {
		return fallback
	}
	// Only the safety check trims. A safe return URL retains its original spaces.
	return value
}

func (r referenceUserInfoRun) rawTarget() legacy.Text {
	key := legacy.TextFromString("touserid")
	r.need(r.p.Form != nil, "Request.Form(touserid)")
	value := wapBookActionMust(r.p.Form(key))
	if len(value) == 0 {
		r.need(r.p.Query != nil, "Request.QueryString(touserid)")
		value = wapBookActionMust(r.p.Query(key))
	}
	if value == nil {
		value = legacy.Text{}
	}
	return value
}

func LoadWAPReferenceUserInfo(s *WAPReferenceUserInfoState, base WAPHomepageSteps, p WAPReferenceUserInfoPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPReferenceUserInfoPage(s, p)
}

// Page_Load has no catch and no login gate. Do not fold its distinct numeric
// and literal userid branches together, nor roll back completed visit effects.
func LoadWAPReferenceUserInfoPage(s *WAPReferenceUserInfoState, p WAPReferenceUserInfoPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := referenceUserInfoRun{p}
	t, cat := legacy.TextFromString, concatWAPGateText
	fallback := cat(t("myfile.aspx?siteid="), s.SiteID)
	s.BackURL = r.backURL(fallback)
	version := r.text(s.Site, "Version")
	r.need(p.SiteDefault != nil, "GetSiteDefault(27)")
	s.Type = wapBookActionMust(p.SiteDefault(version, 27))
	raw := wapBookActionMust(TrimWAPVersionAuto(r.rawTarget()))
	target, parseErr := legacy.ParseCLRInt64ZhCN(raw)
	if parseErr != nil || target <= 0 {
		message := r.lang(t("\u53c2\u6570\u9519\u8bef\uff01|\u53c3\u6578\u932f\u8aa4\uff01|Invalid parameter!"))
		back := r.backURL(fallback)
		r.need(p.ShowTip != nil, "ShowTipInfo invalid parameter")
		return p.ShowTip(message, back)
	}
	s.ToUserID = t(strconv.FormatInt(target, 10))
	r.need(p.IsCheckManager != nil, "IsCheckManagerLvl(|00|01|,empty)")
	s.IsAdmin = wapBookActionMust(p.IsCheckManager(t("|00|01|"), t("")))
	viewer, viewerErr := legacy.ParseCLRInt64ZhCN(s.UserID)
	if viewerErr != nil {
		viewer = 0
	}
	s.CanViewSensitiveInfo = s.IsAdmin || viewer > 0 && viewer == target
	r.need(p.NewUser != nil, "new user_BLL")
	user := wapBookActionMust(p.NewUser(s.InstanceName))
	r.need(!wapNullModelReference(user) && p.GetUser != nil, "user_BLL.getUserInfo")
	s.Target = wapBookActionMust(p.GetUser(user, s.ToUserID, s.SiteID))
	if wapNullModelReference(s.Target) {
		message := r.lang(t("\u65e0\u8d44\u6599\u8bb0\u5f55\uff0c\u5f53\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\u6216\u6e38\u5ba2\uff01|\u7121\u8cc7\u6599\u8a18\u9304\uff0c\u7576\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\u6216\u6e38\u5ba2\uff01|No data records, may be anonymous, may be deleted!"))
		r.need(p.ShowTip != nil, "ShowTipInfo missing user")
		return p.ShowTip(message, s.BackURL)
	}
	if r.number(s.Target, "LockUser") == 1 {
		r.need(p.ShowTip != nil, "ShowTipInfo locked user")
		return p.ShowTip(t("\u6b64\u7528\u6237\u5df2\u88ab\u9501\u5b9a\u3002"), s.BackURL)
	}
	manager := r.text(s.Target, "managerlvl")
	r.need(p.IDName != nil, "GetIDName")
	s.IDType = wapBookActionMust(p.IDName(s.SiteID, s.ToUserID, manager, s.Lang))
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	r.need(p.LoadSummary != nil, "LoadPublicSummary")
	wapBookActionMust(true, p.LoadSummary(s, site, target))
	r.need(p.ClassAdmin != nil, "GetClassAdmin")
	s.AdminClass = wapBookActionMust(p.ClassAdmin(s.HTTPStart, s.SID, s.SiteID, s.ToUserID))
	if viewer > 0 && viewer != target {
		r.need(p.SaveVisitZone != nil, "SaveVisitZone")
		wapBookActionMust(true, p.SaveVisitZone(viewer, target))
		r.need(p.TodayZoneCount != nil, "GetTodayZoneCount")
		s.TodayZoneCount = wapBookActionMust(p.TodayZoneCount(site, target))
		r.need(p.FcountFlag != nil, "getFcountSubMoneyFlag")
		flag := wapBookActionMust(p.FcountFlag(s.SiteID, s.UserID, s.IP))
		if flag == nil {
			return legacy.ErrCLRNullString
		}
		r.need(p.IndexOf != nil, "SubMoneyFlag.IndexOf")
		if wapBookActionMust(p.IndexOf(flag, cat(t("ZONE"), s.ToUserID))) < 0 {
			r.need(p.UpdateZoneCount != nil, "UpdateZoneCount")
			wapBookActionMust(true, p.UpdateZoneCount(cat(flag, t("ZONE"), s.ToUserID, t(","))))
		}
	}
	if !textEqual(s.UserID, "0") {
		r.need(p.NewFriends != nil, "new wap_friends_BLL")
		friends := wapBookActionMust(p.NewFriends(s.InstanceName))
		friendSite := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
		friendUser := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
		friendTarget := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToUserID))
		r.need(!wapNullModelReference(friends) && p.GetFriend != nil, "GetModelBySiteUserFriend")
		s.Remark = wapBookActionMust(p.GetFriend(friends, friendSite, friendUser, 0, friendTarget))
		if !wapNullModelReference(s.Remark) {
			r.need(p.FriendUsername != nil, "friendusername")
			s.ToUserIDRemark = wapBookActionMust(p.FriendUsername(s.Remark))
		}
	}
	if viewer > 0 {
		nickname := wapBookActionMust(WAPReferenceUserInfoDisplayNickname(s, p))
		r.need(p.Left != nil, "WapTool.left")
		nickname = wapBookActionMust(p.Left(nickname, 20))
		r.need(p.Visit != nil, "VisiteCount")
		wapBookActionMust(true, p.Visit(cat(t("\u6d4f\u89c8<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("\">"), nickname, t("\u7a7a\u95f4</a>"))))
		r.need(p.ActionUserDo != nil, "Action_user_doit(4)")
		return p.ActionUserDo(4)
	}
	return nil
}

func WAPReferenceUserInfoDisplayNickname(s *WAPReferenceUserInfoState, p WAPReferenceUserInfoPageSteps) (value legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	if wapNullModelReference(s.Target) {
		return legacy.Text{}, nil
	}
	r := referenceUserInfoRun{p}
	value = r.text(s.Target, "nickname")
	r.need(p.ToHtm != nil, "HtmlText(nickname)")
	return p.ToHtm(value)
}

func WAPReferenceUserInfoMoneyText(s *WAPReferenceUserInfoState, p WAPReferenceUserInfoPageSteps) (value legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	if s.CanViewSensitiveInfo && !wapNullModelReference(s.Target) {
		return legacy.FormatCLRMembershipInt64ZhCN(referenceUserInfoRun{p}.number(s.Target, "money"))
	}
	return legacy.TextFromString("\u5df2\u9690\u85cf"), nil
}

func WAPReferenceUserInfoAgeText(s *WAPReferenceUserInfoState, p WAPReferenceUserInfoPageSteps) (value legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	r := referenceUserInfoRun{p}
	t := legacy.TextFromString
	if s.CanViewSensitiveInfo && !wapNullModelReference(s.Target) && r.number(s.Target, "age") > 0 {
		age := wapBookActionMust(legacy.FormatCLRMembershipInt64ZhCN(r.number(s.Target, "age")))
		return concatWAPGateText(t(" "), age, t("\u5c81")), nil
	}
	return t(" \u5df2\u9690\u85cf"), nil
}

func WAPReferenceUserInfoGuestbookToken(s *WAPReferenceUserInfoState, p WAPReferenceActionTokenSteps) (legacy.Text, error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	return GetWAPReferenceActionToken(t("bbs_guestbook_add"), concatWAPGateText(s.ToUserID, t(":"), s.SiteID, t(":"), s.ClassID), p)
}
