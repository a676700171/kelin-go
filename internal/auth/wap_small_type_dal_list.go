package auth

import (
	"reflect"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPSmallTypeParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPSmallTypeListEvent struct {
	Stage, Name, Number string
	Text                legacy.Text
	Completed           bool
	Parameter           *WAPSmallTypeParameter
	Model               *WAPSmallTypeModel
	List                *WAPSmallTypeList
}

type WAPSmallTypeEnumerator interface {
	MoveNext() (bool, error)
	Current() (any, error)
}

type WAPSmallTypeDALListSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
	ToString       func(any) (legacy.Text, error)
	Observe        func(*WAPSmallTypeListEvent) error
	NewModel       func(*WAPSmallTypeModel)
	GetEnumerator  func(*WAPCounterRows) (WAPSmallTypeEnumerator, error)
}

const WAPSmallTypeListCommand = "exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere"

type wapSmallTypeListMapper struct {
	steps WAPSmallTypeDALListSteps
	list  *WAPSmallTypeList
	model *WAPSmallTypeModel
}

func (r *wapSmallTypeListMapper) op(stage, name string, action func(*WAPSmallTypeListEvent) error) error {
	e := &WAPSmallTypeListEvent{Stage: stage, Name: name, List: r.list, Model: r.model}
	if r.steps.Observe != nil {
		if err := r.steps.Observe(e); err != nil {
			return err
		}
	}
	if err := action(e); err != nil {
		return err
	}
	e.Completed = true
	return nil
}

