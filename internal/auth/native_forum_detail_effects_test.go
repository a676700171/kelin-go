package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeForumDetailEffectsTestInput() NativeForumDetailEffectsInput {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai())
	return NativeForumDetailEffectsInput{SiteID: 1, UserIDText: legacy.TextFromString("4"), ActionNumber: 3,
		ActionTime: now.Add(-time.Hour), ActionState: legacy.TextFromString("0"), ActionStateRead: true,
		Now: now, SiteVersion: legacy.Text{}}
}

func TestNativeForumDetailEffectsNoOpNeedsActualDate(t *testing.T) {
	in := nativeForumDetailEffectsTestInput()
	in.UserIDText, in.ActionStateRead, in.Now = legacy.TextFromString("0"), false, time.Time{}
	got, err := PlanNativeForumDetailEffects(in)
	if err != nil || !got.NoOp || got.NoOpReason != "guest" || got.RequiresProgress || got.Reward != nil {
		t.Fatalf("guest plan=%+v err=%v", got, err)
	}
	in = nativeForumDetailEffectsTestInput()
	in.ActionTime = in.Now.AddDate(0, 0, -1)
	got, err = PlanNativeForumDetailEffects(in)
	if err != nil || !got.NoOp || got.RequiresProgress || got.RequiresRewardPlan {
		t.Fatalf("prior day plan=%+v err=%v", got, err)
	}
	in.ActionTime, in.ActionStateRead = time.Time{}, false
	if _, err := PlanNativeForumDetailEffects(in); !errors.Is(err, ErrNativeForumDetailEffects) {
		t.Fatalf("missing date was treated as original Year1: %v", err)
	}
	// Latest user_DAL.getUserInfo leaves DateTime's constructor Year1 on DBNull.
	// Only the real-read flag permits that witnessed mapping, not missing data.
	in.ActionStateRead = true
	got, err = PlanNativeForumDetailEffects(in)
	if err != nil || !got.NoOp || got.NoOpReason != "different-action-day" {
		t.Fatalf("witnessed DBNull Year1 plan=%+v err=%v", got, err)
	}
}

func TestNativeForumDetailEffectsSameDayAlwaysProgress(t *testing.T) {
	for _, state := range []string{"0", "1", "", "00"} {
		in := nativeForumDetailEffectsTestInput()
		in.ActionState = legacy.TextFromString(state)
		got, err := PlanNativeForumDetailEffects(in)
		if err != nil || got.NoOp || !got.RequiresProgress || got.RequiresRewardPlan != (state == "0") || got.ActionNumber != 3 {
			t.Fatalf("state=%q plan=%+v err=%v", state, got, err)
		}
	}
	in := nativeForumDetailEffectsTestInput()
	in.UserIDText, in.ActionStateRead = legacy.TextFromString("00"), false
	if _, err := PlanNativeForumDetailEffects(in); !errors.Is(err, ErrNativeForumDetailEffects) {
		t.Fatalf("numeric-zero text wrongly bypassed member read: %v", err)
	}
}

func TestNativeForumDetailEffectsRewardRawConditionAndDeltas(t *testing.T) {
	for _, tc := range []struct {
		threshold, money, experience string
		count                        int64
		match                        bool
		wantMoney, wantExperience    int64
	}{
		{"2", "10", "20", 2, true, 10, 20},
		{"02", "10", "20", 2, false, 10, 20},
		{"+2", "10", "20", 2, false, 10, 20},
		{"0", "10", "20", 0, false, 10, 20},
		{"00", "10", "20", 0, false, 10, 20},
		{"1.5", "1.5", "bad", 0, false, 0, 0},
		{"2", "-02", "00", 2, true, -2, 0},
		{"2", "0", "0", 2, true, 0, 0},
	} {
		in := nativeForumDetailEffectsTestInput()
		parts := make([]string, 39)
		parts[36], parts[37], parts[38] = tc.threshold, tc.money, tc.experience
		in.SiteVersion = legacy.TextFromString(strings.Join(parts, "|"))
		got, err := PlanNativeForumDetailEffects(in)
		if err != nil || !got.RequiresProgress || !got.RequiresRewardPlan || got.Reward == nil || !got.Reward.RequiresCompletedCount {
			t.Fatalf("input=%+v plan=%+v err=%v", tc, got, err)
		}
		match, err := got.Reward.MatchesCompletedCount(tc.count)
		if err != nil || match != tc.match || got.Reward.MoneyDelta != tc.wantMoney || got.Reward.ExperienceDelta != tc.wantExperience {
			t.Fatalf("input=%+v reward=%+v match=%v err=%v", tc, got.Reward, match, err)
		}
		if tc.money == "-02" && got.Reward.MoneyText.String() != "-02" {
			t.Fatal("original bank-log delta text was normalized away")
		}
		want := []string{"completed-action-count", "conditional-member-money-experience-state", "conditional-bank-log", "conditional-success-tip"}
		if !reflect.DeepEqual(got.Reward.RequiredStages(), want) {
			t.Fatalf("stages=%v", got.Reward.RequiredStages())
		}
	}
}

func TestNativeForumDetailEffectsMissingDependencies(t *testing.T) {
	for _, edit := range []func(*NativeForumDetailEffectsInput){
		func(in *NativeForumDetailEffectsInput) { in.ActionStateRead = false },
		func(in *NativeForumDetailEffectsInput) { in.Now = time.Time{} },
		func(in *NativeForumDetailEffectsInput) { in.SiteVersion = nil },
		func(in *NativeForumDetailEffectsInput) { in.ActionNumber = 4 },
		func(in *NativeForumDetailEffectsInput) { in.SiteID = 0 },
		func(in *NativeForumDetailEffectsInput) { in.UserIDText = nil },
	} {
		in := nativeForumDetailEffectsTestInput()
		edit(&in)
		if _, err := PlanNativeForumDetailEffects(in); !errors.Is(err, ErrNativeForumDetailEffects) {
			t.Fatalf("missing dependency err=%v", err)
		}
	}
	if _, err := (NativeForumDetailRewardPlan{}).MatchesCompletedCount(-1); !errors.Is(err, ErrNativeForumDetailEffects) {
		t.Fatalf("invalid count=%v", err)
	}
}
