package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// NOTRUN. Captured SQL string millisecond cases and the independently pinned
// typed parameter 300-Hz helper are separate evidence, not a new UA replay.
func TestNativeMemberUADataRowDateAndPhysicalReadbackAreSeparate(t *testing.T) {
	for _, raw := range []string{"2024-02-29 12:34:56.123", "2024-02-29 12:34:56.123456", "2024-02-29 12:34:56.1234567"} {
		physical, err := nativeLatestUserInfoDate(raw)
		if err != nil || physical.Nanosecond() == 0 {
			t.Fatal("physical date precision was discarded", raw, physical, err)
		}
		projected, err := nativeMemberDataRowDate(raw)
		if err != nil || projected.Nanosecond() != 0 || !projected.Equal(physical.Truncate(time.Second)) {
			t.Fatal("source typed DataRow general format retained fractions", raw, projected, err)
		}
	}
	if _, err := nativeMemberDataRowDate("invalid"); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("source parse failure hidden", err)
	}
}

func TestNativeMemberUASQLDateTimeCapturedMillisecondRounding(t *testing.T) {
	base := time.Date(2020, 2, 29, 12, 34, 0, 0, legacy.Shanghai())
	for _, tc := range []struct{ input, want int }{{0, 0}, {1, 0}, {2, 3}, {3, 3}, {4, 3}, {5, 7}, {6, 7}, {7, 7}, {8, 7}, {9, 10}, {10, 10}, {997, 997}, {998, 997}, {999, 1000}} {
		stored, err := nativeMemberUASQLDateTime(base.Add(time.Duration(tc.input) * time.Millisecond))
		want := base.Add(time.Duration(tc.want) * time.Millisecond)
		if err != nil || !stored.Equal(want) {
			t.Fatal("captured SQL datetime millisecond pattern differs", tc, stored, err)
		}
	}
	rollover := time.Date(2020, 2, 29, 23, 59, 59, 999000000, legacy.Shanghai())
	stored, err := nativeMemberUASQLDateTime(rollover)
	if err != nil || !stored.Equal(time.Date(2020, 3, 1, 0, 0, 0, 0, legacy.Shanghai())) {
		t.Fatal("SQL date rollover differs", stored, err)
	}
}

func TestNativeMemberUASQLDateTimeUsesTypedTicksAndMaxValueClamp(t *testing.T) {
	base := time.Date(2024, 2, 29, 12, 34, 56, 0, legacy.Shanghai())
	for _, tc := range []struct{ ns, wantMS int }{{1666600, 0}, {1666700, 3}, {123456700, 123}, {998333300, 997}, {998333400, 1000}} {
		stored, err := nativeMemberUASQLDateTime(base.Add(time.Duration(tc.ns)))
		if err != nil || !stored.Equal(base.Add(time.Duration(tc.wantMS)*time.Millisecond)) {
			t.Fatal("typed 100-ns/300-Hz boundary differs", tc, stored, err)
		}
	}
	max := time.Date(9999, 12, 31, 23, 59, 59, 999999900, legacy.Shanghai())
	stored, err := nativeMemberUASQLDateTime(max)
	if err != nil || stored.Nanosecond() != 997000000 || stored.Year() != 9999 {
		t.Fatal("exact CLR MaxValue was not specially clamped", stored, err)
	}
	if _, err := nativeMemberUASQLDateTime(max.Add(-100 * time.Nanosecond)); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("preceding MaxValue tick was silently clamped", err)
	}
	if _, err := nativeMemberUASQLDateTime(time.Date(1752, 12, 31, 23, 59, 59, 999000000, legacy.Shanghai())); err == nil {
		t.Fatal("pre-1753 input rounded into SQL range")
	}
}

func TestNativeMemberUANumericLiteralAdmissionIsNotCLRParsing(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int64
	}{{"+0240", 240}, {" \t-00320\r\n", -320}, {"9223372036854775807", 9223372036854775807}, {"-9223372036854775808", -9223372036854775808}} {
		got, err := nativeMemberUASQLIntegerLiteral(legacy.TextFromString(tc.raw), "towidthpx")
		if err != nil || got != tc.want {
			t.Fatal("exact integer literal subset differs", tc, got, err)
		}
	}
	for _, raw := range []string{"240.0", "2.4e2", "9223372036854775808", "1+239", "0xF0", "NULL", "", "+", "1\u00a0", "1_0", "240 OR 1=1"} {
		_, err := nativeMemberUASQLIntegerLiteral(legacy.TextFromString(raw), "towidthpx")
		var pending *NativeMemberUANumericPendingError
		if !errors.Is(err, ErrNativeMemberUANumericPending) || !errors.As(err, &pending) || pending.Field != "towidthpx" || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("unadmitted SQL domain became CLR error/admitted expression", raw, err)
		}
	}
}

func TestNativeMemberUANumericPendingReachesNeitherSQLNorFurtherFilter(t *testing.T) {
	text := legacy.TextFromString
	filter := NativeMemberUAFilter{Key: legacy.Text{}, NameCN: legacy.Text{}, NameEN: legacy.Text{}, Width: text("240.0"), Height: text("bad-height"), OSystem: legacy.Text{}}
	repo := NativeMemberUARepository{}
	count, err := repo.Count(context.Background(), filter)
	var pending *NativeMemberUANumericPendingError
	if count != 0 || !errors.As(err, &pending) || pending.Field != "towidthpx" {
		t.Fatal("width pending order lost or unqualified SQL reached", count, err)
	}
	rows, err := repo.List(context.Background(), filter, 10, 1, 1)
	if rows != nil || !errors.As(err, &pending) {
		t.Fatal("SQL domain pending fabricated rows", rows, err)
	}
	filter.Width = text("240")
	_, _, err = nativeMemberUAWhere(filter)
	if !errors.As(err, &pending) || pending.Field != "toheightpx" {
		t.Fatal("height expression domain not retained", err)
	}
}