// This leaf retains the saved DAL command boundary; it does not resolve config
// or implement the destination pager's SQL/collation semantics.
func WAPSmallTypeGetListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32, steps WAPSmallTypeDALListSteps) (*WAPSmallTypeList, error) {
	r := wapSmallTypeListMapper{steps: steps}
	var builder legacy.Text
	if err := r.op("builder-new", "", func(e *WAPSmallTypeListEvent) error { builder = legacy.Text{}; return nil }); err != nil {
		return nil, err
	}
	if err := r.op("list-new", "", func(e *WAPSmallTypeListEvent) error {
		r.list = &WAPSmallTypeList{Rows: []*WAPSmallTypeModel{}}
		e.List = r.list
		return nil
	}); err != nil {
		return nil, err
	}
	if err := r.op("append", "", func(e *WAPSmallTypeListEvent) error {
		e.Text = legacy.TextFromString(WAPSmallTypeListCommand)
		builder = append(builder, e.Text...)
		return nil
	}); err != nil {
		return nil, err
	}
	var parameters []*WAPSmallTypeParameter
	if err := r.op("parameter-array-new", "", func(e *WAPSmallTypeListEvent) error {
		parameters = make([]*WAPSmallTypeParameter, 10)
		e.Number = "10"
		return nil
	}); err != nil {
		return nil, err
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, name := range names {
		if err := r.op("parameter-new", name, func(e *WAPSmallTypeListEvent) error {
			parameters[i] = &WAPSmallTypeParameter{Name: legacy.TextFromString(name), Type: types[i]}
			e.Parameter = parameters[i]
			e.Number = strconv.Itoa(int(types[i]))
			return nil
		}); err != nil {
			return nil, err
		}
	}
	// Original long arguments remain boxed Int64 despite SqlDbType.Int.
	values := []any{legacy.TextFromString("wap2_smallType"), fields, order, legacy.Text{}, total, size, index, int32(0), direction, where}
	for i, name := range names {
		if err := r.op("parameter-value", name, func(e *WAPSmallTypeListEvent) error {
			parameters[i].Value = values[i]
			e.Parameter = parameters[i]
			return nil
		}); err != nil {
			return nil, err
		}
	}
	var saved any
	if err := r.op("connection", "", func(e *WAPSmallTypeListEvent) (err error) {
		if steps.Connection == nil {
			return smallTypeListPending("saved DAL b")
		}
		saved, err = steps.Connection()
		return err
	}); err != nil {
		return nil, err
	}
	var source legacy.Text
	if err := r.op("builder-to-string", "", func(e *WAPSmallTypeListEvent) error {
		source = append(legacy.Text{}, builder...)
		e.Text = source
		return nil
	}); err != nil {
		return nil, err
	}
	var dataset *WAPCounterDataset
	if err := r.op("query", "", func(e *WAPSmallTypeListEvent) (err error) {
		e.Text, e.Number = source, "1"
		if steps.ExecuteDataset == nil {
			return smallTypeListPending("ExecuteDataset")
		}
		dataset, err = steps.ExecuteDataset(saved, 1, source, parameters)
		return err
	}); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}

func (r *wapSmallTypeListMapper) rows(dataset *WAPCounterDataset) (*WAPCounterRows, error) {
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPSmallTypeListEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var table *WAPCounterTable
	if err := r.op("table", "", func(e *WAPSmallTypeListEvent) error {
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
	if err := r.op("rows", "", func(e *WAPSmallTypeListEvent) error { rows = table.Rows; return nil }); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *wapSmallTypeListMapper) cell(row *WAPCounterRow, name string) (legacy.Text, error) {
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	var value any
	if err := r.op("cell", name, func(e *WAPSmallTypeListEvent) error {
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
	}); err != nil {
		return nil, err
	}
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	var text legacy.Text
	err := r.op("to-string", "", func(e *WAPSmallTypeListEvent) (err error) {
		if r.steps.ToString != nil {
			text, err = r.steps.ToString(value)
		} else {
			mapper := wapBBSListMapper{steps: WAPCounterDatasetSteps(r.steps.Formatting)}
			text, err = mapper.cell(&WAPCounterRow{Cells: map[string]any{"value": value}}, "value")
		}
		e.Text = text
		return err
	})
	return text, err
}

func (r *wapSmallTypeListMapper) assign(row *WAPCounterRow, name string) error {
	text, err := r.cell(row, name)
	if err != nil {
		return err
	}
	if name == "subclassName" || name == "systype" {
		return r.op("set-text", name, func(e *WAPSmallTypeListEvent) error {
			if name == "subclassName" {
				r.model.SubclassName = text
			} else {
				r.model.SysType = text
			}
			e.Text = text
			return nil
		})
	}
	var number int64
	if err := r.op("parse-number", "", func(e *WAPSmallTypeListEvent) (err error) {
		e.Text = text
		if r.steps.Formatting.ParseInt64 == nil {
			return smallTypeListPending("Int64.Parse")
		}
		number, err = r.steps.Formatting.ParseInt64(text)
		if err == nil {
			e.Number = strconv.FormatInt(number, 10)
		}
		return err
	}); err != nil {
		return err
	}
	return r.op("set-number", name, func(e *WAPSmallTypeListEvent) error {
		switch name {
		case "id":
			r.model.ID = number
		case "siteid":
			r.model.SiteID = number
		case "maker":
			r.model.Maker = number
		case "rank":
			r.model.Rank = number
		default:
			return smallTypeListPending("numeric property " + name)
		}
		e.Number = strconv.FormatInt(number, 10)
		return nil
	})
}

type WAPSmallTypeInvalidCastError struct{}

func (*WAPSmallTypeInvalidCastError) Error() string {
	return "original smallType Current is not a DataRow"
}
func (*WAPSmallTypeInvalidCastError) CLRType() string { return "System.InvalidCastException" }

type wapSmallTypeRowsEnumerator struct {
	rows  *WAPCounterRows
	index int
}

func (e *wapSmallTypeRowsEnumerator) MoveNext() (bool, error) {
	e.index++
	return e.index < len(e.rows.Values), nil
}
func (e *wapSmallTypeRowsEnumerator) Current() (any, error) {
	if e.index < 0 || e.index >= len(e.rows.Values) {
		return nil, &WAPCounterDataIndexError{Collection: "enumerator", Index: int32(e.index)}
	}
	return e.rows.Values[e.index], nil
}
func (*wapSmallTypeRowsEnumerator) Dispose() error { return nil }
func wapSmallTypeNilEnumerator(v WAPSmallTypeEnumerator) bool {
	return v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil())
}

func (r *wapSmallTypeListMapper) mapDataset(dataset *WAPCounterDataset) (result *WAPSmallTypeList, err error) {
	if dataset == nil {
		return nil, nil
	}
	var tables *WAPCounterTables
	if err := r.op("tables", "", func(e *WAPSmallTypeListEvent) error { tables = dataset.Tables; return nil }); err != nil {
		return nil, err
	}
	if tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	var count int
	if err := r.op("count", "", func(e *WAPSmallTypeListEvent) error {
		count = len(tables.Values)
		e.Number = strconv.Itoa(count)
		return nil
	}); err != nil || count == 0 {
		return nil, err
	}
	rows, err := r.rows(dataset)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	if err := r.op("count", "", func(e *WAPSmallTypeListEvent) error {
		count = len(rows.Values)
		e.Number = strconv.Itoa(count)
		return nil
	}); err != nil || count == 0 {
		return nil, err
	}
	rows, err = r.rows(dataset)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	var enumerator WAPSmallTypeEnumerator
	if err := r.op("get-enumerator", "", func(e *WAPSmallTypeListEvent) (err error) {
		if r.steps.GetEnumerator != nil {
			enumerator, err = r.steps.GetEnumerator(rows)
		} else {
			enumerator = &wapSmallTypeRowsEnumerator{rows: rows, index: -1}
		}
		return err
	}); err != nil {
		return nil, err
	}
	// Acquisition is outside the original try/finally; Dispose failure replaces
	// an earlier mapping error, and a non-IDisposable enumerator is not disposed.
	defer func() {
		if disposable, ok := enumerator.(interface{ Dispose() error }); ok && !wapSmallTypeNilEnumerator(enumerator) {
			if disposeErr := r.op("dispose", "", func(e *WAPSmallTypeListEvent) error { return disposable.Dispose() }); disposeErr != nil {
				result, err = nil, disposeErr
			}
		}
	}()
	for {
		if wapSmallTypeNilEnumerator(enumerator) {
			return nil, legacy.ErrCLRNullString
		}
		var next bool
		if err := r.op("move-next", "", func(e *WAPSmallTypeListEvent) (err error) {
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
		if err := r.op("current", "", func(e *WAPSmallTypeListEvent) (err error) { current, err = enumerator.Current(); return err }); err != nil {
			return nil, err
		}
		var row *WAPCounterRow
		if current != nil {
			var ok bool
			row, ok = current.(*WAPCounterRow)
			if !ok {
				return nil, &WAPSmallTypeInvalidCastError{}
			}
		}
		if err := r.op("new-model", "", func(e *WAPSmallTypeListEvent) error { r.model = &WAPSmallTypeModel{}; e.Model = r.model; return nil }); err != nil {
			return nil, err
		}
		if r.steps.NewModel != nil {
			r.steps.NewModel(r.model)
		}
		for _, name := range []string{"id", "siteid", "subclassName", "maker", "rank", "systype"} {
			if err := r.assign(row, name); err != nil {
				return nil, err
			}
		}
		if err := r.op("add", "", func(e *WAPSmallTypeListEvent) error { r.list.Rows = append(r.list.Rows, r.model); return nil }); err != nil {
			return nil, err
		}
	}
}
