package httpapp

import (
	"errors"
	"net/url"

	"kelin-go/internal/frontend"
)

var ErrNativeMemberPublicAccountNavigation = errors.New("native public account navigation is not a confirmed same-site capability")

func nativeMemberPublicRegistrationURL(siteID string) string {
	return frontend.RegistrationPath + "?" + url.Values{"siteid": {siteID}}.Encode()
}

// Change only a cloned registration capability. The existing confirmed
// Login/MyFile/Logout/SID plan remains the authority for incoming identity.
func nativeMemberActivatePublicRegistration(
	page frontend.PageContext,
	navigation *frontend.NativeAccountNavigation,
	registrationURL string,
) (*frontend.NativeAccountNavigation, error) {
	if navigation == nil {
		return nil, ErrNativeMemberPublicAccountNavigation
	}
	page.Navigation = navigation
	if err := frontend.ValidatePageContextNavigation(page); err != nil {
		return nil, errors.Join(ErrNativeMemberPublicAccountNavigation, err)
	}
	// Main login's original class912 landing is not a generic registration URL.
	// Preserve its exact original string; do not normalize/rewrite its branch.
	direct := nativeMemberPublicRegistrationURL(page.SiteID)
	main := "/wapindex.html?siteid=1000&classid=912"
	if registrationURL != direct && (registrationURL != main || page.SiteID != "1000") {
		return nil, ErrNativeMemberPublicAccountNavigation
	}
	if _, err := frontend.NativePageURL(registrationURL); err != nil {
		return nil, ErrNativeMemberPublicAccountNavigation
	}
	out := frontend.CloneNativeAccountNavigation(navigation)
	out.RegistrationURL, out.RegistrationPendingReason = registrationURL, ""
	page.Navigation = out
	if err := frontend.ValidatePageContextNavigation(page); err != nil {
		return nil, errors.Join(ErrNativeMemberPublicAccountNavigation, err)
	}
	return out, nil
}

// Both the private success preflight and confirmed SID result use this same
// planner and route flag. A false flag preserves the old fixture boundary.
func nativeMemberPlanPublicAccountNavigation(
	page frontend.PageContext,
	member bool,
	enabled bool,
	registrationURL string,
) (*frontend.NativeAccountNavigation, error) {
	navigation, err := PlanNativeMemberNavigation(page, member)
	if err != nil || !enabled {
		return navigation, err
	}
	return nativeMemberActivatePublicRegistration(page, navigation, registrationURL)
}

func nativeMemberLoginActivatePublicAccountRoutes(view frontend.LoginView, enabled bool) (frontend.LoginView, error) {
	if !enabled {
		return view, nil
	}
	out := view
	out.PageContext = frontend.ClonePageContext(view.PageContext)
	navigation, err := nativeMemberActivatePublicRegistration(out.PageContext, out.Navigation, out.RegistrationURL)
	if err != nil {
		return frontend.LoginView{}, err
	}
	recovery := frontend.PasswordRecoveryPath
	switch out.Presentation {
	case frontend.LoginMainSite:
	case frontend.LoginGeneral:
		recovery = frontend.PasswordRecoveryGeneralPath
	default:
		return frontend.LoginView{}, ErrNativeMemberPublicAccountNavigation
	}
	out.Navigation = navigation
	// Only the existing recovery field is changed. Original registration,
	// site creation, QQ/WX flags/links, body and identity remain untouched.
	out.AuxiliaryLinks.RecoveryURL = recovery + "?" + url.Values{"siteid": {out.SiteID}}.Encode()
	if _, err := frontend.NativePageURL(out.AuxiliaryLinks.RecoveryURL); err != nil {
		return frontend.LoginView{}, ErrNativeMemberPublicAccountNavigation
	}
	return out, nil
}
