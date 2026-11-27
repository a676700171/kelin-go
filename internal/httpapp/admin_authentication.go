package httpapp

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type AdminLoginOutcome string

const (
	AdminLoginNotSubmitted     AdminLoginOutcome = "NOT_SUBMITTED"
	AdminLoginUnknownAccount   AdminLoginOutcome = "UNKNOWN_ACCOUNT"
	AdminLoginPasswordRejected AdminLoginOutcome = "PASSWORD_REJECTED"
	AdminLoginAccountLocked    AdminLoginOutcome = "ACCOUNT_LOCKED"
	AdminLoginCaptchaRejected  AdminLoginOutcome = "CAPTCHA_REJECTED"
	AdminLoginSiteLocked       AdminLoginOutcome = "SITE_LOCKED"
	AdminLoginAuthenticated    AdminLoginOutcome = "AUTHENTICATED"
)

type AdminLoginResult struct {
	Outcome        AdminLoginOutcome
	SiteID, UserID int64
}

type AdminAuthenticationAccounts interface {
	FindAdminByName(context.Context, string) (*auth.Account, error)
	FindAdminByID(context.Context, int64) (*auth.Account, error)
	SetUserSID(context.Context, int64, int64, string) error
	RecordAdminLogin(context.Context, int64, int64, string, string) error
}

type AdminAuthenticationService struct {
	Accounts AdminAuthenticationAccounts
	Settings *legacy.AppSettings
	Menus    AdminAuthenticationMenus
}

type AdminAuthenticationMenus interface {
	LoadNativeAdminMenu(context.Context, int64, int64) (*auth.NativeAdminMenu, error)
}

var ErrAdminAuthenticationDependencies = errors.New("admin authentication dependencies are missing")

// Authenticate owns the Session request lock. Controllers must not hold it
// while calling this service. Results contain no presentation or credentials.
func (s AdminAuthenticationService) Authenticate(ctx context.Context, input auth.AdminSubmission, session *ASPNETSession, clientIP string) (AdminLoginResult, error) {
	return s.authenticate(ctx, input, session, clientIP, false)
}

// AuthenticateNative publishes native authority only after the complete
// original login sequence. It owns the request lock, including finalization.
func (s AdminAuthenticationService) AuthenticateNative(ctx context.Context, input auth.AdminSubmission, session *ASPNETSession, clientIP string) (AdminLoginResult, error) {
	return s.authenticate(ctx, input, session, clientIP, true)
}

func (s AdminAuthenticationService) authenticate(ctx context.Context, input auth.AdminSubmission, session *ASPNETSession, clientIP string, native bool) (AdminLoginResult, error) {
	if session == nil || session.store == nil || !native && (s.Accounts == nil || s.Menus == nil || s.Settings == nil) {
		return AdminLoginResult{}, ErrAdminAuthenticationDependencies
	}
	defer session.LockRequest()()
	var generation string
	if native {
		var err error
		generation, err = nativeAdminBeginLoginAttempt(session)
		if err != nil {
			return AdminLoginResult{}, err
		}
	} else {
		nativeAdminClearLoginProof(session)
	}
	if s.Accounts == nil || s.Menus == nil || s.Settings == nil {
		return AdminLoginResult{}, ErrAdminAuthenticationDependencies
	}
	return s.authenticateLocked(ctx, input, session, clientIP, generation)
}

