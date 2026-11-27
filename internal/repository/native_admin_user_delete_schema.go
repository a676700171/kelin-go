package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
)

func nativeAdminUserDeleteDDLColumns(ddl string) []string {
	var columns []string
	for _, line := range strings.Split(ddl, "\n") {
		if !strings.HasPrefix(line, "  `") {
			continue
		}
		end := strings.IndexByte(line[3:], '`')
		if end < 1 {
			return nil
		}
		columns = append(columns, line[3:3+end])
	}
	return columns
}

func nativeAdminUserDeleteDDLMatches(witness, observed string) bool {
	if witness == "" || observed == "" {
		return false
	}
	expected, actual := strings.Split(witness, "\n"), strings.Split(observed, "\n")
	if len(expected) != len(actual) {
		return false
	}
	for i := range expected {
		if i == len(expected)-1 {
			if visitWriteDDLIdentityLine(expected[i]) != visitWriteDDLIdentityLine(actual[i]) {
				return false
			}
		} else if expected[i] != actual[i] {
			return false
		}
	}
	return true
}

func nativeAdminUserDeleteDDLRead(ctx context.Context, conn *sql.Conn, table string) (ddl string, err error) {
	rows, err := conn.QueryContext(ctx, "SHOW CREATE TABLE `"+table+"`")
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
		return "", errors.Join(auth.ErrNativeAdminUserDeleteDependency, err)
	}
	if !rows.Next() {
		return "", errors.Join(auth.ErrNativeAdminUserDeleteDependency, rows.Err())
	}
	var name, observed string
	if err := rows.Scan(&name, &observed); err != nil {
		return "", err
	}
	if name != table || !utf8.ValidString(observed) || !strings.HasPrefix(observed, "CREATE TABLE `"+table+"` (") {
		return "", auth.ErrNativeAdminUserDeleteDependency
	}
	if rows.Next() {
		return "", auth.ErrNativeAdminUserDeleteDependency
	}
	if err := errors.Join(rows.Err(), ctx.Err()); err != nil {
		return "", err
	}
	return observed, nil
}

// Capture exact per-environment metadata from the bound read pool at startup.
// This is not an imported local receipt or a SQL Server routine fallback.
func CaptureNativeAdminUserDeleteSchema(ctx context.Context, pool NativeAdminDirectPool) (out NativeAdminUserDeleteSchema, err error) {
	conn, leased, cancel, err := pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			out = NativeAdminUserDeleteSchema{}
		}
	}()
	witness := NativeAdminUserDeleteSchema{TableDDL: make(map[string]string, len(nativeAdminUserDeleteTables))}
	for _, spec := range nativeAdminUserDeleteTables {
		ddl, err := nativeAdminUserDeleteDDLRead(leased, conn, spec.table)
		if err != nil {
			return out, err
		}
		columns := nativeAdminUserDeleteDDLColumns(ddl)
		if !slices.ContainsFunc(columns, func(column string) bool { return strings.EqualFold(column, spec.column) }) {
			return out, auth.ErrNativeAdminUserDeleteDependency
		}
		witness.TableDDL[spec.table] = ddl
	}
	if !adminSiteSettingsDDLProven(witness.TableDDL["user"]) {
		return out, auth.ErrNativeAdminUserDeleteDependency
	}
	if err := guardNativeAdminDirectBinding(leased, conn, pool.Binding); err != nil {
		return out, err
	}
	if err := leased.Err(); err != nil {
		return out, err
	}
	out = witness
	return out, nil
}
