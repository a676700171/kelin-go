package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeMemberIdentityExpiryDependencies  = errors.New("native member identity expiry dependencies unavailable")
	ErrNativeMemberIdentityExpiryAuthorization = errors.New("native member identity expiry requires unused post-bank authorization")
	ErrNativeMemberIdentityExpiryUnconfirmed   = errors.New("native member identity expiry persistence unconfirmed; do not retry")
	ErrNativeMemberIdentityExpiryConflict      = errors.New("native member identity expiry expected snapshot changed")
)

const (
	NativeMemberIdentityExpiryReadBefore = "read_before"
	NativeMemberIdentityExpiryClear      = "clear_identity"
	NativeMemberIdentityExpiryReadAfter  = "read_after"
	NativeMemberIdentityExpiryClose      = "close"
)

type NativeMemberIdentityExpirySnapshot struct {
	SiteID, UserID, SessionTimeout int64
	// Preserve SQL NULL separately from a stored civil DateTime.MinValue.
	EndTime *legacy.CLRDateTimeValue
}

type NativeMemberIdentityExpiryInput struct {
	Member   *NativeMemberIdentity
	Expected NativeMemberIdentityExpirySnapshot
}

type NativeMemberIdentityExpiryPlan struct {
	Input                                   NativeMemberIdentityExpiryInput
	Unlimited, DaysEvaluated, RequiresClear bool
	RoundedDays                             int64
	DisplayText                             legacy.Text
}

type NativeMemberIdentityExpiryBank interface {
	Apply(context.Context, NativeMemberBankInput) (NativeMemberBankResult, error)
}

type nativeMemberIdentityExpiryAuthorizationState struct {
	mu                sync.Mutex
	member            *NativeMemberIdentity
	used, bankWritten bool
}

// Copies of the outer token share the same one-use state. External callers
// cannot initialize that state from a fabricated exported bank result.
type NativeMemberIdentityExpiryAuthorization struct {
	state *nativeMemberIdentityExpiryAuthorizationState
}

func nativeMemberIdentityExpiryMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func cloneNativeMemberIdentityExpirySnapshot(s NativeMemberIdentityExpirySnapshot) NativeMemberIdentityExpirySnapshot {
	if s.EndTime != nil {
		end := *s.EndTime
		s.EndTime = &end
	}
	return s
}

func cloneNativeMemberIdentityExpiryPlan(p NativeMemberIdentityExpiryPlan) NativeMemberIdentityExpiryPlan {
	p.Input.Expected = cloneNativeMemberIdentityExpirySnapshot(p.Input.Expected)
	p.DisplayText = slices.Clone(p.DisplayText)
	return p
}

func nativeMemberIdentityExpiryInputValid(input NativeMemberIdentityExpiryInput) bool {
	if input.Member == nil {
		return false
	}
	r := input.Member.Record()
	return r.SiteID > 0 && r.UserID > 0 && r.LockUser != 1 && len(input.Member.SID1()) > 0 &&
		r.SiteID == input.Expected.SiteID && r.UserID == input.Expected.UserID
}

func nativeMemberIdentityExpiryBasePlan(input NativeMemberIdentityExpiryInput) (NativeMemberIdentityExpiryPlan, error) {
	if !nativeMemberIdentityExpiryInputValid(input) {
		return NativeMemberIdentityExpiryPlan{}, ErrNativeMemberIdentityExpiryDependencies
	}
	input.Expected = cloneNativeMemberIdentityExpirySnapshot(input.Expected)
	p := NativeMemberIdentityExpiryPlan{Input: input}
	if input.Expected.EndTime != nil {
		if err := input.Expected.EndTime.Validate(); err != nil {
			return p, err
		}
	}
	if input.Expected.SiteID == input.Expected.UserID || input.Expected.EndTime == nil || input.Expected.EndTime.Ticks == 0 {
		p.Unlimited = true
		p.DisplayText = legacy.TextFromString("\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650")
		return p, nil
	}
	date, err := legacy.FormatCLRMembershipDateZhCN(legacy.TextFromString("{0:yyyy-MM-dd}"), *input.Expected.EndTime)
	if err != nil {
		return p, err
	}
	p.DisplayText = append(legacy.TextFromString("\u6709\u6548\u671f\u81f3:"), date...)
	return p, nil
}

