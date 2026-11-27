package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeMemberLogoutDependencies = errors.New("native member logout dependencies unavailable")
	ErrNativeMemberLogoutUnconfirmed  = errors.New("native member logout persistence unconfirmed; do not retry")
)

const (
	NativeMemberLogoutDeleteOnline = "delete_online"
	NativeMemberLogoutClearSID     = "clear_sid"
)

// The page adapter supplies its verified principal only after exact isGO=OK.
// This data leaf never accepts query/form identities or changes browser state.
type NativeMemberLogoutInput struct {
	SiteID, UserID int64
	SIDTimeOut     legacy.Text
}

type NativeMemberLogoutReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Affected             int64
	OnlineRemaining      int64
	SIDCleared           bool
}

type NativeMemberLogoutOperation interface {
	DeleteOnline(context.Context) (NativeMemberLogoutReceipt, error)
	ClearSID(context.Context) (NativeMemberLogoutReceipt, error)
	Close() error
}

type NativeMemberLogoutStore interface {
	OpenLogout(context.Context, NativeMemberLogoutInput) (NativeMemberLogoutOperation, error)
}

type NativeMemberLogoutResult struct {
	// Persistence state is not a transaction status or a cookie/session result.
	State                   string
	Receipts                []NativeMemberLogoutReceipt
	FailureStage            string
	Partial, RetryForbidden bool
}

type NativeMemberLogoutService struct{ Store NativeMemberLogoutStore }

func ValidateNativeMemberLogoutInput(input NativeMemberLogoutInput) error {
	if input.SiteID <= 0 || input.UserID <= 0 || len(input.SIDTimeOut) != 16 {
		return ErrNativeMemberLogoutDependencies
	}
	for _, unit := range input.SIDTimeOut {
		if !(unit >= '0' && unit <= '9' || unit >= 'a' && unit <= 'f' || unit >= 'A' && unit <= 'F') {
			return ErrNativeMemberLogoutDependencies
		}
	}
	return nil
}

func nativeMemberLogoutInterrupted(result *NativeMemberLogoutResult, stage string, cause error) error {
	result.FailureStage = stage
	confirmed := 0
	for _, receipt := range result.Receipts {
		result.RetryForbidden = result.RetryForbidden || receipt.Attempted || receipt.Confirmed
		if receipt.Attempted && receipt.Confirmed &&
			(receipt.Stage == NativeMemberLogoutDeleteOnline || receipt.Stage == NativeMemberLogoutClearSID) {
			confirmed++
		}
	}
	result.Partial = confirmed > 0 && confirmed < 2
	switch {
	case confirmed == 2:
		result.State = "complete"
	case result.Partial:
		result.State = "partial"
	case result.RetryForbidden:
		result.State = "unconfirmed"
	default:
		result.State = "not_written"
	}
	if result.RetryForbidden {
		return fmt.Errorf("%w at %s: %w", ErrNativeMemberLogoutUnconfirmed, stage, cause)
	}
	return fmt.Errorf("native member logout at %s: %w", stage, cause)
}

func (s NativeMemberLogoutService) Apply(ctx context.Context, input NativeMemberLogoutInput) (result NativeMemberLogoutResult, err error) {
	result.State = "not_written"
	if ctx == nil || s.Store == nil {
		result.FailureStage = "dependencies"
		return result, ErrNativeMemberLogoutDependencies
	}
	if err := ValidateNativeMemberLogoutInput(input); err != nil {
		result.FailureStage = "input"
		return result, err
	}
	if err := ctx.Err(); err != nil {
		result.FailureStage = "open"
		return result, err
	}
	input.SIDTimeOut = slices.Clone(input.SIDTimeOut)
	op, err := s.Store.OpenLogout(ctx, input)
	if err != nil || op == nil {
		result.FailureStage = "open"
		if err == nil {
			err = ErrNativeMemberLogoutDependencies
		}
		// A provider returning an operation alongside an error still owns a lease.
		if op != nil {
			err = errors.Join(err, op.Close())
		}
		return result, err
	}
	defer func() {
		if closeErr := op.Close(); closeErr != nil {
			stage := result.FailureStage
			closeFailure := nativeMemberLogoutInterrupted(&result, "close", closeErr)
			if stage != "" {
				result.FailureStage = stage
			}
			err = errors.Join(err, closeFailure)
		}
	}()
	step := func(stage string, run func(context.Context) (NativeMemberLogoutReceipt, error)) error {
		if err := ctx.Err(); err != nil {
			return nativeMemberLogoutInterrupted(&result, stage, err)
		}
		receipt, failure := run(ctx)
		result.RetryForbidden = result.RetryForbidden || receipt.Attempted || receipt.Confirmed
		valid := receipt.Stage == stage && receipt.Attempted && receipt.Confirmed && receipt.Affected >= 0
		if stage == NativeMemberLogoutDeleteOnline {
			valid = valid && receipt.OnlineRemaining == 0
		} else {
			valid = valid && receipt.Affected == 1 && receipt.SIDCleared && receipt.OnlineRemaining == 0
		}
		if !valid {
			// Invalid confirmation metadata must not become a successful stage.
			receipt.Confirmed = false
			if failure == nil {
				failure = ErrNativeMemberLogoutUnconfirmed
			}
		}
		result.Receipts = append(result.Receipts, receipt)
		result.RetryForbidden = result.RetryForbidden || receipt.Attempted
		if failure != nil {
			return nativeMemberLogoutInterrupted(&result, stage, failure)
		}
		return nil
	}
	if err = step(NativeMemberLogoutDeleteOnline, op.DeleteOnline); err != nil {
		return result, err
	}
	if err = step(NativeMemberLogoutClearSID, op.ClearSID); err != nil {
		return result, err
	}
	result.State = "complete"
	return result, nil
}
