package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func toGroupViewClassTestRow() *WAPCounterRow {
	cells := map[string]any{}
	for _, name := range strings.Split("classid,childid,userid,typeid,sitelist,hits,articlenum,rank,ismodel,ishidden,total", ",") {
		cells[name] = legacy.TextFromString("7")
	}
	for _, name := range strings.Split("classname,position,smallimg,siteimg,siterowremark,sitedowntip,adminusername,introduce,password,needMoney,subMoney,allowUser,topicID,bbsFace,bbsType,typeName,typePath", ",") {
		cells[name] = legacy.TextFromString(" raw-" + name + " ")
	}
	cells["creatdate"] = &WAPCountDBNull{}
	return &WAPCounterRow{Cells: cells}
}

func toGroupViewClassTestSteps(row *WAPCounterRow) WAPToGroupViewClassDALSteps {
	return WAPToGroupViewClassDALSteps{
		Connection: func() (any, error) { return "saved", nil }, Formatting: WAPBBSListFormattingZhCN(),
		ExecuteDataset: func(any, int32, legacy.Text, []*WAPToGroupViewClassParameter) (*WAPCounterDataset, error) {
			return NewWAPCounterDataset([]*WAPCounterRow{row}), nil
		},
	}
}

func runToGroupViewClassTest(p WAPToGroupViewClassDALSteps) (*WAPClassList, error) {
	return WAPToGroupViewClassGetListVo(10, 1, legacy.TextFromString(" raw WHERE "), legacy.TextFromString("*"), legacy.TextFromString("classid"), 27, 1, p)
}

func TestWAPToGroupViewClassCountSourceAndScalar(t *testing.T) {
	for _, where := range []legacy.Text{legacy.Text{}, legacy.TextFromString(" \t "), legacy.TextFromString(" raw WHERE ")} {
		called := 0
		p := WAPToGroupViewClassDALSteps{Connection: func() (any, error) { return "saved", nil }, Formatting: WAPBBSListFormattingZhCN()}
		p.ExecuteScalar = func(owner any, command int32, source legacy.Text) (any, error) {
			called++
			want := WAPToGroupViewClassCountSQL
			if len(where.Trim()) != 0 {
				want += " where " + where.String()
			}
			if owner != "saved" || command != 1 || source.String() != want {
				t.Fatal(owner, command, source.String(), want)
			}
			return &WAPCounterInt32{Value: 12}, nil
		}
		got, err := WAPToGroupViewClassGetListCount(where, p)
		if err != nil || got != 12 || called != 1 {
			t.Fatal(got, err, called)
		}
	}
	called := false
	p := WAPToGroupViewClassDALSteps{Connection: func() (any, error) { called = true; return nil, nil }}
	if _, err := WAPToGroupViewClassGetListCount(nil, p); !errors.Is(err, legacy.ErrCLRNullString) || called {
		t.Fatal("nil Trim must fail before saved connection", err, called)
	}
	for _, scalar := range []any{nil, legacy.TextFromString("2147483648"), &WAPCountDBNull{}} {
		p := WAPToGroupViewClassDALSteps{Connection: func() (any, error) { return "saved", nil }, Formatting: WAPBBSListFormattingZhCN(), ExecuteScalar: func(any, int32, legacy.Text) (any, error) { return scalar, nil }}
		if _, err := WAPToGroupViewClassGetListCount(legacy.Text{}, p); err == nil {
			t.Fatal("scalar failure must propagate", scalar)
		}
	}
}

func TestWAPToGroupViewClassTenParametersAndNullDataset(t *testing.T) {
	p := toGroupViewClassTestSteps(toGroupViewClassTestRow())
	p.ExecuteDataset = func(owner any, command int32, source legacy.Text, parameters []*WAPToGroupViewClassParameter) (*WAPCounterDataset, error) {
		if owner != "saved" || command != 1 || source.String() != WAPToGroupViewClassListSQL || len(parameters) != 10 {
			t.Fatal(owner, command, source, parameters)
		}
		names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
		types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
		values := []any{legacy.TextFromString("ClassSystypeView"), legacy.TextFromString("*"), legacy.TextFromString("classid"), legacy.Text{}, int64(27), int64(10), int64(1), int32(0), int32(1), legacy.TextFromString(" raw WHERE ")}
		for i, parameter := range parameters {
			if parameter.Name.String() != names[i] || parameter.Type != types[i] || !reflect.DeepEqual(parameter.Value, values[i]) {
				t.Fatal(i, parameter, values[i])
			}
		}
		return nil, nil
	}
	list, err := runToGroupViewClassTest(p)
	if err != nil || list != nil {
		t.Fatal(list, err)
	}
}

