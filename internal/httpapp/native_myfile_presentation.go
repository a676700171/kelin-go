package httpapp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeMyFilePresentationPending = errors.New("native MyFile presentation branch not migrated")

type NativeMyFileIdentityExpiryEffect struct {
	SiteID, UserID, ExpectedSessionTimeout int64
	ExpectedEndTime                        time.Time
	SessionTimeout                         int64
	ClearEndTime                           bool
}

type NativeMyFilePresentationPendingError struct {
	Field, Reason        string
	RequiredExpiryEffect *NativeMyFileIdentityExpiryEffect
}

func (e *NativeMyFilePresentationPendingError) Error() string {
	return "native MyFile presentation pending at " + e.Field + ": " + e.Reason
}
func (e *NativeMyFilePresentationPendingError) Unwrap() error {
	return ErrNativeMyFilePresentationPending
}

type NativeMyFileClassAdminSource interface {
	IsNativeMyFileClassAdmin(context.Context, int64, int64) (bool, error)
}

type NativeMyFileClassAdminTextSource interface {
	IsNativeMyFileClassAdminText(context.Context, int64, legacy.Text) (bool, error)
}

type NativeMyFilePresentationPlan struct {
	View           frontend.MyFileView
	IdentityExpiry *NativeMyFileIdentityExpiryEffect
	ExpiryInput    *auth.NativeMemberIdentityExpiryInput
}

type NativeMyFilePresentationPlanner interface {
	PrepareNativeMyFilePlan(context.Context, NativeMyFilePage, repository.NativeMyFileCounts) (NativeMyFilePresentationPlan, error)
}

type NativeMyFileTargetRequest struct {
	Key                   string
	SiteID, UserID        int64
	UserIDText            string
	ClassID, ManagerLevel string
	ClassAdministrator    bool
	Parameters            url.Values
}

type NativeMyFileResolvedTarget struct{ URL, PendingReason string }

type NativeMyFileTargetSource interface {
	ResolveNativeMyFileTarget(context.Context, NativeMyFileTargetRequest) (NativeMyFileResolvedTarget, error)
}

type NativeMyFilePresentation struct {
	ClassAdmins     NativeMyFileClassAdminSource
	ClassAdminsText NativeMyFileClassAdminTextSource
	Targets         NativeMyFileTargetSource
	HTTPStart       string
	Now             func() time.Time
}

var _ NativeMyFilePresentationSource = NativeMyFilePresentation{}

func nativeMyFilePresentationPending(field, reason string) error {
	return &NativeMyFilePresentationPendingError{Field: field, Reason: reason}
}

// This producer receives a verified real profile and pre-interest counters.
// It reads only the explicit class/target sources and never performs expiry
// downgrades or banking writes while formatting a ready view.
func (s NativeMyFilePresentation) PrepareNativeMyFileView(ctx context.Context, page NativeMyFilePage, counts repository.NativeMyFileCounts) (frontend.MyFileView, error) {
	plan, err := s.PrepareNativeMyFilePlan(ctx, page, counts)
	if err != nil {
		return frontend.MyFileView{}, err
	}
	if plan.IdentityExpiry != nil {
		return frontend.MyFileView{}, &NativeMyFilePresentationPendingError{Field: "Member.IdentityExpiry",
			Reason: "post-bank identity expiry executor is required", RequiredExpiryEffect: plan.IdentityExpiry}
	}
	return plan.View, nil
}