func nativeMemberIdentityExpiryFinishPlan(p NativeMemberIdentityExpiryPlan, now *legacy.CLRDateTimeValue) (NativeMemberIdentityExpiryPlan, error) {
	if p.Unlimited {
		return p, nil
	}
	if now == nil {
		return p, ErrNativeMemberIdentityExpiryDependencies
	}
	ticks, err := legacy.CLRDateTimeSubtract(*p.Input.Expected.EndTime, *now)
	if err != nil {
		return p, err
	}
	fixed, err := legacy.FormatCLRMembershipDoubleZhCN(legacy.CLRTimeSpanTotalDays(ticks), legacy.TextFromString("f0"))
	if err != nil {
		return p, err
	}
	p.RoundedDays, err = legacy.ParseCLRMembershipInt64ZhCN(fixed)
	if err != nil {
		return p, err
	}
	number, err := legacy.FormatCLRMembershipInt64ZhCN(p.RoundedDays)
	if err != nil {
		return p, err
	}
	p.DaysEvaluated, p.RequiresClear = true, p.RoundedDays < 1
	label := " \u8fd8\u6709:"
	if p.RequiresClear {
		label = " \u5df2\u8fc7:"
	}
	p.DisplayText = append(p.DisplayText, legacy.TextFromString(label)...)
	p.DisplayText = append(p.DisplayText, number...)
	p.DisplayText = append(p.DisplayText, legacy.TextFromString("\u5929")...)
	return p, nil
}

// Planning is pure. A finite plan requires an explicit civil Now; the service
// samples it only after consuming a verified post-bank completion token.
func PlanNativeMemberIdentityExpiry(input NativeMemberIdentityExpiryInput, now *legacy.CLRDateTimeValue) (NativeMemberIdentityExpiryPlan, error) {
	p, err := nativeMemberIdentityExpiryBasePlan(input)
	if err != nil {
		return p, err
	}
	return nativeMemberIdentityExpiryFinishPlan(p, now)
}

func cloneNativeMemberIdentityExpiryBankInput(input NativeMemberBankInput) NativeMemberBankInput {
	input.LevelRegular, input.SiteNickname, input.IP = slices.Clone(input.LevelRegular), slices.Clone(input.SiteNickname), slices.Clone(input.IP)
	return input
}

func cloneNativeMemberIdentityExpiryBankResult(result NativeMemberBankResult) NativeMemberBankResult {
	result.Plan.Input = cloneNativeMemberIdentityExpiryBankInput(result.Plan.Input)
	result.Receipts = slices.Clone(result.Receipts)
	return result
}

func nativeMemberIdentityExpiryBankConfirmed(result NativeMemberBankResult, plan NativeMemberBankPlan) bool {
	if result.FailureStage != "" || result.RetryForbidden || !reflect.DeepEqual(result.Plan, plan) {
		return false
	}
	if plan.Input.Days < 30 {
		return result.State == "skipped" && len(result.Receipts) == 0
	}
	stages := []string{"balance"}
	if plan.Input.BankMoney != 0 {
		stages = append(stages, "banklog", "message")
	}
	if result.State != "complete" || len(result.Receipts) != len(stages) {
		return false
	}
	for i, receipt := range result.Receipts {
		if receipt.Stage != stages[i] || !receipt.Attempted || !receipt.Confirmed || receipt.Affected != 1 {
			return false
		}
		if receipt.Stage != "balance" && receipt.InsertID <= 0 || receipt.Stage == "banklog" && !receipt.LeftMoneyValid {
			return false
		}
	}
	return true
}

