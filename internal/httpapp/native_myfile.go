package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeMyFileDependencies = errors.New("native MyFile dependencies unavailable")
var ErrNativeMyFileUnconfirmed = errors.New("native MyFile business operation unconfirmed")

// Site/class admission and native layout selection are explicit producers.
// Identity must be created by the latest real SIDTimeOut verifier, not the old
// Page loader, decoded userid alone or Session["sid1"]. Admission is read-only.
type NativeMyFilePage struct {
	Context        frontend.PageContext
	Site           *auth.SiteInfo
	User           *auth.UserInfo
	Identity       *auth.NativeMemberIdentity
	Access         NativeMemberLoginAccess
	DenialMessage  string
	Filter         legacy.NativeMemberInputFilter
	ClientIP       string
	CustomLayout   *frontend.NativePageLayout
	PasswordFields []frontend.NativeHiddenField
	SetCookies     []string
}

type NativeMyFilePageSource interface {
	PrepareNativeMyFilePage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeMyFilePage, error)
}

type NativeMyFileCountsSource interface {
	Load(context.Context, int64, int64) (*repository.NativeMyFileCounts, error)
}

// The presentation producer formats actual member/level/title/medal fields and
// selects permission-checked native targets (or explicit pending targets).
// It receives the pre-interest counters. It must not mutate user data.
type NativeMyFilePresentationSource interface {
	PrepareNativeMyFileView(context.Context, NativeMyFilePage, repository.NativeMyFileCounts) (frontend.MyFileView, error)
}

type NativeMyFileBank interface {
	Apply(context.Context, auth.NativeMemberBankInput) (auth.NativeMemberBankResult, error)
}

type NativeMyFileIdentityExpiry interface {
	Preflight(auth.NativeMemberIdentityExpiryInput) error
	Apply(context.Context, *auth.NativeMemberIdentityExpiryAuthorization, auth.NativeMemberIdentityExpiryInput) (auth.NativeMemberIdentityExpiryResult, error)
}

type NativeMyFileService struct {
	Pages    NativeMyFilePageSource
	Counts   NativeMyFileCountsSource
	Views    NativeMyFilePresentationSource
	Bank     NativeMyFileBank
	Expiry   NativeMyFileIdentityExpiry
	Gate     auth.NativeMemberPasswordGate
	Sessions *ASPNETSessionStore
}

type NativeMyFileError struct {
	Stage          string
	CountsLoaded   bool
	Bank           *auth.NativeMemberBankResult
	IdentityExpiry *auth.NativeMemberIdentityExpiryResult
	RetryForbidden bool
	Cause          error
}

func (e *NativeMyFileError) Error() string { return "native MyFile failed at " + e.Stage }
func (e *NativeMyFileError) Unwrap() error { return e.Cause }

var _ frontend.MyFilePageService = NativeMyFileService{}
var _ NativeMyFileCountsSource = repository.NativeMyFileCountsRepository{}
var _ NativeMyFileBank = auth.NativeMemberBankInterestService{}

