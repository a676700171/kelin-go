package auth

import (
	"reflect"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBBSVoteEnumerator interface {
	MoveNext() (bool, error)
	Current() (any, error)
}

type wapBBSVoteDisposable interface{ Dispose() error }

func wapBBSVoteNilEnumerator(v WAPBBSVoteEnumerator) bool {
	return v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil())
}

type WAPBBSVoteDatasetOptions struct {
	Formatting    WAPCounterFormatting
	ToString      func(any) (legacy.Text, error)
	Observe       func(*WAPBBSVoteEvent) error
	NewModel      func(*WAPBBSVoteModel)
	GetEnumerator func(*WAPCounterRows) (WAPBBSVoteEnumerator, error)
}

type WAPBBSVoteInvalidCastError struct{}

func (*WAPBBSVoteInvalidCastError) Error() string   { return "original vote Current is not a DataRow" }
func (*WAPBBSVoteInvalidCastError) CLRType() string { return "System.InvalidCastException" }

func WAPBBSVoteFormattingZhCN() WAPCounterFormatting { return WAPBBSListFormattingZhCN() }

type wapBBSVoteMapper struct {
	options WAPBBSVoteDatasetOptions
	builder legacy.Text
	list    *WAPBBSVoteList
	model   *WAPBBSVoteModel
}

func (r *wapBBSVoteMapper) op(stage, name string, action func(*WAPBBSVoteEvent) error) error {
	e := &WAPBBSVoteEvent{Stage: stage, Name: name, List: r.list, Model: r.model}
	if r.builder != nil {
		e.Builder = append(legacy.Text{}, r.builder...)
	}
	if r.options.Observe != nil {
		if err := r.options.Observe(e); err != nil {
			return err
		}
	}
	if err := action(e); err != nil {
		return err
	}
	e.Completed = true
	return nil
}

func (r *wapBBSVoteMapper) newList() error {
	return r.op("list-new", "", func(e *WAPBBSVoteEvent) error {
		r.list = &WAPBBSVoteList{Rows: []*WAPBBSVoteModel{}}
		e.List = r.list
		return nil
	})
}

