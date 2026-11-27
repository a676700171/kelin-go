package auth

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func domainDALRow() *WAPCountRow {
	row := &WAPCountRow{Cells: map[string]any{}}
	for _, name := range strings.Split(WAPAdminDomainColumns, ",") {
		value := name
		switch name {
		case "ID", "length", "isJump", "siteid", "sitespace", "isUseDNS", "siteDates", "isCheck", "isclose":
			value = "7"
		}
		row.Cells[name] = &WAPCountString{Value: legacy.TextFromString(value)}
	}
	return row
}

func TestWAPDomainDALOriginalOverloadsAndRepeatedCells(t *testing.T) {
	for _, typed := range []bool{false, true} {
		var events, sets []string
		var source legacy.Text
		var params []*WAPDomainParameter
		row := domainDALRow()
		p := WAPDomainDatasetSteps{
			NewModel: func() (*WAPAdminDomainModel, error) {
				events = append(events, "model")
				return &WAPAdminDomainModel{}, nil
			},
			Connection: func() (any, error) { events = append(events, "connection"); return "saved", nil },
			ExecuteDataset: func(owner any, command int32, sql legacy.Text, args []*WAPDomainParameter) (*WAPCountDataset, error) {
				events = append(events, "query")
				source, params = sql, args
				if owner != "saved" || command != 1 {
					t.Fatal(owner, command)
				}
				return NewWAPCountDataset([]*WAPCountRow{row}), nil
			},
			Cell: func(r *WAPCountRow, name legacy.Text) (any, error) {
				events = append(events, "cell:"+name.String())
				return r.Cells[name.String()], nil
			},
			SetModel: func(m *WAPAdminDomainModel, name string, v any) error {
				sets = append(sets, name)
				return setWAPDomainModel(m, name, v)
			},
		}
		var m *WAPAdminDomainModel
		var err error
		if typed {
			m, err = WAPDomainGetModelID(math.MinInt64, p)
		} else {
			m, err = WAPDomainGetModelWhere(legacy.TextFromString(" id<>1 and  siteid=1000"), p)
		}
		if err != nil || m == nil || m.ID != 7 || m.Domain.String() != "domain" || m.InfoDomainName.String() != "infodomainname" || m.HangBiaoShi != 0 {
			t.Fatal(m, err)
		}
		if !reflect.DeepEqual(events[:3], []string{"model", "connection", "query"}) || !reflect.DeepEqual(sets, strings.Split(WAPAdminDomainColumns, ",")) {
			t.Fatal(events, sets)
		}
		var cells []string
		for _, name := range strings.Split(WAPAdminDomainColumns, ",") {
			cells = append(cells, "cell:"+name)
			switch name {
			case "ID", "length", "isJump", "siteid", "sitespace", "isUseDNS", "siteDates", "isCheck", "isclose":
				cells = append(cells, "cell:"+name)
			}
		}
		if !reflect.DeepEqual(events[3:], cells) {
			t.Fatal("numeric check/parse getters were cached", events)
		}
		if typed {
			if source.String() != WAPDomainModelIDSQL || len(params) != 1 || params[0].Name.String() != "@HangBiaoShi" || params[0].Type != 0 || params[0].Value != int64(math.MinInt64) {
				t.Fatal(source, params)
			}
		} else if source.String() != WAPDomainModelWhereSQL+" id<>1 and  siteid=1000" || params != nil {
			t.Fatal(source, params)
		}
	}
}

func TestWAPDomainDALNullAndDBNullKeepOriginalTiming(t *testing.T) {
	for _, where := range []legacy.Text{nil, {}, legacy.TextFromString("  ")} {
		var seen legacy.Text
		p := WAPDomainDatasetSteps{Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(_ any, _ int32, s legacy.Text, _ []*WAPDomainParameter) (*WAPCountDataset, error) {
			seen = s
			return NewWAPCountDataset(nil), nil
		}}
		m, err := WAPDomainGetModelWhere(where, p)
		if err != nil || m != nil || seen.String() != WAPDomainModelWhereSQL+where.String() {
			t.Fatal(m, err, seen)
		}
	}
	row := domainDALRow()
	for k := range row.Cells {
		row.Cells[k] = &WAPCountDBNull{}
	}
	p := WAPDomainDatasetSteps{Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(any, int32, legacy.Text, []*WAPDomainParameter) (*WAPCountDataset, error) {
		return NewWAPCountDataset([]*WAPCountRow{row}), nil
	}}
	m, err := WAPDomainGetModelID(1, p)
	if err != nil || m == nil || m.ID != 0 || m.Domain == nil || m.InfoClose == nil || m.HangBiaoShi != 0 {
		t.Fatal(m, err)
	}
	for _, data := range []*WAPCountDataset{nil, {}, {Tables: &WAPCountTables{}}, {Tables: &WAPCountTables{Values: []*WAPCountTable{nil}}}} {
		p.ExecuteDataset = func(any, int32, legacy.Text, []*WAPDomainParameter) (*WAPCountDataset, error) { return data, nil }
		if _, err := WAPDomainGetModelID(1, p); err == nil {
			t.Fatal("malformed dataset became no rows", data)
		}
	}
}

