package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMyFileClassAdminUnavailable = errors.New("native MyFile class administrator lookup unavailable")

const nativeMyFileClassAdminSQL = "SELECT `classid` FROM `class` WHERE `userid`=? AND `adminusername` IS NOT NULL AND `adminusername`<>'' AND CONCAT('|',`adminusername`,'|') LIKE ? LIMIT 1"

func nativeMyFileClassAdminError(stage string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%w: %s", ErrNativeMyFileClassAdminUnavailable, stage)
	}
	return fmt.Errorf("%w: %s: %w", ErrNativeMyFileClassAdminUnavailable, stage, cause)
}

func nativeMyFileClassAdminNumeric(text legacy.Text) bool {
	if len(text) == 0 {
		return false
	}
	trimmed := text.Trim()
	if len(trimmed) > 0 && trimmed[0] == '-' {
		return false
	}
	_, err := legacy.ParseCLRInt64ZhCN(text)
	return err == nil
}

// The authenticated producer supplies the sealed original userid text. Numeric
// parsing is only a validity gate: never replace 01001, +1001 or padded text
// with the parsed decimal value when building the full pipe-token pattern.
func (r Users) IsNativeMyFileClassAdminText(ctx context.Context, siteID int64, userIDText legacy.Text) (allowed bool, err error) {
	userIDText = slices.Clone(userIDText)
	if !nativeMyFileClassAdminNumeric(userIDText) {
		return false, nil
	}
	if siteID <= 0 {
		return false, nativeMyFileClassAdminError("authenticated site scope", nil)
	}
	if ctx == nil {
		return false, nativeMyFileClassAdminError("nil context", nil)
	}
	if cause := ctx.Err(); cause != nil {
		return false, nativeMyFileClassAdminError("request context", cause)
	}
	if r.DB == nil {
		return false, nativeMyFileClassAdminError("native database pool", nil)
	}
	if r.Timeout < 0 {
		return false, nativeMyFileClassAdminError("negative timeout", nil)
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, cause := r.DB.Conn(ctx)
	if cause != nil {
		return false, nativeMyFileClassAdminError("open native connection", cause)
	}
	defer func() {
		if cause := conn.Close(); cause != nil && err == nil {
			allowed = false
			err = nativeMyFileClassAdminError("close native connection", cause)
		}
	}()

	pattern := "%|" + userIDText.String() + "|%"
	rows, cause := conn.QueryContext(ctx, nativeMyFileClassAdminSQL, siteID, pattern)
	if cause != nil {
		return false, nativeMyFileClassAdminError("read full-site class administrator", cause)
	}
	defer func() {
		if cause := rows.Close(); cause != nil && err == nil {
			allowed = false
			err = nativeMyFileClassAdminError("close class administrator rows", cause)
		}
	}()
	columns, cause := rows.Columns()
	if cause != nil {
		return false, nativeMyFileClassAdminError("read projection", cause)
	}
	if !slices.Equal(columns, []string{"classid"}) {
		return false, nativeMyFileClassAdminError("unexpected projection", nil)
	}
	if rows.Next() {
		// Source tests row existence only; NULL or an otherwise unparsed classid
		// cell is still a matching row, not a fabricated ID conversion failure.
		var ignored any
		if cause := rows.Scan(&ignored); cause != nil {
			return false, nativeMyFileClassAdminError("scan existence row", cause)
		}
		allowed = true
		if rows.Next() {
			return false, nativeMyFileClassAdminError("LIMIT 1 returned multiple rows", nil)
		}
	}
	if cause := rows.Err(); cause != nil {
		return false, nativeMyFileClassAdminError("read class administrator rows", cause)
	}
	if cause := rows.Close(); cause != nil {
		return false, nativeMyFileClassAdminError("close class administrator rows", cause)
	}
	if cause := ctx.Err(); cause != nil {
		return false, nativeMyFileClassAdminError("completed request context", cause)
	}
	return allowed, nil
}
