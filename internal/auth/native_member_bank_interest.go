package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberBankDependencies = errors.New("native member bank interest dependencies unavailable")
var ErrNativeMemberBankUnconfirmed = errors.New("native member bank interest write unconfirmed; do not retry")

type NativeMemberBankInput struct {
	// All values come from the verified current member/site hydration, not forms.
	SiteID, UserID, BankMoney, Days int64
	LevelRegular, SiteNickname, IP  legacy.Text
}

type NativeMemberBankPlan struct {
	Input                             NativeMemberBankInput
	Rate, Months, Remainder, Interest int64
	Balance                           int64
}

type NativeMemberBankReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Affected, InsertID   int64
	LeftMoney            string
	LeftMoneyValid       bool
}

type NativeMemberBankOperation interface {
	UpdateBalance(context.Context) (NativeMemberBankReceipt, error)
	InsertInterestLog(context.Context) (NativeMemberBankReceipt, error)
	InsertInterestMessage(context.Context, legacy.Text, legacy.Text) (NativeMemberBankReceipt, error)
	Close() error
}

type NativeMemberBankStore interface {
	OpenBankInterest(context.Context, NativeMemberBankPlan) (NativeMemberBankOperation, error)
}

type NativeMemberBankResult struct {
	// skipped/not_written/partial/unconfirmed/complete describe persistence,
	// never a fictitious transaction rollback.
	State          string
	Plan           NativeMemberBankPlan
	Receipts       []NativeMemberBankReceipt
	FailureStage   string
	RetryForbidden bool
}

type NativeMemberBankInterestService struct {
	Store NativeMemberBankStore
	Now   func() (time.Time, error)
}

func PlanNativeMemberBankInterest(input NativeMemberBankInput) (NativeMemberBankPlan, error) {
	if input.SiteID <= 0 || input.UserID <= 0 {
		return NativeMemberBankPlan{}, ErrNativeMemberBankDependencies
	}
	input.LevelRegular, input.SiteNickname, input.IP = slices.Clone(input.LevelRegular), slices.Clone(input.SiteNickname), slices.Clone(input.IP)
	p := NativeMemberBankPlan{Input: input, Balance: input.BankMoney}
	if input.Days < 30 {
		return p, nil
	}
	p.Rate = legacy.CLRVisitLevelRegularZhCN(input.LevelRegular, 7)
	p.Months, p.Remainder = input.Days/30, input.Days%30
	// Go signed Int64 operations retain the original unchecked wrap at each
	// multiplication/addition; division by 100 truncates toward zero.
	p.Interest = input.BankMoney * p.Rate * p.Months / 100
	p.Balance = input.BankMoney + p.Interest
	return p, nil
}

func nativeMemberBankInterrupted(result *NativeMemberBankResult, stage string, cause error) error {
	result.FailureStage = stage
	confirmed, attempted := false, false
	for _, receipt := range result.Receipts {
		confirmed = confirmed || receipt.Attempted && receipt.Confirmed
		attempted = attempted || receipt.Attempted
	}
	result.RetryForbidden = attempted
	if confirmed {
		result.State = "partial"
	} else if attempted {
		result.State = "unconfirmed"
	} else {
		result.State = "not_written"
	}
	if attempted {
		return fmt.Errorf("%w at %s: %w", ErrNativeMemberBankUnconfirmed, stage, cause)
	}
	return fmt.Errorf("native member bank interest at %s: %w", stage, cause)
}

func (s NativeMemberBankInterestService) Apply(ctx context.Context, input NativeMemberBankInput) (result NativeMemberBankResult, err error) {
	plan, err := PlanNativeMemberBankInterest(input)
	if err != nil {
		return NativeMemberBankResult{State: "not_written", FailureStage: "plan"}, err
	}
	result = NativeMemberBankResult{State: "not_written", Plan: plan}
	if input.Days < 30 {
		result.State = "skipped"
		return result, nil
	}
	if s.Store == nil || s.Now == nil {
		result.FailureStage = "dependencies"
		return result, ErrNativeMemberBankDependencies
	}
	op, err := s.Store.OpenBankInterest(ctx, plan)
	if err != nil {
		result.FailureStage = "open"
		return result, err
	}
	if op == nil {
		result.FailureStage = "open"
		return result, ErrNativeMemberBankDependencies
	}
	defer func() {
		if closeErr := op.Close(); closeErr != nil {
			// Confirmed writes remain confirmed even when releasing the lease fails.
			for _, receipt := range result.Receipts {
				result.RetryForbidden = result.RetryForbidden || receipt.Attempted
			}
			if result.FailureStage == "" {
				result.FailureStage = "close"
			}
			closeFailure := fmt.Errorf("native member bank interest at close: %w", closeErr)
			if result.RetryForbidden {
				closeFailure = fmt.Errorf("%w: %w", ErrNativeMemberBankUnconfirmed, closeFailure)
			}
			err = errors.Join(err, closeFailure)
		}
	}()
	step := func(stage string, run func() (NativeMemberBankReceipt, error)) error {
		receipt, failure := run()
		receipt.Stage = stage
		result.Receipts = append(result.Receipts, receipt)
		if failure != nil {
			return nativeMemberBankInterrupted(&result, stage, failure)
		}
		if !receipt.Attempted {
			return nativeMemberBankInterrupted(&result, stage, ErrNativeMemberBankDependencies)
		}
		if !receipt.Confirmed {
			return nativeMemberBankInterrupted(&result, stage, ErrNativeMemberBankUnconfirmed)
		}
		return nil
	}
	if err = step("balance", func() (NativeMemberBankReceipt, error) { return op.UpdateBalance(ctx) }); err != nil {
		return result, err
	}
	months, err := legacy.FormatCLRMembershipInt64ZhCN(plan.Months)
	if err != nil {
		err = nativeMemberBankInterrupted(&result, "message_title", err)
		return result, err
	}
	interest, err := legacy.FormatCLRMembershipInt64ZhCN(plan.Interest)
	if err != nil {
		err = nativeMemberBankInterrupted(&result, "message_title", err)
		return result, err
	}
	title := legacy.TextFromString("\u60a8\u7684\u94f6\u884c\u6708\u7ed3\u606f:" + months.String() + "\u4e2a\u6708\uff0c\u5229\u606f:" + interest.String())
	// DateTime.Now is reached after UPDATE, even when the original bank is zero.
	now, err := s.Now()
	if err != nil {
		err = nativeMemberBankInterrupted(&result, "message_clock", err)
		return result, err
	}
	when, err := legacy.CLRBusinessDateTime(now, 2)
	if err != nil {
		err = nativeMemberBankInterrupted(&result, "message_clock", err)
		return result, err
	}
	date, err := legacy.FormatCLRVisitGeneralDateZhCN(when)
	if err != nil {
		err = nativeMemberBankInterrupted(&result, "message_clock", err)
		return result, err
	}
	content := append(legacy.TextFromString("\u6267\u884c\u65f6\u95f4"), date...)
	if input.BankMoney != 0 {
		if err = step("banklog", func() (NativeMemberBankReceipt, error) { return op.InsertInterestLog(ctx) }); err != nil {
			return result, err
		}
		if err = step("message", func() (NativeMemberBankReceipt, error) { return op.InsertInterestMessage(ctx, title, content) }); err != nil {
			return result, err
		}
	}
	result.State = "complete"
	return result, nil
}
