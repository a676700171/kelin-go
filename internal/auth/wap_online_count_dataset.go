package auth

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPOnlineCountConnection interface {
	QueryOnlineCount(context.Context, int32, legacy.Text) (*WAPOnlineCountDataset, error)
}

type WAPOnlineCountInt32Formatter func(int32) (legacy.Text, error)
type WAPOnlineCountDataset struct{ Tables *WAPOnlineCountTables }
type WAPOnlineCountTables struct{ Values []*WAPOnlineCountTable }
type WAPOnlineCountTable struct{ Rows *WAPOnlineCountRows }
type WAPOnlineCountRows struct{ Values []*WAPOnlineCountRow }
type WAPOnlineCountRow struct{ Cells []any }
type WAPOnlineCountInt32 struct{ Value int32 }
type WAPOnlineCountDBNull struct{}

// Real COUNT(fid) without GROUP BY is one row containing boxed Int32. The
// nullable factory also represents a controlled DBNull boundary without a
// COALESCE or an early Object.ToString call.
func NewWAPOnlineCountDataset(value *int32) *WAPOnlineCountDataset {
	var cell any = &WAPOnlineCountDBNull{}
	if value != nil {
		cell = &WAPOnlineCountInt32{Value: *value}
	}
	return &WAPOnlineCountDataset{Tables: &WAPOnlineCountTables{Values: []*WAPOnlineCountTable{{
		Rows: &WAPOnlineCountRows{Values: []*WAPOnlineCountRow{{Cells: []any{cell}}}},
	}}}}
}

type WAPOnlineCountDataIndexError struct {
	Collection string
	Index      int32
}

func (e *WAPOnlineCountDataIndexError) Error() string {
	return fmt.Sprintf("original GetOnlineCount %s index %d is out of range", e.Collection, e.Index)
}
func (e *WAPOnlineCountDataIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

func FormatWAPOnlineCountInt32Nonnegative(value int32) (legacy.Text, error) {
	if value < 0 {
		return nil, wapOnlineCountPending("negative Int32.ToString CurrentCulture")
	}
	return legacy.TextFromString(strconv.FormatInt(int64(value), 10)), nil
}

// Minimal ordinal DataSet access for the actual COUNT projection, not a
// replacement generic DataTable/culture/comparison implementation.
func WAPOnlineCountDatasetSteps(format WAPOnlineCountInt32Formatter) WAPOnlineCountSteps {
	indexError := func(collection string, index int32) error { return &WAPOnlineCountDataIndexError{collection, index} }
	return WAPOnlineCountSteps{
		Tables: func(v any) (any, error) {
			data, ok := v.(*WAPOnlineCountDataset)
			if !ok {
				return nil, wapOnlineCountPending("typed COUNT DataSet")
			}
			if data == nil {
				return nil, legacy.ErrCLRNullString
			}
			return data.Tables, nil
		},
		Table: func(v any, index int32) (any, error) {
			tables, ok := v.(*WAPOnlineCountTables)
			if !ok {
				return nil, wapOnlineCountPending("typed COUNT table collection")
			}
			if tables == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(tables.Values)) {
				return nil, indexError("tables", index)
			}
			return tables.Values[index], nil
		},
		Rows: func(v any) (any, error) {
			table, ok := v.(*WAPOnlineCountTable)
			if !ok {
				return nil, wapOnlineCountPending("typed COUNT table")
			}
			if table == nil {
				return nil, legacy.ErrCLRNullString
			}
			return table.Rows, nil
		},
		Count: func(v any) (int32, error) {
			rows, ok := v.(*WAPOnlineCountRows)
			if !ok {
				return 0, wapOnlineCountPending("typed COUNT row collection")
			}
			if rows == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(rows.Values) > math.MaxInt32 {
				return 0, wapOnlineCountPending("CLR row collection capacity")
			}
			return int32(len(rows.Values)), nil
		},
		Row: func(v any, index int32) (any, error) {
			rows, ok := v.(*WAPOnlineCountRows)
			if !ok {
				return nil, wapOnlineCountPending("typed COUNT row collection")
			}
			if rows == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(rows.Values)) {
				return nil, indexError("rows", index)
			}
			return rows.Values[index], nil
		},
		Cell: func(v any, index int32) (any, error) {
			row, ok := v.(*WAPOnlineCountRow)
			if !ok {
				return nil, wapOnlineCountPending("typed COUNT row")
			}
			if row == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(row.Cells)) {
				return nil, indexError("columns", index)
			}
			return row.Cells[index], nil
		},
		ToString: func(v any) (legacy.Text, error) {
			switch cell := v.(type) {
			case *WAPOnlineCountDBNull:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.Text{}, nil
			case *WAPOnlineCountInt32:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format == nil {
					return nil, wapOnlineCountPending("Int32.ToString CurrentCulture")
				}
				return format(cell.Value)
			case nil:
				return nil, legacy.ErrCLRNullString
			default:
				return nil, wapOnlineCountPending("non-COUNT boxed value ToString")
			}
		},
	}
}

func (r *WAPCacheRuntime) GetOnlineCount(ctx context.Context, kind, site legacy.Text) (legacy.Text, error) {
	p := WAPOnlineCountDatasetSteps(FormatWAPOnlineCountInt32Nonnegative)
	p.Connection = func() (any, error) { return r.ConnectionHandle() }
	p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
		connection, ok := owner.(WAPOnlineCountConnection)
		if !ok {
			return nil, wapOnlineCountPending("GetOnlineCount resolved _ConnStr")
		}
		data, err := connection.QueryOnlineCount(ctx, command, source)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	return GetWAPOnlineCount(kind, site, p)
}
