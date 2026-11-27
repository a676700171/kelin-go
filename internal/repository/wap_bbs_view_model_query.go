package repository

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapBBSViewModelNativeSQL() string {
	return wapBBSViewModelNativeSQLForColumns(wapBBSViewModelColumns)
}

func wapBBSViewModelNativeSQLForColumns(columns string) string {
	var projection []string
	for _, name := range strings.Split(columns, ",") {
		projection = append(projection, "`"+name+"` AS `"+name+"`")
	}
	// Original PK_id is unique. Reject incompatible imported duplicates instead
	// of inventing an ORDER BY to choose a different TOP 1 row.
	return "SELECT " + strings.Join(projection, ",") + ",COUNT(*) OVER () AS `__view_model_id_count` FROM `wap_bbs` WHERE `id`=? LIMIT 1"
}

func wapBBSViewModelCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	name := strings.ToLower(column)
	if name == "whylock" || name == "book_img" {
		if !utf8.ValidString(value.String) {
			return nil, bbsListPending("view model UTF-16 string mapping")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	}
	if name == "reshow" || name == "hasmoney" || name == "viewtype" {
		bits := 32
		if name == "viewtype" {
			bits = 16
		}
		n, err := strconv.ParseInt(value.String, 10, bits)
		if err != nil || strconv.FormatInt(n, 10) != value.String {
			return nil, bbsListPending("view model original boxed integer")
		}
		if bits == 16 {
			return &auth.WAPBBSListInt16{Value: int16(n)}, nil
		}
		return &auth.WAPCounterInt32{Value: int32(n)}, nil
	}
	return bbsListCell(name, value)
}

func (c *WAPBLLConnection) QueryWAPBBSViewModel(ctx context.Context, id int64) (*auth.WAPCounterDataset, error) {
	return c.queryWAPBBSViewModelColumns(ctx, id, wapBBSViewModelColumns)
}

func (c *WAPBLLConnection) queryWAPBBSViewModelColumns(ctx context.Context, id int64, projection string) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	rows, err := conn.QueryContext(ctx, wapBBSViewModelNativeSQLForColumns(projection), id)
	if err != nil {
		return nil, bbsListQueryError(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	columns := strings.Split(projection, ",")
	if !slices.Equal(names, append(slices.Clone(columns), "__view_model_id_count")) {
		return nil, bbsListPending("view model native projection")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if cells[len(columns)].String != "1" {
			return nil, bbsListPending("view model original unique PK_id domain")
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(columns))}
		for i, column := range columns {
			cell, err := wapBBSViewModelCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCounterDataset(result), nil
}
