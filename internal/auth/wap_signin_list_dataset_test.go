package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

var signinListDateError = errors.New("injected signin date parser failure")

type signinListTestField struct{ column, property, kind string }
type signinListTestMethod struct {
	name   string
	mapRow func(*WAPSigninListBuffer, *WAPCounterDataset, WAPSigninListDatasetOptions) ([]*WAPSigninModel, error)
	fields []signinListTestField
}

func signinListTestMethods() []signinListTestMethod {
	return []signinListTestMethod{
		{"list", MapWAPSigninGetListDatasetInto, []signinListTestField{{"ID", "ID", "number"}, {"userid", "UserID", "number"}, {"content", "Content", "text"}, {"date", "Date", "date"}, {"siteid", "SiteID", "number"}}},
		{"vo", MapWAPSigninGetListVoDatasetInto, []signinListTestField{{"id", "ID", "number"}, {"userid", "UserID", "number"}, {"content", "Content", "text"}, {"date", "Date", "date"}, {"siteid", "SiteID", "number"}}},
		{"hot", MapWAPSigninGetListHotDatasetInto, []signinListTestField{{"ID", "ID", "number"}, {"userid", "UserID", "number"}, {"Total", "Total", "number"}, {"LastSigninTime", "LastSigninTime", "date"}, {"siteid", "SiteID", "number"}}},
		{"vo2", MapWAPSigninGetListVo2DatasetInto, []signinListTestField{{"ID", "ID", "number"}, {"userid", "UserID", "number"}, {"Total", "IDNum", "number"}, {"LastSigninTime", "Date", "date"}, {"siteid", "SiteID", "number"}}},
	}
}

func signinListTestRow(offset int64) *WAPCounterRow {
	return &WAPCounterRow{Cells: map[string]any{
		"ID": &WAPCountInt64{Value: 11 + offset}, "id": &WAPCountInt64{Value: 211 + offset},
		"userid": &WAPCountInt64{Value: 21 + offset}, "siteid": &WAPCountInt64{Value: 31 + offset},
		"content":        legacy.TextFromString("raw<&'" + strconv.FormatInt(offset, 10)),
		"date":           &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 40 + offset, Kind: 1}},
		"Total":          &WAPCountInt64{Value: 51 + offset},
		"LastSigninTime": &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 60 + offset, Kind: 2}},
	}}
}

func signinListTestExpected(method string, offset int64) WAPSigninModel {
	want := WAPSigninModel{ID: 11 + offset, UserID: 21 + offset, SiteID: 31 + offset}
	switch method {
	case "list", "vo":
		if method == "vo" {
			want.ID = 211 + offset
		}
		want.Content = legacy.TextFromString("raw<&'" + strconv.FormatInt(offset, 10))
		want.Date = legacy.CLRDateTimeValue{Ticks: 1040 + offset, Kind: 2}
	case "hot":
		want.Total = 51 + offset
		want.LastSigninTime = legacy.CLRDateTimeValue{Ticks: 1060 + offset, Kind: 0}
	case "vo2":
		want.IDNum = 51 + offset
		want.Date = legacy.CLRDateTimeValue{Ticks: 1060 + offset, Kind: 0}
	}
	return want
}

func signinListTestClear(model *WAPSigninModel, property string) {
	switch property {
	case "ID":
		model.ID = 0
	case "UserID":
		model.UserID = 0
	case "SiteID":
		model.SiteID = 0
	case "Total":
		model.Total = 0
	case "IDNum":
		model.IDNum = 0
	case "Content":
		model.Content = nil
	case "Date":
		model.Date = legacy.CLRDateTimeValue{}
	case "LastSigninTime":
		model.LastSigninTime = legacy.CLRDateTimeValue{}
	}
}

type signinListTestEnumerator struct {
	rows                        []*WAPCounterRow
	index, moves, currents      int
	moveFailure, currentFailure error
	failMove                    int
	currentValue                any
	useCurrentValue             bool
}

