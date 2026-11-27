package auth

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func smallTypeModTestRow() *WAPCounterRow {
	return &WAPCounterRow{Cells: map[string]any{
		"id": &WAPCountInt64{Value: 2147483648}, "siteid": &WAPCountInt64{Value: 1001},
		"subclassName": &WAPCountString{Value: legacy.TextFromString(" raw name ")},
		"maker":        &WAPCountInt64{Value: 2000}, "rank": &WAPCountInt64{Value: math.MinInt64},
		"systype": &WAPCountString{Value: legacy.TextFromString("identity")},
	}}
}

func smallTypeModTestSteps(dataset *WAPCounterDataset) WAPSmallTypeDALGetModelSteps {
	return WAPSmallTypeDALGetModelSteps{
		Connection: func() (any, error) { return "saved", nil },
		ExecuteDataset: func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (*WAPCounterDataset, error) {
			return dataset, nil
		},
		Formatting: WAPBBSListFormattingZhCN(),
	}
}

func TestWAPSmallTypeGetModelSavedCommandAndOrder(t *testing.T) {
	row := smallTypeModTestRow()
	p := smallTypeModTestSteps(NewWAPCounterDataset([]*WAPCounterRow{row, {Cells: map[string]any{}}}))
	var created *WAPSmallTypeModel
	var trace, cells []string
	p.NewModel = func(m *WAPSmallTypeModel) { created = m; trace = append(trace, "new-model") }
	p.Connection = func() (any, error) {
		if created == nil {
			t.Fatal("connection read before model construction")
		}
		trace = append(trace, "connection")
		return row, nil
	}
	p.ExecuteDataset = func(saved any, command int32, source legacy.Text, parameters []*WAPSmallTypeParameter) (*WAPCounterDataset, error) {
		trace = append(trace, "execute")
		want := "select  top 1 id,siteid,subclassName,maker,rank,systype from wap2_smallType  where id=@id "
		if saved != row || command != 1 || source.String() != want || source.String() != WAPSmallTypeGetModelCommand {
			t.Fatal("original saved command changed", command, source.String())
		}
		if len(parameters) != 1 || parameters[0].Name.String() != "@id" || parameters[0].Type != 0 || parameters[0].Value != int64(2147483648) {
			t.Fatal("original Int64 parameter changed", parameters)
		}
		return NewWAPCounterDataset([]*WAPCounterRow{row, {Cells: map[string]any{}}}), nil
	}
	p.Observe = func(e *WAPSmallTypeListEvent) error {
		if e.Stage == "cell" {
			cells = append(cells, e.Name)
		}
		return nil
	}
	m, err := WAPSmallTypeGetModel(2147483648, p)
	if err != nil || m != created || m.ID != 2147483648 || m.SiteID != 1001 || m.Maker != 2000 || m.Rank != math.MinInt64 || m.SubclassName.String() != " raw name " || m.SysType.String() != "identity" {
		t.Fatal("six-property model changed", m, err)
	}
	if !reflect.DeepEqual(trace, []string{"new-model", "connection", "execute"}) || !reflect.DeepEqual(cells, []string{"id", "id", "siteid", "siteid", "subclassName", "maker", "maker", "rank", "rank", "systype"}) {
		t.Fatal("original construction/double numeric reads changed", trace, cells)
	}
}

func TestWAPSmallTypeGetModelEmptyAndMalformedDataset(t *testing.T) {
	tests := []struct {
		name    string
		dataset *WAPCounterDataset
		null    bool
		index   bool
	}{
		{"empty-rows", NewWAPCounterDataset(nil), false, false},
		{"null-dataset", nil, true, false},
		{"null-tables", &WAPCounterDataset{}, true, false},
		{"empty-tables", &WAPCounterDataset{Tables: &WAPCounterTables{}}, false, true},
		{"null-table", &WAPCounterDataset{Tables: &WAPCounterTables{Values: []*WAPCounterTable{nil}}}, true, false},
		{"null-rows", &WAPCounterDataset{Tables: &WAPCounterTables{Values: []*WAPCounterTable{{}}}}, true, false},
		{"null-first-row", NewWAPCounterDataset([]*WAPCounterRow{nil}), true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := smallTypeModTestSteps(tc.dataset)
			constructed := false
			p.NewModel = func(*WAPSmallTypeModel) { constructed = true }
			m, err := WAPSmallTypeGetModel(1, p)
			var index *WAPCounterDataIndexError
			if !constructed || m != nil || tc.null != errors.Is(err, legacy.ErrCLRNullString) || tc.index != errors.As(err, &index) || !tc.null && !tc.index && err != nil {
				t.Fatal("GetModel null/index/empty semantics changed", m, err)
			}
		})
	}
}

