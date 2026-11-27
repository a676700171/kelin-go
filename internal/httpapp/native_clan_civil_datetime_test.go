package httpapp

import (
	"errors"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestNativeClanCivilDateTimeIgnoresLocationAndKind(t *testing.T) {
	zones := []*time.Location{time.UTC, time.Local, legacy.Shanghai(), time.FixedZone("db", 0), time.FixedZone("east", 14*3600), time.FixedZone("west", -12*3600)}
	var expected int64
	for i, zone := range zones {
		date := time.Date(2026, 11, 20, 1, 2, 3, 123456789, zone)
		for kind := int32(0); kind <= 2; kind++ {
			got, err := nativeClanCivilDateTime(date, kind)
			if err != nil {
				t.Fatalf("zone=%s kind=%d: %v", zone, kind, err)
			}
			if i == 0 && kind == 0 {
				expected = got.Ticks
			}
			if got.Ticks != expected || got.Kind != kind || got.Ticks%10000000 != 1234567 {
				t.Fatalf("zone=%s kind=%d: %+v want ticks=%d", zone, kind, got, expected)
			}
		}
	}
}

func TestNativeClanCivilDateTimeFullRangeAndValidation(t *testing.T) {
	min := time.Date(1, 1, 1, 0, 0, 0, 0, time.FixedZone("east", 14*3600))
	max := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.FixedZone("west", -12*3600))
	for _, tc := range []struct {
		date time.Time
		want int64
	}{{min, 0}, {max, legacy.CLRDateTimeMaxTicks}} {
		got, err := nativeClanCivilDateTime(tc.date, 0)
		if err != nil || got.Ticks != tc.want {
			t.Fatalf("date=%v: %+v %v want=%d", tc.date, got, err, tc.want)
		}
	}
	for _, year := range []int{0, 10000} {
		if _, err := nativeClanCivilDateTime(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), 0); !errors.Is(err, legacy.ErrLegacyDateRange) {
			t.Fatalf("year=%d: %v", year, err)
		}
	}
	for _, kind := range []int32{-1, 3} {
		if _, err := nativeClanCivilDateTime(min, kind); !errors.Is(err, legacy.ErrCLRDateTimeKind) {
			t.Fatalf("kind=%d: %v", kind, err)
		}
	}
}

func TestNativeClanRobElapsedPreservesCivilTicksAndOriginalG15Split(t *testing.T) {
	base := time.Date(2026, 11, 20, 1, 2, 3, 0, time.FixedZone("db", 0))
	for _, tc := range []struct {
		name    string
		seconds int
		nanos   int
		want    int64
		wantErr bool
	}{
		{"positive-5.9", 5, 900000000, 5, false},
		{"positive-5.9999999", 5, 999999999, 5, false},
		{"subsecond", 0, 900000000, 0, false},
		{"below-one-tick", 0, 99, 0, false},
		{"one-tick-scientific-parse-error", 0, 100, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 11, 20, 1, 2, 3+tc.seconds, tc.nanos, time.FixedZone("business", 8*3600))
			for _, reverse := range []bool{false, true} {
				a, b, want := now, base, tc.want
				if reverse {
					a, b, want = b, a, -want
				}
				got, err := nativeClanRobElapsed(a, b)
				if (err != nil) != tc.wantErr || (!tc.wantErr && got != want) {
					t.Fatalf("reverse=%v: got=%d err=%v want=%d wantErr=%v", reverse, got, err, want, tc.wantErr)
				}
			}
		})
	}
}

func TestNativeClanRobElapsedFullRangeRetainsFrameworkDoubleRounding(t *testing.T) {
	min := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	max := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.FixedZone("west", -12*3600))
	for _, tc := range []struct {
		now, updated time.Time
		want         int64
	}{
		{time.Date(1001, 1, 1, 0, 0, 0, 0, time.UTC), min, 31556908800},
		{max, min, 315537897600},
		{min, max, -315537897600},
	} {
		got, err := nativeClanRobElapsed(tc.now, tc.updated)
		if err != nil || got != tc.want {
			t.Fatalf("now=%v updated=%v: got=%d err=%v want=%d", tc.now, tc.updated, got, err, tc.want)
		}
	}
}

func TestNativeClanCivilRepairDoesNotChangeNowBusinessClock(t *testing.T) {
	instant := time.Date(2026, 11, 20, 1, 2, 3, 456789000, time.UTC)
	s := &NativeClanService{Now: func() time.Time { return instant }}
	got, err := s.now()
	want := instant.In(legacy.Shanghai())
	if err != nil || got != want || got.Hour() != 9 {
		t.Fatalf("now=%v err=%v want=%v", got, err, want)
	}
}