// Plans expose all display fields for preflight without performing the later
// expiry write. The service must execute the effect only after confirmed bank.
func (s NativeMyFilePresentation) PrepareNativeMyFilePlan(ctx context.Context, page NativeMyFilePage, counts repository.NativeMyFileCounts) (NativeMyFilePresentationPlan, error) {
	if ctx == nil {
		return NativeMyFilePresentationPlan{}, ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return NativeMyFilePresentationPlan{}, err
	}
	if s.Now != nil && page.User != nil && !nativeMyFileMinimumDate(page.User.EndTime) {
		now := s.Now()
		s.Now = func() time.Time { return now }
	}
	var effect *NativeMyFileIdentityExpiryEffect
	view, err := s.prepareNativeMyFileView(ctx, page, counts, &effect)
	if err != nil {
		return NativeMyFilePresentationPlan{}, err
	}
	plan := NativeMyFilePresentationPlan{View: view, IdentityExpiry: effect}
	if page.User != nil && page.User.UserID != page.Site.UserID && !nativeMyFileMinimumDate(page.User.EndTime) {
		end, err := legacy.CLRBusinessDateTime(page.User.EndTime, 2)
		if err != nil {
			return NativeMyFilePresentationPlan{}, err
		}
		plan.ExpiryInput = &auth.NativeMemberIdentityExpiryInput{Member: page.Identity,
			Expected: auth.NativeMemberIdentityExpirySnapshot{SiteID: page.User.SiteID, UserID: page.User.UserID,
				SessionTimeout: page.User.SessionTimeout, EndTime: &end}}
	}
	return plan, nil
}

