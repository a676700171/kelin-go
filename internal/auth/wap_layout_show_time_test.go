package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// These are literal SOURCE-derived expectations for the fixed zh-CN Gregorian
// profile in WapTool.cs:5144-5212, not a native execution oracle.
type layoutShowTimeCivilSourceCase struct {
	name, value, now, want string
}

type layoutShowTimeDeltaSourceCase struct {
	name  string
	ticks int64
	want  string
}

func layoutShowTimeCivilFixture(t *testing.T, civil string, kind int32) legacy.CLRDateTimeValue {
	t.Helper()
	date, err := time.Parse("2006-01-02 15:04:05.9999999", civil)
	if err != nil {
		t.Fatalf("civil fixture %q: %v", civil, err)
	}
	// UTC is only a civil-field fixture carrier, not a timezone conversion.
	value := legacy.CLRDateTimeValue{
		Ticks: (date.Unix()+62135596800)*10000000 + int64(date.Nanosecond()/100),
		Kind:  kind,
	}
	if err := value.Validate(); err != nil {
		t.Fatalf("civil fixture %q kind %d: %v", civil, kind, err)
	}
	return value
}

func layoutShowTimeWant(t *testing.T, value, now legacy.CLRDateTimeValue, want string) {
	t.Helper()
	got, err := RenderWAPLayoutShowTime(value, now)
	if err != nil {
		t.Fatalf("RenderWAPLayoutShowTime(%+v, %+v): %v", value, now, err)
	}
	wantText := legacy.TextFromString(want)
	if !reflect.DeepEqual(got, wantText) {
		t.Fatalf("value=%+v now=%+v: got UTF16 %v (%q), want %v (%q)", value, now, got, got.String(), wantText, want)
	}
}

func layoutShowTimeCivilCases(t *testing.T, cases []layoutShowTimeCivilSourceCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			value := layoutShowTimeCivilFixture(t, tc.value, 0)
			now := layoutShowTimeCivilFixture(t, tc.now, 0)
			layoutShowTimeWant(t, value, now, tc.want)
		})
	}
}

func layoutShowTimeDeltaCases(t *testing.T, cases []layoutShowTimeDeltaSourceCase) {
	t.Helper()
	now := layoutShowTimeCivilFixture(t, "2026-11-08 12:00:00", 0)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			value := now
			value.Ticks -= tc.ticks
			layoutShowTimeWant(t, value, now, tc.want)
		})
	}
}

func TestWAPLayoutShowTimeSourceSeconds(t *testing.T) {
	layoutShowTimeDeltaCases(t, []layoutShowTimeDeltaSourceCase{
		{"zero", 0, "0\u79d2\u524d"},
		{"one_tick", 1, "0\u79d2\u524d"},
		{"half_second_minus_tick", 4_999_999, "0\u79d2\u524d"},
		{"half_second", 5_000_000, "1\u79d2\u524d"},
		{"half_second_plus_tick", 5_000_001, "1\u79d2\u524d"},
		{"one_and_half_seconds_minus_tick", 14_999_999, "1\u79d2\u524d"},
		{"one_and_half_seconds", 15_000_000, "2\u79d2\u524d"},
		{"one_and_half_seconds_plus_tick", 15_000_001, "2\u79d2\u524d"},
		{"fifty_nine_and_half_minus_tick", 594_999_999, "59\u79d2\u524d"},
		{"fifty_nine_and_half", 595_000_000, "60\u79d2\u524d"},
		{"fifty_nine_and_half_plus_tick", 595_000_001, "60\u79d2\u524d"},
		{"minute_minus_tick_keeps_seconds", 599_999_999, "60\u79d2\u524d"},
	})
}

