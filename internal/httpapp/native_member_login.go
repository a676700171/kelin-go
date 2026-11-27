package httpapp

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeMemberLoginDependencies  = errors.New("native member login dependencies are missing")
	ErrNativeMemberLoginUnconfirmed   = errors.New("native member login mutation is unconfirmed")
	ErrNativeMemberLoginLayoutPending = errors.New("native custom login layout result is not connected")
)

type NativeMemberLoginAccess string

const (
	NativeMemberLoginAllowed NativeMemberLoginAccess = "ALLOWED"
	NativeMemberLoginDenied  NativeMemberLoginAccess = "DENIED"
)

// A native source resolves site/defaults, the existing incoming SID and member,
// site/class permissions and deployment before returning this request context.
// It must not use an old page loader, HTML response or replacement identity.
type NativeMemberLoginPage struct {
	SiteID                          int64
	SiteText, ClassID               legacy.Text
	Site                            *auth.SiteInfo
	SID, Ver, CS, Lang, MyUA, Width legacy.Text
	CurrentUserID                   int64
	CurrentNickname                 legacy.Text
	ClientIP                        string
	Filter                          legacy.NativeMemberInputFilter
	Stylesheets                     []string
	InlineCSS                       []string
	DeploymentVersion               string
	HasCustomLoginLayout            bool
	CustomLayout                    *frontend.NativePageLayout
	Access                          NativeMemberLoginAccess
	DenialMessage                   string
	SetCookies                      []string
	VisitFrame                      *NativeMemberVisitFrame
	Navigation                      *frontend.NativeAccountNavigation
	Header                          *frontend.NativeHeaderPresentation
	Footer                          *frontend.NativeFooterPresentation
	Breadcrumbs                     []frontend.NativeBreadcrumbItem
}

type NativeMemberLoginPageSource interface {
	PrepareNativeMemberLoginPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeMemberLoginPage, error)
}

// Lookups preserve the five-field account query and its textual username input.
// In particular, its Account.SiteID is not a selected field or a new identity.
type NativeMemberLoginAccounts interface {
	FindMemberLoginByID(context.Context, int64, int64) (*auth.Account, error)
	FindMemberLoginByName(context.Context, int64, legacy.Text) (*auth.Account, error)
}

type NativeMemberLoginPublicAccount struct {
	ID, Name string
}

// A nil account means a real lookup confirmed that this site is unconfigured.
type NativeMemberLoginPublicAccounts interface {
	FindMemberLoginPublicAccount(context.Context, int64) (*NativeMemberLoginPublicAccount, error)
}

type NativeMemberLoginKey struct {
	SiteID, UserID int64
	IP             string
}

type NativeMemberLoginAttempts interface {
	ReadMemberLoginFlag(context.Context, NativeMemberLoginKey) (legacy.Text, error)
	CompareAndWriteMemberLoginFlag(context.Context, NativeMemberLoginKey, legacy.Text, legacy.Text) (bool, error)
}

type NativeMemberLoginSIDStore interface {
	// True means one real matching account and complete digest readback, not
	// merely Exec returned nil. Missing/changed rows must not authenticate.
	StoreMemberLoginSID(context.Context, int64, int64, legacy.Text) (bool, error)
}

type NativeMemberLoginVisit struct {
	Key                   NativeMemberLoginKey
	ClassID               legacy.Text
	Owner, Nickname, Rule legacy.Text
	Action, Referer       legacy.Text
	UserAgent             string
	RequestTime           time.Time
	Frame                 *NativeMemberVisitFrame
	prepared              *nativeMemberLoginPreparedVisit
}

type NativeMemberLoginVisits interface {
	// Requires the latest PageWap statistics/Session/Application prefix and
	// complete configured online/log or seven-column new-visit branch.
	// Old vcount/partial Visit adapters are not implementations; binding is pending.
	RecordNativeMemberLoginVisit(context.Context, NativeMemberLoginVisit) (bool, error)
}