func (e *signinListTestEnumerator) MoveNext() (bool, error) {
	e.moves++
	if e.moveFailure != nil && e.moves == e.failMove {
		return false, e.moveFailure
	}
	e.index++
	return e.index < len(e.rows), nil
}
func (e *signinListTestEnumerator) Current() (any, error) {
	e.currents++
	if e.currentFailure != nil {
		return nil, e.currentFailure
	}
	if e.useCurrentValue {
		return e.currentValue, nil
	}
	return e.rows[e.index], nil
}

type signinListTestDisposable struct {
	*signinListTestEnumerator
	calls int
	err   error
}

func (e *signinListTestDisposable) Dispose() error { e.calls++; return e.err }

type signinListTestHarness struct {
	t                        *testing.T
	data                     *WAPCounterDataset
	options                  WAPSigninListDatasetOptions
	buffer                   *WAPSigninListBuffer
	events                   []*WAPBBSListDatasetEvent
	models                   []*WAPSigninModel
	iterator                 *signinListTestEnumerator
	disposable               *signinListTestDisposable
	numberInputs, dateInputs []legacy.Text
	dateOperands             []legacy.CLRDateTimeValue
	observe                  func(*WAPBBSListDatasetEvent) error
	factoryRows              *WAPCounterRows
}

func newSigninListTestHarness(t *testing.T, rows ...*WAPCounterRow) *signinListTestHarness {
	t.Helper()
	h := &signinListTestHarness{t: t, data: NewWAPCounterDataset(rows)}
	h.iterator = &signinListTestEnumerator{index: -1}
	h.disposable = &signinListTestDisposable{signinListTestEnumerator: h.iterator}
	h.options.Formatting = WAPCounterFormattingZhCN()
	parseNumber := h.options.Formatting.ParseInt64
	h.options.Formatting.ParseInt64 = func(text legacy.Text) (int64, error) {
		h.numberInputs = append(h.numberInputs, slices.Clone(text))
		return parseNumber(text)
	}
	h.options.Formatting.DateText = func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
		h.dateOperands = append(h.dateOperands, d)
		return legacy.TextFromString("marker:" + strconv.FormatInt(d.Ticks, 10) + ":" + strconv.FormatInt(int64(d.Kind), 10)), nil
	}
	h.options.Formatting.ParseDate = func(text legacy.Text) (legacy.CLRDateTimeValue, error) {
		h.dateInputs = append(h.dateInputs, slices.Clone(text))
		if text == nil || len(text) == 0 {
			return legacy.CLRDateTimeValue{}, signinListDateError
		}
		parts := strings.Split(text.String(), ":")
		if len(parts) != 3 || parts[0] != "marker" {
			return legacy.CLRDateTimeValue{}, signinListDateError
		}
		ticks, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return legacy.CLRDateTimeValue{}, err
		}
		kind, err := strconv.ParseInt(parts[2], 10, 32)
		if err != nil {
			return legacy.CLRDateTimeValue{}, err
		}
		return legacy.CLRDateTimeValue{Ticks: ticks + 1000, Kind: int32((kind + 1) % 3)}, nil
	}
	h.options.Observe = func(e *WAPBBSListDatasetEvent) error {
		h.events = append(h.events, e)
		if h.observe != nil {
			return h.observe(e)
		}
		return nil
	}
	h.options.NewModel = func(model *WAPSigninModel) error {
		if !reflect.DeepEqual(*model, WAPSigninModel{}) {
			t.Fatal("constructor was not complete zero/null storage")
		}
		h.models = append(h.models, model)
		return nil
	}
	h.options.GetEnumerator = func(rows *WAPCounterRows) (WAPSigninListEnumerator, error) {
		h.factoryRows = rows
		// A controlled snapshot fixture, not a CLR tree enumerator emulator.
		h.iterator.rows = slices.Clone(rows.Values)
		return h.disposable, nil
	}
	var err error
	h.buffer, err = NewWAPSigninListBuffer(h.options)
	if err != nil || h.buffer == nil || h.buffer.Models == nil || len(h.buffer.Models) != 0 {
		t.Fatal("fresh list construction failed", err)
	}
	return h
}

