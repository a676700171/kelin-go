package auth

import (
	"context"
	"fmt"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPFcountSubMoneyFlagConnection interface {
	QueryFcountSubMoneyFlag(context.Context, int32, legacy.Text) (*WAPFcountSubMoneyFlagDataset, error)
}

type WAPFcountSubMoneyFlagDataset struct{ Tables *WAPFcountSubMoneyFlagTables }
type WAPFcountSubMoneyFlagTables struct{ Values []*WAPFcountSubMoneyFlagTable }
type WAPFcountSubMoneyFlagTable struct{ Rows *WAPFcountSubMoneyFlagRows }
type WAPFcountSubMoneyFlagRows struct{ Values []*WAPFcountSubMoneyFlagRow }
type WAPFcountSubMoneyFlagRow struct{ Cells map[string]any }

func NewWAPFcountSubMoneyFlagDataset(rows []*WAPFcountSubMoneyFlagRow) *WAPFcountSubMoneyFlagDataset {
	return &WAPFcountSubMoneyFlagDataset{Tables: &WAPFcountSubMoneyFlagTables{Values: []*WAPFcountSubMoneyFlagTable{{Rows: &WAPFcountSubMoneyFlagRows{Values: rows}}}}}
}

type WAPFcountSubMoneyFlagNullArgumentError struct{}

func (*WAPFcountSubMoneyFlagNullArgumentError) Error() string {
	return "original Int64.Parse received a null string"
}
func (*WAPFcountSubMoneyFlagNullArgumentError) CLRType() string {
	return "System.ArgumentNullException"
}

func ParseWAPFcountSubMoneyFlagInt64ZhCN(value legacy.Text) (int64, error) {
	if value == nil {
		return 0, &WAPFcountSubMoneyFlagNullArgumentError{}
	}
	return legacy.ParseInt64(value.String())
}

type WAPFcountSubMoneyFlagIndexError struct {
	Collection string
	Index      int32
}

func (e *WAPFcountSubMoneyFlagIndexError) Error() string {
	return fmt.Sprintf("original fcount flag %s index %d is out of range", e.Collection, e.Index)
}
func (*WAPFcountSubMoneyFlagIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

type WAPFcountSubMoneyFlagColumnError struct{ Name legacy.Text }

func (e *WAPFcountSubMoneyFlagColumnError) Error() string {
	return "original fcount flag column was not found: " + e.Name.String()
}
func (*WAPFcountSubMoneyFlagColumnError) CLRType() string { return "System.ArgumentException" }

func WAPFcountSubMoneyFlagDatasetSteps() WAPFcountSubMoneyFlagSteps {
	return WAPFcountSubMoneyFlagSteps{
		Tables: func(v any) (any, error) {
			d, ok := v.(*WAPFcountSubMoneyFlagDataset)
			if !ok {
				return nil, wapFcountSubMoneyFlagPending("typed fcount DataSet")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			return d.Tables, nil
		},
		Table: func(v any, index int32) (any, error) {
			t, ok := v.(*WAPFcountSubMoneyFlagTables)
			if !ok {
				return nil, wapFcountSubMoneyFlagPending("typed fcount table collection")
			}
			if t == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(t.Values)) {
				return nil, &WAPFcountSubMoneyFlagIndexError{"tables", index}
			}
			return t.Values[index], nil
		},
		Rows: func(v any) (any, error) {
			t, ok := v.(*WAPFcountSubMoneyFlagTable)
			if !ok {
				return nil, wapFcountSubMoneyFlagPending("typed fcount table")
			}
			if t == nil {
				return nil, legacy.ErrCLRNullString
			}
			return t.Rows, nil
		},
		Count: func(v any) (int32, error) {
			r, ok := v.(*WAPFcountSubMoneyFlagRows)
			if !ok {
				return 0, wapFcountSubMoneyFlagPending("typed fcount row collection")
			}
			if r == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(r.Values) > math.MaxInt32 {
				return 0, wapFcountSubMoneyFlagPending("CLR fcount row capacity")
			}
			return int32(len(r.Values)), nil
		},
		Row: func(v any, index int32) (any, error) {
			r, ok := v.(*WAPFcountSubMoneyFlagRows)
			if !ok {
				return nil, wapFcountSubMoneyFlagPending("typed fcount row collection")
			}
			if r == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(r.Values)) {
				return nil, &WAPFcountSubMoneyFlagIndexError{"rows", index}
			}
			return r.Values[index], nil
		},
		Cell: func(v any, name legacy.Text) (any, error) {
			r, ok := v.(*WAPFcountSubMoneyFlagRow)
			if !ok {
				return nil, wapFcountSubMoneyFlagPending("typed fcount row")
			}
			if r == nil {
				return nil, legacy.ErrCLRNullString
			}
			if !slices.Equal(name, legacy.TextFromString("SubMoneyFlag")) {
				return nil, wapFcountSubMoneyFlagPending("non-fcount flag column lookup")
			}
			for column := range r.Cells {
				if column != "SubMoneyFlag" {
					return nil, wapFcountSubMoneyFlagPending("non-schema fcount flag columns")
				}
			}
			cell, found := r.Cells["SubMoneyFlag"]
			if !found {
				return nil, &WAPFcountSubMoneyFlagColumnError{Name: name}
			}
			return cell, nil
		},
		ToString: func(v any) (legacy.Text, error) {
			switch cell := v.(type) {
			case *WAPCountString:
				if cell == nil || cell.Value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return cell.Value, nil
			case *WAPCountDBNull:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.Text{}, nil
			case nil:
				return nil, legacy.ErrCLRNullString
			default:
				return nil, wapFcountSubMoneyFlagPending("unsupported boxed SubMoneyFlag ToString")
			}
		},
	}
}

func (r *WAPCacheRuntime) GetFcountSubMoneyFlag(ctx context.Context, site, user, ip legacy.Text, formatting WAPFcountSubMoneyFlagSteps) (legacy.Text, error) {
	p := WAPFcountSubMoneyFlagDatasetSteps()
	p.ParseInt64, p.Int64Text = formatting.ParseInt64, formatting.Int64Text
	p.Connection = func() (any, error) { return r.ConnectionHandle() }
	p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
		connection, ok := owner.(WAPFcountSubMoneyFlagConnection)
		if !ok {
			return nil, wapFcountSubMoneyFlagPending("fcount flag resolved _ConnStr")
		}
		data, err := connection.QueryFcountSubMoneyFlag(ctx, command, source)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	return GetWAPFcountSubMoneyFlag(site, user, ip, p)
}
