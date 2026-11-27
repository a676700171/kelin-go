package auth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type counterDatasetProbe struct {
	data   *WAPCounterDataset
	called bool
	value  legacy.Text
}

func (p *counterDatasetProbe) QueryWAPCounterModel2(_ context.Context, command int32, source legacy.Text, values []*WAPCounterParameter) (*WAPCounterDataset, error) {
	if command != 1 || source.String() != WAPCounterModel2SQL || len(values) != 1 || values[0].Type != 22 || values[0].Size != 50 || values[0].Name.String() != "@UserName" {
		return nil, errors.New("wrong original counter command")
	}
	p.called = true
	p.value = values[0].Value
	return p.data, nil
}

func counterDatasetErrorType(err error) string {
	if err == nil {
		return ""
	}
	if typed, ok := err.(interface{ CLRType() string }); ok {
		return typed.CLRType()
	}
	if errors.Is(err, legacy.ErrCLRNullString) {
		return "System.NullReferenceException"
	}
	if errors.Is(err, legacy.ErrCLRFormat) {
		return "System.FormatException"
	}
	if errors.Is(err, legacy.ErrCLROverflow) {
		return "System.OverflowException"
	}
	return "pending"
}

func TestWAPCounterTypedDatasetOriginalRows(t *testing.T) {
	raw, err := os.ReadFile("wap_counter_mapper_verified_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	// Preserve the oracle's underscore field name.
	var source struct {
		Cases []struct {
			Name      string
			Profile   int
			FailAt    int `json:"fail_at"`
			Row       []counterMapperValue
			Exception *string
			Result    map[string]counterMapperValue
		}
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	admitted, pending := 0, 0
	for _, item := range source.Cases {
		if item.FailAt != 0 {
			continue
		}
		t.Run(item.Name, func(t *testing.T) {
			row := &WAPCounterRow{Cells: map[string]any{}}
			for i, value := range item.Row {
				var box any
				switch value.Kind {
				case "dbnull":
					box = &WAPCountDBNull{}
				case "text":
					box = &WAPCountString{Value: value.Text}
				case "number":
					n, err := strconv.ParseInt(value.Number, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					box = &WAPCountInt64{Value: n}
				case "date":
					n, err := strconv.ParseInt(value.Number, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					box = &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: n}}
				case "null-box":
					box = struct{}{}
				default:
					t.Fatal("unknown oracle box")
				}
				row.Cells[wapCounterProperties[i].name] = box
			}
			var data *WAPCounterDataset
			switch item.Profile {
			case 0:
				data = NewWAPCounterDataset([]*WAPCounterRow{row})
			case 1:
			case 2:
				data = &WAPCounterDataset{Tables: &WAPCounterTables{}}
			case 3:
				data = NewWAPCounterDataset(nil)
			default:
				t.Fatal("unknown profile")
			}
			owner := &counterDatasetProbe{data: data}
			got, err := ReadWAPCounterModel2(context.Background(), owner, legacy.TextFromString("wap"), WAPCounterFormattingZhCN())
			if !owner.called || owner.value.String() != "wap" {
				t.Fatal("original raw parameter/provider not reached")
			}
			if errors.Is(err, ErrWAPCounterMapperPending) || errors.Is(err, legacy.ErrCLRVisitFormatPending) {
				pending++
				if got != nil {
					t.Fatal("pending returned model")
				}
				return
			}
			admitted++
			wantError := ""
			if item.Exception != nil {
				wantError = *item.Exception
			}
			if counterDatasetErrorType(err) != wantError {
				t.Fatalf("original exception differs: %v expected %s", err, wantError)
			}
			if item.Result == nil {
				if got != nil {
					t.Fatal("original null result differs")
				}
				return
			}
			if got == nil {
				t.Fatal("original model missing")
			}
			for _, p := range wapCounterProperties {
				want := item.Result[p.name]
				switch p.kind {
				case "number":
					n, err := WAPCounterModelNumber(got, p.name)
					if err != nil || strconv.FormatInt(n, 10) != want.Number {
						t.Fatalf("number %s differs", p.name)
					}
				case "date":
					date, err := WAPCounterModelDate(got, p.name)
					if err != nil || strconv.FormatInt(date.Ticks, 10) != want.Number || date.Kind != 0 {
						t.Fatalf("date %s differs", p.name)
					}
				case "text":
					text, err := WAPCounterModelText(got, p.name)
					if err != nil || !reflect.DeepEqual(text, want.Text) {
						t.Fatalf("text %s differs", p.name)
					}
				}
			}
		})
	}
	if admitted == 0 || pending == 0 {
		t.Fatal("typed admission accounting missing")
	}
	t.Logf("typed original rows: %d admitted exact outcomes, %d explicit unsupported CLR object/date parser outcomes", admitted, pending)
}

func TestWAPCounterTypedBoxAndLazyModelDefaults(t *testing.T) {
	p := WAPCounterDatasetSteps(WAPCounterFormattingZhCN())
	text, err := p.ToString(&WAPCounterInt32{Value: -2147483648})
	if err != nil || text.String() != "-2147483648" {
		t.Fatal("INT32 ToString differs", err)
	}
	for _, v := range []any{nil, (*WAPCounterDateTime)(nil), (*WAPCountString)(nil)} {
		if _, err := p.ToString(v); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null boxed receiver differs")
		}
	}
	var raw legacy.Text
	owner := &counterDatasetProbe{data: NewWAPCounterDataset(nil)}
	model, err := ReadWAPCounterModel2(context.Background(), owner, raw, WAPCounterFormatting{})
	if err != nil || model != nil || !owner.called || owner.value != nil {
		t.Fatal("empty rows eagerly required formatting/defaulted rawnull", err)
	}
	if _, err := WAPCounterModelNumber(NewWAPCounterModel(), "VTODAY"); !errors.Is(err, ErrWAPCounterMapperPending) {
		t.Fatal("property case folding invented")
	}
	if _, err := p.Cell(&WAPCounterRow{Cells: map[string]any{}}, legacy.TextFromString("vtoday")); counterDatasetErrorType(err) != "System.ArgumentException" {
		t.Fatal("missing exact column differs")
	}
}
