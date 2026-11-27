package httpapp

import (
	"context"
	"errors"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeBookViewAddTaskStore interface {
	PreflightBookViewAddTaskStore(context.Context) error
	AdvanceBookViewAddAction1(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	CompletedActionCount(context.Context, int64, int64) (int64, error)
	RewardActions(context.Context, int64, int64, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	SaveActionBankLog(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error)
}

type NativeBookViewAddTaskService struct {
	Store NativeBookViewAddTaskStore
	Now   func() time.Time
}

var _ NativeBookViewAddTasks = NativeBookViewAddTaskService{}
var _ NativeBookViewAddTaskStore = repository.NativeMemberUserInfoRepository{}

func nativeBookViewAddTaskPlan(page NativeBookViewAddPage, extras repository.NativeBookViewAddActorExtras, now time.Time) (auth.NativeMemberUserInfoActionPlan, error) {
	if page.Policy.Site == nil || page.Policy.User == nil || extras.SiteID != page.Policy.Site.UserID ||
		extras.UserID != page.Policy.User.UserID || extras.UserID <= 0 {
		return auth.NativeMemberUserInfoActionPlan{}, auth.ErrNativeBookViewAddPending
	}
	viewer := *page.Policy.User
	viewer.ActionTime, viewer.ActionState = extras.ActionTime, extras.ActionState
	return auth.PlanNativeMemberUserInfoAction(page.Policy.Site, &viewer, legacy.TextFromString(strconv.FormatInt(extras.UserID, 10)), now)
}

func (s NativeBookViewAddTaskService) PreflightBookViewAddTask(ctx context.Context, page NativeBookViewAddPage, extras repository.NativeBookViewAddActorExtras) error {
	if ctx == nil || nativeMemberLoginMissing(s.Store) || s.Now == nil {
		return auth.ErrNativeBookViewAddPending
	}
	if _, err := nativeBookViewAddTaskPlan(page, extras, s.Now()); err != nil {
		return err
	}
	return s.Store.PreflightBookViewAddTaskStore(ctx)
}

func (s NativeBookViewAddTaskService) CompleteBookViewAddTask(ctx context.Context, page NativeBookViewAddPage, extras repository.NativeBookViewAddActorExtras, action int) (out NativeBookViewAddTaskResult, err error) {
	if ctx == nil || nativeMemberLoginMissing(s.Store) || s.Now == nil || action != 1 {
		return out, auth.ErrNativeBookViewAddPending
	}
	plan, err := nativeBookViewAddTaskPlan(page, extras, s.Now())
	if err != nil {
		return out, err
	}
	if plan.NoOp {
		return NativeBookViewAddTaskResult{Returned: true}, nil
	}
	site, user := extras.SiteID, extras.UserID
	confirm := func(receipt repository.NativeMemberUserInfoReceipt, e error) error {
		if e != nil {
			return e
		}
		if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
			return auth.ErrNativeBookViewAddPending
		}
		return nil
	}
	receipt, err := s.Store.AdvanceBookViewAddAction1(ctx, site, user)
	if err = confirm(receipt, err); err != nil {
		return out, err
	}
	if !plan.NeedsCompletedCount {
		return NativeBookViewAddTaskResult{Returned: true}, nil
	}
	count, err := s.Store.CompletedActionCount(ctx, site, user)
	if err != nil {
		return out, err
	}
	if !plan.MatchesCompleted(count) {
		return NativeBookViewAddTaskResult{Returned: true}, nil
	}
	money, err := legacy.ParseCLRInt64ZhCN(plan.Money)
	if err != nil {
		return out, err
	}
	experience, err := legacy.ParseCLRInt64ZhCN(plan.Experience)
	if err != nil {
		return out, err
	}
	receipt, err = s.Store.RewardActions(ctx, site, user, money, experience)
	if err = confirm(receipt, err); err != nil {
		return out, err
	}
	date, err := legacy.CLRBusinessDateTime(s.Now().In(legacy.Shanghai()), 2)
	if err != nil {
		return out, err
	}
	dateText, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
	if err != nil {
		return out, err
	}
	receipt, err = s.Store.SaveActionBankLog(ctx, site, user, plan.Money, legacy.TextFromString(page.Policy.User.Nickname), legacy.TextFromString("\u5b8c\u6210\u65f6\u95f4["+dateText.String()+"]"), legacy.TextFromString(page.IP))
	if err = confirm(receipt, err); err != nil {
		return out, err
	}
	if receipt.InsertID <= 0 || receipt.Affected != 1 {
		return out, errors.New("native ordinary-post task bank log was not confirmed")
	}
	out = NativeBookViewAddTaskResult{Returned: true, Ended: true, Message: "\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210" + plan.Threshold.String() + "\u4e2a\u4efb\u52a1\uff0c\u9001" + page.Policy.Site.SiteMoneyName + ":" + plan.Money.String() + "\u4e2a\uff1b\u9001\u7ecf\u9a8c:" + plan.Experience.String() + "\u4e2a\u3002"}
	return out, nil
}
