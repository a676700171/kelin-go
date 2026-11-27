package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// MySQL's binary vuser index is not the original Chinese_PRC_CI_AS predicate.
// Read the keys with the values in one snapshot and compare without altering
// the schema. Multiple equivalent keys cannot acquire an invented TOP winner.
const wapCountSQL = "SELECT `vuser`,`vtoday`,`vyestaday`,`vtotal`,`vmonth`,`vweek` FROM `vcount`"

var wapCountColumns = []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"}

func countStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPCountPending, stage)
}

func parseWAPCountSQL(source legacy.Text) (string, error) {
	prefix := legacy.TextFromString("select top 1 vtoday,vyestaday,vtotal,vmonth,vweek from vcount where vuser='")
	if len(source) < len(prefix)+1 || !slices.Equal(source[:len(prefix)], prefix) || source[len(source)-1] != '\'' {
		return "", countStoragePending("non-GetCount SELECT shape")
	}
	name := source[len(prefix) : len(source)-1]
	for _, unit := range name {
		if (unit >= 'a' && unit <= 'z') || (unit >= 'A' && unit <= 'Z') || (unit >= '0' && unit <= '9') || unit == '.' || unit == '_' || unit == '@' || unit == '-' || unit == ' ' {
			continue
		}
		// Original non-N SQL literals use CP936, not a VarChar(50) parameter.
		// Quoting, expressions and wider collation/codepage cases need evidence.
		return "", countStoragePending("original vuser literal grammar/codepage/comparison")
	}
	// There is deliberately no parameter-size truncation in the original leaf.
	return name.String(), nil
}

func wapCountComparisonKey(name string) (string, error) {
	return wapVuserComparisonKey(name)
}

func (c *WAPBLLConnection) QueryCount(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	if c == nil || c.Users.DB == nil {
		return nil, countStoragePending("GetCount saved connection database mapping")
	}
	ctx, cancel := context.WithTimeout(ctx, c.Users.Timeout)
	defer cancel()
	conn, err := c.Users.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 {
		return nil, countStoragePending("non-Text command type")
	}
	name, err := parseWAPCountSQL(source)
	if err != nil {
		return nil, err
	}
	key, err := wapCountComparisonKey(name)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, wapCountSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, append([]string{"vuser"}, wapCountColumns...)) {
		return nil, countStoragePending("MySQL GetCount projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != len(wapCountColumns)+1 {
		return nil, countStoragePending("MySQL GetCount column type count")
	}
	for n, typ := range types {
		expected := "BIGINT"
		if n == 0 || n == 4 {
			expected = "VARCHAR"
		}
		if typ.DatabaseTypeName() != expected {
			return nil, countStoragePending("MySQL GetCount boxed column type mapping")
		}
	}
	var result []*auth.WAPCountRow
	for rows.Next() {
		values := make([]sql.NullString, len(wapCountColumns)+1)
		dest := make([]any, len(values))
		for n := range values {
			dest[n] = &values[n]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !values[0].Valid {
			continue
		}
		storedKey, err := wapCountComparisonKey(values[0].String)
		if err != nil {
			return nil, err
		}
		if storedKey != key {
			continue
		}
		if len(result) != 0 {
			return nil, countStoragePending("unique vuser/TOP ordering witness returned multiple rows")
		}
		row, err := translateWAPCountRow(values[1:])
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCountDataset(result), nil
}

func translateWAPCountRow(values []sql.NullString) (*auth.WAPCountRow, error) {
	if len(values) != len(wapCountColumns) {
		return nil, countStoragePending("GetCount row width")
	}
	row := &auth.WAPCountRow{Cells: make(map[string]any, len(values))}
	for n, value := range values {
		var cell any
		if !value.Valid {
			cell = &auth.WAPCountDBNull{}
		} else if n == 3 {
			if !utf8.ValidString(value.String) {
				return nil, countStoragePending("MySQL vmonth UTF-8 to original UTF-16")
			}
			cell = &auth.WAPCountString{Value: legacy.TextFromString(value.String)}
		} else {
			v, err := strconv.ParseInt(value.String, 10, 64)
			if err != nil {
				return nil, countStoragePending("MySQL GetCount BIGINT value")
			}
			cell = &auth.WAPCountInt64{Value: v}
		}
		row.Cells[wapCountColumns[n]] = cell
	}
	return row, nil
}
