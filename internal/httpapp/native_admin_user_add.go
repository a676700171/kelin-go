package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeAdminUserAddDependencies = errors.New("native admin user add dependencies unavailable")
var ErrNativeAdminUserAddDenied = errors.New("native admin user add admission denied")
var ErrNativeAdminUserAddPassword = errors.New("native admin user add password prompt requires a native common-page binding")

type NativeAdminUserAddPasswordPresentation func(frontend.PageContext, *frontend.NativePageLayout, *frontend.MemberPasswordPrompt, bool) (frontend.AdminUserAddResult, error)

type NativeAdminUserAddPage struct {
	Context           frontend.PageContext
	Site              *auth.SiteInfo
	User              *auth.UserInfo
	Identity          *auth.NativeMemberIdentity
	Access            NativeMemberLoginAccess
	Filter            legacy.NativeMemberInputFilter
	ClientIP          string
	HTTPStart         string
	DeploymentVersion string
	CustomLayout      *frontend.NativePageLayout
	SetCookies        []string
}

type NativeAdminUserAddPageSource interface {
	PrepareNativeAdminUserAddPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeAdminUserAddPage, error)
}

type NativeAdminUserAddStore interface {
	AdminUserAddPolicy(context.Context, int64) (repository.RegistrationConfig, error)
	RegistrationNameExists(context.Context, string) (bool, error)
	RegistrationNicknameExists(context.Context, int64, string) (bool, error)
	AddAdminUser(context.Context, repository.RegistrationInput, *auth.SiteInfo) (repository.NativeAdminUserAddWriteResult, error)
}

type NativeAdminUserAddService struct {
	Pages     NativeAdminUserAddPageSource
	Store     NativeAdminUserAddStore
	Sessions  *ASPNETSessionStore
	Settings  *legacy.AppSettings
	Matching  auth.WAPCultureSteps
	Gate      auth.NativeMemberPasswordGate
	TickCount func() (int32, error)
	// Must be a real dispatcher, including its actual configured CLOSED result.
	SendEmail    func(string, string, string, string, string, bool) string
	CaptchaImage func(context.Context, *http.Request, string) (*frontend.BookViewImage, error)
	// Optional only when the actual owner-registration route is not registered.
	RegisterOwnerURL     func(context.Context, NativeAdminUserAddPage) (string, error)
	PasswordPresentation NativeAdminUserAddPasswordPresentation
}

type NativeAdminUserAddError struct {
	Stage          string
	UserID         int64
	RetryForbidden bool
	Cause          error
}

func (e *NativeAdminUserAddError) Error() string { return "native admin user add failed at " + e.Stage }
func (e *NativeAdminUserAddError) Unwrap() error { return e.Cause }

var _ frontend.AdminUserAddPageService = NativeAdminUserAddService{}
var _ NativeAdminUserAddPageSource = NativeMemberPages{}
var _ NativeAdminUserAddStore = repository.NativeAdminUserAddRepository{}

func (s NativeMemberPages) PrepareNativeAdminUserAddPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeAdminUserAddPage, error) {
	if r == nil || r.URL == nil || r.URL.Path != frontend.AdminUserAddPath {
		return NativeAdminUserAddPage{}, ErrNativeAdminUserAddDependencies
	}
	p, err := s.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return NativeAdminUserAddPage{}, err
	}
	page := NativeAdminUserAddPage{Context: frontend.ClonePageContext(p.context), Site: p.envelope.Site, User: p.user,
		Access: p.access, Filter: p.filter, ClientIP: p.ip, CustomLayout: p.layout, SetCookies: slices.Clone(p.cookies), DeploymentVersion: p.envelope.Deployment.Version}
	if page.Site == nil {
		return NativeAdminUserAddPage{}, ErrNativeAdminUserAddDependencies
	}
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	page.HTTPStart = scheme + r.Host + "/"
	version := strings.Split(page.Site.Version, "|")
	if len(version) > 17 && version[17] == "1" {
		page.HTTPStart = "/"
	}
	if p.access == NativeMemberLoginAllowed {
		page.Identity = p.envelope.Identity.Member
	}
	// The new admin route transports identity in native cookies, never hidden SID.
	if nav := page.Context.Navigation; nav != nil {
		for _, target := range []*string{&nav.LoginURL, &nav.MyFileURL, &nav.LogoutURL, &nav.RegistrationURL} {
			if *target == "" {
				continue
			}
			u, err := url.Parse(*target)
			if err != nil {
				return NativeAdminUserAddPage{}, err
			}
			query, err := url.ParseQuery(u.RawQuery)
			if err != nil {
				return NativeAdminUserAddPage{}, err
			}
			for name := range query {
				if strings.EqualFold(name, "sid") {
					delete(query, name)
				}
			}
			u.RawQuery = query.Encode()
			*target = u.String()
		}
	}
	if header := page.Context.Header; header != nil {
		for i := range header.Menu {
			header.Menu[i].URL, err = nativeAdminUserAddPublicURL(header.Menu[i].URL)
			if err != nil {
				return NativeAdminUserAddPage{}, err
			}
		}
		if header.Search != nil {
			header.Search.SubmitURL, err = nativeAdminUserAddPublicURL(header.Search.SubmitURL)
			if err != nil {
				return NativeAdminUserAddPage{}, err
			}
		}
		if header.Member != nil {
			for i := range header.Member.QuickLinks {
				header.Member.QuickLinks[i].URL, err = nativeAdminUserAddPublicURL(header.Member.QuickLinks[i].URL)
				if err != nil {
					return NativeAdminUserAddPage{}, err
				}
			}
		}
	}
	page.Context.SID = ""
	return page, frontend.ValidatePageContextNavigation(page.Context)
}

