package httpapp

import (
	"time"

	"kelin-go/internal/legacy"
)

// These inputs already hold DateTime.Now or stored DateTime calendar fields.
// DateTime subtraction ignores Kind and offsets; do not convert them again.
func nativeClanCivilDateTime(date time.Time, kind int32) (legacy.CLRDateTimeValue, error) {
	if date.Year() < 1 || date.Year() > 9999 {
		return legacy.CLRDateTimeValue{}, legacy.ErrLegacyDateRange
	}
	civil := time.Date(date.Year(), date.Month(), date.Day(), date.Hour(), date.Minute(), date.Second(), 0, time.UTC)
	value := legacy.CLRDateTimeValue{
		Ticks: (civil.Unix()+62135596800)*10000000 + int64(date.Nanosecond()/100),
		Kind:  kind,
	}
	return value, value.Validate()
}