func TestWAPDomainDALChangedGetterAndPartialAssignment(t *testing.T) {
	row := domainDALRow()
	var captured *WAPAdminDomainModel
	calls := 0
	p := WAPDomainDatasetSteps{
		NewModel:   func() (*WAPAdminDomainModel, error) { captured = &WAPAdminDomainModel{}; return captured, nil },
		Connection: func() (any, error) { return nil, nil },
		ExecuteDataset: func(any, int32, legacy.Text, []*WAPDomainParameter) (*WAPCountDataset, error) {
			return NewWAPCountDataset([]*WAPCountRow{row}), nil
		},
		Cell: func(r *WAPCountRow, name legacy.Text) (any, error) {
			if name.String() == "ID" {
				calls++
				return &WAPCountString{Value: legacy.TextFromString(string(rune('0' + calls)))}, nil
			}
			return r.Cells[name.String()], nil
		},
	}
	row.Cells["length"] = &WAPCountString{Value: legacy.TextFromString("junk")}
	m, err := WAPDomainGetModelID(1, p)
	if m != nil || !errors.Is(err, legacy.ErrCLRFormat) || calls != 2 || captured.ID != 2 || captured.Domain.String() != "domain" || captured.RealPath.String() != "realpath" || captured.Filter != nil {
		t.Fatal(m, err, calls, captured)
	}
	delete(row.Cells, "length")
	if _, err := WAPDomainGetModelID(1, p); err == nil {
		t.Fatal("missing unrelated column bypassed")
	}
	p.Cell = func(*WAPCountRow, legacy.Text) (any, error) { return nil, nil }
	if _, err := WAPDomainGetModelID(1, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPDomainDALCountTrimRawAppendAndScalarConversion(t *testing.T) {
	for _, c := range []struct {
		where legacy.Text
		sql   string
	}{{legacy.Text{}, WAPDomainCountSQL}, {legacy.TextFromString(" \t\r\n"), WAPDomainCountSQL}, {legacy.TextFromString(" id<>1 and siteid= +0012 "), WAPDomainCountSQL + " where  id<>1 and siteid= +0012 "}} {
		var events []string
		p := WAPDomainDatasetSteps{Connection: func() (any, error) { events = append(events, "connection"); return "saved", nil }, ExecuteScalar: func(owner any, command int32, s legacy.Text) (any, error) {
			events = append(events, "scalar")
			if owner != "saved" || command != 1 || s.String() != c.sql {
				t.Fatal(owner, command, s)
			}
			return &WAPCounterInt32{Value: math.MaxInt32}, nil
		}}
		n, err := WAPDomainGetListCount(c.where, p)
		if err != nil || n != math.MaxInt32 || !reflect.DeepEqual(events, []string{"connection", "scalar"}) {
			t.Fatal(n, err, events)
		}
		events = nil
		if _, err := WAPDomainGetListCount(nil, p); !errors.Is(err, legacy.ErrCLRNullString) || events != nil {
			t.Fatal("null Trim did not precede Open", err, events)
		}
	}
	for _, c := range []struct {
		v     any
		cause error
	}{{nil, legacy.ErrCLRNullString}, {&WAPCountDBNull{}, legacy.ErrCLRFormat}, {&WAPCountString{Value: legacy.TextFromString("2147483648")}, legacy.ErrCLROverflow}, {&WAPCountString{Value: legacy.TextFromString("junk")}, legacy.ErrCLRFormat}} {
		p := WAPDomainDatasetSteps{Connection: func() (any, error) { return nil, nil }, ExecuteScalar: func(any, int32, legacy.Text) (any, error) { return c.v, nil }}
		if _, err := WAPDomainGetListCount(legacy.Text{}, p); !errors.Is(err, c.cause) {
			t.Fatal(c.v, err)
		}
	}
}

func TestWAPDomainConflictOriginalRawSQLAndDatasetBranch(t *testing.T) {
	var events []string
	var data *WAPCountDataset
	raw := legacy.TextFromString("x'\\\x00.test")
	p := WAPDomainConflictSteps{
		Connection: func() (any, error) { events = append(events, "connection"); return "static", nil },
		ParseInt64: func(v legacy.Text) (int64, error) {
			events = append(events, "parse")
			return legacy.ParseCLRInt64ZhCN(v)
		},
		Int64Text: func(v int64) (legacy.Text, error) {
			events = append(events, "format")
			return legacy.FormatCLRMembershipInt64ZhCN(v)
		},
		ExecuteDataset: func(owner any, command int32, s legacy.Text) (*WAPCountDataset, error) {
			events = append(events, "query")
			if owner != "static" || command != 1 || s.String() != "select top 1 id from domainname where domain='x'\\\x00.test' and siteid<>12" {
				t.Fatal(owner, command, s)
			}
			return data, nil
		},
	}
	for _, d := range []*WAPCountDataset{nil, NewWAPCountDataset(nil), NewWAPCountDataset([]*WAPCountRow{nil})} {
		data = d
		events = nil
		got, err := WAPDomainIsExistBinDomain(legacy.TextFromString(" +0012 "), raw, p)
		if err != nil || got != (d != nil && len(d.Tables.Values[0].Rows.Values) > 0) || !reflect.DeepEqual(events, []string{"connection", "parse", "format", "query"}) {
			t.Fatal(got, err, events)
		}
	}
	events = nil
	if _, err := WAPDomainIsExistBinDomain(legacy.TextFromString("bad"), raw, p); !errors.Is(err, legacy.ErrCLRFormat) || !reflect.DeepEqual(events, []string{"connection", "parse"}) {
		t.Fatal(err, events)
	}
	data = &WAPCountDataset{}
	if _, err := WAPDomainIsExistBinDomain(legacy.TextFromString("12"), raw, p); err == nil {
		t.Fatal("non-null malformed dataset became false")
	}
}