func TestWAPLayoutShowTimeSourceMinutes(t *testing.T) {
	layoutShowTimeDeltaCases(t, []layoutShowTimeDeltaSourceCase{
		{"exact_minute", 600_000_000, "1\u5206\u949f\u524d"},
		{"minute_plus_tick", 600_000_001, "1\u5206\u949f\u524d"},
		{"one_and_half_minutes_minus_tick", 899_999_999, "1\u5206\u949f\u524d"},
		{"one_and_half_minutes", 900_000_000, "2\u5206\u949f\u524d"},
		{"one_and_half_minutes_plus_tick", 900_000_001, "2\u5206\u949f\u524d"},
		{"fifteen_minutes", 9_000_000_000, "15\u5206\u949f\u524d"},
		{"fifty_nine_minutes", 35_400_000_000, "59\u5206\u949f\u524d"},
		{"fifty_nine_and_half_minutes_minus_tick", 35_699_999_999, "59\u5206\u949f\u524d"},
		{"fifty_nine_and_half_minutes", 35_700_000_000, "60\u5206\u949f\u524d"},
		{"fifty_nine_and_half_minutes_plus_tick", 35_700_000_001, "60\u5206\u949f\u524d"},
		{"hour_minus_tick_keeps_minutes", 35_999_999_999, "60\u5206\u949f\u524d"},
	})
}

func TestWAPLayoutShowTimeSourceHours(t *testing.T) {
	layoutShowTimeDeltaCases(t, []layoutShowTimeDeltaSourceCase{
		{"exact_hour_falls_through", 36_000_000_000, "\u4eca\u5929 \u4e0a\u5348"},
		{"hour_plus_tick", 36_000_000_001, "1\u5c0f\u65f6\u524d"},
		{"one_and_half_hours_minus_tick", 53_999_999_999, "1\u5c0f\u65f6\u524d"},
		{"one_and_half_hours", 54_000_000_000, "2\u5c0f\u65f6\u524d"},
		{"one_and_half_hours_plus_tick", 54_000_000_001, "2\u5c0f\u65f6\u524d"},
		{"two_hours", 72_000_000_000, "2\u5c0f\u65f6\u524d"},
		{"two_and_half_hours_minus_tick", 89_999_999_999, "2\u5c0f\u65f6\u524d"},
		{"two_and_half_hours", 90_000_000_000, "3\u5c0f\u65f6\u524d"},
		{"two_and_half_hours_plus_tick", 90_000_000_001, "3\u5c0f\u65f6\u524d"},
		{"three_hours", 108_000_000_000, "3\u5c0f\u65f6\u524d"},
		{"twelve_hours", 432_000_000_000, "12\u5c0f\u65f6\u524d"},
	})
}

func TestWAPLayoutShowTimeSourceExactHourPeriods(t *testing.T) {
	layoutShowTimeCivilCases(t, []layoutShowTimeCivilSourceCase{
		{"midnight", "2026-11-08 00:00:00", "2026-11-08 01:00:00", "\u4eca\u5929 \u5348\u591c"},
		{"early_morning", "2026-11-08 04:00:00", "2026-11-08 05:00:00", "\u4eca\u5929 \u65e9\u4e0a"},
		{"morning", "2026-11-08 08:00:00", "2026-11-08 09:00:00", "\u4eca\u5929 \u4e0a\u5348"},
		{"noon", "2026-11-08 12:00:00", "2026-11-08 13:00:00", "\u4eca\u5929 \u4e2d\u5348"},
		{"afternoon", "2026-11-08 14:00:00", "2026-11-08 15:00:00", "\u4eca\u5929 \u4e0b\u5348"},
		{"evening", "2026-11-08 18:00:00", "2026-11-08 19:00:00", "\u4eca\u5929 \u665a\u4e0a"},
	})
}

