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

type wapBBSReplyOracleValue struct {
	Kind, Number string
	Text         legacy.Text
	Texts        []legacy.Text
}

type wapBBSReplyOracleParameter struct {
	Name  legacy.Text
	Type  int32
	Value wapBBSReplyOracleValue
}

type wapBBSReplyOracleQuery struct {
	Owner, SQL legacy.Text
	Command    int32
	Parameters []wapBBSReplyOracleParameter
}

type wapBBSReplyOracleCase struct {
	Name, Missing, Casing, Iterator, Exception string
	Size, Index, Total                         string
	Where, Fields, Order                       legacy.Text
	Typ                                        int32
	Profile                                    int
	FailAt                                     int      `json:"fail_at"`
	ColumnNames                                []string `json:"column_names"`
	Rows                                       [][]wapBBSReplyOracleValue
	Queries                                    []wapBBSReplyOracleQuery
	Events                                     []wapBBSOracleEvent
	Models, Result                             []map[string]wapBBSReplyOracleValue
}

type wapBBSReplyOracleFixture struct {
	SourceHash string `json:"source_sha256"`
	Columns    []string
	Defaults   map[string]wapBBSReplyOracleValue
	Cases      []wapBBSReplyOracleCase
	Shape      struct {
		Original []struct {
			Token        uint32
			Instructions int
			RawILHash    string `json:"raw_il_sha256"`
			IL           []string
			Handlers     []struct {
				Kind         string
				TryStart     int `json:"try_start"`
				TryEnd       int `json:"try_end"`
				HandlerStart int `json:"handler_start"`
				HandlerEnd   int `json:"handler_end"`
			}
		}
	}
}

func loadWAPBBSReplyOracle(t *testing.T) wapBBSReplyOracleFixture {
	t.Helper()
	path := os.Getenv("KELIN_BBS_REPLY_LIST_ORIGINAL")
	if path == "" {
		path = "testdata/csharp_wap_bbs_reply_list_v1.json.gz"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(path, ".gz") {
		reader, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		raw, err = io.ReadAll(reader)
		closeErr := reader.Close()
		if err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
	hash := sha256.Sum256(raw)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "77D6726319F75F1712F455C8028F1974B9A4FDD5F8595B7BFE56A7D4EFAA5E4A" {
		t.Fatal("new independent reply receipt identity changed")
	}
	var f wapBBSReplyOracleFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.SourceHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 315 || len(f.Columns) != 14 || len(f.Shape.Original) != 5 {
		t.Fatal("original complete reply fixture shape changed")
	}
	method := f.Shape.Original[0]
	if method.Token != 0x06001415 || method.Instructions != 517 || len(method.IL) != 517 || method.RawILHash != "30D1344ED772A5E63F188F901A3D85A20724420C4399EFF7BF4083629656E9BA" || len(method.Handlers) != 1 {
		t.Fatal("original reply DAL identity changed")
	}
	eh := method.Handlers[0]
	if eh.Kind != "Finally" || eh.TryStart != 0x01c5 || eh.TryEnd != 0x05d7 || eh.HandlerStart != 0x05d7 || eh.HandlerEnd != 0x0630 {
		t.Fatal("original reply enumerable finally changed")
	}
	if f.Shape.Original[1].Token != 0x06000f04 || f.Shape.Original[1].Instructions != 20 || f.Shape.Original[1].RawILHash != "2DDDC47F1EAB96FAA1D7FDEA8B81491785A6F872BB645CEBF71438D2BB2F71AE" {
		t.Fatal("original complete BLL forwarding changed")
	}
	return f
}

func wapBBSReplyModelSnapshot(m *WAPBBSReplyModel) map[string]wapBBSReplyOracleValue {
	if m == nil {
		return nil
	}
	result := map[string]wapBBSReplyOracleValue{}
	for name, n := range map[string]int64{
		"id": m.ID, "userid": m.UserID, "classid": m.ClassID, "bookid": m.BookID,
		"book_top": m.BookTop, "myGetMoney": m.MyGetMoney, "isdown": m.IsDown,
		"ischeck": m.IsCheck, "reply": m.Reply, "HangBiaoShi": m.HangBiaoShi,
	} {
		result[name] = wapBBSReplyOracleValue{Kind: "number", Number: strconv.FormatInt(n, 10)}
	}
	for name, text := range map[string]legacy.Text{"devid": m.DevID, "nickname": m.Nickname, "content": m.Content} {
		result[name] = wapBBSReplyOracleValue{Kind: "text", Text: text}
	}
	result["redate"] = wapBBSReplyOracleValue{Kind: "date", Number: strconv.FormatInt(m.ReDate.Ticks, 10)}
	return result
}

type wapBBSReplyProbeError struct{}

func (*wapBBSReplyProbeError) Error() string   { return "reply observed failure" }
func (*wapBBSReplyProbeError) CLRType() string { return "LegacyWapBBSReplyListOracle+ProbeException" }

type wapBBSReplyDisposeProbeError struct{}

func (*wapBBSReplyDisposeProbeError) Error() string { return "reply dispose failure" }
func (*wapBBSReplyDisposeProbeError) CLRType() string {
	return "LegacyWapBBSReplyListOracle+DisposeProbeException"
}

type wapBBSReplySequence struct {
	values []legacy.Text
	index  int
}

func (s *wapBBSReplySequence) next() legacy.Text {
	i := s.index
	s.index++
	if i >= len(s.values) {
		i = len(s.values) - 1
	}
	return s.values[i]
}

type wapBBSReplyPlainIterator struct {
	rows    *WAPCounterRows
	index   int
	profile string
}

func (e *wapBBSReplyPlainIterator) MoveNext() (bool, error) {
	if e.profile == "move-throws" || e.profile == "move-dispose-throws" {
		return false, &wapBBSReplyProbeError{}
	}
	e.index++
	return e.index < len(e.rows.Values), nil
}
func (e *wapBBSReplyPlainIterator) Current() (any, error) {
	if e.profile == "wrong-current" {
		return int32(42), nil
	}
	if e.profile == "current-null" {
		return nil, nil
	}
	return e.rows.Values[e.index], nil
}

type wapBBSReplyTestIterator struct{ *wapBBSReplyPlainIterator }

func (e *wapBBSReplyTestIterator) Dispose() error {
	if e.profile == "dispose-throws" || e.profile == "move-dispose-throws" {
		return &wapBBSReplyDisposeProbeError{}
	}
	return nil
}

func wapBBSReplyOracleBox(t *testing.T, v wapBBSReplyOracleValue) any {
	t.Helper()
	n, _ := strconv.ParseInt(v.Number, 10, 64)
	switch v.Kind {
	case "dbnull":
		return &WAPCountDBNull{}
	case "text":
		return &WAPCountString{Value: v.Text}
	case "null-box":
		return legacy.Text(nil)
	case "number":
		return &WAPCountInt64{Value: n}
	case "int32":
		return &WAPCounterInt32{Value: int32(n)}
	case "int16":
		return &WAPBBSListInt16{Value: int16(n)}
	case "date":
		return &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: n}}
	case "sequence":
		return &wapBBSReplySequence{values: v.Texts}
	default:
		t.Fatal("unknown original reply box", v.Kind)
		return nil
	}
}