func (s NativeMyFileService) LoadMyFilePage(ctx context.Context, r *http.Request) (result frontend.MyFileResult, err error) {
	progress := &NativeMyFileError{Stage: "request"}
	defer func() {
		if err == nil {
			if result.RedirectURL == "" {
				progress.Stage = "native result presentation"
				err = frontend.ValidateMyFileView(result.View)
			} else {
				_, err = frontend.NativePageURL(result.RedirectURL)
			}
		}
		if err != nil {
			progress.Cause = err
			err, result = progress, frontend.MyFileResult{}
		}
	}()
	if r == nil || r.URL == nil || r.URL.Path != frontend.MyFilePath ||
		(r.Method != http.MethodGet && r.Method != http.MethodPost) ||
		r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return result, ErrNativeMyFileDependencies
	}
	progress.Stage = "dependencies"
	if nativeMemberLoginMissing(s.Pages) || nativeMemberLoginMissing(s.Counts) ||
		nativeMemberLoginMissing(s.Views) || nativeMemberLoginMissing(s.Bank) || s.Sessions == nil {
		return result, ErrNativeMyFileDependencies
	}
	progress.Stage = "request values"
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return result, err
		}
		if len(body) > maxLegacyFormSize {
			return result, ErrNativeMyFileDependencies
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	progress.Stage = "session"
	var sessionValue *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		sessionValue = &cookie.Value
	}
	session, emitSessionCookie, err := s.Sessions.Open(sessionValue)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	progress.Stage = "native page admission"
	page, err := s.Pages.PrepareNativeMyFilePage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	siteID, err := nativeMyFileValidatePage(page)
	if err != nil {
		return result, err
	}
	page = cloneNativeMyFilePage(page)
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
		result.Status, result.View = http.StatusForbidden, frontend.MyFileView{
			PageContext: page.Context, Outcome: frontend.MyFileDenied, Message: page.DenialMessage, CustomLayout: page.CustomLayout,
		}
		return result, nil
	}
	if page.Identity == nil {
		back := frontend.MyFilePath + "?" + url.Values{"siteid": {page.Context.SiteID}}.Encode()
		result.Status, result.RedirectURL = http.StatusFound, "/waplogin.html?"+url.Values{
			"siteid": {page.Context.SiteID}, "backurl": {back},
		}.Encode()
		return result, nil
	}
	identity := page.Identity.Record()
	progress.Stage = "password gate"
	// getArryString index54 is an exact flag, not the older inverted condition.
	version := strings.Split(page.Site.Version, "|")
	if len(version) > 54 && version[54] == "1" {
		submitted, readErr := legacy.NativeMemberRequestValue(values, "needpassword", page.Filter)
		if readErr != nil {
			return result, readErr
		}
		passwordIdentity := page.Identity.PasswordIdentity()
		input := auth.NativeMemberPasswordGateInput{Identity: passwordIdentity, Submitted: submitted}
		if cookie, cookieErr := r.Cookie("GET" + passwordIdentity.UserIDText.String()); cookieErr == nil {
			input.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
		}
		decision, gateErr := s.Gate.Evaluate(input)
		if gateErr != nil {
			return result, gateErr
		}
		if write := decision.CookieWrite; write != nil {
			cookie := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
			if err = nativeMemberLoginCookies([]string{cookie}); err != nil {
				return result, err
			}
			result.SetCookies = append(result.SetCookies, cookie)
		}
		switch decision.Outcome {
		case auth.NativeMemberPasswordRequired, auth.NativeMemberPasswordRejected:
			outcome := frontend.MyFilePasswordRequired
			if decision.Outcome == auth.NativeMemberPasswordRejected {
				outcome = frontend.MyFilePasswordRejected
			}
			fields := []frontend.NativeHiddenField{{Name: "siteid", Value: page.Context.SiteID},
				{Name: "classid", Value: page.Context.ClassID}, {Name: "sid", Value: page.Context.SID}}
			fields = append(fields, page.PasswordFields...)
			result.Status, result.View = http.StatusOK, frontend.MyFileView{
				PageContext: page.Context, Outcome: outcome, CustomLayout: page.CustomLayout,
				PasswordPrompt: &frontend.MemberPasswordPrompt{FormActionURL: frontend.MyFilePath, HiddenFields: fields,
					ClientIP: page.ClientIP, ShowDisableHint: textIsNativeMyFileAdmin(identity.ManagerLevel)},
			}
			return result, nil
		case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
			// CookieWrite alone is not approval, including a midnight transition.
		default:
			return result, ErrNativeMyFileUnconfirmed
		}
	}
	progress.Stage = "native counters"
	counts, err := s.Counts.Load(ctx, siteID, identity.UserID)
	if err != nil {
		return result, err
	}
	if counts == nil || counts.SiteID != siteID || counts.UserID != identity.UserID ||
		counts.UnreadMessages < 0 || counts.TotalMessages < counts.UnreadMessages || counts.Friends < 0 ||
		!counts.PostCount.Valid || !counts.ReplyCount.Valid {
		return result, ErrNativeMyFileDependencies
	}
	progress.CountsLoaded = true
	progress.Stage = "native ready presentation"
	var view frontend.MyFileView
	var expiryInput *auth.NativeMemberIdentityExpiryInput
	if planner, ok := s.Views.(NativeMyFilePresentationPlanner); ok {
		presentation, planErr := planner.PrepareNativeMyFilePlan(ctx, page, *counts)
		err, view, expiryInput = planErr, presentation.View, presentation.ExpiryInput
		if err == nil && expiryInput != nil {
			progress.Stage = "identity expiry preflight"
			if nativeMemberLoginMissing(s.Expiry) || expiryInput.Member != page.Identity {
				return result, ErrNativeMyFileDependencies
			}
			end, endErr := legacy.CLRBusinessDateTime(page.User.EndTime, 2)
			expected := auth.NativeMemberIdentityExpirySnapshot{SiteID: siteID, UserID: identity.UserID,
				SessionTimeout: page.User.SessionTimeout, EndTime: &end}
			if endErr != nil || !reflect.DeepEqual(expiryInput.Expected, expected) {
				return result, ErrNativeMyFileDependencies
			}
			if err := s.Expiry.Preflight(*expiryInput); err != nil {
				return result, err
			}
		} else if err == nil && (presentation.IdentityExpiry != nil ||
			page.User.UserID != siteID && !nativeMyFileMinimumDate(page.User.EndTime)) {
			return result, ErrNativeMyFileDependencies
		}
	} else {
		view, err = s.Views.PrepareNativeMyFileView(ctx, page, *counts)
	}
	if err != nil {
		return result, err
	}
	view = cloneNativeMyFileView(view)
	if !reflect.DeepEqual(view.PageContext, page.Context) || !reflect.DeepEqual(view.CustomLayout, page.CustomLayout) ||
		view.Outcome != frontend.MyFileReady || view.Member.UserID != strconv.FormatInt(identity.UserID, 10) ||
		view.Member.MessageCount != strconv.FormatInt(int64(counts.UnreadMessages), 10) ||
		view.Member.PostCount != strconv.FormatInt(counts.PostCount.Int64, 10) ||
		view.Member.ReplyCount != strconv.FormatInt(counts.ReplyCount.Int64, 10) {
		return result, ErrNativeMyFileDependencies
	}
	if err = frontend.ValidateMyFileView(view); err != nil {
		return result, err
	}
	// The newest MyFile Page_Load has no explicit Visit call. Counters precede
	// interest; a new interest message is not counted until the next request.
	input := auth.NativeMemberBankInput{SiteID: siteID, UserID: identity.UserID,
		BankMoney: page.User.MyBankMoney, Days: page.User.Days, LevelRegular: legacy.TextFromString(page.Site.LvlRegular),
		SiteNickname: legacy.TextFromString(page.Site.Nickname), IP: legacy.TextFromString(page.ClientIP)}
	progress.Stage = "bank interest"
	var bank auth.NativeMemberBankResult
	var authorization *auth.NativeMemberIdentityExpiryAuthorization
	if expiryInput != nil {
		bank, authorization, err = auth.CompleteNativeMemberIdentityExpiryBank(ctx, page.Identity, s.Bank, input)
	} else {
		bank, err = s.Bank.Apply(ctx, input)
	}
	bank.Receipts = slices.Clone(bank.Receipts)
	progress.Bank, progress.RetryForbidden = &bank, bank.RetryForbidden
	for _, receipt := range bank.Receipts {
		progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
	}
	if err != nil {
		return result, err
	}
	plan, err := auth.PlanNativeMemberBankInterest(input)
	if err != nil {
		return result, err
	}
	if !nativeMyFileBankConfirmed(bank, plan) {
		for _, receipt := range bank.Receipts {
			progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
		}
		return result, ErrNativeMyFileUnconfirmed
	}
	if expiryInput != nil {
		progress.Stage = "post-bank identity expiry"
		for _, receipt := range bank.Receipts {
			progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
		}
		expiry, err := s.Expiry.Apply(ctx, authorization, *expiryInput)
		expiry.Receipts = slices.Clone(expiry.Receipts)
		progress.IdentityExpiry = &expiry
		progress.RetryForbidden = progress.RetryForbidden || expiry.RetryForbidden || expiry.BankWritten
		if err != nil {
			return result, err
		}
		if !nativeMyFileExpiryConfirmed(expiry, *expiryInput) {
			return result, ErrNativeMyFileUnconfirmed
		}
		view.Member.IdentityExpiry = expiry.Plan.DisplayText.String()
		if expiry.Plan.RequiresClear {
			view.Member.Identity = ""
			view.Member.IdentityImage = &frontend.MyFileDisplayImage{URL: "/NetImages/vipx.gif",
				Alt: "\u5df2\u8fc7\u671f" + strconv.FormatInt(expiry.Plan.RoundedDays, 10) + "\u5929"}
		}
	}
	result.Status, result.View = http.StatusOK, view
	return result, nil
}

