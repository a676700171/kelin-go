package auth

import (
	"context"
	"fmt"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

// This capability belongs to the saved _ConnStr owner, independently of
// _InstanceName and any per-request user DAL.
type WAPAllCountConnection interface {
	QueryAllCount(context.Context, int32, legacy.Text) (*WAPAllCountDataset, error)
}

type WAPAllCountInt64Formatter func(int64) (legacy.Text, error)

// These objects represent only the actual SUM(bigint) DataSet shape. They are
// not a general DataTable engine or a culture-sensitive column-name matcher.
type WAPAllCountDataset struct{ Tables *WAPAllCountTables }
type WAPAllCountTables struct{ Values []*WAPAllCountTable }
type WAPAllCountTable struct{ Rows *WAPAllCountRows }
type WAPAllCountRows struct{ Values []*WAPAllCountRow }
type WAPAllCountRow struct{ MM any }
type WAPAllCountInt64 struct{ Value int64 }
type WAPAllCountDBNull struct{}

var wapAllCountDBNull = &WAPAllCountDBNull{}

// SQL SUM without GROUP BY returns one row even for an empty/all-null source.
// Preserve the boxed value until the original Object.ToString boundary.
func NewWAPAllCountDataset(value *int64) *WAPAllCountDataset {
	var cell any = wapAllCountDBNull
	if value != nil {
		cell = &WAPAllCountInt64{Value: *value}
	}
	return &WAPAllCountDataset{Tables: &WAPAllCountTables{Values: []*WAPAllCountTable{{
		Rows: &WAPAllCountRows{Values: []*WAPAllCountRow{{MM: cell}}},
	}}}}
}

type WAPAllCountDataIndexError struct {
	Collection string
	Index      int32
}

func (e *WAPAllCountDataIndexError) Error() string {
	return fmt.Sprintf("original GetAllCount %s index %d is out of range", e.Collection, e.Index)
}
func (e *WAPAllCountDataIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

// Each callback reads its supplied object at that exact boundary. No collection
// or cell is cached across the leaf's repeated reads.
func WAPAllCountDatasetSteps(formatInt64 WAPAllCountInt64Formatter) WAPAllCountSteps {
	return WAPAllCountSteps{
		Tables: func(v any) (any, error) {
			data, ok := v.(*WAPAllCountDataset)
			if !ok {
				return nil, wapAllCountPending("typed SUM DataSet")
			}
			if data == nil {
				return nil, legacy.ErrCLRNullString
			}
			return data.Tables, nil
		},
		Table: func(v any, index int32) (any, error) {
			tables, ok := v.(*WAPAllCountTables)
			if !ok {
				return nil, wapAllCountPending("typed SUM table collection")
			}
			if tables == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(tables.Values)) {
				return nil, &WAPAllCountDataIndexError{"tables", index}
			}
			return tables.Values[index], nil
		},
		Rows: func(v any) (any, error) {
			table, ok := v.(*WAPAllCountTable)
			if !ok {
				return nil, wapAllCountPending("typed SUM table")
			}
			if table == nil {
				return nil, legacy.ErrCLRNullString
			}
			return table.Rows, nil
		},
		Count: func(v any) (int32, error) {
			rows, ok := v.(*WAPAllCountRows)
			if !ok {
				return 0, wapAllCountPending("typed SUM row collection")
			}
			if rows == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(rows.Values) > math.MaxInt32 {
				return 0, wapAllCountPending("CLR row collection capacity")
			}
			return int32(len(rows.Values)), nil
		},
		Row: func(v any, index int32) (any, error) {
			rows, ok := v.(*WAPAllCountRows)
			if !ok {
				return nil, wapAllCountPending("typed SUM row collection")
			}
			if rows == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(rows.Values)) {
				return nil, &WAPAllCountDataIndexError{"rows", index}
			}
			return rows.Values[index], nil
		},
		Cell: func(v any, name legacy.Text) (any, error) {
			row, ok := v.(*WAPAllCountRow)
			if !ok {
				return nil, wapAllCountPending("typed SUM row")
			}
			if row == nil {
				return nil, legacy.ErrCLRNullString
			}
			if !slices.Equal(name, legacy.TextFromString("mm")) {
				return nil, wapAllCountPending("non-SUM column-name lookup")
			}
			return row.MM, nil
		},
		ToString: func(v any) (legacy.Text, error) {
			switch cell := v.(type) {
			case *WAPAllCountDBNull:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.Text{}, nil
			case *WAPAllCountInt64:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				if formatInt64 == nil {
					return nil, wapAllCountPending("Int64.ToString CurrentCulture")
				}
				return formatInt64(cell.Value)
			case nil:
				return nil, legacy.ErrCLRNullString
			default:
				return nil, wapAllCountPending("non-SUM boxed value ToString")
			}
		},
	}
}

func (r *WAPCacheRuntime) GetAllCount(ctx context.Context, formatInt64 WAPAllCountInt64Formatter) (legacy.Text, error) {
	p := WAPAllCountDatasetSteps(formatInt64)
	p.Connection = func() (any, error) { return r.ConnectionHandle() }
	p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
		connection, ok := owner.(WAPAllCountConnection)
		if !ok {
			return nil, wapAllCountPending("GetAllCount resolved _ConnStr")
		}
		data, err := connection.QueryAllCount(ctx, command, source)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	return GetWAPAllCount(p)
}