func (h *signinListTestHarness) count(stage string) int {
	n := 0
	for _, e := range h.events {
		if e.Stage == stage {
			n++
		}
	}
	return n
}
func (h *signinListTestHarness) names(stage string) []string {
	result := make([]string, 0)
	for _, e := range h.events {
		if e.Stage == stage {
			result = append(result, e.Name)
		}
	}
	return result
}
func (h *signinListTestHarness) vector() []int {
	return []int{h.count("tables"), h.count("table"), h.count("rows"), h.count("tables-count"), h.count("count"), h.count("row")}
}

func signinListTestSequence(fields []signinListTestField, rows int) []string {
	want := []string{"new-list:", "tables:", "tables-count:", "tables:", "table:", "rows:", "count:", "tables:", "table:", "rows:", "get-enumerator:"}
	for i := 0; i < rows; i++ {
		want = append(want, "move-next:", "current:", "cast-row:", "new-model:")
		for _, field := range fields {
			want = append(want, "cell:"+field.column, "to-string:")
			if field.kind != "text" {
				want = append(want, "parse-"+field.kind+":"+field.column)
			}
			want = append(want, "set-"+field.kind+":"+field.property)
		}
		want = append(want, "add:")
	}
	return append(want, "move-next:", "is-disposable:", "dispose:")
}

func TestWAPSigninListDatasetSuccess(t *testing.T) {
	for _, method := range signinListTestMethods() {
		t.Run(method.name, func(t *testing.T) {
			r1, r2 := signinListTestRow(0), signinListTestRow(100)
			h := newSigninListTestHarness(t, r1, r2)
			adds := 0
			h.options.BeforeAdd = func(row *WAPCounterRow, model *WAPSigninModel) error {
				wantRow := []*WAPCounterRow{r1, r2}[adds]
				if row != wantRow || model != h.models[adds] {
					t.Fatal("Add changed Current row/model identity")
				}
				adds++
				return nil
			}
			got, err := method.mapRow(h.buffer, h.data, h.options)
			if err != nil || len(got) != 2 || got[0] == got[1] || adds != 2 {
				t.Fatal("two independent rows failed", err)
			}
			for i, offset := range []int64{0, 100} {
				if !reflect.DeepEqual(*got[i], signinListTestExpected(method.name, offset)) {
					t.Fatal("full model differs", i, *got[i])
				}
			}
			trace := make([]string, 0, len(h.events))
			for _, e := range h.events {
				if !e.Completed {
					t.Fatal("successful operation not completed", e)
				}
				trace = append(trace, e.Stage+":"+e.Name)
			}
			if !slices.Equal(trace, signinListTestSequence(method.fields, 2)) || !slices.Equal(h.vector(), []int{3, 2, 2, 1, 1, 0}) {
				t.Fatal("exact F sequence/getter counts differ", trace, h.vector())
			}
			if h.iterator.moves != 3 || h.iterator.currents != 2 || h.disposable.calls != 1 || len(h.dateOperands) != 2 || len(h.dateInputs) != 2 {
				t.Fatal("enumeration or injected date chain differs")
			}
		})
	}
}

