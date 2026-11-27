package repository

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const bbsViewModelOracleSHA = "9D89EB382D34D2846C702ABC1BA9A78090127EC17424A508C5862111CBE42FEA"

type bbsViewModelOracleValue struct {
	Kind, Number string
	Text         legacy.Text
	Boolean      bool
}

type bbsViewModelOracleEvent struct {
	Stage, Name, Number string
	Text                legacy.Text
	Completed           bool
}

type bbsViewModelOracleCase struct {
	Name, ID        string
	Rows            [][]bbsViewModelOracleValue
	Profile         int
	Missing, Casing string
	ColumnNames     []string `json:"column_names"`
	FailAt          int      `json:"fail_at"`
	QueryFailure    bool     `json:"query_failure"`
	Exception       string
	Events          []bbsViewModelOracleEvent
	Models          []map[string]bbsViewModelOracleValue
	Result          map[string]bbsViewModelOracleValue
	Query           *struct {
		Owner       legacy.Text `json:"owner_utf16"`
		CommandType int32       `json:"command_type"`
		SQL         legacy.Text `json:"sql_utf16"`
		Parameters  []struct {
			Name      string
			SQLType   int32 `json:"sql_type"`
			Size      int32
			ValueType string `json:"value_type"`
			Value     string
		}
	}
}

func loadBBSViewModelOracle(t *testing.T) []bbsViewModelOracleCase {
	t.Helper()
	f, err := os.Open("testdata/csharp_wap_bbs_view_model_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	raw, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != bbsViewModelOracleSHA {
		t.Fatal("original ViewModel raw fixture hash changed")
	}
	var fixture struct {
		Version       int
		SourceSHA     string `json:"source_sha256"`
		Columns       []string
		Defaults      map[string]bbsViewModelOracleValue
		CaseCount     int `json:"case_count"`
		BaselineCount int `json:"baseline_event_count"`
		Cases         []bbsViewModelOracleCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.SourceSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.CaseCount != 831 || len(fixture.Cases) != 831 || fixture.BaselineCount != 412 || !slices.Equal(fixture.Columns, strings.Split(wapBBSViewModelColumns, ",")) {
		t.Fatal("independent original ViewModel fixture accounting changed")
	}
	if got := bbsViewModelSnapshot(auth.NewWAPBBSModel()); len(got) != 33 || !reflect.DeepEqual(got, fixture.Defaults) {
		t.Fatal("complete original model defaults differ")
	}
	return fixture.Cases
}

func bbsViewModelSnapshot(model *auth.WAPBBSModel) map[string]bbsViewModelOracleValue {
	if model == nil {
		return nil
	}
	result := make(map[string]bbsViewModelOracleValue)
	v := reflect.ValueOf(model).Elem()
	for i := 0; i < v.NumField(); i++ {
		var value bbsViewModelOracleValue
		switch field := v.Field(i).Interface().(type) {
		case int64:
			value = bbsViewModelOracleValue{Kind: "number", Number: strconv.FormatInt(field, 10)}
		case legacy.CLRDateTimeValue:
			value = bbsViewModelOracleValue{Kind: "date", Number: strconv.FormatInt(field.Ticks, 10)}
		case legacy.Text:
			value = bbsViewModelOracleValue{Kind: "text", Text: field}
		}
		result[v.Type().Field(i).Tag.Get("json")] = value
	}
	return result
}

type bbsViewModelProbeError struct{}

func (*bbsViewModelProbeError) Error() string { return "original ViewModel observed failure" }
func (*bbsViewModelProbeError) CLRType() string {
	return "LegacyWapBBSViewModelOracle+ProbeException"
}

func bbsViewModelException(err error) string {
	if err == nil {
		return ""
	}
	var clr interface{ CLRType() string }
	if errors.As(err, &clr) {
		return clr.CLRType()
	}
	switch {
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		return "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRNullString):
		return "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRFormat):
		return "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		return "System.OverflowException"
	default:
		return "pending"
	}
}

func bbsViewModelDataset(t *testing.T, item bbsViewModelOracleCase) *auth.WAPCounterDataset {
	t.Helper()
	columns := strings.Split(wapBBSViewModelColumns, ",")
	var rows []*auth.WAPCounterRow
	for _, source := range item.Rows {
		row := &auth.WAPCounterRow{Cells: make(map[string]any)}
		for i, value := range source {
			if item.Missing == columns[i] {
				continue
			}
			var box any
			n, _ := strconv.ParseInt(value.Number, 10, 64)
			switch value.Kind {
			case "dbnull":
				box = &auth.WAPCountDBNull{}
			case "null-box":
				box = legacy.Text(nil)
			case "text":
				box = &auth.WAPCountString{Value: value.Text}
			case "number":
				box = &auth.WAPCountInt64{Value: n}
			case "int32":
				box = &auth.WAPCounterInt32{Value: int32(n)}
			case "int16":
				box = &auth.WAPBBSListInt16{Value: int16(n)}
			case "date":
				box = &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: n}}
			case "boolean":
				box = value.Boolean
			default:
				t.Fatal("unrecognized original ViewModel box", value.Kind)
			}
			row.Cells[item.ColumnNames[i]] = box
		}
		if item.Casing == "ambiguous" {
			row.Cells["TOPIC"] = &auth.WAPCountInt64{Value: 123}
		}
		rows = append(rows, row)
	}
	switch item.Profile {
	case 0:
		return auth.NewWAPCounterDataset(rows)
	case 1:
		return nil
	case 2:
		return &auth.WAPCounterDataset{Tables: &auth.WAPCounterTables{}}
	case 3:
		return auth.NewWAPCounterDataset(nil)
	default:
		t.Fatal("unrecognized original ViewModel dataset profile")
		return nil
	}
}

