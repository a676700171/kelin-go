package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceUserInfoMorePending = errors.New("reference UserInfoMore dependency is pending")

// The later GetMobielUA calls IsNumeric, which rejects a leading minus even
// for -0. Keep this local to the reference page; the old package allowed it.
func IsWAPReferenceMobileID(value legacy.Text) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	trimmed, err := TrimWAPVersionAuto(value)
	if err != nil {
		return false, err
	}
	if len(trimmed) > 0 && trimmed[0] == '-' {
		return false, nil
	}
	return legacy.CLRIsNumericZhCN(value)
}

// The later overload strips the rank color/options after '#' and adds PNG.
// Do not change GetWAPMyID: retained first-package account pages still use it.
func GetWAPReferenceUserInfoMoreID(id, lang legacy.Text, p WAPMyIDSteps) (legacy.Text, error) {
	x := legacy.TextFromString
	getLang := p.GetLang
	if getLang == nil {
		getLang = GetWAPLang
	}
	if len(id) == 0 || len(id) == 1 && id[0] == '#' {
		var err error
		id, err = getLang(x("\u666e\u901a\u4f1a\u5458|\u666e\u901a\u6703\u54e1|Ordinary Members"), lang)
		if err != nil {
			return nil, err
		}
	}
	id = concatWAPGateText(id, x("#"))
	for i, unit := range id {
		if unit == '#' {
			id = id[:i]
			break
		}
	}
	for _, extension := range []string{".gif", ".jpg", ".png"} {
		if p.Lower == nil {
			return nil, ErrWAPReferenceUserInfoMorePending
		}
		lower, err := p.Lower(id)
		if err != nil {
			return nil, err
		}
		if lower == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.IndexOf == nil {
			return nil, ErrWAPReferenceUserInfoMorePending
		}
		index, err := p.IndexOf(lower, x(extension))
		if err != nil {
			return nil, err
		}
		if index > 0 {
			label, err := getLang(x("\u56fe|\u5716|PIC"), lang)
			if err != nil {
				return nil, err
			}
			return concatWAPGateText(x("<img src=\""), id, x("\" alt=\""), label, x("\"/>")), nil
		}
	}
	return id, nil
}

// This page has its own lifecycle: reading details must not award activity or
// record a member-space visit by executing UserInfo.Page_Load.
type WAPReferenceUserInfoMoreState struct {
	*WAPLoadBodyState
	InstanceName, ToUserID, INFO, ERROR, BackURL legacy.Text
	IDType, MyMobile, Type                       legacy.Text
	Target                                       any
	CanViewSensitiveInfo                         bool
}

type WAPReferenceUserInfoMorePageSteps struct {
	WAPReferenceUserInfoPageSteps
	Mobile func(legacy.Text, legacy.Text) (legacy.Text, error)
}

