package repository

import (
	"context"
	"database/sql"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The owner must admit the entire selected path on this held connection,
// including driver deadlines and concurrent writers. Reward and Invite must
// retain their own command guards. There are no implicit no-op capabilities.
type registrationSQLContinuations struct {
	Admit  func(context.Context, *sql.Conn, RegistrationInput, auth.SiteInfo) error
	Reward func(context.Context, *sql.Conn, int64, int64, int64) error
	Invite func(context.Context, *sql.Conn, int64, int64, string) error
}

// This bridge is not yet bound to RegisterManual or the HTTP route. The caller
// owns the connection until every selected command finishes; later commands
// are autocommitted independently, never included in the first user's Tx.
func executeRegistrationSQLSequence(ctx context.Context, conn *sql.Conn, in RegistrationInput, site *auth.SiteInfo, continuation registrationSQLContinuations) (int64, error) {
	if conn == nil || continuation.Admit == nil {
		return 0, registrationWritePending("held registration connection/admission")
	}
	steps := registrationWriteSteps{
		Admit: func(ctx context.Context, in RegistrationInput, site auth.SiteInfo) error {
			return continuation.Admit(ctx, conn, in, site)
		},
		InsertUser: func(ctx context.Context, plan registrationWritePlan) (int64, error) {
			result, err := executeRegistrationUserCommand(ctx, conn, plan)
			if err != nil {
				return result.Identity, err
			}
			if result.Commit != registrationUserCommitConfirmed {
				return result.Identity, errRegistrationUserCommitUnknown
			}
			return result.Identity, nil
		},
		Insert: func(ctx context.Context, plan registrationWritePlan) error {
			return executeRegistrationContinuationInsert(ctx, conn, plan)
		},
	}
	if continuation.Reward != nil {
		steps.Reward = func(ctx context.Context, userID, money, experience int64) error {
			return continuation.Reward(ctx, conn, userID, money, experience)
		}
	}
	if continuation.Invite != nil {
		steps.Invite = func(ctx context.Context, siteID, userID int64, code string) error {
			return continuation.Invite(ctx, conn, siteID, userID, code)
		}
	}
	return executeRegistrationWriteSequence(ctx, in, site, steps)
}

func registrationContinuationInsertPlanShape(plan registrationWritePlan) bool {
	var widths []int
	switch plan.table {
	case "wap_message":
		if plan.query != registrationMessageInsertQuery() || len(plan.args) != 6 {
			return false
		}
		widths = []int{-1, -1, 50, 0, 0, -1}
	case "wap_friends":
		if plan.query != registrationFriendInsertQuery() || len(plan.args) != 5 || plan.args[3] != "" {
			return false
		}
		widths = []int{-1, -1, -1, 50, 50}
	default:
		return false
	}
	for i, width := range widths {
		if width < 0 {
			if _, ok := plan.args[i].(int64); !ok {
				return false
			}
			continue
		}
		value, ok := plan.args[i].(string)
		if !ok || !utf8.ValidString(value) || width > 0 && len(legacy.TextFromString(value)) > width {
			return false
		}
	}
	return true
}

func executeRegistrationContinuationInsert(ctx context.Context, conn *sql.Conn, plan registrationWritePlan) error {
	if conn == nil || !registrationContinuationInsertPlanShape(plan) {
		return registrationWritePending("continuation INSERT connection/plan")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	plan.args = append([]any(nil), plan.args...)
	if err := guardRegistrationInsert(ctx, conn, plan); err != nil {
		return err
	}
	_, err := conn.ExecContext(ctx, plan.query, plan.args...)
	return err
}
