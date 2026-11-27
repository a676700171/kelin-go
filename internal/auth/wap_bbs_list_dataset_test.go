package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type wapBBSOracleValue struct {
	Kind, Number string
	Text         legacy.Text
}

type wapBBSOracleEvent struct {
	Stage, Name, Number string
	Text                legacy.Text
	Completed           bool
}

type wapBBSOracleCase struct {
	Name           string
	Top            bool
	Rows           [][]wapBBSOracleValue
	Profile        int
	Missing        string
	Casing         string
	ColumnNames    []string `json:"column_names"`
	FailAt         int      `json:"fail_at"`
	Exception      string
	Events         []wapBBSOracleEvent
	Models, Result []map[string]wapBBSOracleValue
}

type wapBBSOracleFixture struct {
	SourceHash string `json:"source_sha256"`
	Columns    []string
	Defaults   map[string]wapBBSOracleValue
	Cases      []wapBBSOracleCase
}

func loadWAPBBSOracle(t *testing.T) wapBBSOracleFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_bbs_list_dataset.json")
	if err != nil {
		t.Fatal(err)
	}
	var f wapBBSOracleFixture
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.SourceHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 754 {
		t.Fatal("independent original BBS fixture changed")
	}
	return f
}

func wapBBSModelSnapshot(m *WAPBBSModel) map[string]wapBBSOracleValue {
	if m == nil {
		return nil
	}
	result := map[string]wapBBSOracleValue{}
	v := reflect.ValueOf(m).Elem()
	for i := 0; i < v.NumField(); i++ {
		var value wapBBSOracleValue
		switch field := v.Field(i).Interface().(type) {
		case int64:
			value = wapBBSOracleValue{Kind: "number", Number: strconv.FormatInt(field, 10)}
		case legacy.CLRDateTimeValue:
			value = wapBBSOracleValue{Kind: "date", Number: strconv.FormatInt(field.Ticks, 10)}
		case legacy.Text:
			value = wapBBSOracleValue{Kind: "text", Text: field}
		}
		result[v.Type().Field(i).Tag.Get("json")] = value
	}
	return result
}

func TestWAPBBSModelOriginalCompleteDefaults(t *testing.T) {
	f := loadWAPBBSOracle(t)
	got := wapBBSModelSnapshot(NewWAPBBSModel())
	if len(got) != 33 || !reflect.DeepEqual(got, f.Defaults) {
		t.Fatalf("complete CLR defaults differ: %#v", got)
	}
}

type wapBBSProbeError struct{}

func (*wapBBSProbeError) Error() string   { return "BBS observed failure" }
func (*wapBBSProbeError) CLRType() string { return "LegacyWapBBSListDatasetOracle+ProbeException" }

func wapBBSExceptionType(err error) string {
	if errors.Is(err, legacy.ErrCLRInt64ArgumentNull) {
		return "System.ArgumentNullException"
	}
	return counterDatasetErrorType(err)
}

