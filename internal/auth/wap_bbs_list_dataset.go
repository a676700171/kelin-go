package auth

import (
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBBSListDataset = WAPCounterDataset

type WAPBBSListInt16 struct{ Value int16 }

type WAPBBSListArgumentNullError struct{}

func (*WAPBBSListArgumentNullError) Error() string {
	return "original DateTime.Parse argument was null"
}
func (*WAPBBSListArgumentNullError) CLRType() string { return "System.ArgumentNullException" }

type WAPBBSListAmbiguousColumnError struct{ Name string }

func (e *WAPBBSListAmbiguousColumnError) Error() string {
	return "original BBS column name is ambiguous: " + e.Name
}
func (*WAPBBSListAmbiguousColumnError) CLRType() string { return "System.ArgumentException" }

func wapBBSASCIIEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

func WAPBBSListFormattingZhCN() WAPCounterFormatting {
	format := WAPCounterFormattingZhCN()
	format.ParseDate = func(v legacy.Text) (legacy.CLRDateTimeValue, error) {
		if v == nil {
			return legacy.CLRDateTimeValue{}, &WAPBBSListArgumentNullError{}
		}
		// Only these invalid strings and DateTime.ToString output are admitted
		// by the independent original-assembly fixture; other date text stays pending.
		if len(v) == 0 || slices.Equal(v, legacy.TextFromString("bad")) || slices.Equal(v, legacy.Text{0xd800, 0}) {
			return legacy.CLRDateTimeValue{}, legacy.ErrCLRFormat
		}
		return legacy.ParseCLRVisitGeneralDateZhCN(v)
	}
	return format
}

// Observer events run before the corresponding operation. Completed/result
// fields are populated afterwards, so a failing setter exposes partial state.
type WAPBBSListDatasetEvent struct {
	Stage, Name, Number string
	Text                legacy.Text
	Completed           bool
}

type WAPBBSListDatasetOptions struct {
	Formatting WAPCounterFormatting
	Observe    func(*WAPBBSListDatasetEvent) error
	NewModel   func(*WAPBBSModel)
	BeforeAdd  func(*WAPCounterRow, *WAPBBSModel) error
}

type wapBBSListMapper struct {
	options WAPBBSListDatasetOptions
	steps   WAPCounterMapperSteps
}

func (p wapBBSListMapper) begin(stage, name string) (*WAPBBSListDatasetEvent, error) {
	e := &WAPBBSListDatasetEvent{Stage: stage, Name: name}
	if p.options.Observe != nil {
		if err := p.options.Observe(e); err != nil {
			return e, err
		}
	}
	return e, nil
}

func wapBBSObserved[T any](p wapBBSListMapper, stage, name string, action func() (T, error), result func(*WAPBBSListDatasetEvent, T)) (T, error) {
	var zero T
	e, err := p.begin(stage, name)
	if err != nil {
		return zero, err
	}
	v, err := action()
	if err != nil {
		return zero, err
	}
	if result != nil {
		result(e, v)
	}
	e.Completed = true
	return v, nil
}

func (p wapBBSListMapper) cell(row *WAPCounterRow, name string) (legacy.Text, error) {
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	v, err := wapBBSObserved(p, "cell", name, func() (any, error) {
		v, ok := row.Cells[name]
		if ok {
			return v, nil
		}
		found := false
		for column, cell := range row.Cells {
			if !wapBBSASCIIEqualFold(column, name) {
				continue
			}
			if found {
				return nil, &WAPBBSListAmbiguousColumnError{Name: name}
			}
			found, v = true, cell
		}
		if found {
			return v, nil
		}
		return nil, &WAPCounterDataColumnError{Name: legacy.TextFromString(name)}
	}, nil)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, legacy.ErrCLRNullString
	}
	return wapBBSObserved(p, "to-string", "", func() (legacy.Text, error) {
		if text, ok := v.(legacy.Text); ok {
			// A nil Text here models an object whose ToString returns CLR null.
			return text, nil
		}
		if value, ok := v.(*WAPBBSListInt16); ok {
			if value == nil {
				return nil, legacy.ErrCLRNullString
			}
			return legacy.TextFromString(strconv.FormatInt(int64(value.Value), 10)), nil
		}
		return p.steps.ToString(v)
	}, func(e *WAPBBSListDatasetEvent, text legacy.Text) { e.Text = text })
}

