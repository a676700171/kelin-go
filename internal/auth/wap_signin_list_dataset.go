package auth

import (
	"errors"
	"math"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninListMapperPending = errors.New("original signin list mapper dependency is pending")

type WAPSigninListInvalidCastError struct{}

func (*WAPSigninListInvalidCastError) Error() string {
	return "original signin Current is not a DataRow"
}
func (*WAPSigninListInvalidCastError) CLRType() string { return "System.InvalidCastException" }

type WAPSigninListEnumerator interface {
	MoveNext() (bool, error)
	Current() (any, error)
}

type WAPSigninListDisposable interface{ Dispose() error }

type WAPSigninListBuffer struct{ Models []*WAPSigninModel }

type WAPSigninListDatasetOptions struct {
	Formatting    WAPCounterFormatting
	Observe       func(*WAPBBSListDatasetEvent) error
	GetEnumerator func(*WAPCounterRows) (WAPSigninListEnumerator, error)
	NewModel      func(*WAPSigninModel) error
	BeforeAdd     func(*WAPCounterRow, *WAPSigninModel) error
}

func newWAPSigninListObserver(options WAPSigninListDatasetOptions) wapBBSListMapper {
	return wapBBSListMapper{
		options: WAPBBSListDatasetOptions{Formatting: options.Formatting, Observe: options.Observe},
		steps:   WAPCounterDatasetSteps(options.Formatting),
	}
}

// The caller constructs this before querying, as F does. MapInto does not
// construct another list or simulate query/provider/constructor ordering.
func NewWAPSigninListBuffer(options WAPSigninListDatasetOptions) (*WAPSigninListBuffer, error) {
	return wapBBSObserved(newWAPSigninListObserver(options), "new-list", "", func() (*WAPSigninListBuffer, error) {
		return &WAPSigninListBuffer{Models: make([]*WAPSigninModel, 0)}, nil
	}, nil)
}

type wapSigninListField struct{ column, property, kind string }

type wapSigninListMapper struct {
	p       wapBBSListMapper
	data    *WAPCounterDataset
	options WAPSigninListDatasetOptions
}

func (m wapSigninListMapper) tables() (*WAPCounterTables, error) {
	tables, err := wapBBSObserved(m.p, "tables", "", func() (any, error) { return m.p.steps.Tables(m.data) }, nil)
	if err != nil {
		return nil, err
	}
	return tables.(*WAPCounterTables), nil
}

func (m wapSigninListMapper) rows() (*WAPCounterRows, error) {
	tables, err := m.tables()
	if err != nil {
		return nil, err
	}
	table, err := wapBBSObserved(m.p, "table", "", func() (any, error) { return m.p.steps.Table(tables, 0) }, func(e *WAPBBSListDatasetEvent, _ any) { e.Number = "0" })
	if err != nil {
		return nil, err
	}
	rows, err := wapBBSObserved(m.p, "rows", "", func() (any, error) { return m.p.steps.Rows(table) }, nil)
	if err != nil {
		return nil, err
	}
	return rows.(*WAPCounterRows), nil
}

func (m wapSigninListMapper) guard() (bool, error) {
	if m.data == nil {
		return false, nil
	}
	tables, err := m.tables()
	if err != nil {
		return false, err
	}
	count, err := wapBBSObserved(m.p, "tables-count", "", func() (int32, error) {
		if tables == nil {
			return 0, legacy.ErrCLRNullString
		}
		if len(tables.Values) > math.MaxInt32 {
			return 0, ErrWAPSigninListMapperPending
		}
		return int32(len(tables.Values)), nil
	}, func(e *WAPBBSListDatasetEvent, n int32) { e.Number = strconv.FormatInt(int64(n), 10) })
	if err != nil || count == 0 {
		return false, err
	}
	rows, err := m.rows()
	if err != nil {
		return false, err
	}
	count, err = wapBBSObserved(m.p, "count", "", func() (int32, error) { return m.p.steps.Count(rows) }, func(e *WAPBBSListDatasetEvent, n int32) { e.Number = strconv.FormatInt(int64(n), 10) })
	return count > 0 && err == nil, err
}

func (m wapSigninListMapper) assign(row *WAPCounterRow, model *WAPSigninModel, field wapSigninListField) error {
	text, err := m.p.cell(row, field.column)
	if err != nil {
		return err
	}
	switch field.kind {
	case "number":
		n, err := wapBBSObserved(m.p, "parse-number", field.column, func() (int64, error) {
			if m.options.Formatting.ParseInt64 == nil {
				return 0, ErrWAPSigninListMapperPending
			}
			return m.options.Formatting.ParseInt64(text)
		}, func(e *WAPBBSListDatasetEvent, n int64) { e.Text, e.Number = text, strconv.FormatInt(n, 10) })
		if err != nil {
			return err
		}
		_, err = wapBBSObserved(m.p, "set-number", field.property, func() (int64, error) {
			switch field.property {
			case "ID":
				model.ID = n
			case "UserID":
				model.UserID = n
			case "SiteID":
				model.SiteID = n
			case "Total":
				model.Total = n
			case "IDNum":
				model.IDNum = n
			}
			return n, nil
		}, func(e *WAPBBSListDatasetEvent, n int64) { e.Number = strconv.FormatInt(n, 10) })
		return err
	case "date":
		d, err := wapBBSObserved(m.p, "parse-date", field.column, func() (legacy.CLRDateTimeValue, error) {
			if m.options.Formatting.ParseDate == nil {
				return legacy.CLRDateTimeValue{}, ErrWAPSigninListMapperPending
			}
			return m.options.Formatting.ParseDate(text)
		}, func(e *WAPBBSListDatasetEvent, d legacy.CLRDateTimeValue) {
			e.Text, e.Number = text, strconv.FormatInt(d.Ticks, 10)
		})
		if err != nil {
			return err
		}
		_, err = wapBBSObserved(m.p, "set-date", field.property, func() (legacy.CLRDateTimeValue, error) {
			if field.property == "Date" {
				model.Date = d
			} else {
				model.LastSigninTime = d
			}
			return d, nil
		}, func(e *WAPBBSListDatasetEvent, d legacy.CLRDateTimeValue) { e.Number = strconv.FormatInt(d.Ticks, 10) })
		return err
	default:
		_, err = wapBBSObserved(m.p, "set-text", field.property, func() (legacy.Text, error) { model.Content = text; return text, nil }, func(e *WAPBBSListDatasetEvent, text legacy.Text) { e.Text = text })
		return err
	}
}

func mapWAPSigninListDatasetInto(buffer *WAPSigninListBuffer, data *WAPCounterDataset, options WAPSigninListDatasetOptions, fields [5]wapSigninListField) (result []*WAPSigninModel, err error) {
	m := wapSigninListMapper{p: newWAPSigninListObserver(options), data: data, options: options}
	ready, err := m.guard()
	if err != nil || !ready {
		return nil, err
	}
	// F reads fresh Rows for GetEnumerator, without another Rows.Count.
	rows, err := m.rows()
	if err != nil {
		return nil, err
	}
	iterator, err := wapBBSObserved(m.p, "get-enumerator", "", func() (WAPSigninListEnumerator, error) {
		if rows == nil {
			return nil, legacy.ErrCLRNullString
		}
		if options.GetEnumerator == nil {
			return nil, ErrWAPSigninListMapperPending
		}
		return options.GetEnumerator(rows)
	}, nil)
	if err != nil {
		return nil, err
	}
	// Only the enumeration body is within F's finally region. Optional Dispose
	// and injected failures model control flow, not native enumerator behavior.
	defer func() {
		disposable, e := wapBBSObserved(m.p, "is-disposable", "", func() (WAPSigninListDisposable, error) {
			if wapNullModelReference(iterator) {
				return nil, nil
			}
			d, _ := iterator.(WAPSigninListDisposable)
			return d, nil
		}, nil)
		if e == nil && disposable != nil {
			_, e = wapBBSObserved(m.p, "dispose", "", func() (bool, error) { return true, disposable.Dispose() }, nil)
		}
		if e != nil {
			result, err = nil, e
		}
	}()
	for {
		hasRow, e := wapBBSObserved(m.p, "move-next", "", func() (bool, error) {
			if wapNullModelReference(iterator) {
				return false, legacy.ErrCLRNullString
			}
			return iterator.MoveNext()
		}, func(e *WAPBBSListDatasetEvent, yes bool) { e.Number = strconv.FormatBool(yes) })
		if e != nil {
			return nil, e
		}
		if !hasRow {
			break
		}
		current, e := wapBBSObserved(m.p, "current", "", iterator.Current, nil)
		if e != nil {
			return nil, e
		}
		row, e := wapBBSObserved(m.p, "cast-row", "", func() (*WAPCounterRow, error) {
			if wapNullModelReference(current) {
				return nil, nil
			}
			row, ok := current.(*WAPCounterRow)
			if !ok {
				return nil, &WAPSigninListInvalidCastError{}
			}
			return row, nil
		}, nil)
		if e != nil {
			return nil, e
		}
		model, e := wapBBSObserved(m.p, "new-model", "", func() (*WAPSigninModel, error) {
			model := &WAPSigninModel{}
			if options.NewModel != nil {
				return model, options.NewModel(model)
			}
			return model, nil
		}, nil)
		if e != nil {
			return nil, e
		}
		for _, field := range fields {
			if e := m.assign(row, model, field); e != nil {
				return nil, e
			}
		}
		_, e = wapBBSObserved(m.p, "add", "", func() (bool, error) {
			if buffer == nil {
				return false, legacy.ErrCLRNullString
			}
			if options.BeforeAdd != nil {
				if e := options.BeforeAdd(row, model); e != nil {
					return false, e
				}
			}
			buffer.Models = append(buffer.Models, model)
			return true, nil
		}, nil)
		if e != nil {
			return nil, e
		}
	}
	if buffer == nil {
		return nil, legacy.ErrCLRNullString
	}
	return buffer.Models, nil
}

func MapWAPSigninGetListDatasetInto(buffer *WAPSigninListBuffer, data *WAPCounterDataset, options WAPSigninListDatasetOptions) ([]*WAPSigninModel, error) {
	return mapWAPSigninListDatasetInto(buffer, data, options, [5]wapSigninListField{
		{"ID", "ID", "number"}, {"userid", "UserID", "number"}, {"content", "Content", "text"}, {"date", "Date", "date"}, {"siteid", "SiteID", "number"},
	})
}

func MapWAPSigninGetListVoDatasetInto(buffer *WAPSigninListBuffer, data *WAPCounterDataset, options WAPSigninListDatasetOptions) ([]*WAPSigninModel, error) {
	return mapWAPSigninListDatasetInto(buffer, data, options, [5]wapSigninListField{
		{"id", "ID", "number"}, {"userid", "UserID", "number"}, {"content", "Content", "text"}, {"date", "Date", "date"}, {"siteid", "SiteID", "number"},
	})
}

func MapWAPSigninGetListHotDatasetInto(buffer *WAPSigninListBuffer, data *WAPCounterDataset, options WAPSigninListDatasetOptions) ([]*WAPSigninModel, error) {
	return mapWAPSigninListDatasetInto(buffer, data, options, [5]wapSigninListField{
		{"ID", "ID", "number"}, {"userid", "UserID", "number"}, {"Total", "Total", "number"}, {"LastSigninTime", "LastSigninTime", "date"}, {"siteid", "SiteID", "number"},
	})
}

func MapWAPSigninGetListVo2DatasetInto(buffer *WAPSigninListBuffer, data *WAPCounterDataset, options WAPSigninListDatasetOptions) ([]*WAPSigninModel, error) {
	return mapWAPSigninListDatasetInto(buffer, data, options, [5]wapSigninListField{
		{"ID", "ID", "number"}, {"userid", "UserID", "number"}, {"Total", "IDNum", "number"}, {"LastSigninTime", "Date", "date"}, {"siteid", "SiteID", "number"},
	})
}