func textIsNativeMyFileAdmin(level legacy.Text) bool {
	return slices.Equal(level, legacy.TextFromString("00")) || slices.Equal(level, legacy.TextFromString("01"))
}

func nativeMyFileValidatePage(page NativeMyFilePage) (int64, error) {
	siteID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.Context.SiteID))
	if err != nil || siteID <= 0 || page.Site == nil || page.Site.UserID != siteID ||
		(page.Access != NativeMemberLoginAllowed && page.Access != NativeMemberLoginDenied) ||
		(page.Access == NativeMemberLoginDenied && strings.TrimSpace(page.DenialMessage) == "") {
		return 0, ErrNativeMyFileDependencies
	}
	classID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.Context.ClassID))
	if err != nil || classID < 0 {
		return 0, ErrNativeMyFileDependencies
	}
	if page.Identity == nil {
		if page.User != nil {
			return 0, ErrNativeMyFileDependencies
		}
		return siteID, nil
	}
	identity := page.Identity.Record()
	firstSID := strings.SplitN(page.Context.SID, "-", 2)[0]
	if identity.SiteID != siteID || identity.UserID <= 0 || identity.LockUser == 1 || page.User == nil ||
		!slices.Equal(page.Identity.SID1(), legacy.TextFromString(firstSID)) ||
		page.User.SiteID != siteID || page.User.UserID != identity.UserID || page.User.LockUser == 1 ||
		!slices.Equal(identity.SIDTimeOut, legacy.TextFromString(page.User.SIDTimeOut)) ||
		!slices.Equal(identity.Password, legacy.TextFromString(page.User.Password)) ||
		!slices.Equal(identity.ManagerLevel, legacy.TextFromString(page.User.ManagerLevel)) {
		return 0, ErrNativeMyFileDependencies
	}
	return siteID, nil
}

