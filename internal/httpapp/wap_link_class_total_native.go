package httpapp

import (
	"context"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeWAPLinkCountRequestValue(request func(legacy.Text) (legacy.Text, error)) func(legacy.Text) (legacy.Text, error) {
	return func(name legacy.Text) (legacy.Text, error) {
		if strings.EqualFold(name.String(), "getTotal") {
			return legacy.Text{}, nil
		}
		return request(name)
	}
}

// Only the result of an unfiltered, same-site class listing can refresh the
// class total. The classid=0 view has no physical class to update.
func (f LegacyFlow) refreshNativeWAPLinkClassTotal(ctx context.Context, frame *auth.WAPLoadBodyState, site, column, key, hidden, toSite legacy.Text, superAdmin bool) error {
	siteID, siteErr := legacy.ParseCLRInt64ZhCN(site)
	classID, classErr := legacy.ParseCLRInt64ZhCN(column)
	if siteErr != nil || siteID <= 0 || classErr != nil || classID < 0 {
		return auth.ErrWAPClassTotalPending
	}
	trimmedKey, err := auth.TrimWAPLinkListText(key)
	if err != nil {
		return err
	}
	trimmedHidden, err := auth.TrimWAPLinkListText(hidden)
	if err != nil {
		return err
	}
	if classID == 0 || len(trimmedKey) != 0 || len(trimmedHidden) != 0 {
		return nil
	}
	if superAdmin {
		filterSiteID, err := legacy.ParseCLRInt64ZhCN(toSite)
		if err != nil || filterSiteID != siteID {
			return nil
		}
	}
	if frame == nil || frame.SIDReadState == nil || frame.Class == nil {
		return auth.ErrWAPClassTotalPending
	}
	frameSiteID, frameSiteErr := legacy.ParseCLRInt64ZhCN(frame.SiteID)
	frameClassID, frameClassErr := legacy.ParseCLRInt64ZhCN(frame.ClassID)
	if frameSiteErr != nil || frameSiteID != siteID || frameClassErr != nil || frameClassID != classID ||
		frame.Class.UserID != siteID || frame.Class.ClassID != classID {
		return auth.ErrWAPClassTotalPending
	}
	if frame.Class.TypePath.String() != "link/index.aspx" || frame.Class.TypeID <= 0 {
		return nil
	}
	if f.WAPCache == nil || f.WAPBLL == nil {
		return auth.ErrWAPClassTotalPending
	}
	return f.WAPBLL.RefreshWAPLinkClassTotal(ctx, f.WAPCache.InstanceName, siteID, classID, frame.Class)
}