func nativeAdminUserAddPublicURL(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", err
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	for name := range query {
		if strings.EqualFold(name, "sid") {
			delete(query, name)
		}
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func nativeAdminUserAddToken(session *ASPNETSession) (string, error) {
	const key = "NativeAdminUserAdd:CSRF"
	if token, exists := session.GetString(key); exists && token != "" {
		return token, nil
	}
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(bytes[:])
	if !session.SetString(key, token) {
		return "", ErrNativeAdminUserAddDependencies
	}
	return token, nil
}

func nativeAdminUserAddTarget(source int64, role, proposed string) (int64, error) {
	if source <= 0 || role != "00" && role != "01" {
		return 0, ErrNativeAdminUserAddDenied
	}
	if role != "00" {
		return source, nil
	}
	numeric, _ := legacy.CLRIsNumericZhCN(legacy.TextFromString(proposed))
	if !numeric {
		return source, nil
	}
	// The original unquoted SQL numeric token is admitted by the existing CLR/SQL
	// conversion contract. Unsupported tokens fail, rather than choosing a site.
	id, err := repository.NativeAdminUserAddSiteIntegerLiteral(proposed)
	if err != nil {
		return 0, ErrNativeAdminUserAddDependencies
	}
	return id, nil
}

func nativeAdminUserAddNameOutcome(username string, p repository.RegistrationConfig, matching auth.WAPCultureSteps) (string, error) {
	if p.MinimumUsernameSize > 0 && int64(len(legacy.TextFromString(username))) < p.MinimumUsernameSize {
		return "MAXLEN", nil
	}
	valid, err := legacy.CLRIsNotChineseZhCN(legacy.TextFromString(username))
	if err != nil {
		return "", err
	}
	if !valid {
		return "NOTENORNUM", nil
	}
	if matching.IndexOf == nil {
		return "", ErrNativeAdminUserAddDependencies
	}
	index, err := matching.IndexOf(legacy.TextFromString("|"+p.UsernameFilter+"|"), legacy.TextFromString("|"+username+"|"))
	if err != nil {
		return "", err
	}
	if index >= 0 {
		return "HASEXISTUSERNAME", nil
	}
	return "", nil
}

func nativeAdminUserAddRequestScalars(values legacy.RequestValues) bool {
	for _, fields := range []legacy.Values{values.Form, values.Query} {
		seen := map[string]bool{}
		for _, field := range fields {
			name := strings.ToLower(field.Name.String())
			if name == "" || name == "sid" || seen[name] {
				return false
			}
			seen[name] = true
		}
	}
	return true
}

func nativeAdminUserAddPasswordSubmission(values legacy.RequestValues, r *http.Request) bool {
	if r == nil || r.Method != http.MethodPost || len(values.Query) != 0 || values.Form.Get("needpassword") == nil {
		return false
	}
	for _, field := range values.Form {
		switch strings.ToLower(field.Name.String()) {
		case "siteid", "classid", "csrf", "needpassword", "go":
		default:
			return false
		}
	}
	return true
}

func (s NativeAdminUserAddService) LoadAdminUserAddPage(ctx context.Context, r *http.Request) (result frontend.AdminUserAddResult, err error) {
	progress := &NativeAdminUserAddError{Stage: "request"}
	defer func() {
		if err == nil && result.RedirectURL == "" {
			err = frontend.ValidateAdminUserAddView(result.View)
		}
		if err != nil {
			progress.Cause = err
			err, result = progress, frontend.AdminUserAddResult{}
		}
	}()
	if r == nil || r.URL == nil || r.URL.Path != frontend.AdminUserAddPath || r.Host == "" ||
		strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return result, ErrNativeAdminUserAddDependencies
	}
	if nativeMemberLoginMissing(s.Pages) || nativeMemberLoginMissing(s.Store) || s.Sessions == nil || s.Settings == nil || s.Matching.IndexOf == nil || s.TickCount == nil || s.SendEmail == nil || s.PasswordPresentation == nil {
		return result, ErrNativeAdminUserAddDependencies
	}
	if _, ok := nativeAdminReadMethod(r); !ok {
		return result, ErrNativeAdminUserAddDependencies
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return result, err
		}
		if len(body) > maxLegacyFormSize {
			return result, ErrNativeAdminUserAddDependencies
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	if !nativeAdminUserAddRequestScalars(values) {
		return result, ErrNativeAdminUserAddDenied
	}
	var sessionCookie *string
	if cookie, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		sessionCookie = &cookie.Value
	}
	session, emitCookie, err := s.Sessions.Open(sessionCookie)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	progress.Stage = "native page admission"
	page, err := s.Pages.PrepareNativeAdminUserAddPage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	siteID, err := strconv.ParseInt(page.Context.SiteID, 10, 64)
	if err != nil || siteID <= 0 || page.Site == nil || page.Site.UserID != siteID || page.Context.SID != "" || page.Access != NativeMemberLoginAllowed && page.Access != NativeMemberLoginDenied {
		return result, ErrNativeAdminUserAddDependencies
	}
	result.SetCookies = slices.Clone(page.SetCookies)
	if emitCookie {
		cookie, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return result, err
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if page.Access == NativeMemberLoginDenied {
		return result, ErrNativeAdminUserAddDenied
	}
	if page.Identity == nil {
		result.Status, result.RedirectURL = http.StatusFound, frontend.LoginPath+"?"+url.Values{"siteid": {page.Context.SiteID}, "backurl": {frontend.AdminUserAddPath + "?" + url.Values{"siteid": {page.Context.SiteID}}.Encode()}}.Encode()
		return result, nil
	}
	identity := page.Identity.Record()
	if identity.SiteID != siteID || page.User == nil || page.User.SiteID != siteID || page.User.LockUser == 1 || page.User.UserID != identity.UserID || page.User.ManagerLevel != identity.ManagerLevel.String() || identity.ManagerLevel.String() != "00" && identity.ManagerLevel.String() != "01" {
		return result, ErrNativeAdminUserAddDenied
	}
	token, err := nativeAdminUserAddToken(session)
	if err != nil {
		return result, err
	}
	if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(values.Form.Get("csrf").String()), []byte(token)) != 1 {
		return result, ErrNativeAdminUserAddDenied
	}
	action, err := legacy.NativeMemberRequestValue(values, "action", page.Filter)
	if err != nil {
		return result, err
	}
	// The original common prompt posts needpassword/go, never a registration
	// action. Keep that entire POST isolated even with an existing gate cookie.
	passwordControls := values.Form.Get("needpassword") != nil || values.Form.Get("go") != nil
	authorizing := r.Method == http.MethodPost && passwordControls
	if values.Query.Get("needpassword") != nil || values.Query.Get("go") != nil ||
		passwordControls && !authorizing || authorizing && !nativeAdminUserAddPasswordSubmission(values, r) {
		return result, ErrNativeAdminUserAddDenied
	}
	progress.Stage = "management password gate"
	submitted, err := legacy.NativeMemberRequestValue(values, "needpassword", page.Filter)
	if err != nil {
		return result, err
	}
	passwordIdentity := page.Identity.PasswordIdentity()
	gateInput := auth.NativeMemberPasswordGateInput{Identity: passwordIdentity, Submitted: submitted}
	if cookie, e := r.Cookie("GET" + passwordIdentity.UserIDText.String()); e == nil {
		gateInput.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
	}
	gate, err := s.Gate.Evaluate(gateInput)
	if err != nil {
		return result, err
	}
	if gate.Outcome != auth.NativeMemberPasswordGranted && gate.Outcome != auth.NativeMemberPasswordBypassed {
		if gate.Outcome != auth.NativeMemberPasswordRequired && gate.Outcome != auth.NativeMemberPasswordRejected {
			return result, ErrNativeAdminUserAddPassword
		}
		cookies := slices.Clone(result.SetCookies)
		prompt := &frontend.MemberPasswordPrompt{FormActionURL: frontend.AdminUserAddPath, ClientIP: page.ClientIP, ShowDisableHint: true,
			HiddenFields: []frontend.NativeHiddenField{{Name: "siteid", Value: page.Context.SiteID}, {Name: "classid", Value: page.Context.ClassID}, {Name: "csrf", Value: token}}}
		result, err = s.PasswordPresentation(frontend.ClonePageContext(page.Context), page.CustomLayout, prompt, gate.Outcome == auth.NativeMemberPasswordRejected)
		if err != nil {
			return result, err
		}
		wantStatus := http.StatusOK
		wantOutcome := frontend.AdminUserAddOutcome("PASSWORD_REQUIRED")
		if gate.Outcome == auth.NativeMemberPasswordRejected {
			wantStatus, wantOutcome = http.StatusForbidden, frontend.AdminUserAddOutcome("PASSWORD_REJECTED")
		}
		if result.Status != wantStatus || result.View.Outcome != wantOutcome || result.RedirectURL != "" || len(result.SetCookies) != 0 || result.View.SiteID != page.Context.SiteID || result.View.ClassID != page.Context.ClassID || result.View.Form != nil || result.View.Receipt != nil {
			return result, ErrNativeAdminUserAddPassword
		}
		result.SetCookies = append(cookies, result.SetCookies...)
		if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
			return result, err
		}
		return result, nil
	}
	if write := gate.CookieWrite; write != nil {
		result.SetCookies = append(result.SetCookies, (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header())
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	if authorizing {
		result.Status, result.RedirectURL = http.StatusSeeOther, frontend.AdminUserAddPath+"?"+url.Values{"siteid": {page.Context.SiteID}, "classid": {page.Context.ClassID}}.Encode()
		return result, nil
	}
	progress.Stage = "source registration policy"
	policy, err := s.Store.AdminUserAddPolicy(ctx, siteID)
	if err != nil {
		return result, err
	}
	imageSetting, err := s.Settings.GetAppString(legacy.TextFromString("KL_RegUser_CheckCode"))
	if err != nil {
		return result, err
	}
	image := imageSetting.String() == "1"
	random, err := legacy.NewDefaultFrameworkRandom(s.TickCount)
	if err != nil {
		return result, err
	}
	number, err := random.NextRange(5000, 99999)
	if err != nil {
		return result, err
	}
	challenge := strconv.Itoa(number)
	form := &frontend.AdminUserAddFormFields{SiteID: page.Context.SiteID, Sex: "0", CSRF: token, Challenge: challenge}
	if referral, exists := session.GetString("TJ"); exists {
		form.Referral = referral
	}
	if image {
		if s.CaptchaImage == nil {
			return result, ErrNativeAdminUserAddDependencies
		}
		if r.Method != http.MethodPost || action.String() == "" {
			form.CaptchaImage, err = s.CaptchaImage(ctx, r, challenge)
			if err != nil || form.CaptchaImage == nil {
				return result, errors.Join(ErrNativeAdminUserAddDependencies, err)
			}
		}
	} else {
		form.CaptchaText = challenge[:4]
	}
	view := frontend.AdminUserAddView{PageContext: page.Context, Outcome: frontend.AdminUserAddForm, Form: form, MinimumUsernameLength: strconv.FormatInt(policy.MinimumUsernameSize, 10), CustomLayout: page.CustomLayout}
	if identity.ManagerLevel.String() == "00" && (page.DeploymentVersion == "0" || page.DeploymentVersion == "1") && s.RegisterOwnerURL != nil {
		view.RegisterOwnerURL, err = s.RegisterOwnerURL(ctx, page)
		if err != nil {
			return result, err
		}
	}
	result.Status, result.View = http.StatusOK, view
	if action.String() == "" {
		return result, nil
	}
	if action.String() != "goadd" || r.Method != http.MethodPost {
		return result, ErrNativeAdminUserAddDependencies
	}
	fields := make(map[string]string)
	for _, name := range []string{"tousername", "tonickname", "topassword", "tomobile", "tosex", "toemail", "tositeid", "codecheck", "codechecks"} {
		value, err := legacy.NativeMemberRequestValue(values, name, page.Filter)
		if err != nil {
			return result, err
		}
		fields[name] = value.String()
	}
	target, err := nativeAdminUserAddTarget(siteID, identity.ManagerLevel.String(), fields["tositeid"])
	if err != nil {
		return result, err
	}
	form.SiteID, form.Username, form.Nickname, form.Password, form.Email, form.VerificationCode = strconv.FormatInt(target, 10), fields["tousername"], fields["tonickname"], fields["topassword"], fields["toemail"], fields["codecheck"]
	if fields["tosex"] == "0" || fields["tosex"] == "1" {
		form.Sex = fields["tosex"]
	}
	check, hasCheck := session.GetString("CheckCode")
	outcome := adminUserAddRequiredAndCaptcha(fields, image, check, hasCheck)
	if outcome == "" {
		outcome, err = nativeAdminUserAddNameOutcome(fields["tousername"], policy, s.Matching)
	}
	if err != nil {
		return result, err
	}
	if outcome == "" {
		exists, err := s.Store.RegistrationNameExists(ctx, fields["tousername"])
		if err != nil {
			return result, err
		}
		if exists {
			outcome = "HASEXISTUSERNAME"
		}
	}
	if outcome == "" {
		exists, err := s.Store.RegistrationNicknameExists(ctx, target, fields["tonickname"])
		if err != nil {
			return result, err
		}
		if exists {
			outcome = "HASEXISTNICKNAME"
		}
	}
	if outcome != "" {
		if image {
			form.CaptchaImage, err = s.CaptchaImage(ctx, r, challenge)
			if err != nil || form.CaptchaImage == nil {
				return result, errors.Join(ErrNativeAdminUserAddDependencies, err)
			}
		}
		result.View.Outcome = frontend.AdminUserAddOutcome(outcome)
		return result, nil
	}
	remark := "\u8fd9\u5bb6\u4f19\u5f88\u61d2\uff0c\u4ec0\u4e48\u90fd\u6ca1\u7559\u4e0b\uff01"
	parts := strings.Split(page.Site.Version, "|")
	if len(parts) > 29 && parts[29] != "" {
		remark = parts[29]
	}
	money := page.Site.MailServerPassWord
	in := repository.RegistrationInput{SiteID: target, Username: fields["tousername"], Nickname: fields["tonickname"], Password: fields["topassword"], Mobile: fields["tomobile"], Sex: fields["tosex"], Email: fields["toemail"], IP: page.ClientIP, Remark: remark, InitialMoneyLiteral: &money, MaxPerPage: page.Site.MaxPerPageContent}
	if referral, exists := session.GetString("TJ"); exists {
		in.ReferrerLiteral = &referral
	}
	progress.Stage = "user and native continuations"
	write, err := s.Store.AddAdminUser(ctx, in, page.Site)
	progress.UserID, progress.RetryForbidden = write.UserID, write.Attempted
	if err != nil {
		return result, err
	}
	if !write.Completed || write.UserID <= 0 || write.User == nil || write.User.UserID != write.UserID || write.User.SiteID != target || write.User.Values["managerlvl"] != "02" {
		return result, ErrNativeAdminUserAddDependencies
	}
	progress.Stage = "real registration email"
	siteURL := page.HTTPStart
	if siteURL == "" {
		return result, ErrNativeAdminUserAddDependencies
	}
	title, content := registrationEmail(in.Username, write.UserID, in.Password, page.Site.SiteName, siteURL)
	mailResult := s.SendEmail(in.Email, in.Nickname, page.Site.SiteName, title, content, false)
	if mailResult == "" {
		return result, ErrNativeAdminUserAddDependencies
	}
	result.View.Outcome, result.View.Form = frontend.AdminUserAddCreated, nil
	result.View.Receipt = &frontend.AdminUserAddReceipt{Username: in.Username, UserID: strconv.FormatInt(write.UserID, 10), CreatedPassword: in.Password, Email: in.Email, MailResult: mailResult, SiteName: page.Site.SiteName, SiteURL: siteURL}
	return result, nil
}