// Replace, never follow, the page's one bank.Apply call with this barrier.
func CompleteNativeMemberIdentityExpiryBank(ctx context.Context, member *NativeMemberIdentity, bank NativeMemberIdentityExpiryBank, input NativeMemberBankInput) (NativeMemberBankResult, *NativeMemberIdentityExpiryAuthorization, error) {
	if ctx == nil || nativeMemberIdentityExpiryMissing(bank) || member == nil {
		return NativeMemberBankResult{}, nil, ErrNativeMemberIdentityExpiryDependencies
	}
	if err := ctx.Err(); err != nil {
		return NativeMemberBankResult{}, nil, err
	}
	r := member.Record()
	if r.SiteID != input.SiteID || r.UserID != input.UserID || r.SiteID <= 0 || r.UserID <= 0 || r.LockUser == 1 || len(member.SID1()) == 0 {
		return NativeMemberBankResult{}, nil, ErrNativeMemberIdentityExpiryAuthorization
	}
	input = cloneNativeMemberIdentityExpiryBankInput(input)
	plan, err := PlanNativeMemberBankInterest(input)
	if err != nil {
		return NativeMemberBankResult{}, nil, err
	}
	result, err := bank.Apply(ctx, cloneNativeMemberIdentityExpiryBankInput(input))
	result = cloneNativeMemberIdentityExpiryBankResult(result)
	if err != nil {
		for _, receipt := range result.Receipts {
			result.RetryForbidden = result.RetryForbidden || receipt.Attempted || receipt.Confirmed
		}
		return result, nil, err
	}
	if !nativeMemberIdentityExpiryBankConfirmed(result, plan) {
		for _, receipt := range result.Receipts {
			result.RetryForbidden = result.RetryForbidden || receipt.Attempted || receipt.Confirmed
		}
		return result, nil, ErrNativeMemberIdentityExpiryAuthorization
	}
	written := false
	for _, receipt := range result.Receipts {
		written = written || receipt.Attempted
	}
	authorization := &NativeMemberIdentityExpiryAuthorization{state: &nativeMemberIdentityExpiryAuthorizationState{member: member, bankWritten: written}}
	return result, authorization, nil
}

type NativeMemberIdentityExpiryReceipt struct {
	Stage                       string
	Attempted, Confirmed, Write bool
	Affected                    int64
	Snapshot                    *NativeMemberIdentityExpirySnapshot
}

type NativeMemberIdentityExpiryOperation interface {
	ReadBefore(context.Context) (NativeMemberIdentityExpirySnapshot, error)
	// Implementations must predicate the update on the supplied expected values,
	// not merely on site/user, so a concurrent renewal cannot be erased.
	ClearIdentity(context.Context) (NativeMemberIdentityExpiryReceipt, error)
	ReadAfter(context.Context) (NativeMemberIdentityExpirySnapshot, error)
	Close() error
}

type NativeMemberIdentityExpiryStore interface {
	OpenIdentityExpiry(context.Context, NativeMemberIdentityExpiryPlan) (NativeMemberIdentityExpiryOperation, error)
}

type NativeMemberIdentityExpiryResult struct {
	State, FailureStage                                               string
	Plan                                                              NativeMemberIdentityExpiryPlan
	Receipts                                                          []NativeMemberIdentityExpiryReceipt
	BankCompleted, BankWritten, AuthorizationConsumed, RetryForbidden bool
}

type NativeMemberIdentityExpiryService struct {
	Store NativeMemberIdentityExpiryStore
	Now   func() (legacy.CLRDateTimeValue, error)
}

// Bank-before-write readiness check: no clock, token consumption or storage IO.
func (s NativeMemberIdentityExpiryService) Preflight(input NativeMemberIdentityExpiryInput) error {
	if nativeMemberIdentityExpiryMissing(s.Store) {
		return ErrNativeMemberIdentityExpiryDependencies
	}
	plan, err := nativeMemberIdentityExpiryBasePlan(input)
	if err != nil {
		return err
	}
	if !plan.Unlimited && s.Now == nil {
		return ErrNativeMemberIdentityExpiryDependencies
	}
	return nil
}

