package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func smsRegTestDataset() *WAPCountDataset {
	n := func(v int64) any { return &WAPCountInt64{Value: v} }
	x := func(v string) any { return &WAPCountString{Value: legacy.TextFromString(v)} }
	return NewWAPCountDataset([]*WAPCountRow{{Cells: map[string]any{"id": n(9), "siteid": n(1000), "myorder": x("order"), "myorderid": n(42), "checkCode": x("code"), "isClose": &WAPCounterInt32{Value: 4}, "remark": x("raw"), "firstName": x("first"), "HangBiaoShi": &WAPCounterInt32{Value: -7}}}})
}

func smsRegDatasetTestSteps(t *testing.T, d *WAPCountDataset) WAPSMSRegDatasetSteps {
	t.Helper()
	return WAPSMSRegDatasetSteps{
		Connection: func() (any, error) { return "saved", nil },
		ExecuteDataset: func(owner any, command int32, sql legacy.Text, p []*WAPSMSRegParameter) (*WAPCountDataset, error) {
			if owner != "saved" || command != 1 || sql.String() != WAPSMSRegGetModelSQL || len(p) != 1 || p[0].Name.String() != "@siteid" || p[0].Type != 0 || !slices.Equal(p[0].Value.(legacy.Text), legacy.TextFromString("raw-site")) {
				t.Fatal(owner, command, sql, p)
			}
			return d, nil
		},
	}
}

func TestWAPSMSRegMapperDefaultsAndTypedStringParameter(t *testing.T) {
	d := smsRegTestDataset()
	p := smsRegDatasetTestSteps(t, d)
	m, err := WAPSMSRegGetModel(legacy.TextFromString("raw-site"), p)
	if err != nil || m.ID != 9 || m.SiteID != 1000 || m.MyOrderID != 42 || m.IsClose != 4 || m.HangBiaoShi != -7 || m.MyOrder.String() != "order" || m.CheckCode.String() != "code" || m.FirstName.String() != "first" || m.Remark.String() != "raw" {
		t.Fatal(err, m)
	}
	for k := range d.Tables.Values[0].Rows.Values[0].Cells {
		d.Tables.Values[0].Rows.Values[0].Cells[k] = &WAPCountDBNull{}
	}
	m, err = WAPSMSRegGetModel(legacy.TextFromString("raw-site"), p)
	if err != nil || m.ID != 0 || m.SiteID != 0 || m.MyOrderID != 0 || m.IsClose != 0 || m.HangBiaoShi != 0 || m.MyOrder == nil || m.CheckCode == nil || m.Remark == nil || m.FirstName != nil {
		t.Fatal("DBNull mapping differs", err, m)
	}
	for _, name := range []string{"id", "siteid", "myorder", "myorderid", "checkCode", "isClose", "remark", "firstname", "HangBiaoShi"} {
		if _, err := m.Get(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Set("isClose", int32(4)); !errors.Is(err, ErrWAPModifySMSClosePending) {
		t.Fatal("CLR model accepts wrong box", err)
	}
}

func TestWAPSMSRegMapperReadSetOrderAndRepeatedToString(t *testing.T) {
	d := smsRegTestDataset()
	p := smsRegDatasetTestSteps(t, d)
	var reads, setters []string
	p.Cell = func(row *WAPCountRow, column legacy.Text) (any, error) {
		key := column.String()
		reads = append(reads, key)
		if key == "firstname" {
			key = "firstName"
		}
		return row.Cells[key], nil
	}
	p.SetModel = func(m *WAPSMSRegModel, name string, v any) error {
		setters = append(setters, name)
		return m.Set(name, v)
	}
	if _, err := WAPSMSRegGetModel(legacy.TextFromString("raw-site"), p); err != nil {
		t.Fatal(err)
	}
	want := []string{"id", "id", "siteid", "siteid", "myorder", "myorderid", "myorderid", "checkCode", "isClose", "isClose", "remark", "HangBiaoShi", "HangBiaoShi", "firstname", "firstname"}
	if !reflect.DeepEqual(reads, want) || !reflect.DeepEqual(setters, []string{"id", "siteid", "myorder", "myorderid", "checkCode", "isClose", "remark", "HangBiaoShi", "firstname"}) {
		t.Fatal(reads, setters)
	}
	// Getter callbacks may change the live DataSet between repeated accesses.
	reads = nil
	get := p.Cell
	p.Cell = func(row *WAPCountRow, name legacy.Text) (any, error) {
		v, err := get(row, name)
		if name.String() == "id" && len(reads) == 1 {
			replacement := smsRegTestDataset().Tables.Values[0]
			replacement.Rows.Values[0].Cells["id"] = &WAPCountInt64{Value: 17}
			d.Tables.Values[0] = replacement
		}
		return v, err
	}
	m, err := WAPSMSRegGetModel(legacy.TextFromString("raw-site"), p)
	if err != nil || m.ID != 17 {
		t.Fatal("mapper snapshotted row/table", err, m)
	}
}

func TestWAPSMSRegMapperEmptyAndMissingDatasetBoundaries(t *testing.T) {
	for _, d := range []*WAPCountDataset{nil, {}, {Tables: &WAPCountTables{}}, NewWAPCountDataset(nil)} {
		p := smsRegDatasetTestSteps(t, d)
		m, err := WAPSMSRegGetModel(legacy.TextFromString("raw-site"), p)
		if d != nil && d.Tables != nil && len(d.Tables.Values) == 1 {
			if err != nil || m != nil {
				t.Fatal("empty rows must return null", err, m)
			}
		} else if err == nil || m != nil {
			t.Fatal("Tables[0] silently guarded", err, m)
		}
	}
	d := smsRegTestDataset()
	delete(d.Tables.Values[0].Rows.Values[0].Cells, "remark")
	if _, err := WAPSMSRegGetModel(legacy.TextFromString("raw-site"), smsRegDatasetTestSteps(t, d)); err == nil {
		t.Fatal("missing column accepted")
	}
	d = smsRegTestDataset()
	d.Tables.Values[0].Rows.Values[0].Cells["myorderid"] = &WAPCountString{Value: legacy.TextFromString("bad")}
	if _, err := WAPSMSRegGetModel(legacy.TextFromString("raw-site"), smsRegDatasetTestSteps(t, d)); err == nil {
		t.Fatal("bad numeric mapping accepted")
	}
}
