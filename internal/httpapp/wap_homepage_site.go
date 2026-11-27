package httpapp

import (
	"context"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Preserve WapTool's shared static initialization and the DAL constructor's
// separate connection lookup. Do not silently replace a changed InstanceName.
func (f LegacyFlow) wapAdminDomain(ctx context.Context, id int64) (*auth.WAPAdminDomainModel, error) {
	instance, err := f.WAPCache.InstanceName()
	if err != nil {
		return nil, err
	}
	if f.WAPBLL == nil || f.WAPBLL.Resolve == nil {
		return nil, fmt.Errorf("%w: DomainName connection provider", auth.ErrWAPLoadBodyPending)
	}
	connection, err := f.WAPBLL.Resolve(instance)
	if err != nil {
		return nil, err
	}
	if connection == nil || connection.Users.DB == nil {
		return nil, fmt.Errorf("%w: DomainName database", auth.ErrWAPLoadBodyPending)
	}
	return connection.Users.GetWAPAdminDomain(ctx, id)
}

// These callbacks are reusable by UBB isAllowUA/isAllowIP as well as CheckSite.
// They read no WapTool fields: preserve BeforeFieldInit fast paths rather than
// forcing shared initialization at every static method entry.
func (f LegacyFlow) wapMobileAccess() (func(legacy.Text) (bool, error), func(legacy.Text) (bool, error)) {
	access := auth.WAPMobileAccess{
		IndexOf:  auth.NewWAPCultureSteps(f.Culture).IndexOf,
		IPNumber: legacy.WAPIPToNumber,
		Config: func(name string) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, fmt.Errorf("%w: mobile access appSettings", auth.ErrWAPLoadBodyPending)
			}
			return f.WAPSettings.GetAppString(legacy.TextFromString(name))
		},
	}
	return access.AllowUA, access.AllowIP
}

// Bind only the verified nested site check; account, authorization, charging,
// ShowTip and lifecycle callbacks are untouched and must still execute.
func (f LegacyFlow) bindHomepageSite(ctx context.Context, p auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	allowUA, allowIP := f.wapMobileAccess()
	check := auth.WAPSiteCheck{
		IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
		AllowUA: allowUA, AllowIP: allowIP,
		SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
			return legacy.WAPSiteDefault(value, index), nil
		},
		AdminInfo: func(kind legacy.Text) (legacy.Text, error) {
			return auth.GetWAPAdminSuperInfo(kind, func(id int64) (*auth.WAPAdminDomainModel, error) {
				return f.wapAdminDomain(ctx, id)
			})
		},
	}
	p.Body.CheckSite = func(value any, ipUA, userID legacy.Text) (legacy.Text, error) {
		var view *auth.WAPSiteCheckData
		if value != nil {
			model, ok := value.(*auth.WAPUserModel)
			if !ok {
				return nil, fmt.Errorf("%w: complete site user_Model", auth.ErrWAPLoadBodyPending)
			}
			if model != nil {
				view = &auth.WAPSiteCheckData{SiteID: model.SiteID, Valid: model.IsValid, LockUser: model.LockUser,
					ManagerLevel: model.ManagerLevel, Version: model.Version, UAFilter: model.UAFilter,
					Mobile: model.Mobile, Email: model.Email}
			}
		}
		return check.Check(view, ipUA, userID)
	}
	return p
}