func TestWAPSmallTypeGetModelDBNullDefaultsAndColumnLookup(t *testing.T) {
	row := &WAPCounterRow{Cells: map[string]any{}}
	for _, name := range []string{"id", "siteid", "subclassName", "maker", "rank", "systype"} {
		row.Cells[strings.ToUpper(name)] = &WAPCountDBNull{}
	}
	p := smallTypeModTestSteps(NewWAPCounterDataset([]*WAPCounterRow{row}))
	reads := 0
	p.Observe = func(e *WAPSmallTypeListEvent) error {
		if e.Stage == "cell" {
			reads++
		}
		return nil
	}
	p.Formatting.ParseInt64 = func(legacy.Text) (int64, error) { t.Fatal("empty numeric text parsed"); return 0, nil }
	m, err := WAPSmallTypeGetModel(1, p)
	if err != nil || m.ID != 0 || m.SiteID != 0 || m.Maker != 0 || m.Rank != 0 || m.SubclassName == nil || len(m.SubclassName) != 0 || m.SysType == nil || len(m.SysType) != 0 || reads != 6 {
		t.Fatal("DBNull defaults or case-insensitive lookup changed", m, err, reads)
	}
	row.Cells["Id"] = &WAPCountInt64{Value: 1}
	_, err = WAPSmallTypeGetModel(1, p)
	var ambiguous *WAPBBSListAmbiguousColumnError
	if !errors.As(err, &ambiguous) {
		t.Fatal("ambiguous case-insensitive column was accepted", err)
	}
}

func TestWAPSmallTypeGetModelSecondReadAndFailurePrefix(t *testing.T) {
	row := smallTypeModTestRow()
	dataset := NewWAPCounterDataset([]*WAPCounterRow{row})
	p := smallTypeModTestSteps(dataset)
	var m *WAPSmallTypeModel
	p.NewModel = func(created *WAPSmallTypeModel) { m = created }
	idReads := 0
	p.Observe = func(e *WAPSmallTypeListEvent) error {
		if e.Stage == "cell" && e.Name == "id" {
			idReads++
			if idReads == 2 {
				row.Cells["id"] = &WAPCountInt64{Value: 9}
			}
		}
		return nil
	}
	delete(row.Cells, "rank")
	result, err := WAPSmallTypeGetModel(2147483648, p)
	var column *WAPCounterDataColumnError
	if result != nil || !errors.As(err, &column) || column.Name.String() != "rank" || m.ID != 9 || m.SiteID != 1001 || m.SubclassName.String() != " raw name " || m.Maker != 2000 || m.Rank != 0 || m.SysType != nil {
		t.Fatal("numeric second read or partial mapping prefix changed", result, m, err)
	}
	row = smallTypeModTestRow()
	dataset.Tables.Values[0].Rows.Values[0] = row
	p.Observe = func(e *WAPSmallTypeListEvent) error {
		if e.Stage == "set-number" && e.Name == "id" {
			dataset.Tables.Values = nil
		}
		return nil
	}
	result, err = WAPSmallTypeGetModel(1, p)
	var index *WAPCounterDataIndexError
	if result != nil || !errors.As(err, &index) || index.Collection != "tables" || m.SiteID != 0 {
		t.Fatal("mapping reused a stale first row instead of rereading Tables[0]", result, m, err)
	}
}

