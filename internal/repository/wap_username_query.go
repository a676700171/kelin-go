package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

// MySQL collation cannot safely prefilter the original CI_AS equality. Apply
// both original name predicates before TOP 1, using one ordered site snapshot.
const wapByNameCandidates = "SELECT password, lockuser, userid, username, MailServerUserName FROM `user` WHERE siteid = ? ORDER BY userid DESC"

var ErrWAPUsernameComparisonPending = errors.New("original WAP username comparison adapter pending")

type wapUsernameQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func wapUsernameParameters(site int64, username legacy.Text) ([2]legacy.Text, error) {
	var names [2]legacy.Text
	var err error
	// DbHelperSQL maps a null parameter to DBNull; concatenating the site ID
	// with a null string still produces the non-null site ID parameter.
	if username != nil {
		names[0], err = legacy.SQLVarCharCP936(username)
		if err != nil {
			return names, err
		}
	}
	names[1], err = legacy.SQLVarCharCP936(append(legacy.TextFromString(strconv.FormatInt(site, 10)), username...))
	return names, err
}

func wapUsernameResource() (*sql80resources.Bundle, error) {
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		return nil, fmt.Errorf("%w: resource load: %w", ErrWAPUsernameComparisonPending, err)
	}
	profile := bundle.Profile()
	if !strings.EqualFold(bundle.Digest(), sql80resources.OriginalBundleSHA256) || profile.CID != 0xD024 ||
		profile.LCID != 0x804 || profile.Flags != 0x08030001 || profile.Version != 0 {
		return nil, fmt.Errorf("%w: SQL80 CI_AS resource profile", ErrWAPUsernameComparisonPending)
	}
	return bundle, nil
}

func wapUsernameMatches(ctx context.Context, bundle *sql80resources.Bundle, cell sql.NullString, names [2]legacy.Text) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	stored := sql80resources.SQLText{Null: !cell.Valid}
	if cell.Valid {
		if !utf8.ValidString(cell.String) {
			return false, fmt.Errorf("%w: username UTF-8 storage", ErrWAPUsernameComparisonPending)
		}
		stored.Units = legacy.TextFromString(cell.String)
	}
	// The saved scalar ABI supports 50 UTF-16 units on the column side,
	// including the online backup's nvarchar(50), but longer right operands.
	// Never truncate either side or CP936-convert the stored NVARCHAR value.
	matched := false
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		truth, err := bundle.Equal(stored, sql80resources.SQLText{Null: name == nil, Units: name})
		if err != nil {
			return false, fmt.Errorf("%w: scalar evaluation: %w", ErrWAPUsernameComparisonPending, err)
		}
		matched = matched || truth == sql80resources.SQLTrue
	}
	return matched, nil
}

func queryWAPByName(ctx context.Context, queryer wapUsernameQueryer, site int64, username legacy.Text) (*auth.Account, error) {
	names, err := wapUsernameParameters(site, username)
	if err != nil {
		return nil, err
	}
	bundle, err := wapUsernameResource()
	if err != nil {
		return nil, err
	}
	rows, err := queryer.QueryContext(ctx, wapByNameCandidates, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var selected [5]sql.NullString
	found := false
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if found {
			// Finish the single result stream before returning an account. Do
			// not convert or compare later rows that TOP 1 would not return.
			continue
		}
		var cells [5]sql.NullString
		if err := rows.Scan(&cells[0], &cells[1], &cells[2], &cells[3], &cells[4]); err != nil {
			return nil, err
		}
		match, err := wapUsernameMatches(ctx, bundle, cells[3], names)
		if err != nil {
			return nil, err
		}
		if match {
			selected, found = cells, true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return mapWAPAccount(selected)
}
