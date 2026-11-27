package auth

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

type NativeMemberUserInfoActionPlan struct {
	NoOp, NeedsProgress, NeedsCompletedCount bool
	Threshold, Money, Experience             legacy.Text
}

// Only the existing pre-mutation viewer cache is used. A missing latest mapper
// marker is not evidence of an old-day no-op and never authorizes a tail read.
func PlanNativeMemberUserInfoAction(site *SiteInfo, viewer *UserInfo, viewerText legacy.Text, now time.Time) (out NativeMemberUserInfoActionPlan, err error) {
	t := legacy.TextFromString
	if slices.Equal(viewerText, t("0")) {
		out.NoOp = true
		return out, nil
	}
	if site == nil || viewer == nil || !viewer.LatestProfileFieldsRead || viewer.SiteID != site.SiteID || viewer.UserID <= 0 || now.IsZero() {
		return out, ErrNativeMemberProfileDisplay
	}
	id, e := legacy.ParseCLRInt64ZhCN(viewerText)
	if e != nil || id != viewer.UserID {
		return out, ErrNativeMemberProfileDisplay
	}
	previous, e := legacy.CLRBusinessDateTime(viewer.ActionTime, 0)
	if e != nil {
		return out, e
	}
	today, e := legacy.CLRBusinessDateTime(now.In(legacy.Shanghai()), 2)
	if e != nil {
		return out, e
	}
	oldDate, e := legacy.FormatCLRMembershipDateZhCN(t("{0:yyyy-MM-dd}"), previous)
	if e != nil {
		return out, e
	}
	newDate, e := legacy.FormatCLRMembershipDateZhCN(t("{0:yyyy-MM-dd}"), today)
	if e != nil {
		return out, e
	}
	if !slices.Equal(oldDate, newDate) {
		out.NoOp = true
		return out, nil
	}
	out.NeedsProgress = true
	if viewer.ActionState != "0" {
		return out, nil
	}
	out.NeedsCompletedCount = true
	parts := strings.Split(site.Version, "|")
	values := [3]legacy.Text{}
	for i := range values {
		values[i] = legacy.Text{}
		if len(parts) > 36+i {
			values[i] = t(parts[36+i])
		}
		if !NativeMemberProfileSourceNumeric(values[i]) {
			values[i] = t("0")
		}
	}
	out.Threshold, out.Money, out.Experience = values[0], values[1], values[2]
	return out, nil
}

func (p NativeMemberUserInfoActionPlan) MatchesCompleted(count int64) bool {
	return p.NeedsCompletedCount && count >= 0 && !slices.Equal(p.Threshold, legacy.TextFromString("0")) && slices.Equal(p.Threshold, legacy.TextFromString(strconv.FormatInt(count, 10)))
}