func TestWAPLayoutShowTimeSourceYesterdayPeriods(t *testing.T) {
	layoutShowTimeCivilCases(t, []layoutShowTimeCivilSourceCase{
		{"day_start", "2026-11-07 00:00:00", "2026-11-08 12:00:00", "\u6628\u5929 \u5348\u591c"},
		{"four_minus_tick", "2026-11-07 03:59:59.9999999", "2026-11-08 12:00:00", "\u6628\u5929 \u5348\u591c"},
		{"four", "2026-11-07 04:00:00", "2026-11-08 12:00:00", "\u6628\u5929 \u65e9\u4e0a"},
		{"four_plus_tick", "2026-11-07 04:00:00.0000001", "2026-11-08 12:00:00", "\u6628\u5929 \u65e9\u4e0a"},
		{"eight_minus_tick", "2026-11-07 07:59:59.9999999", "2026-11-08 12:00:00", "\u6628\u5929 \u65e9\u4e0a"},
		{"eight", "2026-11-07 08:00:00", "2026-11-08 12:00:00", "\u6628\u5929 \u4e0a\u5348"},
		{"eight_plus_tick", "2026-11-07 08:00:00.0000001", "2026-11-08 12:00:00", "\u6628\u5929 \u4e0a\u5348"},
		{"twelve_minus_tick", "2026-11-07 11:59:59.9999999", "2026-11-08 12:00:00", "\u6628\u5929 \u4e0a\u5348"},
		{"twelve", "2026-11-07 12:00:00", "2026-11-08 12:00:00", "\u6628\u5929 \u4e2d\u5348"},
		{"twelve_plus_tick", "2026-11-07 12:00:00.0000001", "2026-11-08 12:00:00", "\u6628\u5929 \u4e2d\u5348"},
		{"fourteen_minus_tick", "2026-11-07 13:59:59.9999999", "2026-11-08 12:00:00", "\u6628\u5929 \u4e2d\u5348"},
		{"fourteen", "2026-11-07 14:00:00", "2026-11-08 12:00:00", "\u6628\u5929 \u4e0b\u5348"},
		{"fourteen_plus_tick", "2026-11-07 14:00:00.0000001", "2026-11-08 12:00:00", "\u6628\u5929 \u4e0b\u5348"},
		{"eighteen_minus_tick", "2026-11-07 17:59:59.9999999", "2026-11-08 12:00:00", "\u6628\u5929 \u4e0b\u5348"},
		{"eighteen", "2026-11-07 18:00:00", "2026-11-08 12:00:00", "\u6628\u5929 \u665a\u4e0a"},
		{"eighteen_plus_tick", "2026-11-07 18:00:00.0000001", "2026-11-08 12:00:00", "\u6628\u5929 \u665a\u4e0a"},
		{"twenty_three_minus_tick", "2026-11-07 22:59:59.9999999", "2026-11-08 12:00:00", "\u6628\u5929 \u665a\u4e0a"},
		{"twenty_three", "2026-11-07 23:00:00", "2026-11-08 12:00:00", "\u6628\u5929 \u5348\u591c"},
		{"twenty_three_plus_tick", "2026-11-07 23:00:00.0000001", "2026-11-08 12:00:00", "\u6628\u5929 \u5348\u591c"},
		{"day_end", "2026-11-07 23:59:59.9999999", "2026-11-08 12:00:00", "\u6628\u5929 \u5348\u591c"},
		{"one_tick_crossing_midnight", "2026-11-07 23:59:59.9999999", "2026-11-08 00:00:00", "\u6628\u5929 \u5348\u591c"},
		{"almost_two_elapsed_days_is_yesterday", "2026-11-07 00:00:00", "2026-11-08 23:59:59.9999999", "\u6628\u5929 \u5348\u591c"},
	})
}

