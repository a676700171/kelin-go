package auth

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberProfileDisplay = errors.New("native member profile display dependency unavailable")

// Latest WapTool.IsNumeric is an Int64 parse gate that rejects a trimmed minus,
// not a generic CLR numeric predicate. It rejects even -0, decimals and 1e2.
func NativeMemberProfileSourceNumeric(value legacy.Text) bool {
	if len(value) == 0 {
		return false
	}
	trimmed := value.Trim()
	if len(trimmed) != 0 && trimmed[0] == '-' {
		return false
	}
	_, err := legacy.ParseCLRInt64ZhCN(value)
	return err == nil
}

// This controls only QQ/mobile/email. Latest UserInfoMore.aspx exposes money
// and age directly; the old MoreMoneyText/MoreAgeText mask is not called here.
func NativeMemberProfileContactsVisible(site *SiteInfo, viewer *UserInfo, viewerText, targetText legacy.Text, manager bool, now time.Time) (bool, error) {
	if site == nil {
		return false, ErrNativeMemberProfileDisplay
	}
	parts := strings.Split(site.Version, "|")
	right := ""
	if len(parts) > 35 {
		right = parts[35]
	}
	if (viewerText == nil) == (targetText == nil) && slices.Equal(viewerText, targetText) || manager {
		right = "0," + right
	}
	right = "," + right + ","
	if strings.Contains(right, ",0,") {
		return true, nil
	}
	if viewer == nil || !strings.Contains(right, ","+strconv.FormatInt(viewer.SessionTimeout, 10)+",") {
		return false, nil
	}
	end, err := legacy.CLRBusinessDateTime(viewer.EndTime, 0)
	if err != nil {
		return false, err
	}
	days, err := ShowWAPIDEndTime(site.SiteID, viewer.UserID, end, WAPIDEndTimeSteps{
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN, Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRBusinessDateTime(now.In(legacy.Shanghai()), 2)
		},
		FixedText: legacy.FormatCLRMembershipDoubleZhCN, ParseInt64: legacy.ParseCLRInt64ZhCN})
	return days > 0, err
}
