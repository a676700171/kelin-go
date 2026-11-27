package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const registrationUsernameCandidates = "SELECT username FROM `user`"
const registrationNicknameCandidates = "SELECT nickname FROM `user` WHERE siteid=?"

var ErrRegistrationNameComparisonPending = errors.New("original registration name comparison pending")

func registrationNameResource() (*sql80resources.Bundle, error) {
	bundle, err := sql80resources.RegistrationNameBundle()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRegistrationNameComparisonPending, err)
	}
	profile := bundle.Profile()
	if !strings.EqualFold(bundle.Digest(), sql80resources.RegistrationNameBundleSHA256) ||
		profile.CID != 0xD024 || profile.LCID != 0x804 || profile.Flags != 0x08030001 || profile.Version != 0 {
		return nil, ErrRegistrationNameComparisonPending
	}
	return bundle, nil
}

// Both original existence queries bind NVARCHAR, unlike the login lookup's
// VARCHAR parameters. MySQL must not prefilter the original CI_AS comparison.
func queryRegistrationNameExists(ctx context.Context, db wapUsernameQueryer, query, value string, args ...any) (bool, error) {
	if query != registrationUsernameCandidates && query != registrationNicknameCandidates || !utf8.ValidString(value) {
		return false, ErrRegistrationNameComparisonPending
	}
	bundle, err := registrationNameResource()
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrRegistrationNameComparisonPending, err)
	}
	parameter := sql80resources.SQLText{Units: legacy.TextFromString(value)}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if found {
			// Drain the result, but do not evaluate rows after the first match.
			continue
		}
		var cell sql.NullString
		if err := rows.Scan(&cell); err != nil {
			return false, err
		}
		stored := sql80resources.SQLText{Null: !cell.Valid}
		if cell.Valid {
			if !utf8.ValidString(cell.String) {
				return false, ErrRegistrationNameComparisonPending
			}
			stored.Units = legacy.TextFromString(cell.String)
		}
		truth, err := bundle.Equal(stored, parameter)
		if err != nil {
			return false, fmt.Errorf("%w: %w", ErrRegistrationNameComparisonPending, err)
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