func nativeMemberIdentityExpirySnapshotEqual(actual, expected NativeMemberIdentityExpirySnapshot) bool {
	if actual.SiteID != expected.SiteID || actual.UserID != expected.UserID || actual.SessionTimeout != expected.SessionTimeout || (actual.EndTime == nil) != (expected.EndTime == nil) {
		return false
	}
	return actual.EndTime == nil || actual.EndTime.Validate() == nil && actual.EndTime.Ticks == expected.EndTime.Ticks
}

func nativeMemberIdentityExpiryInterrupted(result *NativeMemberIdentityExpiryResult, stage string, cause error) error {
	result.FailureStage = stage
	writeConfirmed, readbackConfirmed := false, false
	for _, receipt := range result.Receipts {
		if receipt.Write {
			result.RetryForbidden = result.RetryForbidden || receipt.Attempted || receipt.Confirmed
			writeConfirmed = writeConfirmed || receipt.Attempted && receipt.Confirmed
		}
		readbackConfirmed = readbackConfirmed || receipt.Stage == NativeMemberIdentityExpiryReadAfter && receipt.Confirmed
	}
	switch {
	case writeConfirmed && readbackConfirmed:
		result.State = "complete"
	case writeConfirmed:
		result.State = "partial"
	case result.RetryForbidden:
		result.State = "unconfirmed"
	default:
		result.State = "not_written"
	}
	if result.RetryForbidden {
		return fmt.Errorf("%w at %s: %w", ErrNativeMemberIdentityExpiryUnconfirmed, stage, cause)
	}
	return fmt.Errorf("native member identity expiry at %s: %w", stage, cause)
}

