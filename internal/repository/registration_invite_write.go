package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const registrationInviteLockQuery = "SELECT id,siteid,regcode FROM user_regcode FORCE INDEX (PRIMARY) ORDER BY id FOR UPDATE"

var errRegistrationInviteCommitUnknown = errors.New("registration invitation COMMIT outcome unknown; do not retry")

// Original restored metadata has five columns, one ascending id PK, no
// defaults and IDENTITY(1,1). Only the changing allocator spelling is ignored.
func registrationInviteDDLProven(ddl string) bool {
	lines := strings.Split(ddl, "\n")
	for i, line := range lines {
		lines[i] = registrationContinuationDDLCharsetLine("user_regcode", line)
	}
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "722D223CC86737AE354E6A28B3F38873C75950245AF4555CD2E18E578F9DA0AF"
}

// The predicate is the original siteid + Chinese_PRC_CI_AS code equality,
// not MySQL general_ci and not a new userid=0 condition. Lock the complete
// primary range while resolving its row set, then perform one atomic UPDATE.
// This Tx belongs only to that last statement, never to the registration chain.
func executeRegistrationInvitation(ctx context.Context, conn *sql.Conn, siteID, userID int64, rawCode string) (err error) {
	if conn == nil || userID <= 0 {
		return registrationWritePending("registration invitation connection/identity")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	code, err := registrationQuotedText(rawCode, 0)
	if err != nil {
		return err
	}
	return executeRegistrationInvitationValue(ctx, conn, siteID, userID, code)
}

// The caller has checked connection/identity/context. code is the already-
// decoded non-N SQL value, not another SQL literal.
func executeRegistrationInvitationValue(ctx context.Context, conn *sql.Conn, siteID, userID int64, code string) (err error) {
	bundle, err := registrationNameResource()
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(context.WithoutCancel(ctx), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	commitAttempted := false
	defer func() {
		if !commitAttempted {
			if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				err = errors.Join(err, fmt.Errorf("registration invitation rollback: %w", rollbackErr))
			}
		}
	}()
	rows, err := tx.QueryContext(ctx, registrationInviteLockQuery)
	if err != nil {
		return err
	}
	var ids []int64
	var previous int64
	havePrevious := false
	parameter := sql80resources.SQLText{Units: legacy.TextFromString(code)}
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		var id, storedSite int64
		var storedCode string
		if err := rows.Scan(&id, &storedSite, &storedCode); err != nil {
			_ = rows.Close()
			return err
		}
		if havePrevious && id <= previous || !utf8.ValidString(storedCode) || len(legacy.TextFromString(storedCode)) > 8 {
			_ = rows.Close()
			return registrationWritePending("registration invitation primary/transport profile")
		}
		previous, havePrevious = id, true
		if storedSite != siteID {
			continue
		}
		truth, err := bundle.Equal(sql80resources.SQLText{Units: legacy.TextFromString(storedCode)}, parameter)
		if err != nil {
			_ = rows.Close()
			return err
		}
		if truth == sql80resources.SQLTrue {
			ids = append(ids, id)
		}
	}
	rowsErr := rows.Err()
	closeErr := rows.Close()
	if rowsErr != nil || closeErr != nil {
		return errors.Join(rowsErr, closeErr)
	}
	if err := guardRegistrationUpdateSession(ctx, tx, "user_regcode"); err != nil {
		return err
	}
	query := "UPDATE user_regcode SET userid=? WHERE 1=0"
	args := []any{userID}
	if len(ids) != 0 {
		query = "UPDATE user_regcode SET userid=? WHERE id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ")"
		for _, id := range ids {
			args = append(args, id)
		}
	}
	var maxPacket uint64
	if err := tx.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet").Scan(&maxPacket); err != nil {
		return err
	}
	if uint64(len(query))+uint64(len(args))*32+1024 >= maxPacket {
		return registrationWritePending("registration invitation packet profile")
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	// Preserve a successful statement even when the caller cancels after its
	// result. A lost COMMIT response is not rollback or permission to retry.
	commitAttempted = true
	if err := tx.Commit(); err != nil {
		return errors.Join(errRegistrationInviteCommitUnknown, err)
	}
	return nil
}
