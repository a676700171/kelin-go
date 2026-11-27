package frontend

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

type NativeAccountState string

const (
	NativeAccountGuest  NativeAccountState = "GUEST"
	NativeAccountMember NativeAccountState = "MEMBER"
)

// State/capabilities come from confirmed backend identity and registered routes.
// SID text is navigation data, never frontend authentication evidence.
type NativeAccountNavigation struct {
	State                      NativeAccountState
	LoginURL, MyFileURL        string
	LogoutURL, RegistrationURL string
	RegistrationPendingReason  string
}

func CloneNativeAccountNavigation(value *NativeAccountNavigation) *NativeAccountNavigation {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func ClonePageContext(page PageContext) PageContext {
	page.Stylesheets = append([]string(nil), page.Stylesheets...)
	page.InlineCSS = append([]string(nil), page.InlineCSS...)
	page.Navigation = CloneNativeAccountNavigation(page.Navigation)
	page.Header = CloneNativeHeaderPresentation(page.Header)
	page.Breadcrumbs = CloneNativeBreadcrumbs(page.Breadcrumbs)
	page.Footer = CloneNativeFooterPresentation(page.Footer)
	return page
}

func ValidateNativeAccountNavigation(value *NativeAccountNavigation) error {
	if value == nil {
		return nil
	}
	if value.State != NativeAccountGuest && value.State != NativeAccountMember {
		return errors.New("native account navigation identity state is missing")
	}
	login, err := accountNavigationURL(value.LoginURL, LoginPath, GeneralLoginPath)
	if err != nil || accountNavigationHasSID(login) {
		return errors.New("native account login navigation must be a safe registered login page")
	}
	if back := login.Query().Get("backurl"); back != "" {
		parsed, err := accountNavigationURL(back)
		if err != nil || accountNavigationHasSID(parsed) {
			return errors.New("native account login return navigation carries private or nonnative data")
		}
	}
	if value.State == NativeAccountGuest {
		if value.MyFileURL != "" || value.LogoutURL != "" {
			return errors.New("guest account navigation carries member targets")
		}
	} else {
		if _, err := accountNavigationURL(value.MyFileURL, MyFilePath); err != nil {
			return errors.New("member account navigation requires the registered myfile page")
		}
		if _, err := accountNavigationURL(value.LogoutURL, LogoutPath); err != nil {
			return errors.New("member account navigation requires the registered logout page")
		}
	}
	if value.RegistrationURL == "" {
		if strings.TrimSpace(value.RegistrationPendingReason) == "" || !utf8.ValidString(value.RegistrationPendingReason) {
			return errors.New("registration navigation requires a real target or pending reason")
		}
	} else {
		if value.RegistrationPendingReason != "" {
			return errors.New("registration navigation mixes a target and pending state")
		}
		if parsed, err := accountNavigationURL(value.RegistrationURL); err != nil || accountNavigationHasSID(parsed) {
			return errors.New("registration navigation must be a registered native page")
		}
	}
	return nil
}

func accountNavigationURL(value string, paths ...string) (*url.URL, error) {
	native, err := NativePageURL(value)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(native)
	if err != nil {
		return nil, err
	}
	if len(paths) != 0 {
		for _, path := range paths {
			if parsed.Path == path {
				return parsed, nil
			}
		}
		return nil, ErrNonNativeURL
	}
	return parsed, nil
}

func accountNavigationHasSID(value *url.URL) bool {
	if value == nil {
		return false
	}
	for name, values := range value.Query() {
		if strings.EqualFold(name, "sid") {
			for _, text := range values {
				if text != "" {
					return true
				}
			}
		}
	}
	return false
}

func ValidatePageContextNavigation(page PageContext) error {
	if err := ValidateNativeAccountNavigation(page.Navigation); err != nil || page.Navigation == nil {
		return err
	}
	nav := page.Navigation
	for _, value := range []string{nav.LoginURL, nav.MyFileURL, nav.LogoutURL, nav.RegistrationURL} {
		if value == "" {
			continue
		}
		parsed, _ := url.Parse(value)
		var ids, sids []string
		for name, values := range parsed.Query() {
			if strings.EqualFold(name, "siteid") {
				ids = append(ids, values...)
			}
			if strings.EqualFold(name, "sid") {
				sids = append(sids, values...)
			}
		}
		if len(ids) != 1 || ids[0] != page.SiteID || page.SiteID == "" {
			return errors.New("account navigation does not match the selected site")
		}
		if len(sids) > 1 || len(sids) == 1 && sids[0] != "" && (nav.State != NativeAccountMember || sids[0] != page.SID) {
			return errors.New("account navigation does not match the current member SID")
		}
	}
	return nil
}

func nativeDeniedPageContext(page PageContext) (PageContext, error) {
	page = ClonePageContext(page)
	if err := ValidatePageContextNavigation(page); err != nil {
		return PageContext{}, err
	}
	page.SID, page.ClassID = "", ""
	if page.Header != nil {
		page.Header.Member = nil
	}
	if page.Navigation != nil {
		page.Navigation.State = NativeAccountGuest
		page.Navigation.MyFileURL, page.Navigation.LogoutURL = "", ""
	}
	return page, nil
}
