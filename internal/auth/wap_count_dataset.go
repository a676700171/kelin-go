package auth

import (
	"context"
	"fmt"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

// GetCount uses the saved _ConnStr, not the mutable _InstanceName.
type WAPCountConnection interface {
	QueryCount(context.Context, int32, legacy.Text) (*WAPCountDataset, error)
}

type WAPCountInt64Formatter func(int64) (legacy.Text, error)

type WAPCountDataset struct{ Tables *WAPCountTables }
type WAPCountTables struct{ Values []*WAPCountTable }
type WAPCountTable struct{ Rows *WAPCountRows }
type WAPCountRows struct{ Values []*WAPCountRow }
type WAPCountRow struct{ Cells map[string]any }
type WAPCountInt64 struct{ Value int64 }
type WAPCountString struct{ Value legacy.Text }
type WAPCountDBNull struct{}

// Only the five exact production column names are represented here. The
// original DataColumn culture/ambiguity lookup remains an oracle boundary.
func NewWAPCountDataset(rows []*WAPCountRow) *WAPCountDataset {
	return &WAPCountDataset{Tables: &WAPCountTables{Values: []*WAPCountTable{{Rows: &WAPCountRows{Values: rows}}}}}
}

type WAPCountDataIndexError struct {
	Collection string
	Index      int32
}

func (e *WAPCountDataIndexError) Error() string {
	return fmt.Sprintf("original GetCount %s index %d is out of range", e.Collection, e.Index)
}
func (e *WAPCountDataIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

type WAPCountDataColumnError struct{ Name legacy.Text }

func (e *WAPCountDataColumnError) Error() string {
	return "original GetCount column was not found: " + e.Name.String()
}
func (e *WAPCountDataColumnError) CLRType() string { return "System.ArgumentException" }

func WAPCountDatasetSteps(formatInt64 WAPCountInt64Formatter) WAPCountSteps {
	return WAPCountSteps{
		Tables: func(v any) (any, error) {
			data, ok := v.(*WAPCountDataset)
			if !ok {
				return nil, wapCountPending("typed DataSet")
			}
			if data == nil {
				return nil, legacy.ErrCLRNullString
			}
			return data.Tables, nil
		},
		Table: func(v any, index int32) (any, error) {
			tables, ok := v.(*WAPCountTables)
			if !ok {
				return nil, wapCountPending("typed table collection")
			}
			if tables == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(tables.Values)) {
				return nil, &WAPCountDataIndexError{"tables", index}
			}
			return tables.Values[index], nil
		},
		Rows: func(v any) (any, error) {
			table, ok := v.(*WAPCountTable)
			if !ok {
				return nil, wapCountPending("typed table")
			}
			if table == nil {
				return nil, legacy.ErrCLRNullString
			}
			return table.Rows, nil
		},
		Count: func(v any) (int32, error) {
			rows, ok := v.(*WAPCountRows)
			if !ok {
				return 0, wapCountPending("typed row collection")
			}
			if rows == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(rows.Values) > math.MaxInt32 {
				return 0, wapCountPending("CLR row collection capacity")
			}
			return int32(len(rows.Values)), nil
		},
		Row: func(v any, index int32) (any, error) {
			rows, ok := v.(*WAPCountRows)
			if !ok {
				return nil, wapCountPending("typed row collection")
			}
			if rows == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(rows.Values)) {
				return nil, &WAPCountDataIndexError{"rows", index}
			}
			return rows.Values[index], nil
		},
		Cell: func(v any, name legacy.Text) (any, error) {
			row, ok := v.(*WAPCountRow)
			if !ok {
				return nil, wapCountPending("typed row")
			}
			if row == nil {
				return nil, legacy.ErrCLRNullString
			}
			for _, expected := range []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"} {
				if slices.Equal(name, legacy.TextFromString(expected)) {
					cell, found := row.Cells[expected]
					if !found {
						return nil, &WAPCountDataColumnError{Name: name}
					}
					return cell, nil
				}
			}
			return nil, wapCountPending("non-GetCount column lookup")
		},
		ToString: func(v any) (legacy.Text, error) {
			switch cell := v.(type) {
			case *WAPCountDBNull:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.Text{}, nil
			case *WAPCountString:
				if cell == nil || cell.Value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return cell.Value, nil
			case *WAPCountInt64:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				if formatInt64 == nil {
					return nil, wapCountPending("Int64.ToString CurrentCulture")
				}
				return formatInt64(cell.Value)
			case nil:
				return nil, legacy.ErrCLRNullString
			default:
				return nil, wapCountPending("unsupported boxed value ToString")
			}
		},
	}
}

func (r *WAPCacheRuntime) GetCount(ctx context.Context, kind, site legacy.Text, formatInt64 WAPCountInt64Formatter) (legacy.Text, error) {
	p := WAPCountDatasetSteps(formatInt64)
	p.Connection = func() (any, error) { return r.ConnectionHandle() }
	p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
		connection, ok := owner.(WAPCountConnection)
		if !ok {
			return nil, wapCountPending("GetCount resolved _ConnStr")
		}
		data, err := connection.QueryCount(ctx, command, source)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	return GetWAPCount(kind, site, p)
}
