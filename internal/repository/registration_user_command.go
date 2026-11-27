package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

type registrationUserCommitState uint8

const (
	registrationUserCommitNotAttempted registrationUserCommitState = iota
	registrationUserCommitUnknown
	registrationUserCommitConfirmed
)

type registrationUserCommandResult struct {
	// Identity is only an observed allocator result. It is not evidence that
	// the row committed unless Commit is registrationUserCommitConfirmed.
	Identity int64
	Commit   registrationUserCommitState
}

var errRegistrationUserCommitUnknown = errors.New("registration user COMMIT outcome unknown; do not retry")

func registrationUserPlanShape(plan registrationWritePlan) bool {
	if plan.table != "user" || plan.query != registrationUserInsertQuery() || len(plan.args) != 12 {
		return false
	}
	widths := [12]int{0, 50, 16, 20, 2, 0, 15, 50, 0, 20, 0, 50}
	for i, arg := range plan.args {
		if widths[i] == 0 {
			value, ok := arg.(int64)
			if !ok || i == 5 && (value < math.MinInt16 || value > math.MaxInt16) ||
				i == 10 && (value < math.MinInt32 || value > math.MaxInt32) {
				return false
			}
			continue
		}
		value, ok := arg.(string)
		if !ok || !utf8.ValidString(value) || len(legacy.TextFromString(value)) > widths[i] {
			return false
		}
	}
	return plan.args[4] == "02"
}

// This is an unbound first-command primitive, NOT whole-path admission or an
// assertion of native compatibility. The caller must still qualify concurrent
// writers, failure/identity semantics and finite driver I/O timeouts. No later
// welcome, reward, friend, message or invitation command belongs in this Tx.
func executeRegistrationUserCommand(ctx context.Context, conn *sql.Conn, plan registrationWritePlan) (out registrationUserCommandResult, err error) {
	if conn == nil || !registrationUserPlanShape(plan) {
		return out, registrationWritePending("first user command connection/plan")
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	plan.args = append([]any(nil), plan.args...)
	// database/sql would automatically roll back a Tx whose BeginTx context is
	// canceled. Cancellation after a successful INSERT must not erase the row
	// while we read its identity. Queries retain ctx; COMMIT owns its completion.
	tx, err := conn.BeginTx(context.WithoutCancel(ctx), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return out, err
	}
	defer func() {
		if out.Commit == registrationUserCommitNotAttempted {
			if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				err = errors.Join(err, fmt.Errorf("registration rollback: %w", rollbackErr))
			}
		}
	}()
	conflict, err := registrationLockedUsernameConflict(ctx, tx, plan.args[1].(string))
	if err != nil {
		return out, err
	}
	if conflict {
		return out, registrationWritePending("original duplicate username/failed identity behavior")
	}
	// The complete locking read precedes metadata checks, so the transaction
	// already owns user-table metadata locks while inspecting DDL and triggers.
	if err := guardRegistrationInsertSession(ctx, tx, plan); err != nil {
		return out, err
	}
	result, err := tx.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return out, fmt.Errorf("%w: first user INSERT/failed identity: %w", ErrRegistrationWritePending, err)
	}
	var identityErr error
	if result == nil {
		identityErr = registrationWritePending("first user INSERT result missing")
	} else {
		out.Identity, identityErr = result.LastInsertId()
		if identityErr == nil && out.Identity <= 0 {
			identityErr = registrationWritePending("first user returned identity domain")
		}
	}
	// Successful INSERT must commit even if local identity extraction failed.
	// Never compensate, retry COMMIT, or describe an uncertain response as a
	// rollback/success. Later commands may run only after confirmed commitment.
	out.Commit = registrationUserCommitUnknown
	if commitErr := tx.Commit(); commitErr != nil {
		return out, errors.Join(errRegistrationUserCommitUnknown, commitErr, identityErr)
	}
	out.Commit = registrationUserCommitConfirmed
	return out, identityErr
}
