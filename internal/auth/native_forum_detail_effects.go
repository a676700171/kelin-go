package auth

import (
	"errors"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeForumDetailEffects = errors.New("native forum detail action state is unavailable")

// ActionStateRead proves a real bound member read, including a witnessed DAL
// DBNull -> CLR Year1 mapping. An omitted Go zero date is not that proof.
type NativeForumDetailEffectsInput struct {
	SiteID          int64
	UserIDText      legacy.Text
	ActionNumber    int32
	ActionTime      time.Time
	ActionState     legacy.Text
	ActionStateRead bool
	Now             time.Time
	SiteVersion     legacy.Text
}

type NativeForumDetailRewardPlan struct {
	ThresholdText, MoneyText, ExperienceText legacy.Text
	MoneyDelta, ExperienceDelta              int64
	RequiresCompletedCount                   bool
}

// This checks only the witnessed raw-text reward condition. It is not proof
// that progress, count, reward, bank log, and success-tip providers ran.
func (p NativeForumDetailRewardPlan) MatchesCompletedCount(count int64) (bool, error) {
	if count < 0 {
		return false, ErrNativeForumDetailEffects
	}
	return !slices.Equal(p.ThresholdText, legacy.TextFromString("0")) &&
		slices.Equal(p.ThresholdText, legacy.TextFromString(strconv.FormatInt(count, 10))), nil
}

func (p NativeForumDetailRewardPlan) RequiredStages() []string {
	return []string{"completed-action-count", "conditional-member-money-experience-state", "conditional-bank-log", "conditional-success-tip"}
}

type NativeForumDetailEffectsPlan struct {
	NoOp, RequiresProgress, RequiresRewardPlan bool
	NoOpReason                                 string
	SiteID, UserID                             int64
	ActionNumber                               int32
	Reward                                     *NativeForumDetailRewardPlan
}

func nativeForumDetailEffectsDate(value time.Time) (legacy.Text, error) {
	date, err := legacy.CLRBusinessDateTime(value, 0)
	if err != nil {
		return nil, err
	}
	return legacy.FormatCLRMembershipDateZhCN(legacy.TextFromString("{0:yyyy-MM-dd}"), date)
}

// PlanNativeForumDetailEffects is limited to latest Action_user_doit(3).
// Same-day members always need progress, even with an already rewarded state.
// Version slots 36/37/38 are task configuration, not MoneyRegular slots.
func PlanNativeForumDetailEffects(in NativeForumDetailEffectsInput) (NativeForumDetailEffectsPlan, error) {
	plan := NativeForumDetailEffectsPlan{SiteID: in.SiteID, ActionNumber: in.ActionNumber}
	if in.SiteID <= 0 || in.ActionNumber != 3 || in.UserIDText == nil {
		return NativeForumDetailEffectsPlan{}, ErrNativeForumDetailEffects
	}
	userID, err := legacy.ParseCLRInt64ZhCN(in.UserIDText)
	if err != nil || userID < 0 {
		return NativeForumDetailEffectsPlan{}, ErrNativeForumDetailEffects
	}
	plan.UserID = userID
	if slices.Equal(in.UserIDText, legacy.TextFromString("0")) {
		plan.NoOp, plan.NoOpReason = true, "guest"
		return plan, nil
	}
	if !in.ActionStateRead || in.Now.IsZero() {
		return NativeForumDetailEffectsPlan{}, ErrNativeForumDetailEffects
	}
	previous, err := nativeForumDetailEffectsDate(in.ActionTime)
	if err != nil {
		return NativeForumDetailEffectsPlan{}, err
	}
	today, err := nativeForumDetailEffectsDate(in.Now)
	if err != nil {
		return NativeForumDetailEffectsPlan{}, err
	}
	if !slices.Equal(previous, today) {
		plan.NoOp, plan.NoOpReason = true, "different-action-day"
		return plan, nil
	}
	plan.RequiresProgress = true
	if !slices.Equal(in.ActionState, legacy.TextFromString("0")) {
		return plan, nil
	}
	if in.SiteVersion == nil {
		return NativeForumDetailEffectsPlan{}, ErrNativeForumDetailEffects
	}
	reward := &NativeForumDetailRewardPlan{RequiresCompletedCount: true}
	values := [3]legacy.Text{}
	for index := range values {
		values[index] = nativeForumDetailPart(in.SiteVersion, 36+index)
		numeric, err := legacy.CLRIsNumericZhCN(values[index])
		if err != nil {
			return NativeForumDetailEffectsPlan{}, err
		}
		if !numeric {
			values[index] = legacy.TextFromString("0")
		}
	}
	reward.ThresholdText, reward.MoneyText, reward.ExperienceText = values[0], values[1], values[2]
	reward.MoneyDelta, err = legacy.ParseCLRInt64ZhCN(reward.MoneyText)
	if err != nil {
		return NativeForumDetailEffectsPlan{}, err
	}
	reward.ExperienceDelta, err = legacy.ParseCLRInt64ZhCN(reward.ExperienceText)
	if err != nil {
		return NativeForumDetailEffectsPlan{}, err
	}
	plan.RequiresRewardPlan, plan.Reward = true, reward
	return plan, nil
}
