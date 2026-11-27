package legacy

import "math"

// WAPDateDiff preserves WapTool.DateDiff's absolute civil tick difference and
// Framework Total* double multiplication followed by Convert.ToInt64 rounding.
// Invalid Go DateTime values are rejected before the original value-type call.
func WAPDateDiff(now, sub CLRDateTimeValue, selector Text) (int64, error) {
	ticks, err := CLRDateTimeSubtract(now, sub)
	if err != nil {
		return 0, err
	}
	if ticks < 0 {
		ticks = -ticks
	}
	var factor float64
	switch selector.String() {
	case "DD":
		factor = 1.1574074074074074e-12
	case "HH":
		factor = 2.7777777777777777e-11
	case "MM":
		factor = 1.6666666666666667e-9
	case "SS":
		factor = 1e-7
	default:
		return 0, nil
	}
	return int64(math.RoundToEven(float64(ticks) * factor)), nil
}
