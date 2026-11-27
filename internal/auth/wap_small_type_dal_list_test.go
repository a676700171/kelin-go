package auth

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func smallTypeDALSnapshot(m *WAPSmallTypeModel) map[string]wapBBSReplyOracleValue {
	result := map[string]wapBBSReplyOracleValue{}
	for name, n := range map[string]int64{"id": m.ID, "siteid": m.SiteID, "maker": m.Maker, "rank": m.Rank} {
		result[name] = wapBBSReplyOracleValue{Kind: "number", Number: strconv.FormatInt(n, 10)}
	}
	result["subclassName"] = wapBBSReplyOracleValue{Kind: "text", Text: m.SubclassName}
	result["systype"] = wapBBSReplyOracleValue{Kind: "text", Text: m.SysType}
	return result
}

func loadSmallTypeDALOracle(t *testing.T) wapBBSReplyOracleFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_small_type_dal_list.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	raw, err = io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	hash := sha256.Sum256(raw)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "D423E355FD41BCFB839B27768545D37E7158FD11D83E0F29B99F3070A5B1FAD6" {
		t.Fatal("smallType original receipt changed")
	}
	var f wapBBSReplyOracleFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.SourceHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 155 || len(f.Columns) != 6 || len(f.Shape.Original) != 5 {
		t.Fatal("original smallType fixture shape differs")
	}
	method := f.Shape.Original[0]
	if method.Token != 100668220 || method.Instructions != 342 || len(method.IL) != 342 || len(method.Handlers) != 1 {
		t.Fatal("original smallType DAL differs")
	}
	eh := method.Handlers[0]
	if eh.Kind != "Finally" || eh.TryStart != 453 || eh.TryEnd != 783 || eh.HandlerStart != 783 || eh.HandlerEnd != 872 {
		t.Fatal("original smallType finally differs")
	}
	if f.Shape.Original[1].Token != 100666636 || f.Shape.Original[1].Instructions != 20 {
		t.Fatal("original smallType BLL differs")
	}
	return f
}

func TestWAPSmallTypeListDALOriginalDefaults(t *testing.T) {
	f := loadSmallTypeDALOracle(t)
	if got := smallTypeDALSnapshot(&WAPSmallTypeModel{}); !reflect.DeepEqual(got, f.Defaults) {
		t.Fatalf("original model defaults differ: %#v", got)
	}
}

func TestWAPSmallTypeListDALOriginal(t *testing.T) {
	f := loadSmallTypeDALOracle(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			dataset := wapBBSReplyOracleDataset(t, f.Columns, c)
			var events []*WAPSmallTypeListEvent
			models := []map[string]wapBBSReplyOracleValue{}
			modelPointers := []*WAPSmallTypeModel{}
			queries := []wapBBSReplyOracleQuery{}
			steps := WAPSmallTypeDALListSteps{
				Formatting: WAPBBSListFormattingZhCN(),
				Observe: func(e *WAPSmallTypeListEvent) error {
					events = append(events, e)
					if len(events) == c.FailAt {
						return &wapBBSReplyProbeError{}
					}
					return nil
				},
				NewModel:   func(m *WAPSmallTypeModel) { modelPointers = append(modelPointers, m) },
				Connection: func() (any, error) { return legacy.TextFromString("saved-original"), nil },
				ExecuteDataset: func(owner any, command int32, source legacy.Text, parameters []*WAPSmallTypeParameter) (*WAPCounterDataset, error) {
					query := wapBBSReplyOracleQuery{Owner: owner.(legacy.Text), Command: command, SQL: source}
					for _, p := range parameters {
						query.Parameters = append(query.Parameters, wapBBSReplyOracleParameter{Name: p.Name, Type: p.Type, Value: wapBBSReplyOracleParameterValue(t, p.Value)})
					}
					queries = append(queries, query)
					return dataset, nil
				},
				GetEnumerator: func(rows *WAPCounterRows) (WAPSmallTypeEnumerator, error) {
					if c.Iterator == "enum-throws" {
						return nil, &wapBBSReplyProbeError{}
					}
					if c.Iterator == "null" {
						return (*wapBBSReplyTestIterator)(nil), nil
					}
					base := &wapBBSReplyPlainIterator{rows: rows, index: -1, profile: c.Iterator}
					if c.Iterator == "non-disposable" {
						return base, nil
					}
					return &wapBBSReplyTestIterator{base}, nil
				},
			}
			size, _ := strconv.ParseInt(c.Size, 10, 64)
			index, _ := strconv.ParseInt(c.Index, 10, 64)
			total, _ := strconv.ParseInt(c.Total, 10, 64)
			list, err := WAPSmallTypeGetListVo(size, index, c.Where, c.Fields, c.Order, total, c.Typ, steps)
			exception := ""
			if err != nil {
				exception = wapBBSExceptionType(err)
			}
			exception = strings.ReplaceAll(exception, "LegacyWapBBSReplyListOracle", "LegacyWapSmallTypeListOracle")
			if exception != c.Exception {
				t.Fatalf("exception got %q want %q (%v)", exception, c.Exception, err)
			}
			if !reflect.DeepEqual(queries, c.Queries) {
				t.Fatalf("saved query/boxed parameters differ: %#v", queries)
			}
			actualEvents := []wapBBSOracleEvent{}
			for _, e := range events {
				actualEvents = append(actualEvents, wapBBSOracleEvent{Stage: e.Stage, Name: e.Name, Number: e.Number, Text: e.Text, Completed: e.Completed})
			}
			if !reflect.DeepEqual(actualEvents, c.Events) {
				t.Fatalf("original event prefix differs: got %#v want %#v", actualEvents, c.Events)
			}
			for _, m := range modelPointers {
				models = append(models, smallTypeDALSnapshot(m))
			}
			if !reflect.DeepEqual(models, c.Models) {
				t.Fatalf("original partial assignments differ: %#v", models)
			}
			var result []map[string]wapBBSReplyOracleValue
			if list != nil {
				result = []map[string]wapBBSReplyOracleValue{}
				for _, m := range list.Rows {
					result = append(result, smallTypeDALSnapshot(m))
				}
			}
			if !reflect.DeepEqual(result, c.Result) {
				t.Fatalf("original null/list result differs: %#v", result)
			}
		})
	}
}