func (s NativeMemberIdentityExpiryService) Apply(ctx context.Context, authorization *NativeMemberIdentityExpiryAuthorization, input NativeMemberIdentityExpiryInput) (result NativeMemberIdentityExpiryResult, err error) {
	result.State = "not_written"
	input.Expected = cloneNativeMemberIdentityExpirySnapshot(input.Expected)
	if authorization != nil && authorization.state != nil {
		state := authorization.state
		state.mu.Lock()
		if state.member == input.Member {
			result.BankCompleted, result.BankWritten = true, state.bankWritten
		}
		state.mu.Unlock()
	}
	if ctx == nil {
		result.FailureStage = "dependencies"
		return result, ErrNativeMemberIdentityExpiryDependencies
	}
	if err := s.Preflight(input); err != nil {
		result.FailureStage = "preflight"
		return result, err
	}
	if err := ctx.Err(); err != nil {
		result.FailureStage = "authorization"
		return result, err
	}
	if authorization == nil || authorization.state == nil {
		result.FailureStage = "authorization"
		return result, ErrNativeMemberIdentityExpiryAuthorization
	}
	state := authorization.state
	state.mu.Lock()
	if state.member != input.Member || state.used {
		state.mu.Unlock()
		result.FailureStage = "authorization"
		return result, ErrNativeMemberIdentityExpiryAuthorization
	}
	state.used = true
	result.BankCompleted, result.BankWritten, result.AuthorizationConsumed = true, state.bankWritten, true
	state.mu.Unlock()
	plan, err := nativeMemberIdentityExpiryBasePlan(input)
	if err != nil {
		result.FailureStage = "plan"
		return result, err
	}
	result.Plan = cloneNativeMemberIdentityExpiryPlan(plan)
	if !plan.Unlimited {
		if s.Now == nil {
			result.FailureStage = "clock"
			return result, ErrNativeMemberIdentityExpiryDependencies
		}
		now, failure := s.Now()
		if failure != nil {
			result.FailureStage = "clock"
			return result, failure
		}
		plan, err = nativeMemberIdentityExpiryFinishPlan(plan, &now)
		if err != nil {
			result.FailureStage = "plan"
			return result, err
		}
	}
	result.Plan = cloneNativeMemberIdentityExpiryPlan(plan)
	if !plan.RequiresClear {
		result.State = "skipped"
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		result.FailureStage = "open"
		return result, err
	}
	op, err := s.Store.OpenIdentityExpiry(ctx, cloneNativeMemberIdentityExpiryPlan(plan))
	if err != nil || nativeMemberIdentityExpiryMissing(op) {
		result.FailureStage = "open"
		if err == nil {
			err = ErrNativeMemberIdentityExpiryDependencies
		}
		if !nativeMemberIdentityExpiryMissing(op) {
			closeErr := op.Close()
			result.Receipts = append(result.Receipts, NativeMemberIdentityExpiryReceipt{Stage: NativeMemberIdentityExpiryClose, Attempted: true, Confirmed: closeErr == nil})
			err = errors.Join(err, closeErr)
		}
		return result, err
	}
	defer func() {
		closeErr := op.Close()
		result.Receipts = append(result.Receipts, NativeMemberIdentityExpiryReceipt{Stage: NativeMemberIdentityExpiryClose, Attempted: true, Confirmed: closeErr == nil})
		if closeErr != nil {
			stage := result.FailureStage
			failure := nativeMemberIdentityExpiryInterrupted(&result, NativeMemberIdentityExpiryClose, closeErr)
			if stage != "" {
				result.FailureStage = stage
			}
			err = errors.Join(err, failure)
		}
	}()
	read := func(stage string, run func(context.Context) (NativeMemberIdentityExpirySnapshot, error), expected NativeMemberIdentityExpirySnapshot) error {
		if err := ctx.Err(); err != nil {
			return nativeMemberIdentityExpiryInterrupted(&result, stage, err)
		}
		actual, failure := run(ctx)
		actual = cloneNativeMemberIdentityExpirySnapshot(actual)
		confirmed := failure == nil && nativeMemberIdentityExpirySnapshotEqual(actual, expected)
		result.Receipts = append(result.Receipts, NativeMemberIdentityExpiryReceipt{Stage: stage, Attempted: true, Confirmed: confirmed, Snapshot: &actual})
		if failure == nil && !confirmed {
			failure = ErrNativeMemberIdentityExpiryConflict
		}
		if failure != nil {
			return nativeMemberIdentityExpiryInterrupted(&result, stage, failure)
		}
		return nil
	}
	if err = read(NativeMemberIdentityExpiryReadBefore, op.ReadBefore, plan.Input.Expected); err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		failure := nativeMemberIdentityExpiryInterrupted(&result, NativeMemberIdentityExpiryClear, err)
		return result, failure
	}
	receipt, failure := op.ClearIdentity(ctx)
	valid := receipt.Stage == NativeMemberIdentityExpiryClear && receipt.Write && receipt.Attempted && receipt.Confirmed && receipt.Affected == 1 && receipt.Snapshot == nil
	result.RetryForbidden = receipt.Attempted || receipt.Confirmed
	if !valid {
		receipt.Confirmed = false
		if failure == nil {
			failure = ErrNativeMemberIdentityExpiryUnconfirmed
		}
	}
	// A malformed provider cannot label an attempted update as a read operation.
	receipt.Write = true
	if receipt.Snapshot != nil {
		snapshot := cloneNativeMemberIdentityExpirySnapshot(*receipt.Snapshot)
		receipt.Snapshot = &snapshot
	}
	result.Receipts = append(result.Receipts, receipt)
	if failure != nil {
		err = nativeMemberIdentityExpiryInterrupted(&result, NativeMemberIdentityExpiryClear, failure)
		return result, err
	}
	target := NativeMemberIdentityExpirySnapshot{SiteID: plan.Input.Expected.SiteID, UserID: plan.Input.Expected.UserID}
	if err = read(NativeMemberIdentityExpiryReadAfter, op.ReadAfter, target); err != nil {
		return result, err
	}
	result.State = "complete"
	return result, nil
}