func TestWAPLayoutShowTimeSourceCivilDatesAndRange(t *testing.T) {
	layoutShowTimeCivilCases(t, []layoutShowTimeCivilSourceCase{
		{"two_days_concatenates_prefix_and_date", "2026-11-06 12:00:00", "2026-11-08 12:00:00", "\u524d\u592911\u67086\u65e5"},
		{"two_civil_days_just_over_elapsed_day", "2026-11-06 23:59:59.9999999", "2026-11-08 00:00:00", "\u524d\u592911\u67086\u65e5"},
		{"three_days_has_no_prefix", "2026-11-05 12:00:00", "2026-11-08 12:00:00", "11\u67085\u65e5"},
		{"month_day_without_padding", "2026-01-02 12:00:00", "2026-01-05 12:00:00", "1\u67082\u65e5"},
		{"previous_year_two_days", "2025-12-31 23:59:59.9999999", "2026-01-02 00:00:00", "\u524d\u592912\u670831\u65e5"},
		{"previous_year_older", "2025-12-31 12:00:00", "2026-01-03 12:00:00", "12\u670831\u65e5"},
		{"leap_day_two_days", "2024-02-29 12:00:00", "2024-03-02 12:00:00", "\u524d\u59292\u670829\u65e5"},
		{"leap_day_older", "2024-02-29 12:00:00", "2024-03-03 12:00:00", "2\u670829\u65e5"},
		{"non_leap_century", "2100-02-28 12:00:00", "2100-03-02 12:00:00", "\u524d\u59292\u670828\u65e5"},
		{"leap_four_hundred_year", "2000-02-29 12:00:00", "2000-03-02 12:00:00", "\u524d\u59292\u670829\u65e5"},
		{"min_value_equal", "0001-01-01 00:00:00", "0001-01-01 00:00:00", "0\u79d2\u524d"},
		{"max_value_equal", "9999-12-31 23:59:59.9999999", "9999-12-31 23:59:59.9999999", "0\u79d2\u524d"},
		{"min_value_plus_tick", "0001-01-01 00:00:00", "0001-01-01 00:00:00.0000001", "0\u79d2\u524d"},
		{"max_value_minus_tick", "9999-12-31 23:59:59.9999998", "9999-12-31 23:59:59.9999999", "0\u79d2\u524d"},
		{"year_one_two_days", "0001-01-01 00:00:00", "0001-01-03 00:00:00", "\u524d\u59291\u67081\u65e5"},
		{"full_supported_distance", "0001-01-01 00:00:00", "9999-12-31 23:59:59.9999999", "1\u67081\u65e5"},
		{"year_max_two_days", "9999-12-29 12:00:00", "9999-12-31 12:00:00", "\u524d\u592912\u670829\u65e5"},
		{"last_hour_rounding_below_half", "2026-11-08 00:00:00", "2026-11-08 23:29:59.9999999", "23\u5c0f\u65f6\u524d"},
		{"last_hour_rounding_half", "2026-11-08 00:00:00", "2026-11-08 23:30:00", "24\u5c0f\u65f6\u524d"},
		{"same_day_end_can_round_to_twenty_four", "2026-11-08 00:00:00", "2026-11-08 23:59:59.9999999", "24\u5c0f\u65f6\u524d"},
	})
}

func TestWAPLayoutShowTimeSourceFuture(t *testing.T) {
	layoutShowTimeDeltaCases(t, []layoutShowTimeDeltaSourceCase{
		{"future_tick_has_no_negative_zero", -1, "0\u79d2\u524d"},
		{"future_half_minus_tick_has_no_negative_zero", -4_999_999, "0\u79d2\u524d"},
		{"future_half_second_away_from_zero", -5_000_000, "-1\u79d2\u524d"},
		{"future_half_plus_tick", -5_000_001, "-1\u79d2\u524d"},
		{"future_one_and_half_minus_tick", -14_999_999, "-1\u79d2\u524d"},
		{"future_one_and_half", -15_000_000, "-2\u79d2\u524d"},
		{"future_minute_minus_tick_is_seconds", -599_999_999, "-60\u79d2\u524d"},
		{"future_exact_minute_is_seconds", -600_000_000, "-60\u79d2\u524d"},
		{"future_exact_hour_is_seconds", -36_000_000_000, "-3600\u79d2\u524d"},
		{"future_day_end_is_negative_seconds", -431_999_999_999, "-43200\u79d2\u524d"},
	})
	layoutShowTimeCivilCases(t, []layoutShowTimeCivilSourceCase{
		{"future_midnight_leading_space", "2026-11-09 00:00:00", "2026-11-08 12:00:00", " \u5348\u591c"},
		{"future_early_morning_leading_space", "2026-11-09 04:00:00", "2026-11-08 12:00:00", " \u65e9\u4e0a"},
		{"future_morning_leading_space", "2026-11-09 08:00:00", "2026-11-08 12:00:00", " \u4e0a\u5348"},
		{"future_noon_leading_space", "2026-11-09 12:00:00", "2026-11-08 12:00:00", " \u4e2d\u5348"},
		{"future_afternoon_leading_space", "2026-11-09 14:00:00", "2026-11-08 12:00:00", " \u4e0b\u5348"},
		{"future_evening_leading_space", "2026-11-09 18:00:00", "2026-11-08 12:00:00", " \u665a\u4e0a"},
		{"future_twenty_three_leading_space", "2026-11-09 23:00:00", "2026-11-08 12:00:00", " \u5348\u591c"},
		{"future_maximum_date_not_month_day", "9999-12-31 23:59:59.9999999", "0001-01-01 00:00:00", " \u5348\u591c"},
		{"future_minimum_date_tick", "0001-01-01 00:00:00.0000001", "0001-01-01 00:00:00", "0\u79d2\u524d"},
	})
}