func wapBBSReplyOracleDataset(t *testing.T, columns []string, c wapBBSReplyOracleCase) *WAPCounterDataset {
	t.Helper()
	var rows []*WAPCounterRow
	for _, values := range c.Rows {
		row := &WAPCounterRow{Cells: map[string]any{}}
		for i, v := range values {
			if columns[i] != c.Missing {
				row.Cells[c.ColumnNames[i]] = wapBBSReplyOracleBox(t, v)
			}
		}
		if c.Casing == "ambiguous" {
			row.Cells["MYGETMONEY"] = &WAPCountInt64{Value: 123}
		}
		rows = append(rows, row)
	}
	switch c.Profile {
	case 0:
		return NewWAPCounterDataset(rows)
	case 1:
		return nil
	case 2:
		return &WAPCounterDataset{Tables: &WAPCounterTables{}}
	case 3:
		return NewWAPCounterDataset(nil)
	case 4:
		d := NewWAPCounterDataset(rows)
		d.Tables.Values = append(d.Tables.Values, &WAPCounterTable{Rows: &WAPCounterRows{Values: []*WAPCounterRow{{Cells: map[string]any{"ignored": legacy.TextFromString("not a reply")}}}}})
		return d
	default:
		t.Fatal("unknown original reply dataset profile", c.Profile)
		return nil
	}
}

func wapBBSReplyOracleParameterValue(t *testing.T, value any) wapBBSReplyOracleValue {
	t.Helper()
	switch v := value.(type) {
	case legacy.Text:
		if v == nil {
			return wapBBSReplyOracleValue{Kind: "null"}
		}
		return wapBBSReplyOracleValue{Kind: "text", Text: v}
	case int64:
		return wapBBSReplyOracleValue{Kind: "number", Number: strconv.FormatInt(v, 10)}
	case int32:
		return wapBBSReplyOracleValue{Kind: "int32", Number: strconv.FormatInt(int64(v), 10)}
	default:
		t.Fatalf("original boxed parameter type changed: %T", value)
		return wapBBSReplyOracleValue{}
	}
}

func TestWAPBBSReplyCompleteOriginalDefaults(t *testing.T) {
	f := loadWAPBBSReplyOracle(t)
	if got := wapBBSReplyModelSnapshot(NewWAPBBSReplyModel()); !reflect.DeepEqual(got, f.Defaults) {
		t.Fatalf("original complete reply defaults differ: %#v", got)
	}
}