func TestWAPSigninListDatasetGuard(t *testing.T) {
	for _, method := range signinListTestMethods() {
		for _, state := range []string{"nil-dataset", "empty-tables", "zero-rows", "nil-tables", "nil-table", "nil-rows", "fresh-empty", "fresh-nil-rows"} {
			t.Run(method.name+"-"+state, func(t *testing.T) {
				h := newSigninListTestHarness(t, signinListTestRow(0))
				want := []int{0, 0, 0, 0, 0, 0}
				wantError, wantEmpty := false, false
				switch state {
				case "nil-dataset":
					h.data = nil
				case "empty-tables":
					h.data.Tables.Values = nil
					want = []int{1, 0, 0, 1, 0, 0}
				case "zero-rows":
					h.data.Tables.Values[0].Rows.Values = nil
					want = []int{2, 1, 1, 1, 1, 0}
				case "nil-tables":
					h.data.Tables = nil
					want, wantError = []int{1, 0, 0, 1, 0, 0}, true
				case "nil-table":
					h.data.Tables.Values[0] = nil
					want, wantError = []int{2, 1, 1, 1, 0, 0}, true
				case "nil-rows":
					h.data.Tables.Values[0].Rows = nil
					want, wantError = []int{2, 1, 1, 1, 1, 0}, true
				case "fresh-empty", "fresh-nil-rows":
					want = []int{3, 2, 2, 1, 1, 0}
					wantEmpty, wantError = state == "fresh-empty", state == "fresh-nil-rows"
					h.observe = func(e *WAPBBSListDatasetEvent) error {
						if e.Stage == "count" {
							if wantEmpty {
								h.data.Tables.Values[0].Rows = &WAPCounterRows{}
							} else {
								h.data.Tables.Values[0].Rows = nil
							}
						}
						return nil
					}
				}
				got, err := method.mapRow(h.buffer, h.data, h.options)
				if (err != nil) != wantError || (got != nil) != wantEmpty || len(got) != 0 || !slices.Equal(h.vector(), want) {
					t.Fatal("guard result or exact getter vector differs", got, err, h.vector(), want)
				}
				if len(h.models) != 0 || h.count("cell") != 0 || h.count("parse-number") != 0 || h.count("parse-date") != 0 {
					t.Fatal("guard performed field work")
				}
				if wantEmpty {
					if h.iterator.moves != 1 || h.disposable.calls != 1 || h.factoryRows != h.data.Tables.Values[0].Rows {
						t.Fatal("fresh empty enumeration differs")
					}
				} else if h.count("is-disposable") != 0 || h.disposable.calls != 0 || h.factoryRows != nil {
					t.Fatal("pre-try failure entered finally/factory")
				}
			})
		}
	}
}

func TestWAPSigninListDatasetMandatory(t *testing.T) {
	for _, method := range signinListTestMethods() {
		for index, field := range method.fields {
			if field.kind == "text" {
				continue
			}
			t.Run(method.name+"-"+field.column, func(t *testing.T) {
				row := signinListTestRow(0)
				row.Cells[field.column] = &WAPCountDBNull{}
				h := newSigninListTestHarness(t, row)
				got, err := method.mapRow(h.buffer, h.data, h.options)
				if got != nil || err == nil || len(h.models) != 1 || len(h.buffer.Models) != 0 || h.disposable.calls != 1 {
					t.Fatal("mandatory DBNull was skipped or added", err)
				}
				want := signinListTestExpected(method.name, 0)
				for _, remaining := range method.fields[index:] {
					signinListTestClear(&want, remaining.property)
				}
				if !reflect.DeepEqual(*h.models[0], want) {
					t.Fatal("partial model differs", *h.models[0], want)
				}
				var expectedColumns []string
				for _, earlier := range method.fields[:index+1] {
					expectedColumns = append(expectedColumns, earlier.column)
				}
				if !slices.Equal(h.names("cell"), expectedColumns) || h.count("to-string") != index+1 {
					t.Fatal("mandatory read was cached, doubled or continued")
				}
				inputs := h.numberInputs
				if field.kind == "date" {
					inputs = h.dateInputs
				}
				if len(inputs) == 0 || inputs[len(inputs)-1] == nil || len(inputs[len(inputs)-1]) != 0 {
					t.Fatal("DBNull did not reach parser as nonnil empty Text")
				}
			})
		}
	}
}

