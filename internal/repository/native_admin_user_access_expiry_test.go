package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeExpiryTestSnapshot(t *testing.T, user, site int64, raw sql.NullString) NativeAdminUserAccessExpirySnapshot {
	t.Helper()
	s, err := nativeAdminUserAccessExpirySnapshot(user, site, sql.NullString{String: "9007199254740993", Valid: true}, raw)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func nativeExpiryTestNow(t *testing.T, text string) legacy.CLRDateTimeValue {
	t.Helper()
	date, err := time.Parse("2006-01-02 15:04:05.9999999", text)
	if err != nil {
		t.Fatal(err)
	}
	return legacy.CLRDateTimeValue{Ticks: date.Unix()*10000000 + 621355968000000000 + int64(date.Nanosecond()/100), Kind: 2}
}

func TestNativeAdminUserAccessExpiryRawNULLCivilAndWEBSeconds(t *testing.T) {
	for _, raw := range []sql.NullString{{}, {String: "0001-01-01 00:00:00", Valid: true}, {String: "0001-01-01 00:00:00.001", Valid: true}, {String: "2026-11-17 00:00:00.999", Valid: true}, {String: "1991-04-14 02:30:00.007", Valid: true}, {String: "9999-12-31 23:59:59.999", Valid: true}} {
		s := nativeExpiryTestSnapshot(t, 71, 7, raw)
		if s.RawEndTime != raw || (s.HelperEndTime == nil) != (!raw.Valid) {
			t.Fatal("NULL/raw precision lost", s, raw)
		}
		if s.HelperEndTime != nil && s.HelperEndTime.Ticks%10000000 != 0 {
			t.Fatal("WEB ToString fraction was not removed", s)
		}
		if raw.Valid {
			want := nativeExpiryTestNow(t, raw.String[:19])
			want.Kind = 0
			if *s.HelperEndTime != want {
				t.Fatal("civil gap was normalized or instant converted", s, want)
			}
		}
		copy := s.Clone()
		if s.HelperEndTime != nil {
			s.HelperEndTime.Ticks++
			if copy.HelperEndTime.Ticks == s.HelperEndTime.Ticks {
				t.Fatal("snapshot buffer aliases")
			}
		}
	}
	for _, text := range []string{"", "0000-00-00 00:00:00", "2026-02-29 00:00:00", "2026-11-17T00:00:00", "2026-11-17 00:00:00.", "2026-11-17 00:00:00.0001", "2026-11-17 00:00:60", "2026-11-17 00:00:00.abc", "2026-11-17 00:00:00+08:00"} {
		if _, err := nativeAdminUserAccessExpirySnapshot(71, 7, sql.NullString{}, sql.NullString{String: text, Valid: true}); err == nil {
			t.Fatal("invalid current DATETIME(3) accepted", text)
		}
	}
}

func TestNativeAdminUserAccessExpiryLatestRoundedBranchAndNoClockShortcuts(t *testing.T) {
	for _, c := range []struct {
		name, end, now string
		days           int64
		clear          bool
	}{
		{"half-future", "2026-11-17 00:00:00.999", "2026-11-16 12:00:00", 1, false},
		{"half-future-clock-ms", "2026-11-17 00:00:00.999", "2026-11-16 12:00:00.001", 0, true},
		{"future-under-half", "2026-11-16 23:59:59.999", "2026-11-16 12:00:00", 0, true},
		{"past-half", "2026-11-16 00:00:00.999", "2026-11-16 12:00:00", -1, true},
		{"one-and-half", "2026-11-18 00:00:00.007", "2026-11-16 12:00:00", 2, false},
		{"signed-past", "2026-11-15 00:00:00.007", "2026-11-16 12:00:00", -2, true},
		{"ticks-range", "9999-12-31 23:59:59.999", "0001-01-01 00:00:00", 3652059, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := nativeExpiryTestSnapshot(t, 71, 7, sql.NullString{String: c.end, Valid: true})
			calls := 0
			p, err := PlanNativeAdminUserAccessExpiry(s, func() (legacy.CLRDateTimeValue, error) { calls++; return nativeExpiryTestNow(t, c.now), nil })
			label := " \u8fd8\u6709:"
			if c.clear {
				label = " \u5df2\u8fc7:"
			}
			want := "\u6709\u6548\u671f\u81f3:" + c.end[:10] + label + fmt.Sprint(c.days) + "\u5929"
			if err != nil || p.Unlimited || p.RequiresClear != c.clear || p.RoundedDays != c.days || p.Text != want || calls != 1 {
				t.Fatal(p, want, calls, err)
			}
		})
	}
	for _, c := range []struct {
		user, site int64
		raw        sql.NullString
	}{{7, 7, sql.NullString{String: "2020-01-01 00:00:00.999", Valid: true}}, {71, 7, sql.NullString{}}, {71, 7, sql.NullString{String: "0001-01-01 00:00:00.001", Valid: true}}} {
		p, err := PlanNativeAdminUserAccessExpiry(nativeExpiryTestSnapshot(t, c.user, c.site, c.raw), nil)
		if err != nil || !p.Unlimited || p.RequiresClear || p.Text != "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650" {
			t.Fatal("unlimited invented clock/effect", p, err)
		}
	}
	finite := nativeExpiryTestSnapshot(t, 71, 7, sql.NullString{String: "2026-11-17 00:00:00", Valid: true})
	if _, err := PlanNativeAdminUserAccessExpiry(finite, nil); !errors.Is(err, ErrNativeAdminUserAccessExpiryDependency) {
		t.Fatal(err)
	}
	if _, err := PlanNativeAdminUserAccessExpiry(finite, func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{Kind: 3}, nil }); err == nil {
		t.Fatal("invalid clock Kind accepted")
	}
	finite.HelperEndTime.Ticks++
	if _, err := PlanNativeAdminUserAccessExpiry(finite, nil); !errors.Is(err, ErrNativeAdminUserAccessExpiryConflict) {
		t.Fatal("raw/helper mismatch accepted", err)
	}
}