func cloneNativeMyFilePage(page NativeMyFilePage) NativeMyFilePage {
	page.Context = frontend.ClonePageContext(page.Context)
	page.SetCookies = slices.Clone(page.SetCookies)
	page.PasswordFields = slices.Clone(page.PasswordFields)
	if page.Site != nil {
		v := *page.Site
		page.Site = &v
	}
	if page.User != nil {
		v := *page.User
		page.User = &v
	}
	if page.CustomLayout != nil {
		v := *page.CustomLayout
		page.CustomLayout = &v
	}
	return page
}

func cloneNativeMyFileView(view frontend.MyFileView) frontend.MyFileView {
	view.Member.LevelContent = frontend.CloneMyFileDisplayContent(view.Member.LevelContent)
	view.Member.TitleContent = frontend.CloneMyFileDisplayContent(view.Member.TitleContent)
	if view.Member.IdentityImage != nil {
		v := *view.Member.IdentityImage
		view.Member.IdentityImage = &v
	}
	if view.Member.LevelImage != nil {
		v := *view.Member.LevelImage
		view.Member.LevelImage = &v
	}
	if view.Member.TitleImage != nil {
		v := *view.Member.TitleImage
		view.Member.TitleImage = &v
	}
	if view.MedalMoreLink != nil {
		v := *view.MedalMoreLink
		view.MedalMoreLink = &v
	}
	view.PageContext = frontend.ClonePageContext(view.PageContext)
	view.Medals = slices.Clone(view.Medals)
	view.QuickLinks, view.MoneyLinks, view.RMBLinks = slices.Clone(view.QuickLinks), slices.Clone(view.MoneyLinks), slices.Clone(view.RMBLinks)
	view.ActivityLinks, view.OtherLinks, view.AdminLinks = slices.Clone(view.ActivityLinks), slices.Clone(view.OtherLinks), slices.Clone(view.AdminLinks)
	if view.CustomLayout != nil {
		v := *view.CustomLayout
		view.CustomLayout = &v
	}
	if view.PasswordPrompt != nil {
		v := *view.PasswordPrompt
		v.HiddenFields = slices.Clone(v.HiddenFields)
		view.PasswordPrompt = &v
	}
	return view
}

