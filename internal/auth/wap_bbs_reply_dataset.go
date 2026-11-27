package auth

import (
	"reflect"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBBSReplyEnumerator interface {
	MoveNext() (bool, error)
	Current() (any, error)
}

type wapBBSReplyDisposable interface{ Dispose() error }

func wapBBSReplyNilEnumerator(v WAPBBSReplyEnumerator) bool {
	return v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil())
}

type WAPBBSReplyDatasetOptions struct {
	Formatting    WAPCounterFormatting
	ToString      func(any) (legacy.Text, error)
	Observe       func(*WAPBBSReplyEvent) error
	NewModel      func(*WAPBBSReplyModel)
	GetEnumerator func(*WAPCounterRows) (WAPBBSReplyEnumerator, error)
}

type WAPBBSReplyInvalidCastError struct{}

func (*WAPBBSReplyInvalidCastError) Error() string   { return "original reply Current is not a DataRow" }
func (*WAPBBSReplyInvalidCastError) CLRType() string { return "System.InvalidCastException" }

func WAPBBSReplyFormattingZhCN() WAPCounterFormatting { return WAPBBSListFormattingZhCN() }

type wapBBSReplyMapper struct {
	reference bool
	options   WAPBBSReplyDatasetOptions
	builder   legacy.Text
	list      *WAPBBSReplyList
	model     *WAPBBSReplyModel
}

func (r *wapBBSReplyMapper) op(stage, name string, action func(*WAPBBSReplyEvent) error) error {
	e := &WAPBBSReplyEvent{Stage: stage, Name: name, List: r.list, Model: r.model}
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

func (r *wapBBSReplyMapper) newList() error {
	return r.op("list-new", "", func(e *WAPBBSReplyEvent) error {
		r.list = &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{}}
		e.List = r.list
		return nil
	})
}

