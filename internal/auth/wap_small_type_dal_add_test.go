package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSmallTypeAddOriginalFiveParametersAndNullScalar(t *testing.T) {
	model := &WAPSmallTypeModel{ID: 999, SiteID: 1000, Maker: -4, Rank: math.MinInt64, SubclassName: legacy.TextFromString(" raw <'&> "), SysType: legacy.TextFromString("card")}
	owner := &struct{}{}
	var order []string
	p := WAPSmallTypeDALAddSteps{Value: func(m *WAPSmallTypeModel, name string) (any, error) {
		order = append(order, name)
		switch name {
		case "siteid":
			return m.SiteID, nil
		case "subclassName":
			return m.SubclassName, nil
		case "maker":
			return m.Maker, nil
		case "rank":
			return m.Rank, nil
		default:
			return m.SysType, nil
		}
	}, Connection: func() (any, error) { order = append(order, "connection"); return owner, nil }, ExecuteScalar: func(saved any, command int32, source legacy.Text, parameters []*WAPSmallTypeParameter) (any, error) {
		order = append(order, "scalar")
		if saved != owner || command != 1 || source.String() != WAPSmallTypeAddCommand || len(parameters) != 5 {
			t.Fatal("original saved scalar command changed")
		}
		want := []any{model.SiteID, model.SubclassName, model.Maker, model.Rank, model.SysType}
		for i, name := range []string{"siteid", "subclassName", "maker", "rank", "systype"} {
			typ := int32(0)
			if i == 1 || i == 4 {
				typ = 12
			}
			if parameters[i].Name.String() != "@"+name || parameters[i].Type != typ || !reflect.DeepEqual(parameters[i].Value, want[i]) {
				t.Fatal(parameters[i])
			}
		}
		return nil, nil
	}, ConvertInt32: func(any) (int32, error) { t.Fatal("null scalar converted"); return 0, nil }}
	got, err := WAPSmallTypeAdd(model, p)
	if err != nil || got != 1 || !reflect.DeepEqual(order, []string{"siteid", "subclassName", "maker", "rank", "systype", "connection", "scalar"}) {
		t.Fatal(got, err, order)
	}
}

func TestWAPSmallTypeAddModelFailurePrecedesConnection(t *testing.T) {
	p := WAPSmallTypeDALAddSteps{Connection: func() (any, error) { t.Fatal("nil model opened provider"); return nil, nil }, ExecuteScalar: func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (any, error) {
		t.Fatal("nil model executed")
		return nil, nil
	}}
	if _, err := WAPSmallTypeAdd(nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	failure := errors.New("maker getter")
	var order []string
	p.Value = func(_ *WAPSmallTypeModel, name string) (any, error) {
		order = append(order, name)
		if name == "maker" {
			return nil, failure
		}
		return int64(0), nil
	}
	if _, err := WAPSmallTypeAdd(&WAPSmallTypeModel{}, p); err != failure || !reflect.DeepEqual(order, []string{"siteid", "subclassName", "maker"}) {
		t.Fatal(err, order)
	}
}

func TestWAPSmallTypeAddScalarConversionAfterCommand(t *testing.T) {
	for _, n := range []int64{-2147483649, math.MinInt32, 0, math.MaxInt32, 2147483648} {
		commands := 0
		p := WAPSmallTypeDALAddSteps{Connection: func() (any, error) { return nil, nil }, ExecuteScalar: func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (any, error) { commands++; return n, nil }}
		got, err := WAPSmallTypeAdd(&WAPSmallTypeModel{}, p)
		if commands != 1 || n < math.MinInt32 && !errors.Is(err, legacy.ErrCLROverflow) || n > math.MaxInt32 && !errors.Is(err, legacy.ErrCLROverflow) || n >= math.MinInt32 && n <= math.MaxInt32 && (err != nil || got != int32(n)) {
			t.Fatal(n, got, err, commands)
		}
	}
	failure := errors.New("actual scalar failure")
	p := WAPSmallTypeDALAddSteps{Connection: func() (any, error) { return nil, nil }, ExecuteScalar: func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (any, error) { return nil, failure }}
	if _, err := WAPSmallTypeAdd(&WAPSmallTypeModel{}, p); err != failure {
		t.Fatal(err)
	}
	p.ExecuteScalar = func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (any, error) { return &WAPCountDBNull{}, nil }
	if _, err := WAPSmallTypeAdd(&WAPSmallTypeModel{}, p); !errors.Is(err, ErrWAPSmallTypeListPending) {
		t.Fatal("DBNull became null or zero", err)
	}
}
