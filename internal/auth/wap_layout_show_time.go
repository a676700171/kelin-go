package auth

import (
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

// SOURCE-derived from new-ubb-20261108/WapTool.cs:5144-5212. This profile
// retains the original zh-CN Gregorian date round-trip and Framework f0 leaf.
func RenderWAPLayoutShowTime(value, now legacy.CLRDateTimeValue) (legacy.Text, error) {
	if err := value.Validate(); err != nil {
		return nil, err
	}
	if err := now.Validate(); err != nil {
		return nil, err
	}
	const ticksPerDay int64 = 864000000000
	// Both original parsed dates have time 00:00:01, so their difference is
	// whole civil days. DateTime subtraction ignores Kind, not wall time.
	days := now.Ticks/ticksPerDay - value.Ticks/ticksPerDay
	prefix := ""
	switch days {
	case 0:
		prefix = "\u4eca\u5929"
	case 1:
		prefix = "\u6628\u5929"
	case 2:
		prefix = "\u524d\u5929"
	}
	if days < 2 {
		ticks := now.Ticks - value.Ticks
		minutes := float64(ticks) * 1.6666666666666667e-9
		fixed := func(value float64, suffix string) (legacy.Text, error) {
			text, err := legacy.FormatCLRMembershipDoubleZhCN(value, legacy.TextFromString("f0"))
			if err != nil {
				return nil, err
			}
			return append(text, legacy.TextFromString(suffix)...), nil
		}
		if days == 0 && minutes < 1 {
			return fixed(float64(ticks)*1e-7, "\u79d2\u524d")
		}
		if days == 0 && minutes < 60 && minutes > 0 {
			return fixed(minutes, "\u5206\u949f\u524d")
		}
		if days == 0 && minutes > 60 && minutes < 1440 {
			return fixed(minutes/60, "\u5c0f\u65f6\u524d")
		}
	}
	// Extract civil fields without host timezone conversion or time.Duration,
	// whose range cannot represent the full CLR DateTime subtraction domain.
	date := time.Unix(value.Ticks/10000000-62135596800, value.Ticks%10000000*100).UTC()
	if days >= 2 {
		return legacy.TextFromString(prefix + strconv.Itoa(int(date.Month())) + "\u6708" + strconv.Itoa(date.Day()) + "\u65e5"), nil
	}
	period := "\u5348\u591c"
	switch hour := date.Hour(); {
	case hour >= 4 && hour < 8:
		period = "\u65e9\u4e0a"
	case hour >= 8 && hour < 12:
		period = "\u4e0a\u5348"
	case hour >= 12 && hour < 14:
		period = "\u4e2d\u5348"
	case hour >= 14 && hour < 18:
		period = "\u4e0b\u5348"
	case hour >= 18 && hour < 23:
		period = "\u665a\u4e0a"
	}
	return legacy.TextFromString(prefix + " " + period), nil
}
