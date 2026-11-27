package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

var ErrNativeAdminUserDDLWitness = errors.New("native admin current user DDL witness is unavailable or unconfirmed")

const nativeAdminUserDDLWitnessSQL = "SHOW CREATE TABLE `user`"

func nativeAdminUserDDLWitnessFailure(stage string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%w: %s", ErrNativeAdminUserDDLWitness, stage)
	}
	return fmt.Errorf("%w: %s: %w", ErrNativeAdminUserDDLWitness, stage, cause)
}

func nativeAdminUserDDLWitnessCleanup(out *NativeAdminUserBulkLockSchema, err *error, closeErr, contextErr error) {
	*err = errors.Join(*err, closeErr, contextErr)
	if *err != nil {
		*out = NativeAdminUserBulkLockSchema{}
	}
}

func nativeAdminUserDDLWitnessRead(ctx context.Context, conn *sql.Conn) (ddl string, err error) {
	rows, err := conn.QueryContext(ctx, nativeAdminUserDDLWitnessSQL)
	if err != nil {
		return "", err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
		if err != nil {
			ddl = ""
		}
	}()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"Table", "Create Table"}) {
		return "", nativeAdminUserDDLWitnessFailure("SHOW CREATE projection", err)
	}
	if !rows.Next() {
		return "", nativeAdminUserDDLWitnessFailure("missing current DDL row", rows.Err())
	}
	var table, observed string
	if err := rows.Scan(&table, &observed); err != nil {
		return "", err
	}
	if table != "user" || !utf8.ValidString(observed) || !strings.HasPrefix(observed, "CREATE TABLE `user` (") || !adminSiteSettingsDDLProven(observed) {
		return "", nativeAdminUserDDLWitnessFailure("complete admitted permanent user DDL", nil)
	}
	if rows.Next() {
		return "", nativeAdminUserDDLWitnessFailure("ambiguous current DDL rows", nil)
	}
	if err := errors.Join(rows.Err(), ctx.Err()); err != nil {
		return "", err
	}
	return observed, nil
}

// The parent explicitly calls this at startup with its actual bound read pool.
// No stored receipt, inferred schema, command-pool alias or request input is used.
func CaptureNativeAdminUserBulkLockSchema(ctx context.Context, pool NativeAdminDirectPool) (out NativeAdminUserBulkLockSchema, err error) {
	conn, leased, cancel, err := pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() { nativeAdminUserDDLWitnessCleanup(&out, &err, conn.Close(), leased.Err()) }()
	ddl, err := nativeAdminUserDDLWitnessRead(leased, conn)
	if err != nil {
		return out, err
	}
	if err := guardNativeAdminDirectBinding(leased, conn, pool.Binding); err != nil {
		return out, err
	}
	if err := leased.Err(); err != nil {
		return out, err
	}
	out.UserDDL = ddl
	return out, nil
}