func (s NativeMyFilePresentation) prepareNativeMyFileView(ctx context.Context, page NativeMyFilePage, counts repository.NativeMyFileCounts, effect **NativeMyFileIdentityExpiryEffect) (frontend.MyFileView, error) {
	if ctx == nil {
		return frontend.MyFileView{}, ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return frontend.MyFileView{}, err
	}
	siteID, err := nativeMyFileValidatePage(page)
	if err != nil || page.Access != NativeMemberLoginAllowed || page.Identity == nil ||
		!nativeMyFileResourcePrefix(s.HTTPStart) {
		return frontend.MyFileView{}, ErrNativeMyFileDependencies
	}
	page = cloneNativeMyFilePage(page)
	user, site := *page.User, *page.Site
	if counts.SiteID != siteID || counts.UserID != user.UserID || counts.UnreadMessages < 0 ||
		counts.TotalMessages < counts.UnreadMessages || counts.Friends < 0 || !counts.PostCount.Valid || !counts.ReplyCount.Valid {
		return frontend.MyFileView{}, ErrNativeMyFileDependencies
	}
	identity, expiry, image, expiryEffect, err := s.identityPresentation(siteID, user, page.Context.Lang)
	if err != nil {
		return frontend.MyFileView{}, err
	}
	*effect = expiryEffect
	userText := page.Identity.PasswordIdentity().UserIDText
	classAdmin, err := s.classAdministrator(ctx, siteID, user.UserID, userText)
	if err != nil {
		return frontend.MyFileView{}, err
	}
	permission := nativeMyFilePermission(page.Context.SiteID, userText.String(), user.ManagerLevel, page.Context.Lang, classAdmin)
	if strings.TrimSpace(permission) == "" {
		return frontend.MyFileView{}, nativeMyFilePresentationPending("Member.Permission", "actual manager level has no latest display mapping")
	}
	typ := legacy.WAPSiteDefault(legacy.TextFromString(site.Version), 27)
	level, err := auth.GetWAPProfileLevel(legacy.TextFromString(site.LvlNumer), user.Expr, user.Money, typ)
	if err != nil {
		return frontend.MyFileView{}, err
	}
	title, err := auth.GetWAPProfileHandle(legacy.TextFromString(site.LvlNumer), user.Expr, user.Money, typ)
	if err != nil {
		return frontend.MyFileView{}, err
	}
	levelDisplay, err := nativeMyFileRankPresentation(level.String(), "Member.Level")
	if err != nil {
		return frontend.MyFileView{}, err
	}
	titleDisplay, err := nativeMyFileRankPresentation(title.String(), "Member.Title")
	if err != nil {
		return frontend.MyFileView{}, err
	}
	medals, more, err := s.medalPresentation(user.MoneyName, legacy.WAPSiteDefault(legacy.TextFromString(site.Version), 47))
	if err != nil {
		return frontend.MyFileView{}, err
	}
	rmb, err := legacy.FormatCLRDecimalFixed2ZhCN(user.RMB)
	if err != nil {
		return frontend.MyFileView{}, err
	}
	sex := nativeMyFileLang("\u5973|\u5973|Female", page.Context.Lang)
	if user.Sex == 1 {
		sex = nativeMyFileLang("\u7537|\u7537|Male", page.Context.Lang)
	}
	avatar := s.HTTPStart + "bbs/head/64.gif"
	if user.HeadImg != "" {
		switch {
		case strings.HasPrefix(user.HeadImg, "http://qzapp.qlogo.cn"):
			avatar = user.HeadImg
		case strings.Contains(user.HeadImg, "/"):
			avatar = s.HTTPStart + user.HeadImg
		default:
			avatar = s.HTTPStart + "bbs/head/" + user.HeadImg
		}
	}
	if !nativeMyFileAssetURL(avatar) {
		return frontend.MyFileView{}, nativeMyFilePresentationPending("Member.AvatarURL", "actual head image cannot be represented as a native asset URL")
	}
	view := frontend.MyFileView{PageContext: page.Context, Outcome: frontend.MyFileReady, CustomLayout: page.CustomLayout,
		Member: frontend.MyFileMember{UserID: strconv.FormatInt(user.UserID, 10), Username: user.Username, Nickname: user.Nickname,
			Sex: sex, AvatarURL: avatar, Remark: user.Remark, Identity: identity, IdentityImage: image, IdentityExpiry: expiry, Permission: permission,
			MoneyName: auth.NativeMemberMoneyName(legacy.TextFromString(site.SiteMoneyName), legacy.TextFromString(page.Context.Lang)).String(),
			Money:     strconv.FormatInt(user.Money, 10), RMB: rmb.String(), Experience: strconv.FormatInt(user.Expr, 10),
			Level: levelDisplay.Text, LevelImage: levelDisplay.Image, LevelContent: levelDisplay.Content,
			Title: titleDisplay.Text, TitleImage: titleDisplay.Image, TitleContent: titleDisplay.Content,
			MessageCount: strconv.FormatInt(int64(counts.UnreadMessages), 10),
			PostCount:    strconv.FormatInt(counts.PostCount.Int64, 10), ReplyCount: strconv.FormatInt(counts.ReplyCount.Int64, 10)}, Medals: medals}
	base := NativeMyFileTargetRequest{SiteID: siteID, UserID: user.UserID, UserIDText: userText.String(), ClassID: page.Context.ClassID,
		ManagerLevel: user.ManagerLevel, ClassAdministrator: classAdmin}
	if more {
		link, err := s.navigation(ctx, page.Context, base, nativeMyFileNavigation{"medal-more", "\u66f4\u591a", nil})
		if err != nil {
			return frontend.MyFileView{}, err
		}
		view.MedalMoreLink = &link
	}
	groups := []struct {
		out   *[]frontend.MyFileLink
		items []nativeMyFileNavigation
	}{
		{&view.QuickLinks, nativeMyFileQuickNavigation}, {&view.MoneyLinks, nativeMyFileMoneyNavigation},
		{&view.RMBLinks, nativeMyFileRMBNavigation}, {&view.ActivityLinks, nativeMyFileActivityNavigation},
		{&view.OtherLinks, nativeMyFileOtherNavigation},
	}
	for _, group := range groups {
		for _, item := range group.items {
			if item.key == "money-rules" {
				item.label = view.Member.MoneyName + item.label
			}
			link, err := s.navigation(ctx, page.Context, base, item)
			if err != nil {
				return frontend.MyFileView{}, err
			}
			*group.out = append(*group.out, link)
		}
	}
	view.IdentityLink, err = s.navigation(ctx, page.Context, base, nativeMyFileNavigation{"identity", "\u8eab\u4efd\u6709\u6548\u671f", nil})
	if err != nil {
		return frontend.MyFileView{}, err
	}
	view.MedalManageLink, err = s.navigation(ctx, page.Context, base, nativeMyFileNavigation{"medal-manage", "\u7ba1\u7406", url.Values{"classid": {"0"}}})
	if err != nil {
		return frontend.MyFileView{}, err
	}
	adminItems := []nativeMyFileNavigation{}
	if user.ManagerLevel == "00" || user.ManagerLevel == "01" {
		adminItems = append(adminItems, nativeMyFileNavigation{"admin-site", "\u7ad9\u957f\u7ba1\u7406\u540e\u53f0", nil})
	}
	if user.ManagerLevel == "00" {
		adminItems = append(adminItems, nativeMyFileNavigation{"admin-super", "\u8d85\u7ea7\u7ba1\u7406\u5458\u540e\u53f0", nil})
	}
	if user.ManagerLevel == "03" {
		adminItems = append(adminItems, nativeMyFileNavigation{"admin-editor", "\u603b\u7f16\u8f91\u7ba1\u7406\u540e\u53f0", nil})
	}
	if classAdmin {
		adminItems = append(adminItems, nativeMyFileNavigation{"admin-class", "\u680f\u76ee\u7ba1\u7406\u5458\u540e\u53f0", nil})
	}
	if len(adminItems) != 0 {
		adminItems = append(adminItems, nativeMyFileNavigation{"admin-help", "\u7ba1\u7406\u540e\u53f0\u8bf4\u660e", nil})
	}
	for _, item := range adminItems {
		link, err := s.navigation(ctx, page.Context, base, item)
		if err != nil {
			return frontend.MyFileView{}, err
		}
		view.AdminLinks = append(view.AdminLinks, link)
	}
	view.LogoutLink = frontend.MyFileLink{Key: "logout", Label: "\u6ce8\u9500\u767b\u5f55",
		URL: "/waplogout.html?" + url.Values{"siteid": {page.Context.SiteID}}.Encode()}
	return view, nil
}

