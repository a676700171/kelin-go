package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeLogoutDependencies = errors.New("native logout dependencies unavailable")
var ErrNativeLogoutUnconfirmed = errors.New("native logout operation unconfirmed; do not retry")

// Admission resolves the current site and verifies the real SIDTimeOut. It
// must not use a submitted userid, Session sid1 or the historical Page loader.
type NativeLogoutPage struct {
	Context       frontend.PageContext
	Identity      *auth.NativeMemberIdentity
	Access        NativeMemberLoginAccess
	DenialMessage string
	Filter        legacy.NativeMemberInputFilter
	CustomLayout  *frontend.NativePageLayout
	SetCookies    []string
}

type NativeLogoutPageSource interface {
	PrepareNativeLogoutPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeLogoutPage, error)
}

type NativeLogoutPersistence interface {
	Apply(context.Context, auth.NativeMemberLogoutInput) (auth.NativeMemberLogoutResult, error)
}

type NativeLogoutService struct {
	Pages       NativeLogoutPageSource
	Persistence NativeLogoutPersistence
	Sessions    *ASPNETSessionStore
}

type NativeLogoutError struct {
	Stage          string
	Persistence    *auth.NativeMemberLogoutResult
	SessionChanged bool
	RetryForbidden bool
	Cause          error
}

func (e *NativeLogoutError) Error() string { return "native logout failed at " + e.Stage }
func (e *NativeLogoutError) Unwrap() error { return e.Cause }

var _ frontend.LogoutPageService = NativeLogoutService{}
var _ NativeLogoutPersistence = auth.NativeMemberLogoutService{}

func (s NativeLogoutService) LoadLogoutPage(ctx context.Context, r *http.Request) (result frontend.LogoutResult, err error) {
	progress := &NativeLogoutError{Stage: "request"}
	defer func() {
		if err != nil {
			progress.Cause = err
			result, err = frontend.LogoutResult{}, progress
		}
	}()
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != frontend.LogoutPath ||
		(r.Method != http.MethodGet && r.Method != http.MethodPost) || r.Host == "" ||
		strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return result, ErrNativeLogoutDependencies
	}
	progress.Stage = "dependencies"
	if nativeMemberLoginMissing(s.Pages) || nativeMemberLoginMissing(s.Persistence) || s.Sessions == nil {
		return result, ErrNativeLogoutDependencies
	}
	progress.Stage = "request values"
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return result, err
		}
		if len(body) > maxLegacyFormSize {
			return result, ErrNativeLogoutDependencies
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	progress.Stage = "session"
	var cookieValue *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		cookieValue = &cookie.Value
	}
	session, emitSessionCookie, err := s.Sessions.Open(cookieValue)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	entry := session.nativeLogoutSessionEntry()
	if entry == nil {
		return result, ErrNativeLogoutDependencies
	}
	progress.Stage = "native page admission"
	page, err := s.Pages.PrepareNativeLogoutPage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	siteID, err := nativeLogoutValidatePage(page)
	if err != nil {
		return result, err
	}
	page.Context = frontend.ClonePageContext(page.Context)
	if page.CustomLayout != nil {
		layout := *page.CustomLayout
		page.CustomLayout = &layout
	}
	result.SetCookies = slices.Clone(page.SetCookies)
	if emitSessionCookie {
		cookie, cookieErr := ASPNETSessionCookieHeader(session.ID())
		if cookieErr != nil {
			return result, cookieErr
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if err = nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	if page.Access == NativeMemberLoginDenied {
		page.Context.SID = ""
		result.Status, result.View = http.StatusForbidden, frontend.LogoutView{
			PageContext: page.Context, Outcome: frontend.LogoutDenied, Message: page.DenialMessage, CustomLayout: page.CustomLayout,
		}
		return result, frontend.ValidateLogoutView(result.View)
	}
	// IsLogin precedes isGO. Its fixed return excludes OK and submitted backurl.
	if page.Identity == nil {
		back := frontend.LogoutPath + "?" + url.Values{"siteid": {page.Context.SiteID}}.Encode()
		result.Status, result.RedirectURL = http.StatusFound, "/waplogin.html?"+url.Values{
			"siteid": {page.Context.SiteID}, "classid": {page.Context.ClassID}, "backurl": {back},
		}.Encode()
		_, err = frontend.NativePageURL(result.RedirectURL)
		return result, err
	}
	progress.Stage = "confirmation presentation"
	view := frontend.LogoutView{PageContext: page.Context, Outcome: frontend.LogoutForm, CustomLayout: page.CustomLayout,
		HiddenFields: []frontend.NativeHiddenField{
			{Name: "siteid", Value: page.Context.SiteID}, {Name: "classid", Value: page.Context.ClassID},
			{Name: "sid", Value: page.Context.SID}, {Name: "isGO", Value: "OK"},
		}}
	if err = frontend.ValidateLogoutView(view); err != nil {
		return result, err
	}
	isGO, err := legacy.NativeMemberRequestValue(values, "isGO", page.Filter)
	if err != nil {
		return result, err
	}
	if isGO.String() != "OK" {
		result.Status, result.View = http.StatusOK, view
		return result, nil
	}
	progress.Stage = "logout response preflight"
	identity := page.Identity.Record()
	input := auth.NativeMemberLogoutInput{SiteID: siteID, UserID: identity.UserID, SIDTimeOut: identity.SIDTimeOut}
	if err = auth.ValidateNativeMemberLogoutInput(input); err != nil {
		return result, err
	}
	// These are the actual native Login/password-cookie scopes: Path=/,
	// Domain unset. Explicit expiry is a Go wire adaptation, not source null.
	deletions, err := nativeLogoutDeletionCookies(r.Host, page.Identity.PasswordIdentity().UserIDText.String())
	if err != nil {
		return result, err
	}
	home := "/wapindex.html?" + url.Values{"siteid": {page.Context.SiteID}}.Encode()
	if _, err = frontend.NativePageURL(home); err != nil {
		return result, err
	}
	progress.Stage = "logout persistence"
	persisted, err := s.Persistence.Apply(ctx, input)
	persisted.Receipts = slices.Clone(persisted.Receipts)
	progress.Persistence, progress.RetryForbidden = &persisted, persisted.RetryForbidden
	if err != nil {
		return result, err
	}
	if !nativeLogoutPersistenceConfirmed(persisted) {
		return result, ErrNativeLogoutUnconfirmed
	}
	progress.RetryForbidden = true
	progress.Stage = "logout session"
	if !session.clearNativeMemberLogout(entry, page.Identity.PasswordIdentity().UserIDText.String()) {
		return result, ErrNativeLogoutUnconfirmed
	}
	progress.SessionChanged = true
	result.SetCookies = append(result.SetCookies, deletions...)
	result.Status, result.RedirectURL = http.StatusFound, home
	// No Visit, success document, SID2, INFO or caller-selected redirect.
	return result, nil
}

func nativeLogoutValidatePage(page NativeLogoutPage) (int64, error) {
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.Context.SiteID))
	if err != nil || site <= 0 || strings.TrimSpace(page.Context.SiteName) == "" ||
		(page.Access != NativeMemberLoginAllowed && page.Access != NativeMemberLoginDenied) {
		return 0, ErrNativeLogoutDependencies
	}
	class, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.Context.ClassID))
	if err != nil || class < 0 || page.Access == NativeMemberLoginDenied && strings.TrimSpace(page.DenialMessage) == "" {
		return 0, ErrNativeLogoutDependencies
	}
	if page.Identity != nil {
		id := page.Identity.Record()
		if id.SiteID != site || id.UserID <= 0 || id.LockUser == 1 ||
			!slices.Equal(page.Identity.SID1(), legacy.TextFromString(strings.SplitN(page.Context.SID, "-", 2)[0])) {
			return 0, ErrNativeLogoutDependencies
		}
	}
	return site, nil
}