func (r *wapBBSVoteMapper) cell(row *WAPCounterRow, name string) (legacy.Text, error) {
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	var value any
	err := r.op("cell", name, func(e *WAPBBSVoteEvent) error {
		v, found := row.Cells[name]
		if !found {
			for column, cell := range row.Cells {
				if !wapBBSASCIIEqualFold(column, name) {
					continue
				}
				if found {
					return &WAPBBSListAmbiguousColumnError{Name: name}
				}
				v, found = cell, true
			}
		}
		if !found {
			return &WAPCounterDataColumnError{Name: legacy.TextFromString(name)}
		}
		value = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	var text legacy.Text
	err = r.op("to-string", "", func(e *WAPBBSVoteEvent) (err error) {
		if r.options.ToString != nil {
			text, err = r.options.ToString(value)
		} else {
			mapper := wapBBSListMapper{steps: WAPCounterDatasetSteps(r.options.Formatting)}
			// The shared cell adapter supplies the already proved CLR boxed
			// formatting, including Int16 and null-returning Text objects.
			text, err = mapper.cell(&WAPCounterRow{Cells: map[string]any{"value": value}}, "value")
		}
		e.Text = text
		return err
	})
	return text, err
}

func (r *wapBBSVoteMapper) assign(row *WAPCounterRow, name string, number bool) error {
	text, err := r.cell(row, name)
	if err != nil {
		return err
	}
	if !number {
		return r.op("set-text", "voteTitle", func(e *WAPBBSVoteEvent) error {
			r.model.VoteTitle = text
			e.Text = text
			return nil
		})
	}
	var n int64
	if err := r.op("parse-number", "", func(e *WAPBBSVoteEvent) (err error) {
		e.Text = text
		if r.options.Formatting.ParseInt64 == nil {
			return wapBBSVotePending("Int64.Parse")
		}
		n, err = r.options.Formatting.ParseInt64(text)
		if err == nil {
			e.Number = strconv.FormatInt(n, 10)
		}
		return err
	}); err != nil {
		return err
	}
	return r.op("set-number", name, func(e *WAPBBSVoteEvent) error {
		switch name {
		case "vid":
			r.model.VID = n
		case "siteid":
			r.model.SiteID = n
		case "id":
			r.model.ID = n
		case "voteClick":
			r.model.VoteClick = n
		default:
			return wapBBSVotePending("numeric property " + name)
		}
		e.Number = strconv.FormatInt(n, 10)
		return nil
	})
}

type wapBBSVoteRowsEnumerator struct {
	rows  *WAPCounterRows
	index int
}

func (e *wapBBSVoteRowsEnumerator) MoveNext() (bool, error) {
	e.index++
	return e.index < len(e.rows.Values), nil
}
func (e *wapBBSVoteRowsEnumerator) Current() (any, error) {
	if e.index < 0 || e.index >= len(e.rows.Values) {
		return nil, &WAPCounterDataIndexError{Collection: "enumerator", Index: int32(e.index)}
	}
	return e.rows.Values[e.index], nil
}
func (*wapBBSVoteRowsEnumerator) Dispose() error { return nil }

// This public leaf includes the preallocated original List, but no query I/O.
func MapWAPBBSVoteListDataset(dataset *WAPCounterDataset, options WAPBBSVoteDatasetOptions) (*WAPBBSVoteList, error) {
	r := wapBBSVoteMapper{options: options}
	if err := r.newList(); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}

func (r *wapBBSVoteMapper) readRows(dataset *WAPCounterDataset) (*WAPCounterRows, error) {
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPBBSVoteEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var table *WAPCounterTable
	if err := r.op("table", "", func(e *WAPBBSVoteEvent) error {
		e.Number = "0"
		if len(tables.Values) == 0 {
			return &WAPCounterDataIndexError{Collection: "tables", Index: 0}
		}
		table = tables.Values[0]
		return nil
	}); err != nil {
		return nil, err
	}
	if table == nil {
		return nil, legacy.ErrCLRNullString
	}
	var rows *WAPCounterRows
	if err := r.op("rows", "", func(e *WAPBBSVoteEvent) error { rows = table.Rows; return nil }); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *wapBBSVoteMapper) mapDataset(dataset *WAPCounterDataset) (result *WAPBBSVoteList, err error) {
	if dataset == nil {
		return nil, nil
	}
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPBBSVoteEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var count int
	if err := r.op("count", "", func(e *WAPBBSVoteEvent) error {
		count = len(tables.Values)
		e.Number = strconv.Itoa(count)
		return nil
	}); err != nil || count == 0 {
		return nil, err
	}
	rows, err := r.readRows(dataset)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	if err := r.op("count", "", func(e *WAPBBSVoteEvent) error {
		count = len(rows.Values)
		e.Number = strconv.Itoa(count)
		return nil
	}); err != nil || count == 0 {
		return nil, err
	}
	rows, err = r.readRows(dataset)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	var enumerator WAPBBSVoteEnumerator
	if err := r.op("get-enumerator", "", func(e *WAPBBSVoteEvent) (err error) {
		if r.options.GetEnumerator != nil {
			enumerator, err = r.options.GetEnumerator(rows)
		} else {
			enumerator = &wapBBSVoteRowsEnumerator{rows: rows, index: -1}
		}
		return err
	}); err != nil {
		return nil, err
	}
	// The original enumerator is acquired before entering this finally.
	defer func() {
		if disposable, ok := enumerator.(wapBBSVoteDisposable); ok && !wapBBSVoteNilEnumerator(enumerator) {
			if disposeErr := r.op("dispose", "", func(e *WAPBBSVoteEvent) error { return disposable.Dispose() }); disposeErr != nil {
				result, err = nil, disposeErr
			}
		}
	}()
	for {
		if wapBBSVoteNilEnumerator(enumerator) {
			return nil, legacy.ErrCLRNullString
		}
		var next bool
		if err := r.op("move-next", "", func(e *WAPBBSVoteEvent) (err error) {
			next, err = enumerator.MoveNext()
			if err == nil {
				if next {
					e.Number = "1"
				} else {
					e.Number = "0"
				}
			}
			return err
		}); err != nil {
			return nil, err
		}
		if !next {
			return r.list, nil
		}
		var current any
		if err := r.op("current", "", func(e *WAPBBSVoteEvent) (err error) { current, err = enumerator.Current(); return err }); err != nil {
			return nil, err
		}
		var row *WAPCounterRow
		if current != nil {
			var ok bool
			row, ok = current.(*WAPCounterRow)
			if !ok {
				return nil, &WAPBBSVoteInvalidCastError{}
			}
		}
		if err := r.op("new-model", "", func(e *WAPBBSVoteEvent) error {
			r.model = NewWAPBBSVoteModel()
			e.Model = r.model
			return nil
		}); err != nil {
			return nil, err
		}
		if r.options.NewModel != nil {
			r.options.NewModel(r.model)
		}
		for _, field := range []struct {
			name   string
			number bool
		}{
			{"vid", true}, {"siteid", true}, {"id", true}, {"votetitle", false}, {"voteClick", true},
		} {
			if err := r.assign(row, field.name, field.number); err != nil {
				return nil, err
			}
		}
		if err := r.op("add", "", func(e *WAPBBSVoteEvent) error { r.list.Rows = append(r.list.Rows, r.model); return nil }); err != nil {
			return nil, err
		}
	}
}
