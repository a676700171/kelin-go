package legacy

import (
	"testing"
	"time"
)

func TestNativeIdentityIconClockUsesFourDigitYearAnd24Hour(t *testing.T) {
	for _, hour := range []int{0, 1, 12, 23} {
		value, err := CLRBusinessDateTime(time.Date(2026, 11, 19, hour, 2, 3, 0, Shanghai()), 2)
		if err != nil {
			t.Fatal(err)
		}
		out, err := NativeIdentityIconClockText(value)
		if err != nil || out.String() != time.Date(2026, 11, 19, hour, 2, 3, 0, time.UTC).Format("20060102150405") {
			t.Fatal("identity clock was replaced by album/purchase format", hour, out, err)
		}
	}
}

func TestNativeIdentityIconClockRejectsInvalidCLRValue(t *testing.T) {
	if _, err := NativeIdentityIconClockText(CLRDateTimeValue{Ticks: -1}); err == nil {
		t.Fatal("invalid CLR clock formatted")
	}
}