func nativeLogoutDeletionCookies(host, userText string) ([]string, error) {
	if user, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(userText)); err != nil || user <= 0 {
		return nil, ErrNativeLogoutDependencies
	}
	sidName, err := nativeMemberSIDCookieName(host)
	if err != nil {
		return nil, errors.Join(ErrNativeLogoutDependencies, err)
	}
	var result []string
	for _, name := range []string{sidName, "GET" + userText} {
		cookie := &http.Cookie{Name: name, Path: "/", MaxAge: -1, Expires: time.Unix(1, 0).UTC()}
		if cookie.Valid() != nil {
			return nil, ErrNativeLogoutDependencies
		}
		result = append(result, cookie.String())
	}
	return result, nativeMemberLoginCookies(result)
}

func nativeLogoutPersistenceConfirmed(result auth.NativeMemberLogoutResult) bool {
	if result.State != "complete" || result.FailureStage != "" || result.Partial || len(result.Receipts) != 2 {
		return false
	}
	for i, stage := range []string{auth.NativeMemberLogoutDeleteOnline, auth.NativeMemberLogoutClearSID} {
		r := result.Receipts[i]
		if r.Stage != stage || !r.Attempted || !r.Confirmed || r.Affected < 0 || r.OnlineRemaining != 0 ||
			(i == 1 && (r.Affected != 1 || !r.SIDCleared)) {
			return false
		}
	}
	return true
}

// The same request Session entry is changed atomically; unrelated keys and
// its lifetime/ID/admin menu are preserved. Missing or obsolete entries fail after SQL.
func (s *ASPNETSession) nativeLogoutSessionEntry() *aspnetSessionEntry {
	if s == nil || s.store == nil {
		return nil
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entry := s.store.entries[s.id]
	if entry == nil || entry != s.entry {
		return nil
	}
	return entry
}

func (s *ASPNETSession) clearNativeMemberLogout(expected *aspnetSessionEntry, userText string) bool {
	if s == nil || s.store == nil {
		return false
	}
	if user, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(userText)); err != nil || user <= 0 {
		return false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entry := s.store.entries[s.id]
	if entry == nil || entry != expected || entry != s.entry {
		return false
	}
	entry.values[aspnetSessionASCIIKey("sid1")] = legacy.Text{}
	entry.values[aspnetSessionASCIIKey("check_userid")] = nil
	entry.values[aspnetSessionASCIIKey("KL_LOGIN_IS_ADMIN"+userText)] = nil
	return true
}