func TestWAPBBSListDatasetOriginalOracle(t *testing.T) {
	f := loadWAPBBSOracle(t)
	for _, item := range f.Cases {
		t.Run(item.Name, func(t *testing.T) {
			rows := []*WAPCounterRow{}
			for _, sourceRow := range item.Rows {
				row := &WAPCounterRow{Cells: map[string]any{}}
				for i, value := range sourceRow {
					name := f.Columns[i]
					if item.Missing == name {
						continue
					}
					var box any
					n, _ := strconv.ParseInt(value.Number, 10, 64)
					switch value.Kind {
					case "dbnull":
						box = &WAPCountDBNull{}
					case "text":
						box = &WAPCountString{Value: value.Text}
					case "null-box":
						box = legacy.Text(nil)
					case "number":
						box = &WAPCountInt64{Value: n}
					case "int32":
						box = &WAPCounterInt32{Value: int32(n)}
					case "int16":
						box = &WAPBBSListInt16{Value: int16(n)}
					case "date":
						box = &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: n}}
					default:
						t.Fatal("unknown oracle box", value.Kind)
					}
					row.Cells[item.ColumnNames[i]] = box
				}
				if item.Casing == "ambiguous" {
					row.Cells["TOPIC"] = &WAPCountInt64{Value: 123}
				}
				rows = append(rows, row)
			}
			var dataset *WAPBBSListDataset
			switch item.Profile {
			case 0:
				dataset = NewWAPCounterDataset(rows)
			case 1:
			case 2:
				dataset = &WAPBBSListDataset{Tables: &WAPCounterTables{}}
			case 3:
				dataset = NewWAPCounterDataset(nil)
			default:
				t.Fatal("unknown profile")
			}
			var events []*WAPBBSListDatasetEvent
			var models []*WAPBBSModel
			got, err := MapWAPBBSListDataset(dataset, item.Top, WAPBBSListDatasetOptions{
				Formatting: WAPBBSListFormattingZhCN(),
				Observe: func(e *WAPBBSListDatasetEvent) error {
					events = append(events, e)
					if len(events) == item.FailAt {
						return &wapBBSProbeError{}
					}
					return nil
				},
				NewModel: func(m *WAPBBSModel) { models = append(models, m) },
			})
			if want := item.Exception; wapBBSExceptionType(err) != want {
				t.Fatalf("exception %v [%s], original %s", err, wapBBSExceptionType(err), want)
			}
			actualEvents := make([]wapBBSOracleEvent, len(events))
			for i, event := range events {
				actualEvents[i] = wapBBSOracleEvent{event.Stage, event.Name, event.Number, event.Text, event.Completed}
			}
			if !reflect.DeepEqual(actualEvents, item.Events) {
				for i := 0; i < len(actualEvents) && i < len(item.Events); i++ {
					if !reflect.DeepEqual(actualEvents[i], item.Events[i]) {
						t.Fatalf("event %d: got %#v, original %#v", i+1, actualEvents[i], item.Events[i])
					}
				}
				t.Fatalf("event count %d, original %d", len(actualEvents), len(item.Events))
			}
			actualModels := make([]map[string]wapBBSOracleValue, len(models))
			for i, m := range models {
				actualModels[i] = wapBBSModelSnapshot(m)
			}
			if !reflect.DeepEqual(actualModels, item.Models) {
				t.Fatalf("constructed/partially assigned models differ: got %#v, original %#v", actualModels, item.Models)
			}
			var actualResult []map[string]wapBBSOracleValue
			if got != nil {
				actualResult = make([]map[string]wapBBSOracleValue, len(got))
				for i, m := range got {
					actualResult[i] = wapBBSModelSnapshot(m)
				}
			}
			if !reflect.DeepEqual(actualResult, item.Result) {
				t.Fatal("returned list or original null differs")
			}
		})
	}
}

func TestWAPBBSListDatasetLazyFormattingAndRawText(t *testing.T) {
	if got, err := MapWAPBBSListDataset(NewWAPCounterDataset(nil), false, WAPBBSListDatasetOptions{}); err != nil || got != nil {
		t.Fatal("empty list required formatting", err)
	}
	p := wapBBSListMapper{options: WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN()}, steps: WAPCounterDatasetSteps(WAPBBSListFormattingZhCN())}
	raw := legacy.Text{0xd800, 0}
	if got, err := p.cell(&WAPCounterRow{Cells: map[string]any{"book_title": raw}}, "book_title"); err != nil || !reflect.DeepEqual(got, raw) {
		t.Fatal("raw UTF16 was normalized", err)
	}
	if _, err := WAPBBSListFormattingZhCN().ParseDate(legacy.TextFromString("2/29/2024")); !errors.Is(err, legacy.ErrCLRVisitFormatPending) {
		t.Fatal("unverified date parsing silently admitted", err)
	}
}