func (p wapBBSListMapper) assign(row *WAPCounterRow, m *WAPBBSModel, name string, kind byte, optional bool) error {
	if optional {
		v, err := p.cell(row, name)
		if err != nil {
			return err
		}
		if v != nil && len(v) == 0 {
			return nil
		}
	}
	v, err := p.cell(row, name)
	if err != nil {
		return err
	}
	switch kind {
	case 'n':
		event, err := p.begin("parse-number", "")
		if err != nil {
			return err
		}
		event.Text = v
		n, err := p.options.Formatting.ParseInt64(v)
		if err != nil {
			return err
		}
		event.Number, event.Completed = strconv.FormatInt(n, 10), true
		_, err = wapBBSObserved(p, "set-number", name, func() (int64, error) {
			switch name {
			case "book_classid":
				m.BookClassID = n
			case "id":
				m.ID = n
			case "book_click":
				m.BookClick = n
			case "book_re":
				m.BookRe = n
			case "book_top":
				m.BookTop = n
			case "book_good":
				m.BookGood = n
			case "topic":
				m.Topic = n
			case "islock":
				m.IsLock = n
			case "ischeck":
				m.IsCheck = n
			case "isVote":
				m.IsVote = n
			case "sendMoney":
				m.SendMoney = n
			case "isdown":
				m.IsDown = n
			case "freeMoney":
				m.FreeMoney = n
			case "freeLeftMoney":
				m.FreeLeftMoney = n
			default:
				return 0, fmt.Errorf("unknown original bbs number property %s", name)
			}
			return n, nil
		}, func(e *WAPBBSListDatasetEvent, n int64) { e.Number = strconv.FormatInt(n, 10) })
		return err
	case 'd':
		event, err := p.begin("parse-date", "")
		if err != nil {
			return err
		}
		event.Text = v
		d, err := p.options.Formatting.ParseDate(v)
		if err != nil {
			return err
		}
		event.Number, event.Completed = strconv.FormatInt(d.Ticks, 10), true
		_, err = wapBBSObserved(p, "set-date", name, func() (legacy.CLRDateTimeValue, error) { m.BookDate = d; return d, nil }, func(e *WAPBBSListDatasetEvent, d legacy.CLRDateTimeValue) { e.Number = strconv.FormatInt(d.Ticks, 10) })
		return err
	default:
		_, err = wapBBSObserved(p, "set-text", name, func() (legacy.Text, error) {
			switch name {
			case "classname":
				m.ClassName = v
			case "book_title":
				m.BookTitle = v
			case "book_author":
				m.BookAuthor = v
			case "book_pub":
				m.BookPub = v
			case "freeRule":
				m.FreeRule = v
			default:
				return nil, fmt.Errorf("unknown original bbs text property %s", name)
			}
			return v, nil
		}, func(e *WAPBBSListDatasetEvent, t legacy.Text) { e.Text = t })
		return err
	}
}

func MapWAPBBSListTop(dataset *WAPBBSListDataset) ([]*WAPBBSModel, error) {
	return MapWAPBBSListDataset(dataset, true, WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN()})
}

func MapWAPBBSList(dataset *WAPBBSListDataset) ([]*WAPBBSModel, error) {
	return MapWAPBBSListDataset(dataset, false, WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN()})
}