func nativeMyFileLang(values, lang string) string {
	items := strings.Split(values, "|")
	index, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(lang))
	if err != nil || index < 0 || index >= int64(len(items)) {
		index = 2
	}
	return items[index]
}

func nativeMyFilePermission(site, user, level, lang string, classAdmin bool) string {
	switch level {
	case "00":
		if site == user {
			return nativeMyFileLang("\u8d85\u7ea7\u7ba1\u7406\u5458|\u8d85\u7d1a\u7ba1\u7406\u54e1|Super Admin", lang)
		}
		return nativeMyFileLang("\u526f\u8d85\u7ea7\u7ba1\u7406\u5458|\u526f\u8d85\u7d1a\u7ba1\u7406\u54e1|Super Admin", lang)
	case "01":
		if site == user {
			return nativeMyFileLang("\u7ad9\u957f|\u7ad9\u9577|Webmaster", lang)
		}
		return nativeMyFileLang("\u526f\u7ad9\u957f|\u526f\u7ad9\u9577|Webmaster", lang)
	case "03":
		return nativeMyFileLang("\u603b\u7f16\u8f91|\u7e3d\u7de8\u8f2f|Editor In Chief", lang)
	case "04":
		return nativeMyFileLang("\u603b\u7248\u4e3b|\u7e3d\u7248\u4e3b|Super Moderator", lang)
	case "02":
		if classAdmin && site != "" && user != "" {
			return nativeMyFileLang("\u680f\u76ee\u7ba1\u7406\u5458(\u7248\u4e3b)|\u6b04\u76ee\u7ba1\u7406\u54e1(\u7248\u4e3b)|Column Master", lang)
		}
		return nativeMyFileLang("\u666e\u901a|\u666e\u901a|Normal", lang)
	}
	return ""
}

