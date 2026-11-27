package auth

import (
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeUserInfoActionFixture() (*SiteInfo, *UserInfo, time.Time) {
	at := time.Date(2026, 11, 18, 10, 0, 0, 0, legacy.Shanghai())
	values := make([]string, 39)
	values[36], values[37], values[38] = "3", "+005", "007"
	return &SiteInfo{SiteID: 1000, Version: strings.Join(values, "|")}, &UserInfo{UserID: 1001, SiteID: 1000, ActionTime: at, ActionState: "0", LatestProfileFieldsRead: true}, at
}

func TestNativeMemberUserInfoActionGuestIsLiteral(t *testing.T) {
	p, err := PlanNativeMemberUserInfoAction(nil, nil, legacy.TextFromString("0"), time.Time{})
	if err != nil || !p.NoOp || p.NeedsProgress {
		t.Fatal("literal guest touched cached viewer")
	}
	for _, id := range []legacy.Text{nil, legacy.Text{}, legacy.TextFromString("00")} {
		if _, err = PlanNativeMemberUserInfoAction(nil, nil, id, time.Time{}); err == nil {
			t.Fatal("nonliteral guest bypassed dependencies")
		}
	}
}

func TestNativeMemberUserInfoActionMissingLatestMarkerIsNotOldDay(t *testing.T) {
	site, user, at := nativeUserInfoActionFixture()
	user.LatestProfileFieldsRead = false
	user.ActionTime = time.Time{}
	if _, err := PlanNativeMemberUserInfoAction(site, user, legacy.TextFromString("1001"), at); err == nil {
		t.Fatal("old43 cache was accepted as a Year1 no-op")
	}
}

func TestNativeMemberUserInfoActionCachedDateAndState(t *testing.T) {
	site, user, at := nativeUserInfoActionFixture()
	user.ActionTime = time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	p, err := PlanNativeMemberUserInfoAction(site, user, legacy.TextFromString("1001"), at)
	if err != nil || !p.NoOp || p.NeedsProgress {
		t.Fatalf("true constructor Year1 differs: %v", err)
	}
	user.ActionTime, user.ActionState = at, "1"
	p, err = PlanNativeMemberUserInfoAction(site, user, legacy.TextFromString("1001"), at)
	if err != nil || p.NoOp || !p.NeedsProgress || p.NeedsCompletedCount {
		t.Fatalf("same-day rewarded viewer must still progress: %v", err)
	}
}

func TestNativeMemberUserInfoActionRawRewardSlots(t *testing.T) {
	site, user, at := nativeUserInfoActionFixture()
	p, err := PlanNativeMemberUserInfoAction(site, user, legacy.TextFromString("01001"), at)
	if err != nil || !p.NeedsProgress || !p.NeedsCompletedCount || p.Money.String() != "+005" || p.Experience.String() != "007" || !p.MatchesCompleted(3) {
		t.Fatalf("raw reward slot lost: %v", err)
	}
	site.Version = strings.Replace(site.Version, "3|+005|007", "03|+005|007", 1)
	p, err = PlanNativeMemberUserInfoAction(site, user, legacy.TextFromString("1001"), at)
	if err != nil || p.MatchesCompleted(3) {
		t.Fatal("threshold was numerically normalized before literal comparison")
	}
}

func TestNativeMemberUserInfoActionInvalidSlotsBecomeLiteralZero(t *testing.T) {
	site, user, at := nativeUserInfoActionFixture()
	site.Version = strings.Replace(site.Version, "3|+005|007", "-0|1e2|1.5", 1)
	p, err := PlanNativeMemberUserInfoAction(site, user, legacy.TextFromString("1001"), at)
	if err != nil || p.Threshold.String() != "0" || p.Money.String() != "0" || p.Experience.String() != "0" || p.MatchesCompleted(0) {
		t.Fatalf("source IsNumeric fallback differs: %v", err)
	}
}

func TestNativeMemberUserInfoActionWrongViewerFailsClosed(t *testing.T) {
	site, user, at := nativeUserInfoActionFixture()
	for _, id := range []string{"1002", "invalid"} {
		if _, err := PlanNativeMemberUserInfoAction(site, user, legacy.TextFromString(id), at); err == nil {
			t.Fatal("wrong cached viewer admitted")
		}
	}
}