// No default provider or production fallback exists: native page admission,
// confirmed SID/attempt writes and complete Visit must be wired explicitly.
type NativeMemberLoginService struct {
	Pages                      NativeMemberLoginPageSource
	Accounts                   NativeMemberLoginAccounts
	Attempts                   NativeMemberLoginAttempts
	SIDStore                   NativeMemberLoginSIDStore
	UAs                        auth.MobileUAs
	Visits                     NativeMemberLoginVisits
	PublicAccounts             NativeMemberLoginPublicAccounts
	Sessions                   *ASPNETSessionStore
	Settings                   *legacy.AppSettings
	Nonce                      func() (int, error)
	Now                        func() time.Time
	PublicAccountRoutesEnabled bool
}

type NativeMemberLoginError struct {
	Stage            string
	AttemptConfirmed bool
	SIDConfirmed     bool
	SessionChanged   bool
	VisitConfirmed   bool
	Cause            error
}

// Do not include underlying database text or credentials in an error string.
func (e *NativeMemberLoginError) Error() string { return "native member login failed at " + e.Stage }
func (e *NativeMemberLoginError) Unwrap() error { return e.Cause }

var _ frontend.LoginPageService = NativeMemberLoginService{}

func nativeMemberLoginMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
		return v.IsNil()
	}
	return false
}

func (s NativeMemberLoginService) ready() bool {
	return !nativeMemberLoginMissing(s.Pages) && !nativeMemberLoginMissing(s.Accounts) &&
		!nativeMemberLoginMissing(s.Attempts) && !nativeMemberLoginMissing(s.SIDStore) &&
		!nativeMemberLoginMissing(s.UAs) && !nativeMemberLoginMissing(s.Visits) &&
		s.Sessions != nil && s.Settings != nil && s.Nonce != nil && s.Now != nil
}