func TestWAPBBSReplyCompleteOriginalBLLDAL(t *testing.T) {
	f := loadWAPBBSReplyOracle(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			dataset := wapBBSReplyOracleDataset(t, f.Columns, c)
			var events []*WAPBBSReplyEvent
			models := []*WAPBBSReplyModel{}
			queries := []wapBBSReplyOracleQuery{}
			steps := WAPBBSReplyListSteps{
				Formatting: WAPBBSReplyFormattingZhCN(),
				Observe: func(e *WAPBBSReplyEvent) error {
					events = append(events, e)
					if len(events) == c.FailAt {
						return &wapBBSReplyProbeError{}
					}
					return nil
				},
				NewModel:   func(m *WAPBBSReplyModel) { models = append(models, m) },
				Connection: func() (any, error) { return legacy.TextFromString("saved-original"), nil },
				ExecuteDataset: func(owner any, command int32, sql legacy.Text, parameters []*WAPBBSReplyParameter) (*WAPCounterDataset, error) {
					query := wapBBSReplyOracleQuery{Owner: owner.(legacy.Text), Command: command, SQL: sql}
					for _, p := range parameters {
						query.Parameters = append(query.Parameters, wapBBSReplyOracleParameter{Name: p.Name, Type: p.Type, Value: wapBBSReplyOracleParameterValue(t, p.Value)})
					}
					queries = append(queries, query)
					return dataset, nil
				},
				GetEnumerator: func(rows *WAPCounterRows) (WAPBBSReplyEnumerator, error) {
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
				ToString: func(value any) (legacy.Text, error) {
					if sequence, ok := value.(*wapBBSReplySequence); ok {
						return sequence.next(), nil
					}
					mapper := wapBBSListMapper{steps: WAPCounterDatasetSteps(WAPBBSReplyFormattingZhCN())}
					return mapper.cell(&WAPCounterRow{Cells: map[string]any{"value": value}}, "value")
				},
			}
			size, _ := strconv.ParseInt(c.Size, 10, 64)
			index, _ := strconv.ParseInt(c.Index, 10, 64)
			total, _ := strconv.ParseInt(c.Total, 10, 64)
			result, err := WAPBBSReplyGetListVo(size, index, c.Where, c.Fields, c.Order, total, c.Typ, steps)
			if got := wapBBSExceptionType(err); got != c.Exception {
				t.Fatalf("exception %v [%s], original %s", err, got, c.Exception)
			}
			actualEvents := make([]wapBBSOracleEvent, len(events))
			for i, e := range events {
				actualEvents[i] = wapBBSOracleEvent{Stage: e.Stage, Name: e.Name, Number: e.Number, Text: e.Text, Completed: e.Completed}
			}
			if !reflect.DeepEqual(actualEvents, c.Events) {
				for i := 0; i < len(actualEvents) && i < len(c.Events); i++ {
					if !reflect.DeepEqual(actualEvents[i], c.Events[i]) {
						t.Fatalf("event %d: got %#v, original %#v", i+1, actualEvents[i], c.Events[i])
					}
				}
				t.Fatalf("event count %d, original %d", len(actualEvents), len(c.Events))
			}
			if !reflect.DeepEqual(queries, c.Queries) {
				t.Fatalf("original connection/command/boxed parameters differ: got %#v, original %#v", queries, c.Queries)
			}
			actualModels := make([]map[string]wapBBSReplyOracleValue, len(models))
			for i, m := range models {
				actualModels[i] = wapBBSReplyModelSnapshot(m)
			}
			if !reflect.DeepEqual(actualModels, c.Models) {
				t.Fatalf("original constructed/partial models differ: got %#v, original %#v", actualModels, c.Models)
			}
			var actualResult []map[string]wapBBSReplyOracleValue
			if result != nil {
				actualResult = make([]map[string]wapBBSReplyOracleValue, len(result.Rows))
				for i, m := range result.Rows {
					actualResult[i] = wapBBSReplyModelSnapshot(m)
				}
			}
			if !reflect.DeepEqual(actualResult, c.Result) {
				t.Fatal("original returned List/null differs")
			}
		})
	}
}

func TestWAPBBSReplyPublicMapperLazyAndHolderIdentity(t *testing.T) {
	for _, dataset := range []*WAPCounterDataset{nil, {Tables: &WAPCounterTables{}}, NewWAPCounterDataset(nil)} {
		if list, err := MapWAPBBSReplyListDataset(dataset, WAPBBSReplyDatasetOptions{}); list != nil || err != nil {
			t.Fatal("empty mapper required parsing or returned non-null", list, err)
		}
	}
	f := loadWAPBBSReplyOracle(t)
	dataset := wapBBSReplyOracleDataset(t, f.Columns, f.Cases[0])
	var held *WAPBBSReplyList
	list, err := MapWAPBBSReplyListDataset(dataset, WAPBBSReplyDatasetOptions{
		Formatting: WAPBBSReplyFormattingZhCN(),
		Observe: func(e *WAPBBSReplyEvent) error {
			if e.List != nil {
				if held != nil && held != e.List {
					t.Fatal("List holder identity changed")
				}
				held = e.List
			}
			return nil
		},
	})
	if err != nil || list != held || len(list.Rows) != 1 || list.Rows[0].HangBiaoShi != 0 {
		t.Fatal("public reply mapper identity/defaults", list, err)
	}
}
