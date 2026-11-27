package auth

import (
	"reflect"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPAttachmentEnumerator interface {
	MoveNext() (bool, error)
	Current() (any, error)
}

type wapAttachmentDisposable interface{ Dispose() error }

func wapAttachmentNilEnumerator(v WAPAttachmentEnumerator) bool {
	return v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil())
}

type WAPAttachmentDatasetOptions struct {
	Formatting    WAPCounterFormatting
	ToString      func(any) (legacy.Text, error)
	Observe       func(*WAPAttachmentEvent) error
	NewModel      func(*WAPAttachmentModel)
	GetEnumerator func(*WAPCounterRows) (WAPAttachmentEnumerator, error)
}

type WAPAttachmentInvalidCastError struct{}

func (*WAPAttachmentInvalidCastError) Error() string {
	return "original attachment Current is not a DataRow"
}
func (*WAPAttachmentInvalidCastError) CLRType() string { return "System.InvalidCastException" }

func WAPAttachmentFormattingZhCN() WAPCounterFormatting { return WAPBBSListFormattingZhCN() }

type wapAttachmentMapper struct {
	options WAPAttachmentDatasetOptions
	builder legacy.Text
	list    *WAPAttachmentList
	model   *WAPAttachmentModel
}

func (r *wapAttachmentMapper) op(stage, name string, action func(*WAPAttachmentEvent) error) error {
	e := &WAPAttachmentEvent{Stage: stage, Name: name, List: r.list, Model: r.model}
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

func (r *wapAttachmentMapper) newList() error {
	return r.op("list-new", "", func(e *WAPAttachmentEvent) error {
		r.list = &WAPAttachmentList{Rows: []*WAPAttachmentModel{}}
		e.List = r.list
		return nil
	})
}

func (r *wapAttachmentMapper) cell(row *WAPCounterRow, name string) (legacy.Text, error) {
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	var value any
	err := r.op("cell", name, func(e *WAPAttachmentEvent) error {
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
	err = r.op("to-string", "", func(e *WAPAttachmentEvent) (err error) {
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

func (r *wapAttachmentMapper) assign(row *WAPCounterRow, name string, number bool) error {
	text, err := r.cell(row, name)
	if err != nil {
		return err
	}
	if !number {
		if err := r.op("set-text", name, func(e *WAPAttachmentEvent) error {
			switch name {
			case "book_title":
				r.model.BookTitle = text
			case "book_ext":
				r.model.BookExt = text
			case "book_size":
				r.model.BookSize = text
			case "book_type":
				r.model.BookType = text
			case "book_file":
				r.model.BookFile = text
			case "book_content":
				r.model.BookContent = text
			case "platform":
				r.model.Platform = text
			case "screen":
				r.model.Screen = text
			case "serial":
				r.model.Serial = text
			case "manual":
				r.model.Manual = text
			default:
				return wapAttachmentPending("text property " + name)
			}
			e.Text = text
			return nil
		}); err != nil {
			return err
		}
		if name == "book_file" {
			if r.model.BookFile == nil {
				return legacy.ErrCLRNullString
			}
			if len(r.model.BookFile) < 6 {
				return r.op("set-text", "book_file", func(e *WAPAttachmentEvent) error {
					r.model.BookFile = legacy.TextFromString("        ")
					e.Text = r.model.BookFile
					return nil
				})
			}
		}
		return nil
	}
	var n int64
	if err := r.op("parse-number", "", func(e *WAPAttachmentEvent) (err error) {
		e.Text = text
		if r.options.Formatting.ParseInt64 == nil {
			return wapAttachmentPending("Int64.Parse")
		}
		n, err = r.options.Formatting.ParseInt64(text)
		if err == nil {
			e.Number = strconv.FormatInt(n, 10)
		}
		return err
	}); err != nil {
		return err
	}
	property := name
	if name == "id" {
		property = "ID"
	}
	return r.op("set-number", property, func(e *WAPAttachmentEvent) error {
		switch name {
		case "id":
			r.model.ID = n
		case "siteid":
			r.model.SiteID = n
		case "userid":
			r.model.UserID = n
		case "book_id":
			r.model.BookID = n
		case "book_click":
			r.model.BookClick = n
		default:
			return wapAttachmentPending("numeric property " + name)
		}
		e.Number = strconv.FormatInt(n, 10)
		return nil
	})
}

type wapAttachmentRowsEnumerator struct {
	rows  *WAPCounterRows
	index int
}

func (e *wapAttachmentRowsEnumerator) MoveNext() (bool, error) {
	e.index++
	return e.index < len(e.rows.Values), nil
}
func (e *wapAttachmentRowsEnumerator) Current() (any, error) {
	if e.index < 0 || e.index >= len(e.rows.Values) {
		return nil, &WAPCounterDataIndexError{Collection: "enumerator", Index: int32(e.index)}
	}
	return e.rows.Values[e.index], nil
}
func (*wapAttachmentRowsEnumerator) Dispose() error { return nil }

// This public leaf includes the preallocated original List, but no query I/O.
func MapWAPAttachmentListDataset(dataset *WAPCounterDataset, options WAPAttachmentDatasetOptions) (*WAPAttachmentList, error) {
	r := wapAttachmentMapper{options: options}
	if err := r.newList(); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}

func (r *wapAttachmentMapper) readRows(dataset *WAPCounterDataset) (*WAPCounterRows, error) {
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPAttachmentEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var table *WAPCounterTable
	if err := r.op("table", "", func(e *WAPAttachmentEvent) error {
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
	if err := r.op("rows", "", func(e *WAPAttachmentEvent) error { rows = table.Rows; return nil }); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *wapAttachmentMapper) mapDataset(dataset *WAPCounterDataset) (result *WAPAttachmentList, err error) {
	if dataset == nil {
		return nil, nil
	}
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPAttachmentEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var count int
	if err := r.op("count", "", func(e *WAPAttachmentEvent) error {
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
	if err := r.op("count", "", func(e *WAPAttachmentEvent) error {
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
	var enumerator WAPAttachmentEnumerator
	if err := r.op("get-enumerator", "", func(e *WAPAttachmentEvent) (err error) {
		if r.options.GetEnumerator != nil {
			enumerator, err = r.options.GetEnumerator(rows)
		} else {
			enumerator = &wapAttachmentRowsEnumerator{rows: rows, index: -1}
		}
		return err
	}); err != nil {
		return nil, err
	}
	// The original enumerator is acquired before entering this finally.
	defer func() {
		if disposable, ok := enumerator.(wapAttachmentDisposable); ok && !wapAttachmentNilEnumerator(enumerator) {
			if disposeErr := r.op("dispose", "", func(e *WAPAttachmentEvent) error { return disposable.Dispose() }); disposeErr != nil {
				result, err = nil, disposeErr
			}
		}
	}()
	for {
		if wapAttachmentNilEnumerator(enumerator) {
			return nil, legacy.ErrCLRNullString
		}
		var next bool
		if err := r.op("move-next", "", func(e *WAPAttachmentEvent) (err error) {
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
		if err := r.op("current", "", func(e *WAPAttachmentEvent) (err error) { current, err = enumerator.Current(); return err }); err != nil {
			return nil, err
		}
		var row *WAPCounterRow
		if current != nil {
			var ok bool
			row, ok = current.(*WAPCounterRow)
			if !ok {
				return nil, &WAPAttachmentInvalidCastError{}
			}
		}
		if err := r.op("new-model", "", func(e *WAPAttachmentEvent) error {
			r.model = NewWAPAttachmentModel()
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
			{"id", true}, {"siteid", true}, {"userid", true}, {"book_id", true},
			{"book_title", false}, {"book_ext", false}, {"book_size", false}, {"book_type", false}, {"book_file", false},
			{"book_content", false}, {"book_click", true}, {"platform", false}, {"screen", false}, {"serial", false}, {"manual", false},
		} {
			if err := r.assign(row, field.name, field.number); err != nil {
				return nil, err
			}
		}
		if err := r.op("add", "", func(e *WAPAttachmentEvent) error { r.list.Rows = append(r.list.Rows, r.model); return nil }); err != nil {
			return nil, err
		}
	}
}