func TestNativeAdminUserAccessExpiryDirectDTOUsesExistingProjectionAndSearchSQL(t *testing.T) {
	for _, raw := range []any{nil, "2026-11-17 00:00:00.007", "1991-04-14 02:30:00.999"} {
		values := nativeDirectUsersTestRow(71)
		values[14] = raw
		cells := make([]sql.NullString, len(values))
		for i, value := range values {
			if value != nil {
				cells[i] = sql.NullString{String: fmt.Sprint(value), Valid: true}
			}
		}
		user, err := nativeAdminDirectUsersDecode(cells, AdminUserSearch{SiteID: 7}, nil)
		if err != nil || user.AccessExpiry == nil || user.AccessExpiry.RawEndTime != cells[14] || user.AccessExpiry.Identity != cells[13] || user.AccessExpiry.UserID != 71 || user.AccessExpiry.SiteID != 7 {
			t.Fatal("actual selected raw cell not projected", user, err)
		}
		if raw != nil && user.Values["endTime"] != fmt.Sprint(raw)[:19] {
			t.Fatal("WEB seconds are not separate from CAS precision", user)
		}
		if raw == nil {
			if _, ok := user.Values["endTime"]; ok {
				t.Fatal("NULL became empty date")
			}
		}
	}
	expired, remaining := int64(0), int64(1)
	where, args, err := adminUserSearchSQL(AdminUserSearch{SiteID: 7, ExpiredDays: &expired, RemainingDays: &remaining, QQ: "00123"}, nil)
	if err != nil || !strings.Contains(where, "DATEDIFF(CURRENT_DATE,u.endTime)=?") || !strings.Contains(where, "DATEDIFF(u.endTime,CURRENT_DATE)=?") || !strings.Contains(where, "u.aihao LIKE ?") || len(args) != 4 || args[1] != "%00123" || args[2] != expired || args[3] != remaining {
		t.Fatal("f0 helper replaced original day-boundary/QQ search", where, args, err)
	}
}
