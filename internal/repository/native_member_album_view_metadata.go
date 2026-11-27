package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
)

var ErrNativeMemberAlbumViewWitnessRequired = errors.New("native album read view requires actual captured full column metadata witness")

type NativeMemberAlbumViewReadAdmission struct {
	View, WitnessSource            string
	ShowCreateError, MetadataError error
}

func nativeAlbumShowViewDenied(cause error) bool {
	var value *mysql.MySQLError
	return errors.As(cause, &value) && value.Number == 1142
}
func nativeAlbumViewReadFallbackAllowed(write bool, cause error) bool {
	return !write && nativeAlbumShowViewDenied(cause)
}

var nativeAlbumViewMetadataColumns = []string{"ORDINAL_POSITION", "COLUMN_NAME", "COLUMN_TYPE", "IS_NULLABLE", "COLUMN_DEFAULT", "EXTRA", "CHARACTER_SET_NAME", "COLLATION_NAME", "GENERATION_EXPRESSION"}

// Reuse the already captured UserInfo schema witness, not a guessed view JOIN
// or an invented SHOW result. A class view requires the actual physical-name
// full witness supplied by the parent-owned metadata integration, not a name
// guessed from a failed SHOW or inferred from a live request.
func nativeAlbumCapturedViewProjection(table string) ([]string, error) {
	if table != "wap_album_view" && table != "ClassSystypeView" && table != "classsystypeview" {
		return nil, ErrNativeMemberAlbumViewWitnessRequired
	}
	witness, e := nativeUserInfoSchema(table)
	if e != nil {
		return nil, errors.Join(ErrNativeMemberAlbumViewWitnessRequired, e)
	}
	if witness.Type != "VIEW" || !slices.Equal(witness.Columns, nativeAlbumViewMetadataColumns) || len(witness.Rows) == 0 || table == "wap_album_view" && len(witness.Rows) != 20 {
		return nil, ErrNativeMemberAlbumViewWitnessRequired
	}
	projection := make([]string, len(witness.Rows))
	seen := map[string]bool{}
	for i, row := range witness.Rows {
		if len(row) != 9 || !row[0].Valid || row[0].Text != strconv.Itoa(i+1) || !row[1].Valid || row[1].Text == "" {
			return nil, ErrNativeMemberAlbumViewWitnessRequired
		}
		key := strings.ToLower(row[1].Text)
		if seen[key] {
			return nil, ErrNativeMemberAlbumViewWitnessRequired
		}
		seen[key] = true
		projection[i] = row[1].Text
	}
	return projection, nil
}

func (r NativeMemberAlbumRepository) admitViewReadAfterShowDenied(ctx context.Context, c *sql.Conn, table string, showError error) (err error) {
	if !nativeAlbumShowViewDenied(showError) {
		return showError
	}
	physical, e := r.physicalName(table)
	if e != nil {
		return errors.Join(showError, e)
	}
	defer func() {
		if r.ObserveViewReadAdmission != nil {
			r.ObserveViewReadAdmission(NativeMemberAlbumViewReadAdmission{View: physical, WitnessSource: "native-member-userinfo-schema-capture", ShowCreateError: showError, MetadataError: err})
		}
	}()
	if ctx == nil || c == nil {
		return errors.Join(showError, auth.ErrNativeMemberAlbum)
	}
	if _, e := nativeAlbumCapturedViewProjection(physical); e != nil {
		return errors.Join(showError, e)
	}
	// Existing guardian verifies actual TABLE_TYPE=VIEW and every cell of all
	// nine ordered information_schema metadata columns on this same lease.
	// This is strictly read-only; no trigger/FK/write capability is inferred.
	if e := guardNativeMemberUserInfoSchema(ctx, c, physical, false); e != nil {
		return errors.Join(showError, e)
	}
	return nil
}

// Both original personal/public album plans still SELECT * from the same real
// view with their original scope/order/TOP lowering. Validate all twenty result
// names even on empty result sets before the existing typed DAL mapper runs.
func readNativeAlbumViewRows(ctx context.Context, c *sql.Conn, query string, args ...any) (out []referenceUserInfoRow, err error) {
	expected, e := nativeAlbumCapturedViewProjection("wap_album_view")
	if e != nil {
		return nil, e
	}
	rows, e := c.QueryContext(ctx, query, args...)
	if e != nil {
		return nil, fmt.Errorf("native album actual view SELECT: %w", e)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, e := rows.Columns()
	if e != nil {
		return nil, e
	}
	if !slices.Equal(columns, expected) {
		return nil, fmt.Errorf("%w: native album actual view projection changed", auth.ErrNativeMemberAlbum)
	}
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(values))
		for i := range values {
			dest[i] = &values[i]
		}
		if e := rows.Scan(dest...); e != nil {
			return nil, e
		}
		row := make(referenceUserInfoRow, len(columns))
		for i, column := range columns {
			row[strings.ToLower(column)] = values[i]
		}
		out = append(out, row)
	}
	if e := rows.Err(); e != nil {
		return nil, e
	}
	return out, nil
}
