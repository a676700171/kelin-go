package auth

import (
	"context"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPUserVisitParameter struct {
	Name         legacy.Text
	Type         int32
	Value        legacy.Text
	AttachedNull bool
}

type WAPUserVisitDataset struct{ Tables *WAPUserVisitTables }
type WAPUserVisitTables struct{ Values []*WAPUserVisitTable }
type WAPUserVisitTable struct{ Rows *WAPUserVisitRows }
type WAPUserVisitRows struct{ Values []*WAPUserVisitRow }
type WAPUserVisitRow struct{ Cells map[string]any }

type WAPUserVisitConnection interface {
	QueryWAPUserVisit(context.Context, int32, legacy.Text, []*WAPUserVisitParameter) (*WAPUserVisitDataset, error)
	ExecuteWAPUserVisitQuery(context.Context, legacy.Text) (int32, error)
}

func NewWAPUserVisitDataset(rows []*WAPUserVisitRow) *WAPUserVisitDataset {
	return &WAPUserVisitDataset{Tables: &WAPUserVisitTables{Values: []*WAPUserVisitTable{{Rows: &WAPUserVisitRows{Values: rows}}}}}
}

func userVisitDatasetPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPUserVisitDALPending, stage)
}

// The saved provider and request context are bound once. Unknown fields or CLR
// boxes remain pending; no cached row/cell replaces the original repeated reads.
func WAPUserVisitDatasetSteps(ctx context.Context, owner any) WAPUserVisitDALSteps {
	p := WAPUserVisitDALSteps{
		Connection: func() (any, error) { return owner, nil },
		NewParameter: func(name legacy.Text, typ int32) (any, error) {
			valid := (typ == 0 && (slices.Equal(name, legacy.TextFromString("@siteid")) || slices.Equal(name, legacy.TextFromString("@userid")))) ||
				(typ == 12 && (slices.Equal(name, legacy.TextFromString("@ip")) || slices.Equal(name, legacy.TextFromString("@fip"))))
			if !valid {
				return nil, userVisitDatasetPending("parameter shape")
			}
			return &WAPUserVisitParameter{Name: name, Type: typ}, nil
		},
		SetValue: func(v any, value legacy.Text) error {
			p, ok := v.(*WAPUserVisitParameter)
			if !ok {
				return userVisitDatasetPending("parameter receiver")
			}
			if p == nil {
				return legacy.ErrCLRNullString
			}
			p.Value, p.AttachedNull = value, false
			return nil
		},
		SQLText: func(value legacy.Text) (legacy.Text, error) { return value, nil },
		Tables: func(v any) (any, error) {
			d, ok := v.(*WAPUserVisitDataset)
			if !ok {
				return nil, userVisitDatasetPending("dataset receiver")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			return d.Tables, nil
		},
		Table: func(v any, index int32) (any, error) {
			d, ok := v.(*WAPUserVisitTables)
			if !ok {
				return nil, userVisitDatasetPending("table collection")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(d.Values)) {
				return nil, &WAPCounterDataIndexError{"user visit tables", index}
			}
			return d.Values[index], nil
		},
		Rows: func(v any) (any, error) {
			d, ok := v.(*WAPUserVisitTable)
			if !ok {
				return nil, userVisitDatasetPending("table receiver")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			return d.Rows, nil
		},
		Count: func(v any) (int32, error) {
			d, ok := v.(*WAPUserVisitRows)
			if !ok {
				return 0, userVisitDatasetPending("row collection")
			}
			if d == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(d.Values) > 2147483647 {
				return 0, userVisitDatasetPending("row capacity")
			}
			return int32(len(d.Values)), nil
		},
		Row: func(v any, index int32) (any, error) {
			d, ok := v.(*WAPUserVisitRows)
			if !ok {
				return nil, userVisitDatasetPending("row collection")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(d.Values)) {
				return nil, &WAPCounterDataIndexError{"user visit rows", index}
			}
			return d.Values[index], nil
		},
		Cell: func(v any, name legacy.Text) (any, error) {
			d, ok := v.(*WAPUserVisitRow)
			if !ok {
				return nil, userVisitDatasetPending("row receiver")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			if !slices.Equal(name, legacy.TextFromString("n")) && !slices.Equal(name, legacy.TextFromString("fid")) {
				return nil, userVisitDatasetPending("column name")
			}
			if d.Cells == nil {
				return nil, userVisitDatasetPending("unobserved TOP fid winner")
			}
			cell, ok := d.Cells[name.String()]
			if !ok {
				return nil, &WAPCounterDataColumnError{Name: name}
			}
			return cell, nil
		},
		ToString:   WAPCounterDatasetSteps(WAPCounterFormattingZhCN()).ToString,
		ParseInt64: ParseWAPFcountSubMoneyFlagInt64ZhCN,
	}
	p.ExecuteDataset = func(saved any, cmd int32, source legacy.Text, values []any) (any, error) {
		connection, ok := saved.(WAPUserVisitConnection)
		if !ok {
			return nil, userVisitDatasetPending("saved provider")
		}
		params := make([]*WAPUserVisitParameter, len(values))
		for i, value := range values {
			p, ok := value.(*WAPUserVisitParameter)
			if !ok {
				return nil, userVisitDatasetPending("parameter collection")
			}
			params[i] = p
		}
		data, err := connection.QueryWAPUserVisit(ctx, cmd, source, params)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	p.ExecuteQuery = func(saved any, source legacy.Text) (int32, error) {
		connection, ok := saved.(WAPUserVisitConnection)
		if !ok {
			return 0, userVisitDatasetPending("saved provider")
		}
		return connection.ExecuteWAPUserVisitQuery(ctx, source)
	}
	return p
}
