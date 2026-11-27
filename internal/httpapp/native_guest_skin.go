package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/guestprefs"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeGuestSkin = errors.New("native guest skin page dependencies unavailable")
)

type NativeGuestSkinOptionsReader interface {
	GetPublicWAPStyleOptions(context.Context, int64, bool) ([]*auth.WAP2StyleModel, error)
}

type NativeGuestSkinService struct {
	Pages    NativeMemberPages
	Sessions *ASPNETSessionStore
	Styles   NativeGuestSkinOptionsReader
	WebCSS   NativeGuestLanguageWebCSSReader
}

func NewNativeGuestSkinService(pages NativeMemberPages, sessions *ASPNETSessionStore, styles NativeGuestSkinOptionsReader, webCSS NativeGuestLanguageWebCSSReader) (NativeGuestSkinService, error) {
	service := NativeGuestSkinService{Pages: pages, Sessions: sessions, Styles: styles, WebCSS: webCSS}
	if sessions == nil || styles == nil || webCSS == nil || pages.Settings == nil || pages.Requests.Sites == nil || pages.Requests.Identities.Store == nil {
		return NativeGuestSkinService{}, ErrNativeGuestSkin
	}
	return service, nil
}

func (s NativeGuestSkinService) LoadGuestSkinPage(ctx context.Context, r *http.Request) (result frontend.GuestSkinResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.Method != http.MethodGet || r.URL.Path != frontend.GuestSkinPath ||
		s.Sessions == nil || s.Styles == nil || s.Pages.Settings == nil || s.Pages.Requests.Sites == nil || s.Pages.Requests.Identities.Store == nil {
		return result, ErrNativeGuestSkin
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return result, err
	}
	backURLInput, backURL, hasBackURL, err := guestprefs.OptionalPreferenceBackURLs(values.Query)
	if err != nil {
		return result, err
	}
	var selectedCSS []string
	for key, values := range r.URL.Query() {
		if strings.EqualFold(key, "selCSS") {
			selectedCSS = append(selectedCSS, values...)
		}
	}
	if len(selectedCSS) > 1 {
		return result, ErrNativeGuestSkin
	}
	var sessionValue *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		sessionValue = &cookie.Value
	} else if !errors.Is(cookieErr, http.ErrNoCookie) {
		return result, cookieErr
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
			return frontend.GuestSkinResult{}, cookieErr
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	view := frontend.GuestSkinView{PageContext: frontend.ClonePageContext(page.context), Title: nativeGuestLanguage(page.display.Lang, "换皮肤|換皮膚|select skin"),
		Prompt: nativeGuestLanguage(page.display.Lang, "请选择：|請選擇：|Please Select")}
	if page.access == NativeMemberLoginDenied {
		result.Status, view.Outcome = http.StatusForbidden, frontend.GuestLanguageDenied
		view.PageContext.SID, view.PageContext.ClassID = "", ""
		view.Message = page.message
		result.View = view
		return result, nil
	}
	if page.access != NativeMemberLoginAllowed || page.envelope.Identity.Outcome != auth.NativeMemberIdentityAnonymous && page.envelope.Identity.Outcome != auth.NativeMemberIdentityConfirmed {
		return frontend.GuestSkinResult{}, ErrNativeGuestSkin
	}
	identitySID1 := ""
	if page.envelope.Identity.Member != nil {
		identitySID1 = page.envelope.Identity.Member.SID1().String()
	}
	if !strings.HasPrefix(page.context.SID, identitySID1+"-") {
		return frontend.GuestSkinResult{}, ErrNativeGuestSkin
	}
	display, err := guestprefs.ParseDisplaySID(strings.TrimPrefix(page.context.SID, identitySID1))
	if err != nil {
		return frontend.GuestSkinResult{}, err
	}
	if !hasBackURL {
		backURLInput = ""
		backURL = "/"
	} else if backURL == "" {
		backURLInput = "wapindex.aspx?siteid=" + page.context.SiteID
		backURL = backURLInput
	}
	currentReturn, err := guestprefs.ReturnWithSID(backURL, page.context.SiteID, identitySID1, page.context.SID)
	if err != nil {
		return frontend.GuestSkinResult{}, err
	}
	view.Outcome, view.Version, view.SelectedCSS = frontend.GuestLanguageReady, page.display.Ver.String(), ""
	if len(selectedCSS) == 1 {
		view.SelectedCSS = selectedCSS[0]
	}
	view.BackURL, view.SiteID, view.ClassID, view.SID = currentReturn, page.context.SiteID, page.context.ClassID, page.context.SID
	view.BackLabel = nativeGuestLanguage(page.display.Lang, "返 回|返 回|back")
	if view.SelectedCSS != "" {
		view.BackLabel = nativeGuestLanguage(page.display.Lang, "完 成|完 成|finish")
	}
	view.WAP2Label = "【WAP 2.0】"
	view.HTML5Label = "【HTML5】"
	view.WebLabel = nativeGuestLanguage(page.display.Lang, "【电 脑】请选择：|【電 腦】請選擇：|【PC WEB】Please Select")
	view.TabletLabel = nativeGuestLanguage(page.display.Lang, "【平板】请选择：|【平板】請選擇：|【平板】Please Select")
	view.DefaultLabel = "默认"
	if page.layout != nil {
		view.PageContext.Stylesheets = slices.Clone(s.Pages.Stylesheets)
		view.PageContext.InlineCSS = nil
		css, cssErr := s.WebCSS.GetWAPWebCSS(ctx, legacy.TextFromString(page.context.SiteID), page.envelope.SIDFields.CS)
		if cssErr != nil {
			return frontend.GuestSkinResult{}, cssErr
		}
		if css != nil && len(css) > 0 {
			style, styleErr := nativeHomepageStyleDefinition(css.String())
			if styleErr != nil {
				return frontend.GuestSkinResult{}, styleErr
			}
			view.PageContext.Stylesheets = append(view.PageContext.Stylesheets, style.Stylesheets...)
			view.PageContext.InlineCSS = slices.Clone(style.InlineCSS)
		}
		layout := *page.layout
		view.CustomLayout = &layout
	}
	siteID, err := strconv.ParseInt(page.context.SiteID, 10, 64)
	if err != nil || siteID <= 0 {
		return frontend.GuestSkinResult{}, ErrNativeGuestSkin
	}
	wapStyles, err := s.Styles.GetPublicWAPStyleOptions(ctx, siteID, false)
	if err != nil {
		return frontend.GuestSkinResult{}, err
	}
	webStyles, err := s.Styles.GetPublicWAPStyleOptions(ctx, siteID, true)
	if err != nil {
		return frontend.GuestSkinResult{}, err
	}
	for i, style := range wapStyles {
		if style == nil {
			return frontend.GuestSkinResult{}, ErrNativeGuestSkin
		}
		name := guestSkinStyleName(style.StyleName)
		id := strconv.FormatInt(style.ID, 10)
		item, itemErr := nativeGuestSkinStyle(page.context, backURLInput, identitySID1, display, id, "2", name, style.StyleColor.String(), view.SelectedCSS == id, i)
		if itemErr != nil {
			return frontend.GuestSkinResult{}, itemErr
		}
		view.WAP2Styles = append(view.WAP2Styles, item)
		if strings.Contains(strings.ToLower(style.StyleName.String()), "html5") {
			version := "5"
			rowIndex := i
			if view.Version == "1" {
				version = "2"
				rowIndex = len(view.HTML5Styles)
			}
			html5, htmlErr := nativeGuestSkinStyle(page.context, url.QueryEscape(backURLInput), identitySID1, display, id, version, name, style.StyleColor.String(), view.SelectedCSS == id, rowIndex)
			if htmlErr != nil {
				return frontend.GuestSkinResult{}, htmlErr
			}
			view.HTML5Styles = append(view.HTML5Styles, html5)
		}
	}
	encodedBackURL := url.QueryEscape(backURLInput)
	view.HTML5Default, err = nativeGuestSkinStyle(page.context, encodedBackURL, identitySID1, display, "0", "5", view.DefaultLabel, "FFFFFF", false, 0)
	if err != nil {
		return frontend.GuestSkinResult{}, err
	}
	view.WebDefault, err = nativeGuestSkinStyle(page.context, encodedBackURL, identitySID1, display, "0", "3", view.DefaultLabel, "FFFFFF", false, 0)
	if err != nil {
		return frontend.GuestSkinResult{}, err
	}
	view.TabletDefault, err = nativeGuestSkinStyle(page.context, encodedBackURL, identitySID1, display, "0", "4", view.DefaultLabel, "FFFFFF", false, 0)
	if err != nil {
		return frontend.GuestSkinResult{}, err
	}
	for i, style := range webStyles {
		if style == nil {
			return frontend.GuestSkinResult{}, ErrNativeGuestSkin
		}
		id := strconv.FormatInt(style.ID, 10)
		item, itemErr := nativeGuestSkinStyle(page.context, encodedBackURL, identitySID1, display, id, "3", style.StyleName.String(), style.StyleColor.String(), view.SelectedCSS == id, i)
		if itemErr != nil {
			return frontend.GuestSkinResult{}, itemErr
		}
		view.WebStyles = append(view.WebStyles, item)
	}
	result.Status, result.View = http.StatusOK, view
	return result, nil
}

func nativeGuestSkinStyle(page frontend.PageContext, backURL, identitySID1 string, display guestprefs.DisplaySID, id, version, label, color string, selected bool, index int) (frontend.GuestSkinStyle, error) {
	display.Version, display.CSS = version, id
	sid := identitySID1 + "-" + strings.Join([]string{display.Version, display.CSS, display.Language, display.UserAgent, display.Width}, "-")
	query := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "selCSS": {id}, "sid": {sid}, "backurl": {backURL}}
	styleURL := frontend.GuestSkinPath + "?" + query.Encode()
	colorURL := frontend.GuestSkinColorPath + "?sc=" + url.QueryEscape(color)
	rowClass := "line1"
	if index%2 != 0 {
		rowClass = "line2"
	}
	return frontend.GuestSkinStyle{ID: id, Label: label, Color: color, ColorURL: colorURL, URL: styleURL, RowClass: rowClass, Selected: selected}, nil
}

func guestSkinStyleName(value legacy.Text) string {
	return strings.ReplaceAll(value.String(), "[HTML5]", "")
}
