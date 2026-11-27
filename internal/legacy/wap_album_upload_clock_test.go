package legacy

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func albumUploadClockValue(year int, month time.Month, day, hour, minute, second int) CLRDateTimeValue {
	date := time.Date(year, month, day, hour, minute, second, 999999900, time.UTC)
	return CLRDateTimeValue{Ticks: (date.Unix()+62135596800)*10000000 + 9999999, Kind: 2}
}

func TestWAPAlbumUploadClockThreeReadsAndCivilComponents(t *testing.T) {
	for _, item := range []struct {
		name, want string
		values     []CLRDateTimeValue
	}{
		{"ordinary", "2026/11/11/", []CLRDateTimeValue{albumUploadClockValue(2026, 11, 11, 3, 4, 5), albumUploadClockValue(2026, 11, 11, 3, 4, 6), albumUploadClockValue(2026, 11, 11, 3, 4, 7)}},
		{"month-day-year-crossing", "2027/12/01/", []CLRDateTimeValue{albumUploadClockValue(2026, 12, 31, 23, 59, 59), albumUploadClockValue(2027, 1, 1, 0, 0, 0), albumUploadClockValue(2027, 1, 1, 0, 0, 1)}},
		{"separate-year-read", "1/02/29/", []CLRDateTimeValue{albumUploadClockValue(2024, 2, 28, 23, 59, 59), albumUploadClockValue(2024, 2, 29, 0, 0, 0), albumUploadClockValue(1, 1, 1, 0, 0, 0)}},
		{"minimum-year", "1/01/01/", []CLRDateTimeValue{{Kind: 2}, {Kind: 2}, {Kind: 2}}},
	} {
		t.Run(item.name, func(t *testing.T) {
			reads := 0
			got, err := WAPAlbumUploadDatePath(func() (CLRDateTimeValue, error) {
				if reads == len(item.values) {
					t.Fatal("extra clock read")
				}
				value := item.values[reads]
				reads++
				return value, nil
			})
			if err != nil || got.String() != item.want || reads != 3 {
				t.Fatal(got, err, reads)
			}
		})
	}
}

func TestWAPAlbumUploadClockFailureStopsAtRead(t *testing.T) {
	marker := errors.New("controlled clock read failure")
	for _, invalid := range []bool{false, true} {
		for stage := 1; stage <= 3; stage++ {
			t.Run(fmt.Sprintf("invalid-%t/read-%d", invalid, stage), func(t *testing.T) {
				reads := 0
				got, err := WAPAlbumUploadDatePath(func() (CLRDateTimeValue, error) {
					reads++
					if reads == stage {
						if invalid {
							return CLRDateTimeValue{Kind: 3}, nil
						}
						return CLRDateTimeValue{}, marker
					}
					return CLRDateTimeValue{Kind: 2}, nil
				})
				want := marker
				if invalid {
					want = ErrCLRDateTimeKind
				}
				if got != nil || !errors.Is(err, want) || reads != stage {
					t.Fatal("clock prefix changed", got, err, reads)
				}
			})
		}
	}
	if got, err := WAPAlbumUploadDatePath(nil); got != nil || !errors.Is(err, ErrCLRNullString) {
		t.Fatal("nil clock fabricated path", got, err)
	}
}

func TestWAPAlbumUploadClockTextKeepsCivilTime(t *testing.T) {
	for _, item := range []struct {
		hour, minute, second int
		want                 string
	}{{0, 0, 0, "000000"}, {3, 4, 5, "030405"}, {23, 59, 59, "235959"}} {
		for kind := int32(0); kind <= 2; kind++ {
			t.Run(fmt.Sprintf("%s/kind-%d", item.want, kind), func(t *testing.T) {
				value := albumUploadClockValue(2026, 11, 11, item.hour, item.minute, item.second)
				value.Kind = kind
				got, err := WAPAlbumUploadClockText(value)
				if err != nil || got.String() != item.want {
					t.Fatal("HHmmss changed civil time or rounded fraction", got, err)
				}
			})
		}
	}
	if got, err := WAPAlbumUploadClockText(CLRDateTimeValue{Ticks: -1}); got != nil || !errors.Is(err, ErrLegacyDateRange) {
		t.Fatal("invalid date formatted", got, err)
	}
}