// The service owns the same existing Go Session request lock across admission,
// account work and mutations. OK is assigned only after the complete Visit.
func (s NativeMemberLoginService) LoadLoginPage(ctx context.Context, r *http.Request) (result frontend.LoginResult, err error) {
	progress := &NativeMemberLoginError{Stage: "dependencies"}
	defer func() {
		if err == nil && result.RedirectURL == "" {
			if presentationErr := frontend.ValidateLoginView(result.View); presentationErr != nil {
				progress.Stage, err = "native result presentation", presentationErr
			}
		}
		if err != nil {
			progress.Cause = err
			err = progress
			result = frontend.LoginResult{}
		}
	}()
	if r == nil || r.URL == nil {
		return result, ErrNativeMemberLoginDependencies
	}
	progress.Stage = "request"
	if r.Method != http.MethodGet && r.Method != http.MethodPost || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return result, ErrNativeMemberLoginDependencies
	}
	presentation, redirect, err := nativeMemberLoginPresentation(r)
	if err != nil {
		return result, err
	}
	if redirect != "" {
		return frontend.LoginResult{Status: http.StatusFound, RedirectURL: redirect}, nil
	}
	progress.Stage = "dependencies"
	if !s.ready() {
		return result, ErrNativeMemberLoginDependencies
	}
	progress.Stage = "request"
	var body []byte
	if r.Method == http.MethodPost {
		if r.Body == nil {
			body = []byte{}
		} else {
			body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
			if err != nil {
				return result, err
			}
			if len(body) > maxLegacyFormSize {
				return result, ErrNativeMemberLoginDependencies
			}
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	progress.Stage = "session"
	var sessionCookie *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		sessionCookie = &cookie.Value
	}
	session, emitSessionCookie, err := s.Sessions.Open(sessionCookie)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	progress.Stage = "native page admission"
	page, err := s.Pages.PrepareNativeMemberLoginPage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	if err := nativeMemberLoginValidatePage(page); err != nil {
		return result, err
	}
	progress.Stage = "native presentation"
	if page.HasCustomLoginLayout && page.CustomLayout == nil {
		return result, ErrNativeMemberLoginLayoutPending
	}
	if !page.HasCustomLoginLayout && page.CustomLayout != nil {
		return result, ErrNativeMemberLoginDependencies
	}
	if page.CustomLayout != nil {
		layout := *page.CustomLayout
		page.CustomLayout = &layout
	}
	limit, err := nativeMemberLoginLimit(s.Settings)
	if err != nil {
		return result, err
	}
	version := legacy.TextFromString(page.Site.Version)
	registration := "/wapreg.html?" + url.Values{"siteid": {page.SiteText.String()}}.Encode()
	if presentation == frontend.LoginMainSite {
		registration = "/wapindex.html?siteid=1000&classid=912"
	}
	if _, err := frontend.NativePageURL(registration); err != nil {
		return result, err
	}
	errorInfo, err := legacy.NativeMemberRequestValue(values, "errorinfo", page.Filter)
	if err != nil {
		return result, err
	}
	result = frontend.LoginResult{Status: http.StatusOK, View: frontend.LoginView{
		PageContext: frontend.PageContext{SiteID: page.SiteText.String(), ClassID: page.ClassID.String(),
			SID: page.SID.String(), SiteName: page.Site.SiteName, Lang: page.Lang.String(), Stylesheets: slices.Clone(page.Stylesheets), InlineCSS: slices.Clone(page.InlineCSS),
			Navigation: frontend.CloneNativeAccountNavigation(page.Navigation), Header: frontend.CloneNativeHeaderPresentation(page.Header),
			Footer: frontend.CloneNativeFooterPresentation(page.Footer), Breadcrumbs: frontend.CloneNativeBreadcrumbs(page.Breadcrumbs)},
		Outcome: frontend.LoginForm, SaveSID: "0", LoginLimit: strconv.Itoa(int(limit)),
		ShowSiteRegistration: page.DeploymentVersion != "2" && page.DeploymentVersion != "3" &&
			legacy.WAPSiteDefault(version, 63).String() != "1",
		Presentation: presentation, RegistrationURL: registration,
		ConfigWarning: errorInfo.String() == "config",
		ShowQQLogin:   legacy.WAPSiteDefault(version, 51).String() == "0",
		ShowWXLogin:   legacy.WAPSiteDefault(version, 39).String() == "0",
		CustomLayout:  page.CustomLayout,
	}, SetCookies: slices.Clone(page.SetCookies)}
	result.View, err = nativeMemberLoginActivatePublicAccountRoutes(result.View, s.PublicAccountRoutesEnabled)
	if err != nil {
		return result, err
	}
	if emitSessionCookie {
		cookie, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return result, err
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	if page.Access == NativeMemberLoginDenied {
		result.View.Outcome, result.View.Message = frontend.LoginDenied, page.DenialMessage
		if result.View.Navigation != nil {
			result.View.Navigation.State = frontend.NativeAccountGuest
			result.View.Navigation.MyFileURL, result.View.Navigation.LogoutURL = "", ""
			result.View.SID, result.View.ClassID = "", ""
		}
		return result, nil
	}
	progress.Stage = "native continuation"
	back, err := nativeMemberLoginBackURL(values, page.SiteText.String())
	if err != nil {
		return result, err
	}
	result.View.BackURL = back.String()
	progress.Stage = "submission"
	input, err := auth.PrepareNativeMemberLogin(values, page.Filter)
	if err != nil {
		return result, err
	}
	result.View.Username = input.LoginName.String()
	progress.Stage = "native form presentation"
	if err := frontend.ValidateLoginView(result.View); err != nil {
		return result, err
	}
	if input.Action.String() == "weixin" {
		progress.Stage = "public account"
		if nativeMemberLoginMissing(s.PublicAccounts) {
			return result, ErrNativeMemberLoginDependencies
		}
		account, err := s.PublicAccounts.FindMemberLoginPublicAccount(ctx, page.SiteID)
		if err != nil {
			return result, err
		}
		if account != nil {
			if !utf8.ValidString(account.ID) || !utf8.ValidString(account.Name) {
				return result, ErrNativeMemberLoginDependencies
			}
			result.View.PublicAccountID, result.View.PublicAccountName = account.ID, account.Name
		}
		result.View.Outcome = frontend.LoginWeixin
		return result, nil
	}
	if input.Action.String() != "login" {
		return result, nil
	}
	// Validate the planned OK page without authenticating or generating a SID.
	// The actual SID later changes only the URL-encoded query value in this plan.
	progress.Stage = "native success presentation"
	expectedSuccess := result.View
	expectedSuccess.PageContext = frontend.ClonePageContext(result.View.PageContext)
	expectedSuccess.Outcome = frontend.LoginAuthenticated
	expectedSuccess.ContinueURL = nativeMemberLoginContinuation(back, result.View.SID)
	if expectedSuccess.Navigation != nil {
		// This private presentation plan is never returned or authentication
		// evidence. Only confirmed SID + complete Visit promote the real result.
		if expectedSuccess.SID == "" {
			expectedSuccess.SID = "native-login-presentation-plan"
			expectedSuccess.ContinueURL = nativeMemberLoginContinuation(back, expectedSuccess.SID)
		}
		expectedSuccess.Navigation, err = nativeMemberPlanPublicAccountNavigation(expectedSuccess.PageContext, true, s.PublicAccountRoutesEnabled, expectedSuccess.RegistrationURL)
		if err != nil {
			return result, err
		}
	}
	if presentation == frontend.LoginMainSite {
		expectedSuccess.CustomLayout = nil
	}
	if err := frontend.ValidateLoginView(expectedSuccess); err != nil {
		return result, err
	}
	if result.View.CustomLayout != nil {
		// Conditional shells must not hide an error body after attempt writes.
		progress.Stage = "native failure presentation"
		for _, outcome := range []frontend.LoginOutcome{frontend.LoginEmptyUsername, frontend.LoginEmptyPassword,
			frontend.LoginUnknownUser, frontend.LoginWrongPassword, frontend.LoginLockedUser, frontend.LoginLimitReached} {
			expectedFailure := result.View
			expectedFailure.Outcome = outcome
			if err := frontend.ValidateLoginView(expectedFailure); err != nil {
				return result, err
			}
		}
	}
	key := NativeMemberLoginKey{SiteID: page.SiteID, UserID: page.CurrentUserID, IP: page.ClientIP}
	progress.Stage = "complete Visit preflight"
	visit := NativeMemberLoginVisit{
		Key: key, ClassID: slices.Clone(page.ClassID), Owner: legacy.TextFromString(page.Site.Username),
		Nickname: slices.Clone(page.CurrentNickname), Rule: legacy.TextFromString(page.Site.LvlRegular),
		Action: legacy.TextFromString("\u8fdb\u5165\u7f51\u7ad9\u3002"), Referer: legacy.TextFromString(r.Referer()),
		UserAgent: r.UserAgent(), RequestTime: s.Now().In(legacy.Shanghai()),
	}
	if prepare, ok := s.Visits.(NativeMemberLoginVisitPreparer); ok {
		visit.Frame, err = nativeMemberLoginRequestFrame(page, r, session)
		if err != nil {
			return result, err
		}
		visit, err = prepare.PrepareNativeMemberLoginVisit(ctx, visit)
		if err != nil {
			return result, err
		}
	}
	progress.Stage = "attempt flag"
	flag, err := s.Attempts.ReadMemberLoginFlag(ctx, key)
	if err != nil {
		return result, err
	}
	if flag == nil {
		return result, ErrNativeMemberLoginDependencies
	}
	outcome := frontend.LoginOutcome("")
	var successNavigation *frontend.NativeAccountNavigation
	if limit > 0 {
		count := int64(0)
		for _, unit := range flag {
			if unit >= 128 {
				return result, ErrNativeMemberLoginDependencies
			}
			if unit == '~' {
				count++
			}
		}
		if count >= int64(limit) {
			outcome = frontend.LoginLimitReached
		} else {
			fresh := append(slices.Clone(flag), legacy.TextFromString("~,")...)
			confirmed, err := s.Attempts.CompareAndWriteMemberLoginFlag(ctx, key, flag, fresh)
			if err != nil {
				return result, err
			}
			if !confirmed {
				return result, ErrNativeMemberLoginUnconfirmed
			}
			progress.AttemptConfirmed = true
		}
	}
	if len(input.LoginName) == 0 {
		outcome = frontend.LoginEmptyUsername
	}
	if len(input.Password) == 0 {
		outcome = frontend.LoginEmptyPassword
	}
	if outcome == "" {
		progress.Stage = "account"
		var account *auth.Account
		numeric, err := legacy.CLRIsNumericZhCN(input.LoginName)
		if err != nil {
			return result, err
		}
		if numeric {
			id, err := legacy.ParseCLRInt64ZhCN(input.LoginName)
			if err != nil {
				return result, err
			}
			account, err = s.Accounts.FindMemberLoginByID(ctx, page.SiteID, id)
			if err != nil {
				return result, err
			}
		}
		if account == nil {
			account, err = s.Accounts.FindMemberLoginByName(ctx, page.SiteID, input.LoginName)
			if err != nil {
				return result, err
			}
		}
		if account == nil {
			outcome = frontend.LoginUnknownUser
		} else {
			matches, err := nativeMemberLoginPassword(account.Password, input.Password)
			if err != nil {
				return result, err
			}
			if !matches {
				outcome = frontend.LoginWrongPassword
			}
			modelLogin, err := s.Settings.GetAppString(legacy.TextFromString("KL_ModelSite_Close_Login"))
			if err != nil {
				return result, err
			}
			if account.UserID < 300 && modelLogin.String() != "1" {
				outcome = frontend.LoginLockedUser
			}
			if account.LockUser == 1 {
				outcome = frontend.LoginLockedUser
			}
			if outcome == "" {
				if account.UserID <= 0 {
					return result, ErrNativeMemberLoginDependencies
				}
				progress.Stage = "SID generation"
				nonce, err := s.Nonce()
				if err != nil {
					return result, err
				}
				if nonce < 5000 || nonce >= 99999 {
					return result, ErrNativeMemberLoginDependencies
				}
				stored := legacy.TextFromString(account.Password)
				length := 4
				if len(stored) >= 5 {
					length = 6
				}
				if len(stored) < length {
					return result, legacy.ErrLegacySubstring
				}
				digest, err := legacy.MD5Text(append(legacy.TextFromString(strconv.FormatInt(account.UserID, 10)), stored[:length]...))
				if err != nil {
					return result, err
				}
				token, err := legacy.EncodeSIDPayload(page.SiteText.String() + "_" + strconv.Itoa(nonce) + "_" + strconv.FormatInt(account.UserID, 10) + "_0_" + digest.String())
				if err != nil {
					return result, err
				}
				// Validate the eventual response cookie name before any SID store.
				cookieName, err := nativeMemberSIDCookieName(r.Host)
				if err != nil {
					return result, err
				}
				progress.Stage = "SID store/readback"
				confirmed, err := s.SIDStore.StoreMemberLoginSID(ctx, page.SiteID, account.UserID, digest)
				if err != nil {
					return result, err
				}
				if !confirmed {
					return result, ErrNativeMemberLoginUnconfirmed
				}
				progress.SIDConfirmed = true
				progress.Stage = "member UA"
				myUA, width := page.MyUA.String(), page.Width.String()
				uaNumeric, err := legacy.CLRIsNumericZhCN(legacy.TextFromString(account.MailServerUserName))
				if err != nil {
					return result, err
				}
				if uaNumeric {
					id, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(account.MailServerUserName))
					if err != nil {
						return result, err
					}
					ua, err := s.UAs.FindMobileUA(ctx, id)
					if err != nil {
						return result, err
					}
					if ua != nil {
						myUA, width = account.MailServerUserName, strconv.FormatInt(ua.WidthPX, 10)
					}
				}
				suffix := "-" + page.Ver.String() + "-" + page.CS.String() + "-" + page.Lang.String() + "-" + myUA + "-" + width
				sid := token + suffix
				if result.View.Navigation != nil {
					progress.Stage = "confirmed member navigation preflight"
					context := frontend.ClonePageContext(result.View.PageContext)
					context.SID = sid
					successNavigation, err = nativeMemberPlanPublicAccountNavigation(context, true, s.PublicAccountRoutesEnabled, result.View.RegistrationURL)
					if err != nil {
						return result, err
					}
				}
				progress.Stage = "cookie"
				cookie := legacy.SIDCookie{Name: cookieName, Value: sid}
				if input.SaveSID.String() == "0" {
					expires, err := legacy.AddLegacyYear(s.Now())
					if err != nil {
						return result, err
					}
					cookie.Expires = &expires
				} else {
					expires := s.Now().Add(time.Hour)
					cookie.Expires = &expires
				}
				if err := nativeMemberLoginCookies([]string{cookie.Header()}); err != nil {
					return result, err
				}
				result.SetCookies = append(result.SetCookies, cookie.Header())
				result.View.SID = sid
				result.View.ContinueURL = nativeMemberLoginContinuation(back, sid)
				outcome = frontend.LoginAuthenticated
			}
		}
	}
	progress.Stage = "complete request Visit"
	// Original Visit uses the incoming request identity, not the newly found
	// LoginUser. Do not grant it the successful account's ID or nickname.
	confirmed, err := s.Visits.RecordNativeMemberLoginVisit(ctx, visit)
	if err != nil {
		return result, err
	}
	if !confirmed {
		return result, ErrNativeMemberLoginUnconfirmed
	}
	progress.VisitConfirmed = true
	result.View.Outcome = outcome
	if outcome == frontend.LoginAuthenticated && result.View.Navigation != nil {
		if !progress.SIDConfirmed || successNavigation == nil {
			return result, ErrNativeMemberLoginUnconfirmed
		}
		result.View.Navigation = frontend.CloneNativeAccountNavigation(successNavigation)
	}
	if outcome == frontend.LoginAuthenticated && presentation == frontend.LoginMainSite {
		result.View.CustomLayout = nil
	}
	return result, nil
}