func TestWAPSigninListDatasetNullable(t *testing.T) {
	for _, method := range signinListTestMethods()[:2] {
		for _, state := range []string{"dbnull", "returned-null", "unchanged-text"} {
			t.Run(method.name+"-"+state, func(t *testing.T) {
				row := signinListTestRow(0)
				want := signinListTestExpected(method.name, 0)
				switch state {
				case "dbnull":
					row.Cells["content"], want.Content = &WAPCountDBNull{}, legacy.Text{}
				case "returned-null":
					row.Cells["content"], want.Content = legacy.Text(nil), nil
				case "unchanged-text":
					want.Content = legacy.Text{60, 38, 39, 0, 0xd800, 0xdc00}
					row.Cells["content"] = slices.Clone(want.Content)
				}
				h := newSigninListTestHarness(t, row)
				got, err := method.mapRow(h.buffer, h.data, h.options)
				if err != nil || len(got) != 1 || !reflect.DeepEqual(*got[0], want) || h.count("set-text") != 1 || h.count("cell") != 5 {
					t.Fatal("nullable/raw UTF16 content changed", err)
				}
			})
		}
	}
}

func TestWAPSigninListDatasetEH(t *testing.T) {
	for _, state := range []string{"enum-error", "enum-observer-error", "enum-null", "current-error", "wrong-current", "null-current", "new-model-error", "move-error", "after-first-row", "add-error", "set-error", "dispose-only", "dispose-overrides", "non-disposable"} {
		t.Run(state, func(t *testing.T) {
			h := newSigninListTestHarness(t, signinListTestRow(0))
			primary, cleanup := errors.New("primary marker"), errors.New("cleanup marker")
			wantErr := primary
			wantAdds, wantModels, wantDispose, wantProbe := 0, 0, 1, 1
			switch state {
			case "enum-error":
				h.options.GetEnumerator = func(*WAPCounterRows) (WAPSigninListEnumerator, error) { return nil, primary }
				wantDispose, wantProbe = 0, 0
			case "enum-observer-error":
				h.observe = func(e *WAPBBSListDatasetEvent) error {
					if e.Stage == "get-enumerator" {
						return primary
					}
					return nil
				}
				wantDispose, wantProbe = 0, 0
			case "enum-null":
				h.options.GetEnumerator = func(*WAPCounterRows) (WAPSigninListEnumerator, error) { return nil, nil }
				wantErr, wantDispose = legacy.ErrCLRNullString, 0
			case "current-error":
				h.iterator.currentFailure = primary
			case "wrong-current":
				h.iterator.useCurrentValue, h.iterator.currentValue = true, "not a row"
				wantErr = nil
			case "null-current":
				h.iterator.useCurrentValue = true
				wantErr, wantModels = legacy.ErrCLRNullString, 1
			case "new-model-error":
				h.observe = func(e *WAPBBSListDatasetEvent) error {
					if e.Stage == "new-model" {
						return primary
					}
					return nil
				}
			case "move-error", "dispose-overrides":
				h.iterator.moveFailure, h.iterator.failMove = primary, 1
				if state == "dispose-overrides" {
					h.disposable.err, wantErr = cleanup, cleanup
				}
			case "after-first-row":
				h.iterator.moveFailure, h.iterator.failMove = primary, 2
				wantAdds, wantModels = 1, 1
			case "add-error":
				h.options.BeforeAdd = func(*WAPCounterRow, *WAPSigninModel) error { return primary }
				wantModels = 1
			case "set-error":
				h.observe = func(e *WAPBBSListDatasetEvent) error {
					if e.Stage == "set-number" && e.Name == "UserID" {
						return primary
					}
					return nil
				}
				wantModels = 1
			case "dispose-only":
				h.disposable.err, wantErr = cleanup, cleanup
				wantAdds, wantModels = 1, 1
			case "non-disposable":
				h.options.GetEnumerator = func(rows *WAPCounterRows) (WAPSigninListEnumerator, error) {
					h.iterator.rows = slices.Clone(rows.Values)
					return h.iterator, nil
				}
				wantErr, wantAdds, wantModels, wantDispose = nil, 1, 1, 0
			}
			got, err := MapWAPSigninGetListDatasetInto(h.buffer, h.data, h.options)
			if state == "wrong-current" {
				var cast *WAPSigninListInvalidCastError
				if !errors.As(err, &cast) {
					t.Fatal("Current cast type lost", err)
				}
			} else if err != wantErr {
				t.Fatal("original/injected error identity differs", err, wantErr)
			}
			if (got != nil) != (state == "non-disposable") || len(h.buffer.Models) != wantAdds || len(h.models) != wantModels || h.disposable.calls != wantDispose || h.count("is-disposable") != wantProbe {
				t.Fatal("EH region, partial Add or optional Dispose differs", got, h.vector(), len(h.models), h.disposable.calls)
			}
			if state == "null-current" && (h.count("cast-row") != 1 || h.count("new-model") != 1 || h.count("cell") != 0) {
				t.Fatal("null Current did not cast/construct before receiver failure")
			}
			if state == "set-error" && (h.models[0].ID != 11 || h.models[0].UserID != 0 || h.count("cell") != 2) {
				t.Fatal("failed setter mutated or continued")
			}
		})
	}
}