func (s NativeMyFilePresentation) classAdministrator(ctx context.Context, siteID, userID int64, userText legacy.Text) (bool, error) {
	textSource, numericSource := !nativeMemberLoginMissing(s.ClassAdminsText), !nativeMemberLoginMissing(s.ClassAdmins)
	if textSource == numericSource {
		return false, ErrNativeMyFileDependencies
	}
	if textSource {
		return s.ClassAdminsText.IsNativeMyFileClassAdminText(ctx, siteID, userText)
	}
	if userText.String() != strconv.FormatInt(userID, 10) {
		return false, nativeMyFilePresentationPending("ClassAdministrator", "numeric-only source would discard the authenticated userid text")
	}
	return s.ClassAdmins.IsNativeMyFileClassAdmin(ctx, siteID, userID)
}

func nativeMyFileDisplayImage(value, alt, field string) (*frontend.MyFileDisplayImage, error) {
	u, err := url.Parse(value)
	if err != nil {
		return nil, nativeMyFilePresentationPending(field, "actual image URL cannot be parsed")
	}
	if !u.IsAbs() {
		// Both source helpers emit relative URLs from the root MyFile page.
		u = (&url.URL{Path: frontend.MyFilePath}).ResolveReference(u)
	}
	if !nativeMyFileAssetURL(u.String()) || strings.ContainsAny(value, "\\\r\n\t") {
		return nil, nativeMyFilePresentationPending(field, "actual image is not a display resource URL")
	}
	return &frontend.MyFileDisplayImage{URL: u.String(), Alt: alt}, nil
}

func (s NativeMyFilePresentation) identityPresentation(siteID int64, user auth.UserInfo, lang string) (string, string, *frontend.MyFileDisplayImage, *NativeMyFileIdentityExpiryEffect, error) {
	name := user.IDName
	if name == "" || name == "#" {
		name = nativeMyFileLang("\u666e\u901a\u4f1a\u5458|\u666e\u901a\u6703\u54e1|Ordinary Members", lang)
	}
	name = strings.SplitN(name+"#", "#", 2)[0]
	var days int64
	unlimited := nativeMyFileMinimumDate(user.EndTime)
	if !unlimited {
		if s.Now == nil {
			return "", "", nil, nil, ErrNativeMyFileDependencies
		}
		end, err := legacy.CLRBusinessDateTime(user.EndTime, 2)
		if err != nil {
			return "", "", nil, nil, err
		}
		now, err := legacy.CLRBusinessDateTime(s.Now(), 2)
		if err != nil {
			return "", "", nil, nil, err
		}
		ticks, err := legacy.CLRDateTimeSubtract(end, now)
		if err != nil {
			return "", "", nil, nil, err
		}
		fixed, err := legacy.FormatCLRMembershipDoubleZhCN(legacy.CLRTimeSpanTotalDays(ticks), legacy.TextFromString("f0"))
		if err != nil {
			return "", "", nil, nil, err
		}
		days, err = legacy.ParseCLRMembershipInt64ZhCN(fixed)
		if err != nil {
			return "", "", nil, nil, err
		}
	}
	var image *frontend.MyFileDisplayImage
	var effect *NativeMyFileIdentityExpiryEffect
	lower := strings.ToLower(name)
	if !unlimited && days < 1 {
		image = &frontend.MyFileDisplayImage{URL: "/NetImages/vipx.gif", Alt: "\u5df2\u8fc7\u671f" + strconv.FormatInt(days, 10) + "\u5929"}
		name = ""
		if siteID != user.UserID {
			effect = &NativeMyFileIdentityExpiryEffect{SiteID: siteID, UserID: user.UserID,
				ExpectedSessionTimeout: user.SessionTimeout, ExpectedEndTime: user.EndTime, SessionTimeout: 0, ClearEndTime: true}
		}
	} else if strings.Index(lower, ".gif") > 0 || strings.Index(lower, ".jpg") > 0 || strings.Index(lower, ".png") > 0 {
		var err error
		image, err = nativeMyFileDisplayImage(name, nativeMyFileLang("\u56fe|\u5716|PIC", lang), "Member.Identity")
		if err != nil {
			return "", "", nil, nil, err
		}
		name = ""
	}
	if image == nil && strings.TrimSpace(name) == "" {
		return "", "", nil, nil, nativeMyFilePresentationPending("Member.Identity", "actual identity text is empty after the source's color/options split")
	}
	expiry := "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650"
	if siteID != user.UserID && !unlimited {
		status := " \u8fd8\u6709:"
		if days < 1 {
			status = " \u5df2\u8fc7:"
		}
		expiry = "\u6709\u6548\u671f\u81f3:" + user.EndTime.Format("2006-01-02") + status + strconv.FormatInt(days, 10) + "\u5929"
	}
	return name, expiry, image, effect, nil
}