func nativeMemberLoginPresentation(r *http.Request) (frontend.LoginPresentation, string, error) {
	parsed, err := url.Parse("http://" + r.Host)
	if err != nil || parsed.Host != r.Host || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Hostname() == "" {
		return "", "", ErrNativeMemberLoginDependencies
	}
	if err := nativeMemberLoginValidateHost(parsed, r.Host); err != nil {
		return "", "", err
	}
	switch r.URL.Path {
	case frontend.GeneralLoginPath:
		return frontend.LoginGeneral, "", nil
	case frontend.LoginPath:
		if nativeMemberMainLoginHost(parsed) {
			return frontend.LoginMainSite, "", nil
		}
		// Preserve the original query bytes, never read or forward a POST body.
		if _, err := url.QueryUnescape(r.URL.RawQuery); err != nil {
			return "", "", err
		}
		target, err := frontend.NativePageURL((&url.URL{Path: frontend.GeneralLoginPath,
			RawQuery: r.URL.RawQuery, ForceQuery: r.URL.ForceQuery}).String())
		if err != nil {
			return "", "", err
		}
		location, err := url.Parse(target)
		if err != nil || location.Path != frontend.GeneralLoginPath || location.RawQuery != r.URL.RawQuery || location.Fragment != "" {
			return "", "", ErrNativeMemberLoginDependencies
		}
		return "", target, nil
	default:
		return "", "", ErrNativeMemberLoginDependencies
	}
}

