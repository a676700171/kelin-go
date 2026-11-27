package repository

import (
	"context"
	"errors"
	"slices"
)

// Capture on the configured read lease; do not substitute the stored reference
// DDL for the table that the application will actually query.
func CaptureNativeMemberProfileViewSchema(ctx context.Context, pool NativeAdminDirectPool) (schema NativeMemberProfileViewSchema, err error) {
	if ctx == nil {
		return schema, ErrNativeMemberProfileViewDependency
	}
	conn, leased, cancel, err := pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return schema, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			schema = NativeMemberProfileViewSchema{}
		}
	}()
	rows, err := conn.QueryContext(leased, "SHOW CREATE TABLE `wap2_mobile_ua`")
	if err != nil {
		return schema, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"Table", "Create Table"}) {
		return schema, errors.Join(err, ErrNativeMemberProfileViewDependency)
	}
	if !rows.Next() {
		return schema, errors.Join(rows.Err(), ErrNativeMemberProfileViewDependency)
	}
	var name string
	if err := rows.Scan(&name, &schema.UADDL); err != nil {
		return schema, err
	}
	if rows.Next() || name != "wap2_mobile_ua" {
		return schema, ErrNativeMemberProfileViewDependency
	}
	if err := rows.Err(); err != nil {
		return schema, err
	}
	if _, err := NewNativeMemberProfileViewRepository(pool, schema); err != nil {
		return schema, err
	}
	return schema, nil
}