func nativeMyFileMinimumDate(value time.Time) bool {
	return value.Year() == 1 && value.Month() == time.January && value.Day() == 1 &&
		value.Hour() == 0 && value.Minute() == 0 && value.Second() == 0 && value.Nanosecond() == 0
}

func (s NativeMyFilePresentation) medalPresentation(value string, limitText legacy.Text) ([]frontend.MyFileMedal, bool, error) {
	limit := int64(5)
	trimmed, err := auth.TrimWAPVersionAuto(limitText)
	if err != nil {
		return nil, false, err
	}
	parsed, parseErr := legacy.ParseCLRInt64ZhCN(limitText)
	if parseErr == nil && !strings.HasPrefix(trimmed.String(), "-") && limitText.String() != "0" {
		limit = parsed
	}
	result := []frontend.MyFileMedal{}
	for _, item := range strings.Split(value, "|") {
		if item == "" {
			continue
		}
		asset := item
		if strings.Contains(item, "XinZhang") {
			asset = s.HTTPStart + item
		} else if !strings.HasPrefix(item, "/") && !strings.HasPrefix(item, "http") {
			asset = s.HTTPStart + "bbs/medal/" + item
		}
		if !nativeMyFileAssetURL(asset) {
			return nil, false, nativeMyFilePresentationPending("Medals", "actual medal item is not a native image URL")
		}
		result = append(result, frontend.MyFileMedal{Name: ".", ImageURL: asset})
		if limit > math.MaxInt32 {
			return nil, false, nativeMyFilePresentationPending("Medals", "latest reached Int32 medal limit overflows")
		}
		if int64(len(result)) > limit {
			return result, true, nil
		}
	}
	return result, false, nil
}

func nativeMyFileResourcePrefix(value string) bool {
	if value == "/" {
		return true
	}
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.User == nil && u.Opaque == "" && u.RawQuery == "" && u.Fragment == "" && strings.HasSuffix(value, "/") &&
		!strings.ContainsAny(value, "\\\r\n\t")
}