func TestWAPSigninListDatasetDependencies(t *testing.T) {
	for _, state := range []string{"enumerator", "number-parser", "date-parser", "date-formatter", "number-formatter", "list-constructor"} {
		t.Run(state, func(t *testing.T) {
			h := newSigninListTestHarness(t, signinListTestRow(0))
			if state == "list-constructor" {
				marker := errors.New("constructor marker")
				h.observe = func(e *WAPBBSListDatasetEvent) error {
					if e.Stage == "new-list" {
						return marker
					}
					return nil
				}
				buffer, err := NewWAPSigninListBuffer(h.options)
				if buffer != nil || err != marker {
					t.Fatal("constructor error lost")
				}
				return
			}
			want := ErrWAPSigninListMapperPending
			switch state {
			case "enumerator":
				h.options.GetEnumerator = nil
			case "number-parser":
				h.options.Formatting.ParseInt64 = nil
			case "date-parser":
				h.options.Formatting.ParseDate = nil
			case "date-formatter":
				h.options.Formatting.DateText = nil
				want = ErrWAPCounterMapperPending
			case "number-formatter":
				h.options.Formatting.Int64Text = nil
				want = ErrWAPCounterMapperPending
			}
			got, err := MapWAPSigninGetListDatasetInto(h.buffer, h.data, h.options)
			if got != nil || !errors.Is(err, want) || len(h.buffer.Models) != 0 {
				t.Fatal("missing dependency normalized or ignored", err)
			}
			wantDispose := 1
			if state == "enumerator" {
				wantDispose = 0
			}
			if h.disposable.calls != wantDispose {
				t.Fatal("dependency failure EH boundary differs")
			}
		})
	}
}

func TestWAPSigninListDatasetSameRow(t *testing.T) {
	for _, state := range []string{"replace-rows", "replace-tables", "replace-values", "mutate-current-cell"} {
		t.Run(state, func(t *testing.T) {
			row := signinListTestRow(0)
			h := newSigninListTestHarness(t, row)
			h.observe = func(e *WAPBBSListDatasetEvent) error {
				if e.Stage == "set-number" && e.Name == "ID" {
					switch state {
					case "replace-rows":
						h.data.Tables.Values[0].Rows = &WAPCounterRows{Values: []*WAPCounterRow{signinListTestRow(100)}}
					case "replace-tables":
						h.data.Tables = NewWAPCounterDataset([]*WAPCounterRow{signinListTestRow(100)}).Tables
					case "replace-values":
						h.data.Tables.Values[0].Rows.Values = []*WAPCounterRow{signinListTestRow(100)}
					case "mutate-current-cell":
						row.Cells["userid"] = &WAPCountInt64{Value: 777}
					}
				}
				return nil
			}
			got, err := MapWAPSigninGetListDatasetInto(h.buffer, h.data, h.options)
			want := signinListTestExpected("list", 0)
			if state == "mutate-current-cell" {
				want.UserID = 777
			}
			if err != nil || len(got) != 1 || !reflect.DeepEqual(*got[0], want) || h.iterator.currents != 1 || !slices.Equal(h.vector(), []int{3, 2, 2, 1, 1, 0}) {
				t.Fatal("Current row was replaced or cell snapshotted", err)
			}
		})
	}
}

