package repository

import (
	"context"
	"time"

	"kelin-go/internal/auth"
)

type NativeMemberRulesRepository struct{ Users Users }

var _ auth.NativeMemberRulesStore = NativeMemberRulesRepository{}

func (r NativeMemberRulesRepository) ReadNativeMemberRulesSite(ctx context.Context, siteID int64, at time.Time) (*auth.WAPUserModel, error) {
	if ctx == nil || siteID <= 0 {
		return nil, auth.ErrNativeMemberRulesSource
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Reuse the actual full original mapper, selected owner's predicate and
	// date-time handling. This adds one existing owner-row lookup, not new SQL.
	site, err := r.Users.GetWAPSiteInfo(ctx, siteID, at)
	if err != nil {
		return nil, err
	}
	if site == nil {
		return nil, auth.ErrNativeMemberRulesSource
	}
	if site.SiteID != siteID || site.UserID != siteID {
		return nil, auth.ErrNativeMemberRulesSource
	}
	return site, nil
}