func nativeMyFileBankConfirmed(result auth.NativeMemberBankResult, plan auth.NativeMemberBankPlan) bool {
	if !reflect.DeepEqual(result.Plan, plan) || result.FailureStage != "" || result.RetryForbidden {
		return false
	}
	if plan.Input.Days < 30 {
		return result.State == "skipped" && len(result.Receipts) == 0
	}
	stages := []string{"balance"}
	if plan.Input.BankMoney != 0 {
		stages = append(stages, "banklog", "message")
	}
	if result.State != "complete" || len(result.Receipts) != len(stages) {
		return false
	}
	for i, receipt := range result.Receipts {
		if receipt.Stage != stages[i] || !receipt.Attempted || !receipt.Confirmed {
			return false
		}
	}
	return true
}

func nativeMyFileExpiryConfirmed(result auth.NativeMemberIdentityExpiryResult, input auth.NativeMemberIdentityExpiryInput) bool {
	if !result.BankCompleted || !result.AuthorizationConsumed || result.FailureStage != "" ||
		result.Plan.Input.Member != input.Member || !reflect.DeepEqual(result.Plan.Input.Expected, input.Expected) ||
		!result.Plan.DaysEvaluated || result.Plan.DisplayText == nil {
		return false
	}
	if !result.Plan.RequiresClear {
		return result.State == "skipped" && len(result.Receipts) == 0 && result.Plan.RoundedDays >= 1
	}
	stages := []string{auth.NativeMemberIdentityExpiryReadBefore, auth.NativeMemberIdentityExpiryClear,
		auth.NativeMemberIdentityExpiryReadAfter, auth.NativeMemberIdentityExpiryClose}
	if result.State != "complete" || result.Plan.RoundedDays >= 1 || len(result.Receipts) != len(stages) {
		return false
	}
	for i, receipt := range result.Receipts {
		if receipt.Stage != stages[i] || !receipt.Attempted || !receipt.Confirmed {
			return false
		}
		if i == 1 && (!receipt.Write || receipt.Affected != 1) {
			return false
		}
	}
	before, after := result.Receipts[0].Snapshot, result.Receipts[2].Snapshot
	return before != nil && reflect.DeepEqual(*before, input.Expected) && after != nil &&
		after.SiteID == input.Expected.SiteID && after.UserID == input.Expected.UserID &&
		after.SessionTimeout == 0 && after.EndTime == nil
}