func nativeMemberMainLoginHost(host *url.URL) bool {
	if strings.EqualFold(host.Hostname(), "reference.example.invalid") {
		return true
	}
	// User-approved local preview aliases select presentation, never identity.
	return host.Port() == "8080" && (strings.EqualFold(host.Hostname(), "localhost") || host.Hostname() == "127.0.0.1")
}

func nativeMemberSIDCookieName(host string) (string, error) {
	parsed, err := url.Parse("http://" + host)
	if err != nil || parsed.Host != host || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Hostname() == "" {
		return "", ErrNativeMemberLoginDependencies
	}
	if err := nativeMemberLoginValidateHost(parsed, host); err != nil {
		return "", err
	}
	// Request.Url.Host excludes the port in the original cookie name rule.
	name := "sid" + strings.SplitN(parsed.Hostname(), ".", 2)[0]
	if err := nativeMemberLoginCookies([]string{(legacy.SIDCookie{Name: name}).Header()}); err != nil {
		return "", err
	}
	return name, nil
}

func nativeMemberLoginValidateHost(parsed *url.URL, host string) error {
	if port := parsed.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return ErrNativeMemberLoginDependencies
		}
	} else if strings.HasSuffix(host, ":") {
		return ErrNativeMemberLoginDependencies
	}
	hostname := parsed.Hostname()
	if strings.Contains(hostname, ":") || strings.HasPrefix(host, "[") {
		if !strings.HasPrefix(host, "[") || !strings.Contains(hostname, ":") || net.ParseIP(hostname) == nil {
			return ErrNativeMemberLoginDependencies
		}
		return nil
	}
	if net.ParseIP(hostname) != nil {
		return nil
	}
	domain := strings.TrimSuffix(hostname, ".")
	if len(domain) == 0 || len(domain) > 253 {
		return ErrNativeMemberLoginDependencies
	}
	for _, label := range strings.Split(domain, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ErrNativeMemberLoginDependencies
		}
		for _, ch := range label {
			if ch != '-' && (ch < '0' || ch > '9') && (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') {
				return ErrNativeMemberLoginDependencies
			}
		}
	}
	return nil
}