func NewWAPReferenceUserInfoMoreState(config func(legacy.Text) (legacy.Text, error)) (*WAPReferenceUserInfoMoreState, error) {
	s := &WAPReferenceUserInfoMoreState{}
	if config == nil {
		return s, ErrWAPReferenceUserInfoMorePending
	}
	var err error
	s.InstanceName, err = config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	for _, field := range []*legacy.Text{&s.ToUserID, &s.INFO, &s.ERROR, &s.BackURL, &s.IDType, &s.MyMobile, &s.Type} {
		*field = legacy.Text{}
	}
	s.Target = NewWAPUserModel()
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

func LoadWAPReferenceUserInfoMore(s *WAPReferenceUserInfoMoreState, base WAPHomepageSteps, p WAPReferenceUserInfoMorePageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPReferenceUserInfoMorePage(s, p)
}

func LoadWAPReferenceUserInfoMorePage(s *WAPReferenceUserInfoMoreState, p WAPReferenceUserInfoMorePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := referenceUserInfoRun{p.WAPReferenceUserInfoPageSteps}
	t := legacy.TextFromString
	s.BackURL = r.backURL(concatWAPGateText(t("myfile.aspx?siteid="), s.SiteID))
	version := r.text(s.Site, "Version")
	r.need(p.SiteDefault != nil, "GetSiteDefault(27)")
	s.Type = wapBookActionMust(p.SiteDefault(version, 27))
	raw := wapBookActionMust(TrimWAPVersionAuto(r.rawTarget()))
	target, parseErr := legacy.ParseCLRInt64ZhCN(raw)
	if parseErr != nil || target <= 0 {
		message := r.lang(t("\u53c2\u6570\u9519\u8bef\uff01|\u53c3\u6578\u932f\u8aa4\uff01|Invalid parameter!"))
		r.need(p.ShowTip != nil, "ShowTipInfo invalid parameter")
		return p.ShowTip(message, s.BackURL)
	}
	s.ToUserID = t(strconv.FormatInt(target, 10))
	r.need(p.IsCheckManager != nil, "IsCheckManagerLvl")
	admin := wapBookActionMust(p.IsCheckManager(t("|00|01|"), t("")))
	viewer, viewerErr := legacy.ParseCLRInt64ZhCN(s.UserID)
	if viewerErr != nil {
		viewer = 0
	}
	s.CanViewSensitiveInfo = admin || viewer > 0 && viewer == target
	r.need(p.NewUser != nil, "new user_BLL")
	owner := wapBookActionMust(p.NewUser(s.InstanceName))
	r.need(!wapNullModelReference(owner) && p.GetUser != nil, "user_BLL.getUserInfo")
	s.Target = wapBookActionMust(p.GetUser(owner, s.ToUserID, s.SiteID))
	if wapNullModelReference(s.Target) {
		message := r.lang(t("\u65e0\u8d44\u6599\u8bb0\u5f55\uff0c\u5f53\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\uff0c\u4e5f\u53ef\u80fd\u88ab\u7ba1\u7406\u5458\u5220\u9664\uff01|\u7121\u8cc7\u6599\u8a18\u9304\uff0c\u7576\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\uff0c\u4e5f\u53ef\u80fd\u88ab\u7ba1\u7406\u54e1\u522a\u9664\uff01|No data records, may be anonymous, may be deleted!"))
		r.need(p.ShowTip != nil, "ShowTipInfo missing user")
		return p.ShowTip(message, s.BackURL)
	}
	if r.number(s.Target, "LockUser") == 1 {
		r.need(p.ShowTip != nil, "ShowTipInfo locked user")
		return p.ShowTip(t("\u6b64\u7528\u6237\u5df2\u88ab\u9501\u5b9a\u3002"), s.BackURL)
	}
	siteID, targetID := s.SiteID, s.ToUserID
	manager := r.text(s.Target, "managerlvl")
	r.need(p.IDName != nil, "GetIDName")
	s.IDType = wapBookActionMust(p.IDName(siteID, targetID, manager, s.Lang))
	ua := r.text(s.Target, "MailServerUserName")
	if p.Mobile == nil {
		return ErrWAPReferenceUserInfoMorePending
	}
	s.MyMobile, err = p.Mobile(ua, s.Lang)
	return err
}

func WAPReferenceUserInfoMoreDisplayNickname(s *WAPReferenceUserInfoMoreState, p WAPReferenceUserInfoMorePageSteps) (value legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	if wapNullModelReference(s.Target) {
		return legacy.Text{}, nil
	}
	r := referenceUserInfoRun{p.WAPReferenceUserInfoPageSteps}
	value = r.text(s.Target, "nickname")
	r.need(p.ToHtm != nil, "HtmlText(nickname)")
	return p.ToHtm(value)
}

func WAPReferenceUserInfoMoreMoneyText(s *WAPReferenceUserInfoMoreState, p WAPReferenceUserInfoMorePageSteps) (value legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	if s.CanViewSensitiveInfo && !wapNullModelReference(s.Target) {
		return legacy.FormatCLRMembershipInt64ZhCN(referenceUserInfoRun{p.WAPReferenceUserInfoPageSteps}.number(s.Target, "money"))
	}
	return legacy.TextFromString("\u5df2\u9690\u85cf"), nil
}

func WAPReferenceUserInfoMoreAgeText(s *WAPReferenceUserInfoMoreState, p WAPReferenceUserInfoMorePageSteps) (value legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	r := referenceUserInfoRun{p.WAPReferenceUserInfoPageSteps}
	if s.CanViewSensitiveInfo && !wapNullModelReference(s.Target) && r.number(s.Target, "age") > 0 {
		return legacy.FormatCLRMembershipInt64ZhCN(r.number(s.Target, "age"))
	}
	return legacy.TextFromString("\u5df2\u9690\u85cf"), nil
}

func referenceUserInfoMoreHTML(value legacy.Text, p WAPReferenceUserInfoMorePageSteps) (legacy.Text, error) {
	if p.ToHtm == nil {
		return nil, ErrWAPReferenceUserInfoMorePending
	}
	return p.ToHtm(value)
}

func referenceUserInfoMoreMask(s *WAPReferenceUserInfoMoreState, value legacy.Text, start, end int, p WAPReferenceUserInfoMorePageSteps) (legacy.Text, error) {
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	if value == nil {
		value = legacy.Text{}
	}
	if s.CanViewSensitiveInfo {
		return referenceUserInfoMoreHTML(value, p)
	}
	if len(value) == 0 {
		return legacy.Text{}, nil
	}
	// Text is UTF-16: Substring may deliberately split a surrogate pair.
	if len(value) <= start+end {
		return referenceUserInfoMoreHTML(concatWAPGateText(value[:1], legacy.TextFromString("***")), p)
	}
	return referenceUserInfoMoreHTML(concatWAPGateText(value[:start], legacy.TextFromString("***"), value[len(value)-end:]), p)
}

func WAPReferenceUserInfoMoreQQText(s *WAPReferenceUserInfoMoreState, value legacy.Text, p WAPReferenceUserInfoMorePageSteps) (legacy.Text, error) {
	return referenceUserInfoMoreMask(s, value, 2, 2, p)
}

func WAPReferenceUserInfoMoreMobileText(s *WAPReferenceUserInfoMoreState, value legacy.Text, p WAPReferenceUserInfoMorePageSteps) (legacy.Text, error) {
	return referenceUserInfoMoreMask(s, value, 3, 4, p)
}

func WAPReferenceUserInfoMoreEmailText(s *WAPReferenceUserInfoMoreState, value legacy.Text, p WAPReferenceUserInfoMorePageSteps) (legacy.Text, error) {
	if s == nil {
		return nil, legacy.ErrCLRNullString
	}
	if value == nil {
		value = legacy.Text{}
	}
	if s.CanViewSensitiveInfo {
		return referenceUserInfoMoreHTML(value, p)
	}
	index := -1
	for i, unit := range value {
		if unit == '@' {
			index = i
			break
		}
	}
	if index <= 0 || index == len(value)-1 {
		return referenceUserInfoMoreMask(s, value, 1, 0, p)
	}
	return referenceUserInfoMoreHTML(concatWAPGateText(value[:1], legacy.TextFromString("***"), value[index:]), p)
}