func TestWAPBBSViewModelOriginalCompleteMapper(t *testing.T) {
	for _, item := range loadBBSViewModelOracle(t) {
		t.Run(item.Name, func(t *testing.T) {
			var events []*auth.WAPBBSListDatasetEvent
			var models []*auth.WAPBBSModel
			queryCalled := false
			got, err := runWAPBBSViewModel(func() (*auth.WAPCounterDataset, error) {
				queryCalled = true
				if item.QueryFailure {
					return nil, &bbsViewModelProbeError{}
				}
				return bbsViewModelDataset(t, item), nil
			}, WAPBBSViewModelOptions{
				Formatting: auth.WAPBBSListFormattingZhCN(),
				Observe: func(event *auth.WAPBBSListDatasetEvent) error {
					events = append(events, event)
					if len(events) == item.FailAt {
						return &bbsViewModelProbeError{}
					}
					return nil
				},
				NewModel: func(model *auth.WAPBBSModel) { models = append(models, model) },
			})
			if bbsViewModelException(err) != item.Exception {
				t.Fatalf("exception %v [%s], original %s", err, bbsViewModelException(err), item.Exception)
			}
			if queryCalled != (item.Query != nil) {
				t.Fatal("original query failure boundary differs")
			}
			if q := item.Query; q != nil {
				if q.Owner.String() != "saved-original-ViewModel" || q.CommandType != 1 || q.SQL.String() != wapBBSViewModelOriginalSQL || len(q.Parameters) != 1 {
					t.Fatal("original GetModel query shape changed")
				}
				p := q.Parameters[0]
				if p.Name != "@id" || p.SQLType != 0 || p.Size != 0 || p.ValueType != "System.Int64" || p.Value != item.ID {
					t.Fatal("original GetModel has exactly one untruncated BigInt parameter")
				}
			}
			actualEvents := make([]bbsViewModelOracleEvent, len(events))
			for i, event := range events {
				actualEvents[i] = bbsViewModelOracleEvent{event.Stage, event.Name, event.Number, event.Text, event.Completed}
			}
			if !reflect.DeepEqual(actualEvents, item.Events) {
				for i := 0; i < len(actualEvents) && i < len(item.Events); i++ {
					if !reflect.DeepEqual(actualEvents[i], item.Events[i]) {
						t.Fatalf("event %d got %#v, original %#v", i+1, actualEvents[i], item.Events[i])
					}
				}
				t.Fatalf("event count %d, original %d", len(actualEvents), len(item.Events))
			}
			actualModels := make([]map[string]bbsViewModelOracleValue, len(models))
			for i, model := range models {
				actualModels[i] = bbsViewModelSnapshot(model)
			}
			if !reflect.DeepEqual(actualModels, item.Models) || !reflect.DeepEqual(bbsViewModelSnapshot(got), item.Result) {
				t.Fatal("all 33 constructed/partial/returned model slots differ")
			}
		})
	}
}