func nativeMemberLoginValidatePage(page NativeMemberLoginPage) error {
	parsed, err := legacy.ParseCLRInt64ZhCN(page.SiteText)
	if err != nil || parsed <= 0 || parsed != page.SiteID || page.Site == nil || page.Site.UserID != page.SiteID || !utf8.ValidString(page.Site.Version) ||
		page.CurrentUserID < 0 || page.Access == NativeMemberLoginAllowed && page.CurrentNickname == nil || page.ClassID == nil || page.SID == nil ||
		page.ClientIP == "" || strings.ContainsAny(page.ClientIP, "\r\n\x00") ||
		len(page.Ver) == 0 || len(page.CS) == 0 || len(page.Lang) == 0 || len(page.MyUA) == 0 || len(page.Width) == 0 ||
		(page.Access != NativeMemberLoginAllowed && page.Access != NativeMemberLoginDenied) ||
		page.Access == NativeMemberLoginDenied && page.DenialMessage == "" {
		return ErrNativeMemberLoginDependencies
	}
	if _, err := legacy.ParseCLRInt64ZhCN(page.ClassID); err != nil {
		return err
	}
	return nativeMemberLoginPageNavigation(page)
}

func nativeMemberLoginContinuation(back *url.URL, sid string) string {
	continuation := *back
	query := continuation.Query()
	query.Set("sid", sid)
	continuation.RawQuery = query.Encode()
	return continuation.String()
}

