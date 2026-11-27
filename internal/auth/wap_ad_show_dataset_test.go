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

type wapAdOracleValue struct {
	Kind, Number string
	Text         legacy.Text
}

type wapAdOracleEvent struct {
	Stage, Name, Number string
	Text                legacy.Text
	Completed           bool
}

type wapAdOracleCase struct {
	Name, Missing, Casing string
	Rows                  [][]wapAdOracleValue
	ColumnNames           []string `json:"column_names"`
	Profile               int
	FailAt                int `json:"fail_at"`
	Exception             string
	Events                []wapAdOracleEvent
	Model, Result         map[string]wapAdOracleValue
}

type wapAdOracleFixture struct {
	SourceHash string `json:"source_sha256"`
	Columns    []string
	Defaults   map[string]wapAdOracleValue
	Cases      []wapAdOracleCase
}

func loadWAPAdShowOracle(t *testing.T) wapAdOracleFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_ad_show_dataset.json")
	if err != nil {
		t.Fatal(err)
	}
	var f wapAdOracleFixture
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.SourceHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 177 {
		t.Fatal("independent original advertising fixture changed")
	}
	return f
}

func wapAdModelSnapshot(m *WAPAdShowModel) map[string]wapAdOracleValue {
	if m == nil {
		return nil
	}
	result := map[string]wapAdOracleValue{}
	v := reflect.ValueOf(m).Elem()
	for i := 0; i < v.NumField(); i++ {
		var value wapAdOracleValue
		switch field := v.Field(i).Interface().(type) {
		case int64:
			value = wapAdOracleValue{Kind: "number", Number: strconv.FormatInt(field, 10)}
		case legacy.Text:
			value = wapAdOracleValue{Kind: "text", Text: field}
		}
		result[v.Type().Field(i).Tag.Get("json")] = value
	}
	return result
}

func TestWAPAdShowModelOriginalCompleteDefaults(t *testing.T) {
	f := loadWAPAdShowOracle(t)
	got := wapAdModelSnapshot(NewWAPAdShowModel())
	if len(got) != 9 || !reflect.DeepEqual(got, f.Defaults) {
		t.Fatalf("complete CLR defaults differ: %#v", got)
	}
}

type wapAdProbeError struct{}

func (*wapAdProbeError) Error() string   { return "advertising observed failure" }
func (*wapAdProbeError) CLRType() string { return "LegacyWapAdShowDatasetOracle+ProbeException" }

func wapAdExceptionType(err error) string {
	if errors.Is(err, legacy.ErrCLRInt64ArgumentNull) {
		return "System.ArgumentNullException"
	}
	return counterDatasetErrorType(err)
}

func TestWAPAdShowDatasetOriginalOracle(t *testing.T) {
	f := loadWAPAdShowOracle(t)
	for _, item := range f.Cases {
		t.Run(item.Name, func(t *testing.T) {
			var rows []*WAPCounterRow
			for _, sourceRow := range item.Rows {
				row := &WAPCounterRow{Cells: map[string]any{}}
				for i, value := range sourceRow {
					if item.Missing == f.Columns[i] {
						continue
					}
					var box any
					n, err := strconv.ParseInt(value.Number, 10, 64)
					if value.Number != "" && err != nil {
						t.Fatal(err)
					}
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
					case "date":
						box = &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: n}}
					default:
						t.Fatal("unknown original oracle box", value.Kind)
					}
					row.Cells[item.ColumnNames[i]] = box
				}
				if item.Casing == "ambiguous" || item.Casing == "exact" {
					row.Cells["SECONDSHOWTOP"] = &WAPCountString{Value: legacy.TextFromString("duplicate")}
				}
				rows = append(rows, row)
			}
			var data *WAPAdShowDataset
			switch item.Profile {
			case 0:
				data = NewWAPCounterDataset(rows)
			case 1:
			case 2:
				data = &WAPAdShowDataset{Tables: &WAPCounterTables{}}
			case 3:
				data = NewWAPCounterDataset(nil)
			default:
				t.Fatal("unknown original dataset profile")
			}
			var model *WAPAdShowModel
			var events []*WAPAdShowDatasetEvent
			got, err := MapWAPAdShowDatasetWithOptions(data, WAPAdShowDatasetOptions{
				Formatting: WAPCounterFormattingZhCN(),
				NewModel:   func() (*WAPAdShowModel, error) { model = NewWAPAdShowModel(); return model, nil },
				Observe: func(e *WAPAdShowDatasetEvent) error {
					events = append(events, e)
					if len(events) == item.FailAt {
						return &wapAdProbeError{}
					}
					return nil
				},
			})
			if wapAdExceptionType(err) != item.Exception {
				t.Fatalf("exception %v [%s], original %s", err, wapAdExceptionType(err), item.Exception)
			}
			actualEvents := make([]wapAdOracleEvent, len(events))
			for i, e := range events {
				actualEvents[i] = wapAdOracleEvent{e.Stage, e.Name, e.Number, e.Text, e.Completed}
			}
			if !reflect.DeepEqual(actualEvents, item.Events) {
				for i := 0; i < len(actualEvents) && i < len(item.Events); i++ {
					if !reflect.DeepEqual(actualEvents[i], item.Events[i]) {
						t.Fatalf("event %d: got %#v, original %#v", i+1, actualEvents[i], item.Events[i])
					}
				}
				t.Fatalf("event count %d, original %d", len(actualEvents), len(item.Events))
			}
			if !reflect.DeepEqual(wapAdModelSnapshot(model), item.Model) {
				t.Fatalf("partial/constructed model differs: got %#v, original %#v", wapAdModelSnapshot(model), item.Model)
			}
			if !reflect.DeepEqual(wapAdModelSnapshot(got), item.Result) {
				t.Fatal("returned model or original null differs")
			}
		})
	}
}

func TestWAPAdShowDatasetReusesPreconstructedModel(t *testing.T) {
	m := NewWAPAdShowModel()
	m.MakerID = 71
	calls := 0
	got, err := MapWAPAdShowDatasetWithOptions(NewWAPCounterDataset(nil), WAPAdShowDatasetOptions{
		NewModel: func() (*WAPAdShowModel, error) { calls++; return m, nil },
	})
	if err != nil || got != m || calls != 1 || m.MakerID != 71 {
		t.Fatal("preconstructed DAL model replaced/reset", err)
	}
	for _, text := range []legacy.Text{m.SysType, m.SecondShowTop, m.SecondShowDown, m.ThreeShowTop, m.ThreeShowDown} {
		if text == nil || len(text) != 0 {
			t.Fatal("empty rows did not assign original non-null empty strings")
		}
	}
	if model, err := MapWAPAdShowDataset(nil); model != nil || wapAdExceptionType(err) != "System.NullReferenceException" {
		t.Fatal("nil dataset silently became empty model", err)
	}
}
