package legacy

import (
	"errors"
	"time"
)

const CLRDateTimeMaxTicks int64 = 3155378975999999999

var ErrCLRDateTimeKind = errors.New("legacy DateTimeKind is out of range")

// DateTime subtraction/equality use civil ticks, ignoring Kind and UTC offsets.
// This value can represent CLR wall times that are gaps in a timezone database.
type CLRDateTimeValue struct {
	Ticks int64
	Kind  int32
}

func (d CLRDateTimeValue) Validate() error {
	if d.Ticks < 0 || d.Ticks > CLRDateTimeMaxTicks {
		return ErrLegacyDateRange
	}
	if d.Kind < 0 || d.Kind > 2 {
		return ErrCLRDateTimeKind
	}
	return nil
}

func CLRBusinessDateTime(date time.Time, kind int32) (CLRDateTimeValue, error) {
	ticks, err := clrLunarBusinessTicks(date)
	if err != nil {
		return CLRDateTimeValue{}, err
	}
	result := CLRDateTimeValue{Ticks: ticks, Kind: kind}
	return result, result.Validate()
}

// DateTime's full supported range exceeds time.Duration. Subtract ticks first,
// then preserve Framework TimeSpan.TotalDays' multiplication (not division).
func CLRDateTimeTotalDays(end, now CLRDateTimeValue) (float64, error) {
	ticks, err := CLRDateTimeSubtract(end, now)
	if err != nil {
		return 0, err
	}
	return CLRTimeSpanTotalDays(ticks), nil
}

func CLRDateTimeSubtract(end, now CLRDateTimeValue) (int64, error) {
	if err := end.Validate(); err != nil {
		return 0, err
	}
	if err := now.Validate(); err != nil {
		return 0, err
	}
	return end.Ticks - now.Ticks, nil
}

func CLRTimeSpanTotalDays(ticks int64) float64 {
	return float64(ticks) * 1.1574074074074074e-12
}
