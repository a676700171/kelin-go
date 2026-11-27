package auth

import (
	"context"
	"fmt"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPCounterParameter struct {
	Name       legacy.Text
	Type, Size int32
	Value      legacy.Text
}

type WAPCounterDatasetConnection interface {
	QueryWAPCounterModel2(context.Context, int32, legacy.Text, []*WAPCounterParameter) (*WAPCounterDataset, error)
}

type WAPCounterDataset struct{ Tables *WAPCounterTables }
type WAPCounterTables struct{ Values []*WAPCounterTable }
type WAPCounterTable struct{ Rows *WAPCounterRows }
type WAPCounterRows struct{ Values []*WAPCounterRow }
type WAPCounterRow struct{ Cells map[string]any }
type WAPCounterInt32 struct{ Value int32 }
type WAPCounterDateTime struct{ Value legacy.CLRDateTimeValue }

// CLR model fields default to zero/DateTime.MinValue/null. These are property
// storage slots, not a schema migration or a reduced page-level counter copy.
type WAPCounterModel struct {
	numbers [11]int64
	dates   [3]legacy.CLRDateTimeValue
	texts   [11]legacy.Text
}

var wapCounterProperties = []struct {
	name, kind string
	index      int
}{
	{"startcount", "number", 0}, {"vid", "number", 1}, {"vtoday", "number", 2}, {"vyestaday", "number", 3}, {"vtotal", "number", 4},
	{"vstarttime", "date", 0}, {"vdate", "date", 1}, {"vtotal1", "number", 5}, {"vip", "text", 0}, {"vmonth", "text", 1},
	{"vnowmonth", "number", 6}, {"vpremonth", "number", 7}, {"vyear", "text", 2}, {"vnowyear", "number", 8}, {"vweek", "number", 9},
	{"vweeknum", "text", 3}, {"vuser", "text", 4}, {"vpass", "text", 5}, {"vemail", "text", 6}, {"vtitle", "text", 7},
	{"vurl", "text", 8}, {"vcontent", "text", 9}, {"vbanzhu", "text", 10}, {"vregtime", "date", 2}, {"HangBiaoShi", "number", 10},
}

func counterDatasetPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPCounterMapperPending, stage)
}

func counterModelSlot(v any, name, kind string) (*WAPCounterModel, int, error) {
	m, ok := v.(*WAPCounterModel)
	if !ok {
		return nil, 0, counterDatasetPending("typed vcount_Model receiver")
	}
	if m == nil {
		return nil, 0, legacy.ErrCLRNullString
	}
	for _, p := range wapCounterProperties {
		if p.name == name && p.kind == kind {
			return m, p.index, nil
		}
	}
	return nil, 0, counterDatasetPending("non-vcount_Model property/type")
}

func NewWAPCounterModel() *WAPCounterModel { return &WAPCounterModel{} }
func WAPCounterModelNumber(v any, name string) (int64, error) {
	m, i, e := counterModelSlot(v, name, "number")
	if e != nil {
		return 0, e
	}
	return m.numbers[i], nil
}
func WAPCounterModelDate(v any, name string) (legacy.CLRDateTimeValue, error) {
	m, i, e := counterModelSlot(v, name, "date")
	if e != nil {
		return legacy.CLRDateTimeValue{}, e
	}
	return m.dates[i], nil
}
func WAPCounterModelText(v any, name string) (legacy.Text, error) {
	m, i, e := counterModelSlot(v, name, "text")
	if e != nil {
		return nil, e
	}
	return m.texts[i], nil
}

func NewWAPCounterDataset(rows []*WAPCounterRow) *WAPCounterDataset {
	return &WAPCounterDataset{Tables: &WAPCounterTables{Values: []*WAPCounterTable{{Rows: &WAPCounterRows{Values: rows}}}}}
}

type WAPCounterDataIndexError struct {
	Collection string
	Index      int32
}

