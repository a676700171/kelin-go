package httpapp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeAdminOperationServices struct {
	Identity      *auth.NativeAdminOperationIdentity
	Authorization nativeAdminOperationAuthorizer
	Normalize     func(legacy.Text) (legacy.Text, error)
	SiteInfoRequestValue func(legacy.RequestValues, string) (legacy.Text, error)
	Instance      legacy.Text
	MoneyName     string
}

type nativeAdminOperationFactory func(context.Context, int64, int64, *http.Request) (nativeAdminOperationServices, error)

type nativeAdminOperationAccounts interface {
	FindAdminByID(context.Context, int64) (*auth.Account, error)
}

var errNativeAdminOperationAccount = errors.New("native admin operation account or owner is unavailable")

// The target is the server-side Session site. Only the original 00 role may
// operate a different site; ordinary managers must belong to that target.
func loadNativeAdminOperationAccounts(ctx context.Context, accounts nativeAdminOperationAccounts, siteID, userID int64) (*auth.UserModel, *auth.UserModel, bool, error) {
	if accounts == nil || siteID <= 0 || userID <= 0 {
		return nil, nil, false, errNativeAdminOperationAccount
	}
	account, err := accounts.FindAdminByID(ctx, userID)
	if err != nil {
		return nil, nil, false, err
	}
	if account == nil {
		return nil, nil, false, nil
	}
	actor := account.Profile
	if actor == nil || actor.UserID != userID {
		return nil, nil, false, errNativeAdminOperationAccount
	}
	if actor.LockUser == 1 || (actor.ManagerLevel != "00" && actor.ManagerLevel != "01") || (actor.SiteID != siteID && actor.ManagerLevel != "00") {
		return actor, nil, false, nil
	}
	owner := actor
	if actor.UserID != siteID {
		account, err := accounts.FindAdminByID(ctx, siteID)
		if err != nil {
			return nil, nil, false, err
		}
		if account == nil || account.Profile == nil {
			return nil, nil, false, errNativeAdminOperationAccount
		}
		owner = account.Profile
	}
	if owner.UserID != siteID || owner.SiteID != siteID {
		return nil, nil, false, errNativeAdminOperationAccount
	}
	return actor, owner, owner.LockUser != 1, nil
}

