package auth

import (
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// NOTRUN here: the parent alone runs formatting, compiler and tests.
func TestNativeMemberProfileSourceNumericLatestInt64Gate(t *testing.T) {
	for _, test := range []struct {
		value string
		want  bool
	}{{"", false}, {" ", false}, {"-0", false}, {" -1 ", false}, {"1e2", false}, {"1.0", false}, {"9223372036854775808", false}, {"0", true}, {"+1", true}, {" 01 ", true}, {"9223372036854775807", true}} {
		if got := NativeMemberProfileSourceNumeric(legacy.TextFromString(test.value)); got != test.want {
			t.Fatal("latest IsNumeric gate differs", test.value, got)
		}
	}
	if NativeMemberProfileSourceNumeric(nil) {
		t.Fatal("null was numeric")
	}
}

func nativeProfileDisplayTestVersion(groups string) string {
	parts := make([]string, 55)
	parts[35] = groups
	return strings.Join(parts, "|")
}

func TestNativeMemberProfileContactsLiteralSelfAndManager(t *testing.T) {
	site := &SiteInfo{SiteID: 1000, Version: nativeProfileDisplayTestVersion("")}
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	for _, test := range []struct {
		viewer, target string
		manager, want  bool
	}{{"1001", "1001", false, true}, {"01001", "1001", false, false}, {"1001", "1002", true, true}, {"0", "1002", false, false}} {
		got, err := NativeMemberProfileContactsVisible(site, nil, legacy.TextFromString(test.viewer), legacy.TextFromString(test.target), test.manager, now)
		if err != nil || got != test.want {
			t.Fatal("literal self/manager disclosure differs", test, got, err)
		}
	}
}

func TestNativeMemberProfileContactsPublicAndExactGroup(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	for _, test := range []struct {
		groups string
		viewer *UserInfo
		want   bool
	}{{"0", nil, true}, {"10", &UserInfo{UserID: 1001, SessionTimeout: 1, EndTime: now.AddDate(0, 0, 2)}, false}, {"1", &UserInfo{UserID: 1001, SessionTimeout: 1, EndTime: now.AddDate(0, 0, 2)}, true}, {"1", nil, false}} {
		got, err := NativeMemberProfileContactsVisible(&SiteInfo{SiteID: 1000, Version: nativeProfileDisplayTestVersion(test.groups)}, test.viewer, legacy.TextFromString("1001"), legacy.TextFromString("1002"), false, now)
		if err != nil || got != test.want {
			t.Fatal("Version35 exact comma group differs", test.groups, got, err)
		}
	}
}

func TestNativeMemberProfileContactsUsesOriginalRoundedDays(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	site := &SiteInfo{SiteID: 1000, Version: nativeProfileDisplayTestVersion("1")}
	for _, test := range []struct {
		remaining time.Duration
		want      bool
	}{{-time.Hour, false}, {time.Hour, false}, {11 * time.Hour, false}, {13 * time.Hour, true}, {25 * time.Hour, true}} {
		viewer := &UserInfo{UserID: 1001, SessionTimeout: 1, EndTime: now.Add(test.remaining)}
		got, err := NativeMemberProfileContactsVisible(site, viewer, legacy.TextFromString("1001"), legacy.TextFromString("1002"), false, now)
		if err != nil || got != test.want {
			t.Fatal("f0 days branch differs", test.remaining, got, err)
		}
	}
}

func TestNativeMemberProfileContactsUnlimitedNumericOverload(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	site := &SiteInfo{SiteID: 1000, Version: nativeProfileDisplayTestVersion("1")}
	// Actual mapper constructor leaves Shanghai civil Year1, not Go UTC zero.
	minimum := NewWAPUserModel().EndTime
	end, err := legacy.CLRBusinessDateTime(minimum, 0)
	if err != nil || end.Ticks != 0 {
		t.Fatal("actual model minimum lost DateTime.MinValue witness", end, err)
	}
	for _, viewer := range []*UserInfo{{UserID: 1001, SessionTimeout: 1, EndTime: minimum}, {UserID: 1000, SessionTimeout: 1, EndTime: now.AddDate(0, 0, -2)}} {
		got, err := NativeMemberProfileContactsVisible(site, viewer, legacy.TextFromString("1001"), legacy.TextFromString("1002"), false, now)
		if err != nil || !got {
			t.Fatal("numeric unlimited overload differs", got, err)
		}
	}
	finite := &UserInfo{UserID: 1001, SessionTimeout: 1, EndTime: minimum.Add(time.Second)}
	if got, err := NativeMemberProfileContactsVisible(site, finite, legacy.TextFromString("1001"), legacy.TextFromString("1002"), false, now); err != nil || got {
		t.Fatal("non-minimum Year1 was widened into unlimited", got, err)
	}
	if _, err := NativeMemberProfileContactsVisible(nil, nil, nil, nil, false, now); err == nil {
		t.Fatal("missing site produced policy")
	}
}