func TestWAPLayoutShowTimeSourceCivilKind(t *testing.T) {
	cases := []layoutShowTimeCivilSourceCase{
		{"elapsed_minute", "2026-11-08 11:59:00", "2026-11-08 12:00:00", "1\u5206\u949f\u524d"},
		{"civil_yesterday", "2026-11-07 23:59:59.9999999", "2026-11-08 00:00:00", "\u6628\u5929 \u5348\u591c"},
		{"civil_previous_day", "2026-11-06 23:59:59.9999999", "2026-11-08 00:00:00", "\u524d\u592911\u67086\u65e5"},
		{"civil_future", "2026-11-09 08:00:00", "2026-11-08 12:00:00", " \u4e0a\u5348"},
	}
	for valueKind := int32(0); valueKind <= 2; valueKind++ {
		for nowKind := int32(0); nowKind <= 2; nowKind++ {
			t.Run(fmt.Sprintf("value_%d_now_%d", valueKind, nowKind), func(t *testing.T) {
				for _, tc := range cases {
					value := layoutShowTimeCivilFixture(t, tc.value, valueKind)
					now := layoutShowTimeCivilFixture(t, tc.now, nowKind)
					layoutShowTimeWant(t, value, now, tc.want)
				}
			})
		}
	}
}

func TestWAPLayoutShowTimeAPIValidation(t *testing.T) {
	valid := layoutShowTimeCivilFixture(t, "2026-11-08 12:00:00", 0)
	badTickLow := legacy.CLRDateTimeValue{Ticks: -1}
	badTickHigh := legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks + 1}
	badKindLow := valid
	badKindLow.Kind = -1
	badKindHigh := valid
	badKindHigh.Kind = 3
	badBoth := legacy.CLRDateTimeValue{Ticks: -1, Kind: -1}
	// Invalid CLR values cannot exist in the source API. These cases test the
	// explicit Go validation contract: value first, then now; ticks before Kind.
	cases := []struct {
		name       string
		value, now legacy.CLRDateTimeValue
		want       error
	}{
		{"value_tick_low", badTickLow, valid, legacy.ErrLegacyDateRange},
		{"now_tick_low", valid, badTickLow, legacy.ErrLegacyDateRange},
		{"value_tick_high", badTickHigh, valid, legacy.ErrLegacyDateRange},
		{"now_tick_high", valid, badTickHigh, legacy.ErrLegacyDateRange},
		{"value_kind_low", badKindLow, valid, legacy.ErrCLRDateTimeKind},
		{"now_kind_low", valid, badKindLow, legacy.ErrCLRDateTimeKind},
		{"value_kind_high", badKindHigh, valid, legacy.ErrCLRDateTimeKind},
		{"now_kind_high", valid, badKindHigh, legacy.ErrCLRDateTimeKind},
		{"value_ticks_before_kind", badBoth, valid, legacy.ErrLegacyDateRange},
		{"now_ticks_before_kind", valid, badBoth, legacy.ErrLegacyDateRange},
		{"value_kind_before_now_ticks", badKindHigh, badTickLow, legacy.ErrCLRDateTimeKind},
		{"value_ticks_before_now_kind", badTickHigh, badKindLow, legacy.ErrLegacyDateRange},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RenderWAPLayoutShowTime(tc.value, tc.now)
			if !errors.Is(err, tc.want) || got != nil {
				t.Fatalf("got UTF16 %v error %v, want nil and %v", got, err, tc.want)
			}
		})
	}
}
