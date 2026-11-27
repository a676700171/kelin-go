package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceAncestorsCountsAndExactSavedConnectionQueries(t *testing.T) {
	x := legacy.TextFromString
	for _, count := range []int32{-1, 0, 1, 2, 3, 9} {
		owners := []any{new(int), new(int)}
		var queried []int64
		var parameters []*WAPReferenceAncestorParameter
		connections := 0
		p := WAPReferenceAncestorSteps{
			Formatting: WAPBBSListFormattingZhCN(),
			Connection: func() (any, error) { owner := owners[connections]; connections++; return owner, nil },
			ExecuteDataset: func(owner any, typ int32, sql legacy.Text, args []*WAPReferenceAncestorParameter) (*WAPCounterDataset, error) {
				index := len(queried)
				if owner != owners[index] || typ != 1 || sql.String() != "select top 1 childid from [class] where userid=@siteid and classid=@classid" || len(args) != 2 || args[0].Name.String() != "@siteid" || args[1].Name.String() != "@classid" || args[0].Type != 0 || args[1].Type != 0 || args[0].Value != 1000 {
					t.Fatal(owner, sql, args)
				}
				queried = append(queried, args[1].Value)
				parameters = append(parameters, args...)
				next := int64(3)
				if index == 1 {
					next = 0
				}
				return NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"childid": &WAPCountInt64{Value: next}}}}), nil
			},
		}
		got, err := GetWAPReferenceClassAncestors(x("+01000"), count, x("unused"), x("7"), p)
		want := ""
		var wantQueries []int64
		switch {
		case count == 1:
			want = "7;"
		case count == 2:
			want, wantQueries = "3;", []int64{7}
		case count > 2:
			want, wantQueries = "3;0;", []int64{7, 3}
		}
		if err != nil || got.String() != want || !reflect.DeepEqual(queried, wantQueries) || connections != len(queried) {
			t.Fatal(count, got, err, queried)
		}
		if len(parameters) == 4 && (parameters[0] == parameters[2] || parameters[1] == parameters[3]) {
			t.Fatal("parameter objects reused across queries")
		}
	}
	if got, err := GetWAPReferenceClassAncestors(nil, 1, nil, nil, WAPReferenceAncestorSteps{}); err != nil || got.String() != ";" {
		t.Fatal(got, err)
	}
}

func TestWAPReferenceAncestorsDatasetStopsErrorsAndUncheckedCount(t *testing.T) {
	x := legacy.TextFromString
	for _, data := range []*WAPCounterDataset{nil, NewWAPCounterDataset(nil), {Tables: &WAPCounterTables{}}, NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"childid": &WAPCountDBNull{}}}})} {
		calls := 0
		p := WAPReferenceAncestorSteps{Formatting: WAPBBSListFormattingZhCN(), Connection: func() (any, error) { return new(int), nil }, ExecuteDataset: func(any, int32, legacy.Text, []*WAPReferenceAncestorParameter) (*WAPCounterDataset, error) {
			calls++
			return data, nil
		}}
		_, err := GetWAPReferenceClassAncestors(x("1000"), 3, nil, x("7"), p)
		if data == nil || data.Tables != nil && len(data.Tables.Values) == 1 && len(data.Tables.Values[0].Rows.Values) == 0 {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatal("invalid table or empty next parent did not fail")
		}
		if calls != 1 {
			t.Fatal(calls)
		}
	}
	calls := 0
	p := WAPReferenceAncestorSteps{Connection: func() (any, error) { return new(int), nil }, ExecuteDataset: func(any, int32, legacy.Text, []*WAPReferenceAncestorParameter) (*WAPCounterDataset, error) {
		calls++
		return nil, nil
	}}
	if _, err := GetWAPReferenceClassAncestors(x("1000"), math.MinInt32, nil, x("7"), p); err != nil || calls != 1 {
		t.Fatal("unchecked count-- lost", err, calls)
	}
	constructed := 0
	p.NewParameter = func(legacy.Text, int32) (*WAPReferenceAncestorParameter, error) { constructed++; return nil, nil }
	if _, err := GetWAPReferenceClassAncestors(x("bad"), 2, nil, x("7"), p); !errors.Is(err, legacy.ErrCLRFormat) || constructed != 1 {
		t.Fatal("Parse must precede nil setter receiver failure", err, constructed)
	}
}