func TestWAPSigninListDatasetPartial(t *testing.T) {
	for _, method := range signinListTestMethods() {
		t.Run(method.name, func(t *testing.T) {
			h := newSigninListTestHarness(t, signinListTestRow(0), signinListTestRow(100), signinListTestRow(200))
			marker := errors.New("second-row final-field marker")
			parse := h.options.Formatting.ParseInt64
			h.options.Formatting.ParseInt64 = func(text legacy.Text) (int64, error) {
				if slices.Equal(text, legacy.TextFromString("131")) {
					return 0, marker
				}
				return parse(text)
			}
			got, err := method.mapRow(h.buffer, h.data, h.options)
			if got != nil || err != marker || len(h.buffer.Models) != 1 || len(h.models) != 2 || h.models[0] == h.models[1] || h.iterator.currents != 2 || h.iterator.moves != 2 || h.disposable.calls != 1 {
				t.Fatal("failed list falsely returned partial success", err)
			}
			wantPartial := signinListTestExpected(method.name, 100)
			wantPartial.SiteID = 0
			if !reflect.DeepEqual(*h.buffer.Models[0], signinListTestExpected(method.name, 0)) || !reflect.DeepEqual(*h.models[1], wantPartial) || h.count("add") != 1 || h.count("cell") != 10 {
				t.Fatal("already-added prefix or unadded partial model lost")
			}
		})
	}
}

func TestWAPSigninListDatasetInvalid(t *testing.T) {
	for _, state := range []string{"missing-id", "raw-null-id", "returned-null-id", "bad-id", "missing-date", "raw-null-date", "returned-null-date", "bad-date"} {
		t.Run(state, func(t *testing.T) {
			row := signinListTestRow(0)
			column, value := "ID", any(legacy.TextFromString("invalid-number"))
			if strings.HasSuffix(state, "date") {
				column, value = "date", legacy.TextFromString("invalid-date")
			}
			switch {
			case strings.HasPrefix(state, "missing-"):
				delete(row.Cells, column)
				if column == "ID" {
					delete(row.Cells, "id")
				}
			case strings.HasPrefix(state, "raw-null-"):
				row.Cells[column] = nil
			case strings.HasPrefix(state, "returned-null-"):
				row.Cells[column] = legacy.Text(nil)
			default:
				row.Cells[column] = value
			}
			h := newSigninListTestHarness(t, row)
			got, err := MapWAPSigninGetListDatasetInto(h.buffer, h.data, h.options)
			if got != nil || err == nil || len(h.buffer.Models) != 0 || len(h.models) != 1 || h.disposable.calls != 1 {
				t.Fatal("invalid mandatory input skipped", err)
			}
			if strings.HasPrefix(state, "missing-") {
				var missing *WAPCounterDataColumnError
				if !errors.As(err, &missing) {
					t.Fatal("missing column error type lost", err)
				}
			}
			if strings.HasPrefix(state, "raw-null-") && err != legacy.ErrCLRNullString {
				t.Fatal("null receiver error lost", err)
			}
			if strings.HasPrefix(state, "returned-null-") {
				inputs := h.numberInputs
				if column == "date" {
					inputs = h.dateInputs
				}
				if len(inputs) == 0 || inputs[len(inputs)-1] != nil {
					t.Fatal("returned CLR null did not reach parser")
				}
			}
			want := signinListTestExpected("list", 0)
			start := 0
			if column == "date" {
				start = 3
			}
			for _, field := range signinListTestMethods()[0].fields[start:] {
				signinListTestClear(&want, field.property)
			}
			if !reflect.DeepEqual(*h.models[0], want) {
				t.Fatal("invalid input partial target differs")
			}
		})
	}
}