func (f LegacyFlow) nativeAdminOperationServices(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
	if f.WAPSettings == nil || f.WAPBLL == nil || f.Users.DB == nil || f.Culture == nil || r == nil {
		return nativeAdminOperationServices{}, auth.ErrNativeAdminOperationDependencies
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil || len(instance) == 0 {
		return nativeAdminOperationServices{}, auth.ErrNativeAdminOperationDependencies
	}
	services, err := newDirectNativeAdminOperationFactory(f.Users, f.WAPSettings, auth.NewWAPCultureSteps(f.Culture), f.clock)(ctx, siteID, userID, r)
	if err != nil {
		return nativeAdminOperationServices{}, err
	}
	services.Instance = instance
	return services, nil
}

func newDirectNativeAdminOperationFactory(accounts nativeAdminOperationAccounts, settings *legacy.AppSettings, matching auth.WAPCultureSteps, now func() time.Time) nativeAdminOperationFactory {
	return func(ctx context.Context, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
		if accounts == nil || settings == nil || matching.IndexOf == nil || now == nil || r == nil {
			return nativeAdminOperationServices{}, auth.ErrNativeAdminOperationDependencies
		}
		return directNativeAdminOperationServices(ctx, accounts, settings, matching, now, siteID, userID, r)
	}
}

func directNativeAdminOperationServices(ctx context.Context, accounts nativeAdminOperationAccounts, settings *legacy.AppSettings, matching auth.WAPCultureSteps, now func() time.Time, siteID, userID int64, r *http.Request) (nativeAdminOperationServices, error) {
	readSetting := func(name string) (legacy.Text, error) { return settings.GetAppString(legacy.TextFromString(name)) }
	patterns, err := readSetting("KL_In")
	if err != nil {
		return nativeAdminOperationServices{}, err
	}
	all, err := readSetting("KL_Filter_All")
	if err != nil {
		return nativeAdminOperationServices{}, err
	}
	code, err := readSetting("KL_CHECKCODE")
	if err != nil {
		return nativeAdminOperationServices{}, err
	}
	disabled, err := readSetting("KL_WAPAdmin_NeedPassWord")
	if err != nil {
		return nativeAdminOperationServices{}, err
	}
	filter := legacy.InputFilter{KLIn: patterns.String(), KLFilterAll: all.String()}
	latest := legacy.NativeMemberInputFilter{KLIn: patterns.String(), KLFilterAll: all.String()}
	services := nativeAdminOperationServices{
		Normalize: func(value legacy.Text) (legacy.Text, error) {
			if value == nil {
				return nil, legacy.ErrCLRNullString
			}
			return filter.WAP(value)
		},
		SiteInfoRequestValue: func(values legacy.RequestValues, name string) (legacy.Text, error) {
			return legacy.NativeMemberRequestValue(values, name, latest)
		},
		Authorization: nativeAdminCookieOperation{
			Gate:    auth.NativeMemberPasswordGate{CheckCode: code, PasswordPromptDisabled: disabled, Now: func() (time.Time, error) { return now().In(legacy.Shanghai()), nil }},
			Request: r, IndexOf: matching.IndexOf,
		},
	}
	actor, owner, allowed, err := loadNativeAdminOperationAccounts(ctx, accounts, siteID, userID)
	if err != nil {
		return nativeAdminOperationServices{}, err
	}
	if actor == nil {
		return services, nil
	}
	services.Identity = &auth.NativeAdminOperationIdentity{
		SiteID: siteID, UserID: userID, ManagerLevel: legacy.TextFromString(actor.ManagerLevel),
		Password: legacy.TextFromString(actor.Password), ClassAdmins: legacy.Text{},
		LockUser: actor.LockUser, ScopeDenied: !allowed,
	}
	if !allowed {
		return services, nil
	}
	filter.HasSite, filter.SiteList, filter.SiteFilter = true, owner.SiteList, owner.CharFilter
	filter.Manager = actor.ManagerLevel == "00" || actor.ManagerLevel == "01"
	// This direct admin scope is already restricted to real 00/01 actors.
	// Resolve both latest boolean checks independently, not from posted roles.
	roleInput := auth.NativeMemberInputRoleInput{UserID: legacy.TextFromString(strconv.FormatInt(userID, 10)),
		URLPath: legacy.TextFromString(r.URL.Path), Member: &auth.NativeMemberInputRoleMember{ManagerLevel: legacy.TextFromString(actor.ManagerLevel)}}
	roleMatching := auth.NativeMemberInputRoleMatching{IndexOf: matching.IndexOf, StartsWith: matching.StartsWith}
	latest.HasSite, latest.SiteList, latest.SiteFilter = true, owner.SiteList, owner.CharFilter
	// Defer these checks to Info input use; constructing services for other
	// admin pages must not gain new culture calls or failure branches.
	services.SiteInfoRequestValue = func(values legacy.RequestValues, name string) (legacy.Text, error) {
		scoped := latest
		var roleErr error
		scoped.Manager04, roleErr = auth.CheckNativeMemberInputRole(legacy.TextFromString("04"), legacy.Text{}, roleInput, roleMatching)
		if roleErr != nil {
			return nil, roleErr
		}
		scoped.Manager01, roleErr = auth.CheckNativeMemberInputRole(legacy.TextFromString("01"), legacy.Text{}, roleInput, roleMatching)
		if roleErr != nil || !scoped.Manager04 || !scoped.Manager01 {
			return nil, errors.Join(auth.ErrNativeAdminOperationDependencies, roleErr)
		}
		return legacy.NativeMemberRequestValue(values, name, scoped)
	}
	services.MoneyName = owner.SiteMoneyName
	return services, nil
}
