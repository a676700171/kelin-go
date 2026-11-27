package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/guestprefs"
	"kelin-go/internal/legacy"
)

var ErrNativeGuestLanguage = errors.New("native guest language page dependencies unavailable")

type NativeGuestLanguageWebCSSReader interface {
	GetWAPWebCSS(context.Context, legacy.Text, legacy.Text) (legacy.Text, error)
}

type NativeGuestLanguageService struct {
	Pages    NativeMemberPages
	Sessions *ASPNETSessionStore
	WebCSS   NativeGuestLanguageWebCSSReader
}

func NewNativeGuestLanguageService(pages NativeMemberPages, sessions *ASPNETSessionStore, webCSS NativeGuestLanguageWebCSSReader) (NativeGuestLanguageService, error) {
	service := NativeGuestLanguageService{Pages: pages, Sessions: sessions, WebCSS: webCSS}
	if sessions == nil || pages.Settings == nil || pages.Requests.Sites == nil || pages.Requests.Identities.Store == nil || webCSS == nil {
		return NativeGuestLanguageService{}, ErrNativeGuestLanguage
	}
	return service, nil
}

func (s NativeGuestLanguageService) LoadGuestLanguagePage(ctx context.Context, r *http.Request) (result frontend.GuestLanguageResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.Method != http.MethodGet || r.URL.Path != frontend.GuestLanguagePath ||
		s.Sessions == nil || s.Pages.Settings == nil || s.Pages.Requests.Sites == nil || s.Pages.Requests.Identities.Store == nil {
		return result, ErrNativeGuestLanguage
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return result, err
	}
	_, backURL, _, err := guestprefs.OptionalPreferenceBackURLs(values.Query)
	if err != nil {
		return result, err
	}
	if backURL == "" {
		// Lang.aspx uses the site root when its return context is absent or empty.
		backURL = "/"
	}
	var sessionValue *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		sessionValue = &cookie.Value
	}
	session, emitCookie, err := s.Sessions.Open(sessionValue)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return result, err
	}
	result.SetCookies = slices.Clone(page.cookies)
	if emitCookie {
		cookie, cookieErr := ASPNETSessionCookieHeader(session.ID())
		if cookieErr != nil {
			return frontend.GuestLanguageResult{}, cookieErr
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	result.View = frontend.GuestLanguageView{PageContext: frontend.ClonePageContext(page.context), Title: nativeGuestLanguage(page.display.Lang, "多国语言|多國語言|multi - language"),
		Prompt: nativeGuestLanguage(page.display.Lang, "请选择|請選擇|Please Select")}
	if page.access == NativeMemberLoginDenied {
		result.Status, result.View.Outcome = http.StatusForbidden, frontend.GuestLanguageDenied
		result.View.PageContext.SID = ""
		result.View.PageContext.ClassID = ""
		result.View.Message = page.message
		return result, nil
	}
	if page.access != NativeMemberLoginAllowed || page.envelope.Identity.Outcome != auth.NativeMemberIdentityAnonymous && page.envelope.Identity.Outcome != auth.NativeMemberIdentityConfirmed {
		return frontend.GuestLanguageResult{}, ErrNativeGuestLanguage
	}
	identitySID1 := ""
	if page.envelope.Identity.Member != nil {
		identitySID1 = page.envelope.Identity.Member.SID1().String()
	}
	if !strings.HasPrefix(page.context.SID, identitySID1+"-") {
		return frontend.GuestLanguageResult{}, ErrNativeGuestLanguage
	}
	display, err := guestprefs.ParseDisplaySID(strings.TrimPrefix(page.context.SID, identitySID1))
	if err != nil {
		return frontend.GuestLanguageResult{}, err
	}
	if page.layout != nil {
		if s.WebCSS == nil {
			return frontend.GuestLanguageResult{}, ErrNativeGuestLanguage
		}
		// The original ShowWEB_view clears the ordinary WAP response before
		// rendering the selected WEB template and its own stylesheet.
		result.View.PageContext.Stylesheets = slices.Clone(s.Pages.Stylesheets)
		result.View.PageContext.InlineCSS = nil
		css, cssErr := s.WebCSS.GetWAPWebCSS(ctx, legacy.TextFromString(page.context.SiteID), page.envelope.SIDFields.CS)
		if cssErr != nil {
			return frontend.GuestLanguageResult{}, cssErr
		}
		if css != nil && len(css) > 0 {
			style, styleErr := nativeHomepageStyleDefinition(css.String())
			if styleErr != nil {
				return frontend.GuestLanguageResult{}, styleErr
			}
			result.View.PageContext.Stylesheets = append(result.View.PageContext.Stylesheets, style.Stylesheets...)
			result.View.PageContext.InlineCSS = slices.Clone(style.InlineCSS)
		}
		layout := *page.layout
		result.View.CustomLayout = &layout
	}
	siteID := page.envelope.SiteSelection.SiteText.String()
	result.View.Outcome, result.View.Version = frontend.GuestLanguageReady, page.display.Ver.String()
	for _, code := range []string{"0", "1", "2"} {
		sidSuffix, suffixErr := display.WithLanguage(code)
		if suffixErr != nil {
			return frontend.GuestLanguageResult{}, suffixErr
		}
		sid := identitySID1 + sidSuffix
		target, targetErr := guestprefs.ReturnWithSID(backURL, siteID, identitySID1, sid)
		if targetErr != nil {
			return frontend.GuestLanguageResult{}, targetErr
		}
		label := ""
		switch code {
		case "0":
			label = nativeGuestLanguage(page.display.Lang, "中文简体|中文簡體|simplified chinese")
		case "1":
			label = nativeGuestLanguage(page.display.Lang, "中文繁体|中文繁體|Traditional Chinese")
		case "2":
			label = nativeGuestLanguage(page.display.Lang, "英 文|英 文|English")
		}
		result.View.Choices = append(result.View.Choices, frontend.GuestLanguageChoice{Code: code, Label: label, URL: target})
	}
	result.Status = http.StatusOK
	return result, nil
}

func nativeGuestLanguage(lang legacy.Text, source string) string {
	value, err := auth.GetWAPLang(legacy.TextFromString(source), lang)
	if err != nil {
		return ""
	}
	return value.String()
}