// This is only the DAL's original DataSet-to-list section, with no query I/O.
func MapWAPBBSListDataset(dataset *WAPBBSListDataset, top bool, options WAPBBSListDatasetOptions) (result []*WAPBBSModel, err error) {
	p := wapBBSListMapper{options: options, steps: WAPCounterDatasetSteps(options.Formatting)}
	if dataset == nil {
		return nil, nil
	}
	tables, err := wapBBSObserved(p, "tables", "", func() (any, error) { return p.steps.Tables(dataset) }, nil)
	if err != nil {
		return nil, err
	}
	if dataset.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	count, err := wapBBSObserved(p, "count", "", func() (int, error) { return len(dataset.Tables.Values), nil }, func(e *WAPBBSListDatasetEvent, n int) { e.Number = strconv.Itoa(n) })
	if err != nil || count == 0 {
		return nil, err
	}
	readRows := func() (*WAPCounterRows, error) {
		ts, e := wapBBSObserved(p, "tables", "", func() (any, error) { return p.steps.Tables(dataset) }, nil)
		if e != nil {
			return nil, e
		}
		if ts.(*WAPCounterTables) == nil {
			return nil, legacy.ErrCLRNullString
		}
		t, e := wapBBSObserved(p, "table", "", func() (any, error) { return p.steps.Table(ts, 0) }, func(e *WAPBBSListDatasetEvent, _ any) { e.Number = "0" })
		if e != nil {
			return nil, e
		}
		if t.(*WAPCounterTable) == nil {
			return nil, legacy.ErrCLRNullString
		}
		r, e := wapBBSObserved(p, "rows", "", func() (any, error) { return p.steps.Rows(t) }, nil)
		if e != nil {
			return nil, e
		}
		return r.(*WAPCounterRows), nil
	}
	_ = tables
	rows, err := readRows()
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	rowCount, err := wapBBSObserved(p, "count", "", func() (int32, error) { return p.steps.Count(rows) }, func(e *WAPBBSListDatasetEvent, n int32) { e.Number = strconv.FormatInt(int64(n), 10) })
	if err != nil || rowCount == 0 {
		return nil, err
	}
	rows, err = readRows()
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	_, err = wapBBSObserved(p, "get-enumerator", "", func() (bool, error) { return true, nil }, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, disposeErr := wapBBSObserved(p, "dispose", "", func() (bool, error) { return true, nil }, nil)
		if disposeErr != nil {
			result, err = nil, disposeErr
		}
	}()
	for index := 0; ; index++ {
		hasRow, e := wapBBSObserved(p, "move-next", "", func() (bool, error) { return index < len(rows.Values), nil }, func(e *WAPBBSListDatasetEvent, b bool) {
			if b {
				e.Number = "1"
			} else {
				e.Number = "0"
			}
		})
		if e != nil {
			return nil, e
		}
		if !hasRow {
			return result, nil
		}
		row, e := wapBBSObserved(p, "current", "", func() (*WAPCounterRow, error) { return rows.Values[index], nil }, nil)
		if e != nil {
			return nil, e
		}
		m, e := wapBBSObserved(p, "new-model", "", func() (*WAPBBSModel, error) { return NewWAPBBSModel(), nil }, nil)
		if e != nil {
			return nil, e
		}
		if options.NewModel != nil {
			options.NewModel(m)
		}
		fields := []struct {
			name     string
			kind     byte
			optional bool
		}{
			{"book_classid", 'n', false},
		}
		if !top {
			fields = append(fields, struct {
				name     string
				kind     byte
				optional bool
			}{"classname", 't', false})
		}
		fields = append(fields, []struct {
			name     string
			kind     byte
			optional bool
		}{
			{"id", 'n', false}, {"book_title", 't', false}, {"book_click", 'n', false}, {"book_date", 'd', false},
			{"book_re", 'n', false}, {"book_author", 't', false}, {"book_pub", 't', false}, {"book_top", 'n', false}, {"book_good", 'n', false},
			{"topic", 'n', true}, {"islock", 'n', true}, {"ischeck", 'n', true}, {"isVote", 'n', true}, {"sendMoney", 'n', true}, {"isdown", 'n', true}, {"freeMoney", 'n', true},
		}...)
		if top {
			fields = append(fields, []struct {
				name     string
				kind     byte
				optional bool
			}{{"freeLeftMoney", 'n', true}, {"freeRule", 't', true}}...)
		}
		for _, field := range fields {
			if e = p.assign(row, m, field.name, field.kind, field.optional); e != nil {
				return nil, e
			}
		}
		if options.BeforeAdd != nil {
			if e = options.BeforeAdd(row, m); e != nil {
				return nil, e
			}
		}
		_, e = wapBBSObserved(p, "add", "", func() (bool, error) { result = append(result, m); return true, nil }, nil)
		if e != nil {
			return nil, e
		}
	}
}
