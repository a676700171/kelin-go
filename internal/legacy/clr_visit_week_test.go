package legacy

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestOriginalCLRVisitWeekCompleteCivilGregorianCycle(t *testing.T) {
	weeks, err := os.ReadFile("testdata/csharp_visit_weeks.bin")
	if err != nil || len(weeks) != 146097 || fmt.Sprintf("%x", sha256.Sum256(weeks)) != "3cc25dbefe5799b9d7284d9193af5fc252eb5c5267ad1c9c0cac364a7fe15f6b" {
		t.Fatal("immutable original complete Gregorian evidence changed", err)
	}
	day := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, expected := range weeks {
		value := CLRDateTimeValue{Ticks: (day.Unix() + 62135596800) * 10000000}
		for kind := int32(0); kind <= 2; kind++ {
			value.Kind = kind
			if got, err := CLRVisitWeek(value, 0, 1); err != nil || got != int32(expected) {
				t.Fatal("civil/Kind Gregorian week differs from original", day, kind, got, expected, err)
			}
		}
		day = day.AddDate(0, 0, 1)
	}
}

func TestCLRVisitWeekDoesNotReinterpretCivilTicksAsUTCInstant(t *testing.T) {
	for _, c := range []struct {
		day  time.Time
		week int32
	}{
		{time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), 1},
		{time.Date(9999, 12, 31, 23, 59, 59, 999999900, time.UTC), 53},
		{time.Date(2026, 1, 4, 16, 0, 0, 0, time.UTC), 1},
		{time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), 2},
	} {
		value := CLRDateTimeValue{Ticks: (c.day.Unix()+62135596800)*10000000 + int64(c.day.Nanosecond()/100), Kind: 2}
		if got, err := CLRVisitWeek(value, 0, 1); err != nil || got != c.week {
			t.Fatal("civil date was shifted through Shanghai offset", c, got, err)
		}
	}
	for _, value := range []CLRDateTimeValue{{Ticks: -1}, {Ticks: CLRDateTimeMaxTicks + 1}, {Kind: 3}} {
		if _, err := CLRVisitWeek(value, 0, 1); err == nil {
			t.Fatal("invalid CLR date admitted")
		}
	}
	for _, args := range [][2]int32{{1, 1}, {2, 1}, {0, 0}, {0, 7}, {-1, 1}} {
		if _, err := CLRVisitWeek(CLRDateTimeValue{}, args[0], args[1]); !errors.Is(err, ErrCLRVisitFormatPending) {
			t.Fatal("unwitnessed calendar argument admitted", args, err)
		}
	}
}
