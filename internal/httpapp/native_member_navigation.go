package httpapp

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberNavigation = errors.New("native member navigation context is invalid")

// member is supplied only by the backend's confirmed identity/account branch.
// This planner neither authenticates nor decodes SID to infer membership.
func PlanNativeMemberNavigation(page frontend.PageContext, member bool) (*frontend.NativeAccountNavigation, error) {
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.SiteID))
	if err != nil || site <= 0 || !utf8.ValidString(page.SID) || strings.ContainsAny(page.SID, "\r\n\x00") {
		return nil, ErrNativeMemberNavigation
	}
	query := url.Values{"siteid": {page.SiteID}, "classid": {"0"}}
	myfile := frontend.MyFilePath + "?" + query.Encode()
	login := url.Values{"siteid": {page.SiteID}, "classid": {"0"}, "backurl": {myfile}}
	navigation := &frontend.NativeAccountNavigation{
		State: frontend.NativeAccountGuest, LoginURL: frontend.LoginPath + "?" + login.Encode(),
		RegistrationPendingReason: "\u6ce8\u518c\u529f\u80fd\u5f85\u63a5\u5165",
	}
	if member {
		if page.SID == "" {
			return nil, ErrNativeMemberNavigation
		}
		query.Set("sid", page.SID)
		navigation.State = frontend.NativeAccountMember
		navigation.MyFileURL = frontend.MyFilePath + "?" + query.Encode()
		navigation.LogoutURL = frontend.LogoutPath + "?" + query.Encode()
	}
	page.Navigation = navigation
	if err := frontend.ValidatePageContextNavigation(page); err != nil {
		return nil, errors.Join(ErrNativeMemberNavigation, err)
	}
	return frontend.CloneNativeAccountNavigation(navigation), nil
}

func nativeMemberLoginPageNavigation(page NativeMemberLoginPage) error {
	if page.Navigation == nil {
		return nil
	}
	context := frontend.PageContext{SiteID: page.SiteText.String(), SID: page.SID.String(), Navigation: page.Navigation}
	if err := frontend.ValidatePageContextNavigation(context); err != nil {
		return errors.Join(ErrNativeMemberNavigation, err)
	}
	if page.Access == NativeMemberLoginAllowed &&
		(page.Navigation.State == frontend.NativeAccountMember && page.CurrentUserID <= 0 ||
			page.Navigation.State == frontend.NativeAccountGuest && page.CurrentUserID != 0) {
		return ErrNativeMemberNavigation
	}
	return nil
}