func TestWAPToGroupViewClassFullMapperOrderAndNullableColumns(t *testing.T) {
	row := toGroupViewClassTestRow()
	row.Cells["creatdate"] = legacy.TextFromString("date-token")
	row.Cells["childid"] = &WAPCountDBNull{}
	row.Cells["rank"] = legacy.TextFromString(" -0007 ")
	row.Cells["position"] = &WAPCountDBNull{}
	p := toGroupViewClassTestSteps(row)
	p.Formatting.ParseDate = func(v legacy.Text) (legacy.CLRDateTimeValue, error) {
		if v.String() != "date-token" {
			t.Fatal(v)
		}
		return legacy.CLRDateTimeValue{Ticks: 637135347061230000}, nil
	}
	var assignments []string
	reads := map[string]int{}
	p.Observe = func(e *WAPToGroupViewClassEvent) error {
		if e.Stage == "cell" {
			reads[e.Name]++
		}
		if strings.HasPrefix(e.Stage, "set-") {
			assignments = append(assignments, e.Name)
		}
		return nil
	}
	list, err := runToGroupViewClassTest(p)
	if err != nil || list == nil || len(list.Rows) != 1 {
		t.Fatal(list, err)
	}
	want := strings.Split("classid,userid,classname,typeid,position,smallimg,siteimg,sitelist,siterowremark,sitedowntip,hits,articlenum,adminusername,introduce,rank,creatdate,ismodel,ishidden,password,needMoney,subMoney,allowUser,topicID,bbsFace,bbsType,typeName,typePath,total", ",")
	if !slices.Equal(assignments, want) {
		t.Fatal("sequential setters differ", assignments)
	}
	m := list.Rows[0]
	if m.ClassID != 7 || m.ParentID != 0 || m.Rank != -7 || m.HangBiaoShi != 0 || m.Created.Year() != 2020 || m.Created.Nanosecond() != 123000000 || m.Position == nil || len(m.Position) != 0 || m.Name.String() != " raw-classname " || m.AllowUser.String() != " raw-allowUser " || m.TypePath.String() != " raw-typePath " {
		t.Fatal(m)
	}
	if reads["classid"] != 2 || reads["childid"] != 1 || reads["position"] != 2 || reads["creatdate"] != 2 || reads["total"] != 1 {
		t.Fatal("repeated original getters differ", reads)
	}
	row.Cells["position"] = nil
	list, err = runToGroupViewClassTest(p)
	if err != nil || list.Rows[0].Position.String() != "left" {
		t.Fatal("object null is not DBNull", list, err)
	}
}

func TestWAPToGroupViewClassPartialModelAndRequiredTotal(t *testing.T) {
	row := toGroupViewClassTestRow()
	row.Cells["total"] = &WAPCountDBNull{}
	p := toGroupViewClassTestSteps(row)
	var model *WAPClassModel
	p.NewModel = func(m *WAPClassModel) { model = m }
	list, err := runToGroupViewClassTest(p)
	if list != nil || err == nil || model == nil || model.ClassID != 7 || model.TypePath.String() != " raw-typePath " || model.Total != 0 || model.Created.Year() != 1 {
		t.Fatal(list, err, model)
	}
	delete(row.Cells, "typeid")
	model = nil
	list, err = runToGroupViewClassTest(p)
	var column *WAPCounterDataColumnError
	if list != nil || !errors.As(err, &column) || column.Name.String() != "typeid" || model.Name.String() != " raw-classname " || model.SmallImg != nil {
		t.Fatal(list, err, model)
	}
}

type toGroupViewClassTestEnumerator struct {
	row          *WAPCounterRow
	next         bool
	disposed     int
	disposeError error
}

func (e *toGroupViewClassTestEnumerator) MoveNext() (bool, error) {
	if e.next {
		return false, nil
	}
	e.next = true
	return true, nil
}
func (e *toGroupViewClassTestEnumerator) Current() (any, error) { return e.row, nil }
func (e *toGroupViewClassTestEnumerator) Dispose() error        { e.disposed++; return e.disposeError }

func TestWAPToGroupViewClassFinallyAndEmptyDataset(t *testing.T) {
	row := toGroupViewClassTestRow()
	delete(row.Cells, "classid")
	dispose := errors.New("controlled class Dispose failure")
	e := &toGroupViewClassTestEnumerator{row: row, disposeError: dispose}
	p := toGroupViewClassTestSteps(row)
	p.GetEnumerator = func(*WAPCounterRows) (WAPToGroupViewClassEnumerator, error) { return e, nil }
	if list, err := runToGroupViewClassTest(p); list != nil || !errors.Is(err, dispose) || e.disposed != 1 {
		t.Fatal(list, err, e.disposed)
	}
	for _, d := range []*WAPCounterDataset{nil, {Tables: &WAPCounterTables{}}, NewWAPCounterDataset(nil)} {
		p := toGroupViewClassTestSteps(row)
		p.ExecuteDataset = func(any, int32, legacy.Text, []*WAPToGroupViewClassParameter) (*WAPCounterDataset, error) {
			return d, nil
		}
		p.GetEnumerator = func(*WAPCounterRows) (WAPToGroupViewClassEnumerator, error) {
			t.Fatal("empty dataset cannot enumerate")
			return nil, nil
		}
		if list, err := runToGroupViewClassTest(p); list != nil || err != nil {
			t.Fatal(list, err)
		}
	}
}