func TestWAPSmallTypeGetModelParseAndQueryFailures(t *testing.T) {
	cause := errors.New("parse stop")
	p := smallTypeModTestSteps(NewWAPCounterDataset([]*WAPCounterRow{smallTypeModTestRow()}))
	var m *WAPSmallTypeModel
	p.NewModel = func(created *WAPSmallTypeModel) { m = created }
	p.Formatting.ParseInt64 = func(v legacy.Text) (int64, error) {
		if v.String() == "1001" {
			return 0, cause
		}
		return legacy.ParseCLRInt64ZhCN(v)
	}
	result, err := WAPSmallTypeGetModel(1, p)
	if result != nil || err != cause || m.ID != 2147483648 || m.SiteID != 0 || m.SubclassName != nil {
		t.Fatal("parse failure lost the original field prefix", result, m, err)
	}
	p.ExecuteDataset = func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (*WAPCounterDataset, error) { return nil, cause }
	result, err = WAPSmallTypeGetModel(1, p)
	if result != nil || err != cause || m == nil || m.ID != 0 {
		t.Fatal("query failure order changed", result, m, err)
	}
}

func TestWAPSmallTypeUpdateSavedCommandAndVoid(t *testing.T) {
	model := &WAPSmallTypeModel{ID: 2147483648, SiteID: 1001, Maker: 2000, Rank: math.MaxInt64, SubclassName: legacy.TextFromString(" raw "), SysType: legacy.TextFromString("identity")}
	for _, rows := range []int64{0, 1, -1} {
		p := WAPSmallTypeDALUpdateSteps{Connection: func() (any, error) { return model, nil }}
		p.ExecuteNonQuery = func(saved any, command int32, source legacy.Text, parameters []*WAPSmallTypeParameter) (int64, error) {
			want := "update wap2_smallType set siteid=@siteid,subclassName=@subclassName,maker=@maker,rank=@rank,systype=@systype where id=@id  "
			if saved != model || command != 1 || source.String() != want || source.String() != WAPSmallTypeUpdateCommand || len(parameters) != 6 {
				t.Fatal("original Update command changed", source.String(), parameters)
			}
			names := []string{"@id", "@siteid", "@subclassName", "@maker", "@rank", "@systype"}
			types := []int32{0, 0, 12, 0, 0, 12}
			values := []any{model.ID, model.SiteID, model.SubclassName, model.Maker, model.Rank, model.SysType}
			for i, parameter := range parameters {
				if parameter.Name.String() != names[i] || parameter.Type != types[i] || !reflect.DeepEqual(parameter.Value, values[i]) {
					t.Fatal("Update parameter shape/order/raw value changed", i, parameter)
				}
			}
			return rows, nil
		}
		if err := WAPSmallTypeUpdate(model, p); err != nil {
			t.Fatal("void Update invented RowsAffected gate", rows, err)
		}
	}
}

func TestWAPSmallTypeUpdateValueAndConnectionFailureOrder(t *testing.T) {
	model := &WAPSmallTypeModel{}
	cause := errors.New("getter stop")
	var trace []string
	p := WAPSmallTypeDALUpdateSteps{
		Value: func(m *WAPSmallTypeModel, name string) (any, error) {
			trace = append(trace, name)
			if m != model {
				t.Fatal("model receiver replaced")
			}
			if name == "maker" {
				return nil, cause
			}
			return nil, nil
		},
		Connection: func() (any, error) { trace = append(trace, "connection"); return nil, cause },
		ExecuteNonQuery: func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (int64, error) {
			t.Fatal("command executed after earlier failure")
			return 0, nil
		},
	}
	if err := WAPSmallTypeUpdate(model, p); err != cause || !reflect.DeepEqual(trace, []string{"id", "siteid", "subclassName", "maker"}) {
		t.Fatal("getter failure crossed original connection boundary", trace, err)
	}
	p.Value = func(*WAPSmallTypeModel, string) (any, error) { return nil, nil }
	if err := WAPSmallTypeUpdate(model, p); err != cause {
		t.Fatal("connection failure was replaced", err)
	}
	if err := WAPSmallTypeUpdate(nil, WAPSmallTypeDALUpdateSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null model did not fail before dependency checks", err)
	}
	p.Connection = func() (any, error) { return model, nil }
	p.ExecuteNonQuery = func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (int64, error) { return 3, cause }
	if err := WAPSmallTypeUpdate(model, p); err != cause {
		t.Fatal("native execution failure swallowed", err)
	}
}