func nativeMyFileAssetURL(value string) bool {
	if strings.ContainsAny(value, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "" {
		return u.Host == "" && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//")
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

type nativeMyFileNavigation struct {
	key, label string
	parameters url.Values
}

var nativeMyFileQuickNavigation = []nativeMyFileNavigation{
	{"mail", "\u4fe1\u7bb1", url.Values{"classid": {"0"}, "types": {"0"}}},
	{"friends", "\u597d\u53cb", url.Values{"classid": {"0"}, "friendtype": {"0"}}},
	{"favorites", "\u6536\u85cf", url.Values{"classid": {"0"}}}, {"space", "\u7a7a\u95f4", nil},
}
var nativeMyFileMoneyNavigation = []nativeMyFileNavigation{
	{"money-detail", "\u660e\u7ec6", url.Values{"classid": {"0"}}}, {"money-buy", "\u8d2d\u4e70", nil},
	{"money-transfer", "\u8f6c\u8d26", nil}, {"money-bank", "\u94f6\u884c", nil},
}
var nativeMyFileRMBNavigation = []nativeMyFileNavigation{
	{"rmb-detail", "\u660e\u7ec6", nil}, {"rmb-recharge", "\u5145\u503c", nil},
}
var nativeMyFileActivityNavigation = []nativeMyFileNavigation{
	{"posts", "\u6211\u7684\u5e16\u5b50", url.Values{"action": {"search"}, "classid": {"0"}, "type": {"pub"}}},
	{"replies", "\u6211\u7684\u56de\u5e16", url.Values{"action": {"class"}, "classid": {"0"}}}, {"album", "\u6211\u7684\u76f8\u518c", nil},
	{"friends-feed", "\u6211\u7684\u670b\u53cb\u5708", url.Values{"classid": {"0"}, "myfriends": {"1"}}},
	{"clan", "\u6211\u7684\u5bb6\u65cf", url.Values{"classid": {"0"}}}, {"guestbook", "\u7559\u8a00\u7ba1\u7406", url.Values{"action": {"search"}}},
	{"profile", "\u4fee\u6539\u8d44\u6599", nil},
}
var nativeMyFileOtherNavigation = []nativeMyFileNavigation{
	{"pursuing", "\u6211\u7684\u8ffd\u6c42", url.Values{"classid": {"0"}, "friendtype": {"2"}}},
	{"pursuers", "\u8ffd\u6c42\u6211\u7684", url.Values{"classid": {"0"}, "friendtype": {"4"}}},
	{"dates", "\u6211\u7684\u7ea6\u4f1a", url.Values{"classid": {"0"}, "action": {"search"}, "type": {"touserid"}}},
	{"blacklist", "\u52a0\u9ed1\u540d\u5355", url.Values{"classid": {"0"}, "friendtype": {"1"}}}, {"referral", "\u63a8\u8350\u5956\u52b1", nil},
	{"money-rules", "\u83b7\u53d6\u6d88\u8d39", nil}, {"level-rules", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7", nil}, {"identity-buy", "\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b", nil},
	{"medal-rules", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0", nil}, {"online-time", "\u5728\u7ebf\u65f6\u95f4\u56fe\u6807", nil}, {"page-preferences", "\u9875\u9762\u6d4f\u89c8\u5b9a\u5236", nil},
}

func (s NativeMyFilePresentation) navigation(ctx context.Context, page frontend.PageContext, base NativeMyFileTargetRequest, item nativeMyFileNavigation) (frontend.MyFileLink, error) {
	link := frontend.MyFileLink{Key: item.key, Label: item.label}
	if nativeMemberLoginMissing(s.Targets) {
		link.PendingReason = "\u5bf9\u5e94\u539f\u751f Go \u529f\u80fd\u5c1a\u672a\u63a5\u7ebf"
		return link, nil
	}
	base.Key, base.Parameters = item.key, url.Values{"siteid": {page.SiteID}}
	for key, values := range item.parameters {
		base.Parameters[key] = append([]string(nil), values...)
	}
	user := base.UserIDText
	if user == "" {
		user = strconv.FormatInt(base.UserID, 10)
	}
	switch item.key {
	case "space", "replies", "album", "medal-more":
		base.Parameters.Set("touserid", user)
	case "money-detail", "posts", "dates":
		base.Parameters.Set("key", user)
	case "rmb-detail":
		base.Parameters.Set("tositeid", page.SiteID)
		base.Parameters.Set("touserid", user)
	case "guestbook":
		base.Parameters.Set("classid", page.ClassID)
		base.Parameters.Set("touserid", user)
	}
	target, err := s.Targets.ResolveNativeMyFileTarget(ctx, base)
	if err != nil {
		return frontend.MyFileLink{}, err
	}
	if target.URL == "" {
		if strings.TrimSpace(target.PendingReason) == "" {
			return frontend.MyFileLink{}, fmt.Errorf("%w: missing navigation target %s", ErrNativeMyFileDependencies, item.key)
		}
		link.PendingReason = target.PendingReason
		return link, nil
	}
	if target.PendingReason != "" {
		return frontend.MyFileLink{}, ErrNativeMyFileDependencies
	}
	if _, err := frontend.NativePageURL(target.URL); err != nil {
		return frontend.MyFileLink{}, err
	}
	link.URL = target.URL
	return link, nil
}
