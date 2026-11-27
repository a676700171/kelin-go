package legacy

import "fmt"

// Identity upload uses yyyyMMddHHmmss, unlike the album's HHmmss leaf and
// purchase's twelve-hour yyyyMMddhhmmss leaf.
func NativeIdentityIconClockText(value CLRDateTimeValue) (Text, error) {
	clock, err := visitCivilTime(value)
	if err != nil {
		return nil, err
	}
	return TextFromString(fmt.Sprintf("%04d%02d%02d%02d%02d%02d", clock.Year(), clock.Month(), clock.Day(), clock.Hour(), clock.Minute(), clock.Second())), nil
}
