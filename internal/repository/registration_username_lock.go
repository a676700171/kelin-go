package repository

import (
	"context"
	"database/sql"
	"fmt"
	"unicode/utf8"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const registrationUsernameLockQuery = "SELECT userid,username FROM `user` FORCE INDEX (PRIMARY) ORDER BY userid FOR UPDATE"

// The caller must own a SERIALIZABLE transaction on the qualified InnoDB user
// table and keep it open through the INSERT. This scan is not an admission gate:
// it neither establishes isolation nor promises uniqueness after COMMIT against
// writers which bypass the compatibility adapter.
//
// storedName is the planned, SQL-unquoted/CP936-converted NVARCHAR value, not the
// earlier WapReg NVARCHAR existence-query parameter. Nicknames are not unique.
func registrationLockedUsernameConflict(ctx context.Context, tx *sql.Tx, storedName string) (bool, error) {
	if tx == nil || !utf8.ValidString(storedName) || len(legacy.TextFromString(storedName)) > 50 {
		return false, registrationWritePending("locked username input/transaction")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	bundle, err := registrationNameResource()
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrRegistrationWritePending, err)
	}
	parameter := sql80resources.SQLText{Units: legacy.TextFromString(storedName)}
	rows, err := tx.QueryContext(ctx, registrationUsernameLockQuery)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	found, havePrevious := false, false
	var previous int64
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return false, err
		}
		if havePrevious && id <= previous {
			return false, registrationWritePending("locked username primary ordering")
		}
		previous, havePrevious = id, true
		if !name.Valid {
			continue
		}
		if !utf8.ValidString(name.String) || len(legacy.TextFromString(name.String)) > 50 {
			return false, registrationWritePending("locked username stored transport/width")
		}
		// Always consume the complete primary range, including rows after a
		// match. A partial scan cannot establish the upper gap lock boundary.
		if found {
			continue
		}
		truth, err := bundle.Equal(sql80resources.SQLText{Units: legacy.TextFromString(name.String)}, parameter)
		if err != nil {
			return false, fmt.Errorf("%w: %w", ErrRegistrationWritePending, err)
		}
		found = truth == sql80resources.SQLTrue
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return found, nil
}
