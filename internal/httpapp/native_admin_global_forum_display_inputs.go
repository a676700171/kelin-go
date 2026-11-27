package httpapp

import (
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

// Query is display text selected under the same request as the SQL filter.
// Direct TextBoxes are not trimmed/filtered; bindData aliases already are.
type NativeAdminGlobalForumQueryPresentation struct {
	SiteID, ClassID, Keyword string
}

// DateTime.Now subtraction uses civil 100ns ticks, not Go's monotonic duration.
// Framework TotalMilliseconds multiplies ticks by 0.0001; Double.ToString uses
// the zh-CN general number format (15 significant digits, decimal point).
func nativeAdminGlobalForumLoadTime(start, end time.Time) (string, error) {
	first, err := legacy.CLRBusinessDateTime(start, 2)
	if err != nil {
		return "", err
	}
	last, err := legacy.CLRBusinessDateTime(end, 2)
	if err != nil {
		return "", err
	}
	ticks, err := legacy.CLRDateTimeSubtract(last, first)
	if err != nil {
		return "", err
	}
	return strconv.FormatFloat(float64(ticks)*0.0001, 'G', 15, 64), nil
}