func (r *wapBBSReplyMapper) cell(row *WAPCounterRow, name string) (legacy.Text, error) {
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	var value any
	err := r.op("cell", name, func(e *WAPBBSReplyEvent) error {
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
	err = r.op("to-string", "", func(e *WAPBBSReplyEvent) (err error) {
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

func (r *wapBBSReplyMapper) assign(row *WAPCounterRow, name string, kind byte, optional bool) error {
	if optional {
		text, err := r.cell(row, name)
		if err != nil {
			return err
		}
		if text != nil && len(text) == 0 {
			return nil
		}
	}
	text, err := r.cell(row, name)
	if err != nil {
		return err
	}
	switch kind {
	case 'n':
		var n int64
		if err := r.op("parse-number", "", func(e *WAPBBSReplyEvent) (err error) {
			e.Text = text
			if r.options.Formatting.ParseInt64 == nil {
				return wapBBSReplyPending("Int64.Parse")
			}
			n, err = r.options.Formatting.ParseInt64(text)
			if err == nil {
				e.Number = strconv.FormatInt(n, 10)
			}
			return err
		}); err != nil {
			return err
		}
		return r.op("set-number", name, func(e *WAPBBSReplyEvent) error {
			switch name {
			case "id":
				r.model.ID = n
			case "userid":
				r.model.UserID = n
			case "classid":
				r.model.ClassID = n
			case "bookid":
				r.model.BookID = n
			case "book_top":
				r.model.BookTop = n
			case "myGetMoney":
				r.model.MyGetMoney = n
			case "isdown":
				r.model.IsDown = n
			case "ischeck":
				r.model.IsCheck = n
			case "reply":
				r.model.Reply = n
			default:
				return wapBBSReplyPending("numeric property " + name)
			}
			e.Number = strconv.FormatInt(n, 10)
			return nil
		})
	case 'd':
		var date legacy.CLRDateTimeValue
		if err := r.op("parse-date", "", func(e *WAPBBSReplyEvent) (err error) {
			e.Text = text
			if r.options.Formatting.ParseDate == nil {
				return wapBBSReplyPending("DateTime.Parse")
			}
			date, err = r.options.Formatting.ParseDate(text)
			if err == nil {
				e.Number = strconv.FormatInt(date.Ticks, 10)
			}
			return err
		}); err != nil {
			return err
		}
		return r.op("set-date", name, func(e *WAPBBSReplyEvent) error {
			r.model.ReDate = date
			e.Number = strconv.FormatInt(date.Ticks, 10)
			return nil
		})
	default:
		return r.op("set-text", name, func(e *WAPBBSReplyEvent) error {
			switch name {
			case "devid":
				r.model.DevID = text
			case "nickname":
				r.model.Nickname = text
			case "content":
				r.model.Content = text
			default:
				return wapBBSReplyPending("text property " + name)
			}
			e.Text = text
			return nil
		})
	}
}

type wapBBSReplyRowsEnumerator struct {
	rows  *WAPCounterRows
	index int
}

func (e *wapBBSReplyRowsEnumerator) MoveNext() (bool, error) {
	e.index++
	return e.index < len(e.rows.Values), nil
}
func (e *wapBBSReplyRowsEnumerator) Current() (any, error) {
	if e.index < 0 || e.index >= len(e.rows.Values) {
		return nil, &WAPCounterDataIndexError{Collection: "enumerator", Index: int32(e.index)}
	}
	return e.rows.Values[e.index], nil
}
func (*wapBBSReplyRowsEnumerator) Dispose() error { return nil }

// This public leaf includes the preallocated original List, but no query I/O.
func MapWAPBBSReplyListDataset(dataset *WAPCounterDataset, options WAPBBSReplyDatasetOptions) (*WAPBBSReplyList, error) {
	r := wapBBSReplyMapper{options: options}
	if err := r.newList(); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}

func (r *wapBBSReplyMapper) readRows(dataset *WAPCounterDataset) (*WAPCounterRows, error) {
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPBBSReplyEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var table *WAPCounterTable
	if err := r.op("table", "", func(e *WAPBBSReplyEvent) error {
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
	if err := r.op("rows", "", func(e *WAPBBSReplyEvent) error { rows = table.Rows; return nil }); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *wapBBSReplyMapper) mapDataset(dataset *WAPCounterDataset) (result *WAPBBSReplyList, err error) {
	if dataset == nil {
		return nil, nil
	}
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPBBSReplyEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var count int
	if err := r.op("count", "", func(e *WAPBBSReplyEvent) error {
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
	if err := r.op("count", "", func(e *WAPBBSReplyEvent) error {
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
	var enumerator WAPBBSReplyEnumerator
	if err := r.op("get-enumerator", "", func(e *WAPBBSReplyEvent) (err error) {
		if r.options.GetEnumerator != nil {
			enumerator, err = r.options.GetEnumerator(rows)
		} else {
			enumerator = &wapBBSReplyRowsEnumerator{rows: rows, index: -1}
		}
		return err
	}); err != nil {
		return nil, err
	}
	// The original enumerator is acquired before entering this finally.
	defer func() {
		if disposable, ok := enumerator.(wapBBSReplyDisposable); ok && !wapBBSReplyNilEnumerator(enumerator) {
			if disposeErr := r.op("dispose", "", func(e *WAPBBSReplyEvent) error { return disposable.Dispose() }); disposeErr != nil {
				result, err = nil, disposeErr
			}
		}
	}()
	for {
		if wapBBSReplyNilEnumerator(enumerator) {
			return nil, legacy.ErrCLRNullString
		}
		var next bool
		if err := r.op("move-next", "", func(e *WAPBBSReplyEvent) (err error) {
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
		if err := r.op("current", "", func(e *WAPBBSReplyEvent) (err error) { current, err = enumerator.Current(); return err }); err != nil {
			return nil, err
		}
		var row *WAPCounterRow
		if current != nil {
			var ok bool
			row, ok = current.(*WAPCounterRow)
			if !ok {
				return nil, &WAPBBSReplyInvalidCastError{}
			}
		}
		if err := r.op("new-model", "", func(e *WAPBBSReplyEvent) error {
			r.model = NewWAPBBSReplyModel()
			e.Model = r.model
			return nil
		}); err != nil {
			return nil, err
		}
		if r.options.NewModel != nil {
			r.options.NewModel(r.model)
		}
		for _, field := range []struct {
			name     string
			kind     byte
			optional bool
		}{
			{"id", 'n', false}, {"devid", 't', false}, {"userid", 'n', false},
			{"nickname", 't', false}, {"classid", 'n', false}, {"bookid", 'n', false},
			{"content", 't', false}, {"redate", 'd', false}, {"book_top", 'n', true},
			{"myGetMoney", 'n', true}, {"isdown", 'n', true}, {"ischeck", 'n', true}, {"reply", 'n', true},
		} {
			if err := r.assign(row, field.name, field.kind, field.optional); err != nil {
				return nil, err
			}
		}
		if r.reference {
			if err := r.assignReference(row); err != nil {
				return nil, err
			}
		}
		if err := r.op("add", "", func(e *WAPBBSReplyEvent) error { r.list.Rows = append(r.list.Rows, r.model); return nil }); err != nil {
			return nil, err
		}
	}
}