func (s AdminAuthenticationService) authenticateLocked(ctx context.Context, input auth.AdminSubmission, session *ASPNETSession, clientIP, generation string) (AdminLoginResult, error) {
	result := func(outcome AdminLoginOutcome) (AdminLoginResult, error) {
		return AdminLoginResult{Outcome: outcome}, nil
	}
	if input.Action.String() != "login" {
		return result(AdminLoginNotSubmitted)
	}
	policy, err := s.policy()
	if err != nil {
		return AdminLoginResult{}, err
	}
	account, err := s.Accounts.FindAdminByName(ctx, input.Username.String())
	if err != nil {
		return AdminLoginResult{}, err
	}
	if account == nil {
		return result(AdminLoginUnknownAccount)
	}
	if !legacy.AdminPasswordMatches(account.Password, input.Password.String()) {
		return result(AdminLoginPasswordRejected)
	}
	if account.Profile == nil {
		return AdminLoginResult{}, errors.New("admin profile is missing")
	}
	model := account.Profile
	if account.LockUser == 1 || model.LockUser == 1 || model.SiteID < 300 && !policy.templateSiteLogin {
		return result(AdminLoginAccountLocked)
	}
	if model.ManagerLevel == "00" && policy.masterCode != "" {
		if input.CheckCode.String() != policy.masterCode {
			return result(AdminLoginCaptchaRejected)
		}
	} else if !policy.skipSessionCaptcha {
		savedCode, hasCode := session.GetString("CheckCode")
		var saved legacy.Text
		if hasCode {
			saved = legacy.TextFromString(savedCode)
		}
		matches, err := auth.AdminCaptchaMatches(input.CheckCode, legacy.Text{}, saved)
		if err != nil {
			return AdminLoginResult{}, err
		}
		if !matches {
			return result(AdminLoginCaptchaRejected)
		}
	}
	if !setAdminSession(session, model) {
		return AdminLoginResult{}, errors.New("admin session write failed")
	}
	// Preserve the existing mutation order, including partial state on errors.
	digest := model.SIDTimeOut
	if digest == "" {
		digest, err = legacy.WAPSessionDigest(model.UserID, model.Password)
		if err != nil {
			return AdminLoginResult{}, err
		}
		if err = s.Accounts.SetUserSID(ctx, model.SiteID, model.UserID, digest); err != nil {
			return AdminLoginResult{}, err
		}
	}
	token, err := legacy.EncodeSIDPayload(strconv.FormatInt(model.SiteID, 10) + "_888_" + strconv.FormatInt(model.UserID, 10) + "_0_" + digest)
	if err != nil {
		return AdminLoginResult{}, err
	}
	if !session.SetString("Cache:SID", token+"-2-0-0-0-320") {
		return AdminLoginResult{}, errors.New("admin SID write failed")
	}
	logName := model.Username
	if model.UserID != model.SiteID {
		owner, ownerErr := s.Accounts.FindAdminByID(ctx, model.SiteID)
		if ownerErr != nil {
			return AdminLoginResult{}, ownerErr
		}
		if owner == nil || owner.Profile == nil {
			return AdminLoginResult{}, errors.New("site owner profile is missing")
		}
		if !setAdminOwnerSession(session, owner.Profile, model.IsCheckSite) {
			return AdminLoginResult{}, errors.New("site owner session write failed")
		}
		logName = owner.Profile.Username
		if owner.Profile.LockUser == 1 || owner.Profile.SiteID < 300 && !policy.templateSiteLogin {
			session.SetString("Cache:UserID", "")
			session.SetString("Cache:UserName", "")
			session.SetString("Cache:ManagerLvl", "")
			return result(AdminLoginSiteLocked)
		}
	}
	if policy.recordLog {
		if err := s.Accounts.RecordAdminLogin(ctx, model.SiteID, model.UserID, logName, clientIP); err != nil {
			return AdminLoginResult{}, err
		}
	}
	var menu *auth.NativeAdminMenu
	if model.UserID != model.SiteID {
		menu, err = s.Menus.LoadNativeAdminMenu(ctx, model.SiteID, model.UserID)
		if err != nil {
			return AdminLoginResult{}, err
		}
		if menu != nil && (menu.ID <= 0 || menu.SiteID != model.SiteID || !strings.Contains(menu.UserIDs, ","+strconv.FormatInt(model.UserID, 10)+",")) {
			return AdminLoginResult{}, errors.New("admin menu assignment does not match identity")
		}
	}
	if !session.SetAdminMenu(menu) {
		return AdminLoginResult{}, errors.New("admin menu session write failed")
	}
	if generation != "" {
		if err := nativeAdminPublishLoginProof(session, generation, model.SiteID, model.UserID, model.ManagerLevel, token+"-2-0-0-0-320"); err != nil {
			return AdminLoginResult{}, err
		}
	}
	return AdminLoginResult{Outcome: AdminLoginAuthenticated, SiteID: model.SiteID, UserID: model.UserID}, nil
}

type adminAuthenticationPolicy struct {
	masterCode                                       string
	templateSiteLogin, skipSessionCaptcha, recordLog bool
}

func (s AdminAuthenticationService) policy() (adminAuthenticationPolicy, error) {
	var values [4]string
	for i, name := range []string{"KL_CHECKCODE", "KL_ModelSite_Close_Login", "KL_WEB_RegUser_CheckCode", "KL_CLOSE_LOG_INFO"} {
		value, err := s.Settings.GetAppString(legacy.TextFromString(name))
		if err != nil {
			return adminAuthenticationPolicy{}, err
		}
		values[i] = value.String()
	}
	return adminAuthenticationPolicy{
		masterCode: values[0], templateSiteLogin: values[1] == "1",
		skipSessionCaptcha: values[2] == "1", recordLog: values[3] == "0",
	}, nil
}