func nativeMemberLoginLimit(settings *legacy.AppSettings) (int32, error) {
	value, err := settings.GetAppString(legacy.TextFromString("KL_LoginTime"))
	if err != nil {
		return 0, err
	}
	numeric, err := legacy.CLRIsNumericZhCN(value)
	if err != nil {
		return 0, err
	}
	if !numeric {
		return 0, nil
	}
	n, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, ErrNativeMemberLoginDependencies
	}
	return int32(n), nil
}

func nativeMemberLoginPassword(stored string, submitted legacy.Text) (bool, error) {
	if !utf8.ValidString(stored) || submitted == nil {
		return false, ErrNativeMemberLoginDependencies
	}
	a, err := legacy.CLRLowerZhCN(legacy.TextFromString(stored))
	if err != nil {
		return false, err
	}
	b, err := legacy.CLRLowerZhCN(submitted)
	if err != nil {
		return false, err
	}
	if slices.Equal(a, b) {
		return true, nil
	}
	digest, err := legacy.MD5Text(submitted)
	if err != nil {
		return false, err
	}
	digest, err = legacy.CLRLowerZhCN(digest)
	return slices.Equal(a, digest), err
}

func nativeMemberLoginCookies(cookies []string) error {
	for _, line := range cookies {
		if strings.ContainsAny(line, "\r\n") {
			return ErrNativeMemberLoginDependencies
		}
		if _, err := http.ParseSetCookie(line); err != nil {
			return ErrNativeMemberLoginDependencies
		}
	}
	return nil
}

// Preserve query-before-form and the second UTF-8 decode, but return a URL,
// not old HTML-escaped output or an ASPX fallback. Resolve this before writes.
func nativeMemberLoginBackURL(values legacy.RequestValues, site string) (*url.URL, error) {
	value := values.Query.Get("backurl")
	if len(value) == 0 {
		value = values.Form.Get("backurl")
	}
	decoded, err := legacy.URLDecode([]byte(value.String()), "utf-8")
	if err != nil {
		return nil, err
	}
	target := strings.ReplaceAll(decoded.String(), "&amp;", "&")
	if target == "" {
		target = "/wapindex.html?" + url.Values{"siteid": {site}}.Encode()
	}
	// The Clan guest redirects retain the original site-relative spelling.
	switch path, _, _ := strings.Cut(target, "?"); path {
	case "clan/main.html", "clan/my.html", "clan/myinfo.html":
		target = "/" + target
	}
	target, err = frontend.NativePageURL(target)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	// Do not discover malformed query encoding after a successful SID write.
	if _, err := url.ParseQuery(u.RawQuery); err != nil {
		return nil, err
	}
	return u, nil
}