func (e *WAPCounterDataIndexError) Error() string {
	return fmt.Sprintf("original counter %s index %d is out of range", e.Collection, e.Index)
}
func (*WAPCounterDataIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

type WAPCounterDataColumnError struct{ Name legacy.Text }

func (e *WAPCounterDataColumnError) Error() string {
	return "original counter column was not found: " + e.Name.String()
}
func (*WAPCounterDataColumnError) CLRType() string { return "System.ArgumentException" }

type WAPCounterFormatting struct {
	Int64Text  func(int64) (legacy.Text, error)
	Int32Text  func(int32) (legacy.Text, error)
	DateText   func(legacy.CLRDateTimeValue) (legacy.Text, error)
	ParseInt64 func(legacy.Text) (int64, error)
	ParseDate  func(legacy.Text) (legacy.CLRDateTimeValue, error)
}

func WAPCounterFormattingZhCN() WAPCounterFormatting {
	return WAPCounterFormatting{
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN, Int32Text: legacy.FormatCLRVisitInt32ZhCN, DateText: legacy.FormatCLRVisitGeneralDateZhCN,
		ParseInt64: ParseWAPFcountSubMoneyFlagInt64ZhCN, ParseDate: legacy.ParseCLRVisitGeneralDateZhCN,
	}
}

func WAPCounterDatasetSteps(format WAPCounterFormatting) WAPCounterMapperSteps {
	return WAPCounterMapperSteps{
		NewParameter: func(name legacy.Text, typ, size int32) (any, error) {
			if !slices.Equal(name, legacy.TextFromString("@UserName")) || typ != 22 || size != 50 {
				return nil, counterDatasetPending("non-counter SqlParameter shape")
			}
			return &WAPCounterParameter{Name: name, Type: typ, Size: size}, nil
		},
		SetValue: func(v any, value legacy.Text) error {
			p, ok := v.(*WAPCounterParameter)
			if !ok {
				return counterDatasetPending("typed counter parameter")
			}
			if p == nil {
				return legacy.ErrCLRNullString
			}
			p.Value = value
			return nil
		},
		NewModel: func() (any, error) { return NewWAPCounterModel(), nil },
		SQLText:  func(v legacy.Text) (legacy.Text, error) { return v, nil },
		Tables: func(v any) (any, error) {
			d, ok := v.(*WAPCounterDataset)
			if !ok {
				return nil, counterDatasetPending("typed counter dataset")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			return d.Tables, nil
		},
		Table: func(v any, index int32) (any, error) {
			d, ok := v.(*WAPCounterTables)
			if !ok {
				return nil, counterDatasetPending("typed counter table collection")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(d.Values)) {
				return nil, &WAPCounterDataIndexError{"tables", index}
			}
			return d.Values[index], nil
		},
		Rows: func(v any) (any, error) {
			d, ok := v.(*WAPCounterTable)
			if !ok {
				return nil, counterDatasetPending("typed counter table")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			return d.Rows, nil
		},
		Count: func(v any) (int32, error) {
			d, ok := v.(*WAPCounterRows)
			if !ok {
				return 0, counterDatasetPending("typed counter row collection")
			}
			if d == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(d.Values) > math.MaxInt32 {
				return 0, counterDatasetPending("CLR row capacity")
			}
			return int32(len(d.Values)), nil
		},
		Row: func(v any, index int32) (any, error) {
			d, ok := v.(*WAPCounterRows)
			if !ok {
				return nil, counterDatasetPending("typed counter row collection")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(d.Values)) {
				return nil, &WAPCounterDataIndexError{"rows", index}
			}
			return d.Values[index], nil
		},
		Cell: func(v any, name legacy.Text) (any, error) {
			d, ok := v.(*WAPCounterRow)
			if !ok {
				return nil, counterDatasetPending("typed counter row")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			for _, p := range wapCounterProperties {
				if slices.Equal(name, legacy.TextFromString(p.name)) {
					value, found := d.Cells[p.name]
					if !found {
						return nil, &WAPCounterDataColumnError{Name: name}
					}
					return value, nil
				}
			}
			return nil, counterDatasetPending("non-schema counter column lookup")
		},
		ToString: func(v any) (legacy.Text, error) {
			switch value := v.(type) {
			case *WAPCountDBNull:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.Text{}, nil
			case *WAPCountString:
				if value == nil || value.Value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return value.Value, nil
			case *WAPCountInt64:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format.Int64Text == nil {
					return nil, counterDatasetPending("boxed Int64 formatter")
				}
				return format.Int64Text(value.Value)
			case *WAPCounterInt32:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format.Int32Text == nil {
					return nil, counterDatasetPending("boxed Int32 formatter")
				}
				return format.Int32Text(value.Value)
			case *WAPCounterDateTime:
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				if format.DateText == nil {
					return nil, counterDatasetPending("boxed DateTime formatter")
				}
				return format.DateText(value.Value)
			case nil:
				return nil, legacy.ErrCLRNullString
			default:
				return nil, counterDatasetPending("unsupported counter boxed ToString")
			}
		},
		ParseInt64: format.ParseInt64, ParseDate: format.ParseDate,
		SetNumber: func(v any, name string, n int64) error {
			m, i, e := counterModelSlot(v, name, "number")
			if e != nil {
				return e
			}
			m.numbers[i] = n
			return nil
		},
		SetDate: func(v any, name string, date legacy.CLRDateTimeValue) error {
			m, i, e := counterModelSlot(v, name, "date")
			if e != nil {
				return e
			}
			m.dates[i] = date
			return nil
		},
		SetText: func(v any, name string, text legacy.Text) error {
			m, i, e := counterModelSlot(v, name, "text")
			if e != nil {
				return e
			}
			m.texts[i] = text
			return nil
		},
	}
}

func ReadWAPCounterModel2(ctx context.Context, owner any, username legacy.Text, format WAPCounterFormatting) (*WAPCounterModel, error) {
	p := WAPCounterDatasetSteps(format)
	p.Connection = func() (any, error) { return owner, nil }
	p.ExecuteDataset = func(saved any, command int32, sql legacy.Text, values []any) (any, error) {
		connection, ok := saved.(WAPCounterDatasetConnection)
		if !ok {
			return nil, counterDatasetPending("saved counter DAL provider")
		}
		params := make([]*WAPCounterParameter, len(values))
		for i, v := range values {
			parameter, ok := v.(*WAPCounterParameter)
			if !ok {
				return nil, counterDatasetPending("counter parameter receiver")
			}
			params[i] = parameter
		}
		data, err := connection.QueryWAPCounterModel2(ctx, command, sql, params)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	value, err := GetWAPCounterModel2(username, p)
	if value == nil {
		return nil, err
	}
	model, ok := value.(*WAPCounterModel)
	if !ok {
		return nil, counterDatasetPending("counter model result")
	}
	return model, err
}
