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

type wapBBSVoteOracleValue struct {
	Kind, Number string
	Text         legacy.Text
	Texts        []legacy.Text
}

type wapBBSVoteOracleParameter struct {
	Name  legacy.Text
	Type  int32
	Value wapBBSVoteOracleValue
}

type wapBBSVoteOracleQuery struct {
	Owner, SQL legacy.Text
	Command    int32
	Parameters []wapBBSVoteOracleParameter
}

type wapBBSVoteOracleCase struct {
	Name, Missing, Casing, Iterator, Exception string
	Size, Index, Total                         string
	Where, Fields, Order                       legacy.Text
	Typ                                        int32
	Profile                                    int
	FailAt                                     int      `json:"fail_at"`
	ColumnNames                                []string `json:"column_names"`
	Rows                                       [][]wapBBSVoteOracleValue
	Queries                                    []wapBBSVoteOracleQuery
	Events                                     []wapBBSOracleEvent
	Models, Result                             []map[string]wapBBSVoteOracleValue
}

type wapBBSVoteOracleFixture struct {
	SourceHash string `json:"source_sha256"`
	Columns    []string
	Defaults   map[string]wapBBSVoteOracleValue
	Cases      []wapBBSVoteOracleCase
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

func loadWAPBBSVoteOracle(t *testing.T) wapBBSVoteOracleFixture {
	t.Helper()
	path := os.Getenv("KELIN_BBS_VOTE_LIST_ORIGINAL")
	if path == "" {
		path = "testdata/csharp_wap_bbs_vote_list_v1.json.gz"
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
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "89736EA01F3B592A0FDE9E27989EC9F550A0D563D4F063F2963536C3A6054397" {
		t.Fatal("new independent vote receipt identity changed")
	}
	var f wapBBSVoteOracleFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.SourceHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 183 || len(f.Columns) != 8 || len(f.Shape.Original) != 5 {
		t.Fatal("original complete vote fixture shape changed")
	}
	method := f.Shape.Original[0]
	if method.Token != 0x060012f0 || method.Instructions != 335 || len(method.IL) != 335 || method.RawILHash != "80190237EFB7CF9545081BC478753CF8FD22EB82E6262250AFB2EF67029D6246" || len(method.Handlers) != 1 {
		t.Fatal("original vote DAL identity changed")
	}
	eh := method.Handlers[0]
	if eh.Kind != "Finally" || eh.TryStart != 0x01bd || eh.TryEnd != 0x02ee || eh.HandlerStart != 0x02ee || eh.HandlerEnd != 0x0347 {
		t.Fatal("original vote enumerable finally changed")
	}
	if f.Shape.Original[1].Token != 0x06000de1 || f.Shape.Original[1].Instructions != 20 || f.Shape.Original[1].RawILHash != "10F79AD8D1A22A92F938104BE63A7E0F8A023EA818903970C11EDF4702F056D0" {
		t.Fatal("original complete BLL forwarding changed")
	}
	return f
}

func wapBBSVoteModelSnapshot(m *WAPBBSVoteModel) map[string]wapBBSVoteOracleValue {
	if m == nil {
		return nil
	}
	r := map[string]wapBBSVoteOracleValue{}
	for name, n := range map[string]int64{
		"vid": m.VID, "siteid": m.SiteID, "id": m.ID, "voteClick": m.VoteClick,
		"voteWho": m.VoteWho, "HangBiaoShi": m.HangBiaoShi,
	} {
		r[name] = wapBBSVoteOracleValue{Kind: "number", Number: strconv.FormatInt(n, 10)}
	}
	for name, text := range map[string]legacy.Text{"voteTitle": m.VoteTitle, "whovote": m.WhoVote} {
		r[name] = wapBBSVoteOracleValue{Kind: "text", Text: text}
	}
	return r
}

type wapBBSVoteProbeError struct{}

func (*wapBBSVoteProbeError) Error() string   { return "vote observed failure" }
func (*wapBBSVoteProbeError) CLRType() string { return "LegacyWapBBSVoteListOracle+ProbeException" }

type wapBBSVoteDisposeProbeError struct{}

func (*wapBBSVoteDisposeProbeError) Error() string { return "vote dispose failure" }
func (*wapBBSVoteDisposeProbeError) CLRType() string {
	return "LegacyWapBBSVoteListOracle+DisposeProbeException"
}

type wapBBSVoteSequence struct {
	values []legacy.Text
	index  int
}

func (s *wapBBSVoteSequence) next() legacy.Text {
	i := s.index
	s.index++
	if i >= len(s.values) {
		i = len(s.values) - 1
	}
	return s.values[i]
}

type wapBBSVotePlainIterator struct {
	rows    *WAPCounterRows
	index   int
	profile string
}

func (e *wapBBSVotePlainIterator) MoveNext() (bool, error) {
	if e.profile == "move-throws" || e.profile == "move-dispose-throws" {
		return false, &wapBBSVoteProbeError{}
	}
	e.index++
	return e.index < len(e.rows.Values), nil
}
func (e *wapBBSVotePlainIterator) Current() (any, error) {
	if e.profile == "wrong-current" {
		return int32(42), nil
	}
	if e.profile == "current-null" {
		return nil, nil
	}
	return e.rows.Values[e.index], nil
}

type wapBBSVoteTestIterator struct{ *wapBBSVotePlainIterator }

func (e *wapBBSVoteTestIterator) Dispose() error {
	if e.profile == "dispose-throws" || e.profile == "move-dispose-throws" {
		return &wapBBSVoteDisposeProbeError{}
	}
	return nil
}

func wapBBSVoteOracleBox(t *testing.T, v wapBBSVoteOracleValue) any {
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
		return &wapBBSVoteSequence{values: v.Texts}
	default:
		t.Fatal("unknown original vote box", v.Kind)
		return nil
	}
}

func wapBBSVoteOracleDataset(t *testing.T, columns []string, c wapBBSVoteOracleCase) *WAPCounterDataset {
	t.Helper()
	var rows []*WAPCounterRow
	for _, values := range c.Rows {
		row := &WAPCounterRow{Cells: map[string]any{}}
		for i, v := range values {
			if columns[i] != c.Missing {
				row.Cells[c.ColumnNames[i]] = wapBBSVoteOracleBox(t, v)
			}
		}
		if c.Casing == "ambiguous" {
			row.Cells["VOTETITLE"] = &WAPCountInt64{Value: 123}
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
		d.Tables.Values = append(d.Tables.Values, &WAPCounterTable{Rows: &WAPCounterRows{Values: []*WAPCounterRow{{Cells: map[string]any{"ignored": legacy.TextFromString("not a vote")}}}}})
		return d
	default:
		t.Fatal("unknown original vote dataset profile", c.Profile)
		return nil
	}
}

func wapBBSVoteOracleParameterValue(t *testing.T, value any) wapBBSVoteOracleValue {
	t.Helper()
	switch v := value.(type) {
	case legacy.Text:
		if v == nil {
			return wapBBSVoteOracleValue{Kind: "null"}
		}
		return wapBBSVoteOracleValue{Kind: "text", Text: v}
	case int64:
		return wapBBSVoteOracleValue{Kind: "number", Number: strconv.FormatInt(v, 10)}
	case int32:
		return wapBBSVoteOracleValue{Kind: "int32", Number: strconv.FormatInt(int64(v), 10)}
	default:
		t.Fatalf("original boxed parameter type changed: %T", value)
		return wapBBSVoteOracleValue{}
	}
}

func TestWAPBBSVoteCompleteOriginalDefaults(t *testing.T) {
	f := loadWAPBBSVoteOracle(t)
	if got := wapBBSVoteModelSnapshot(NewWAPBBSVoteModel()); !reflect.DeepEqual(got, f.Defaults) {
		t.Fatalf("original complete vote defaults differ: %#v", got)
	}
}

func TestWAPBBSVoteCompleteOriginalBLLDAL(t *testing.T) {
	f := loadWAPBBSVoteOracle(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			dataset := wapBBSVoteOracleDataset(t, f.Columns, c)
			var events []*WAPBBSVoteEvent
			models := []*WAPBBSVoteModel{}
			queries := []wapBBSVoteOracleQuery{}
			steps := WAPBBSVoteListSteps{
				Formatting: WAPBBSVoteFormattingZhCN(),
				Observe: func(e *WAPBBSVoteEvent) error {
					events = append(events, e)
					if len(events) == c.FailAt {
						return &wapBBSVoteProbeError{}
					}
					return nil
				},
				NewModel:   func(m *WAPBBSVoteModel) { models = append(models, m) },
				Connection: func() (any, error) { return legacy.TextFromString("saved-original"), nil },
				ExecuteDataset: func(owner any, command int32, sql legacy.Text, parameters []*WAPBBSVoteParameter) (*WAPCounterDataset, error) {
					query := wapBBSVoteOracleQuery{Owner: owner.(legacy.Text), Command: command, SQL: sql}
					for _, p := range parameters {
						query.Parameters = append(query.Parameters, wapBBSVoteOracleParameter{Name: p.Name, Type: p.Type, Value: wapBBSVoteOracleParameterValue(t, p.Value)})
					}
					queries = append(queries, query)
					return dataset, nil
				},
				GetEnumerator: func(rows *WAPCounterRows) (WAPBBSVoteEnumerator, error) {
					if c.Iterator == "enum-throws" {
						return nil, &wapBBSVoteProbeError{}
					}
					if c.Iterator == "null" {
						return (*wapBBSVoteTestIterator)(nil), nil
					}
					base := &wapBBSVotePlainIterator{rows: rows, index: -1, profile: c.Iterator}
					if c.Iterator == "non-disposable" {
						return base, nil
					}
					return &wapBBSVoteTestIterator{base}, nil
				},
				ToString: func(value any) (legacy.Text, error) {
					if sequence, ok := value.(*wapBBSVoteSequence); ok {
						return sequence.next(), nil
					}
					mapper := wapBBSListMapper{steps: WAPCounterDatasetSteps(WAPBBSVoteFormattingZhCN())}
					return mapper.cell(&WAPCounterRow{Cells: map[string]any{"value": value}}, "value")
				},
			}
			size, _ := strconv.ParseInt(c.Size, 10, 64)
			index, _ := strconv.ParseInt(c.Index, 10, 64)
			total, _ := strconv.ParseInt(c.Total, 10, 64)
			result, err := WAPBBSVoteGetListVo(int32(size), int32(index), c.Where, c.Fields, c.Order, total, c.Typ, steps)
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
			actualModels := make([]map[string]wapBBSVoteOracleValue, len(models))
			for i, m := range models {
				actualModels[i] = wapBBSVoteModelSnapshot(m)
			}
			if !reflect.DeepEqual(actualModels, c.Models) {
				t.Fatalf("original constructed/partial models differ: got %#v, original %#v", actualModels, c.Models)
			}
			var actualResult []map[string]wapBBSVoteOracleValue
			if result != nil {
				actualResult = make([]map[string]wapBBSVoteOracleValue, len(result.Rows))
				for i, m := range result.Rows {
					actualResult[i] = wapBBSVoteModelSnapshot(m)
				}
			}
			if !reflect.DeepEqual(actualResult, c.Result) {
				t.Fatal("original returned List/null differs")
			}
		})
	}
}

func TestWAPBBSVotePublicMapperLazyAndHolderIdentity(t *testing.T) {
	for _, dataset := range []*WAPCounterDataset{nil, {Tables: &WAPCounterTables{}}, NewWAPCounterDataset(nil)} {
		if list, err := MapWAPBBSVoteListDataset(dataset, WAPBBSVoteDatasetOptions{}); list != nil || err != nil {
			t.Fatal("empty mapper required parsing or returned non-null", list, err)
		}
	}
	f := loadWAPBBSVoteOracle(t)
	dataset := wapBBSVoteOracleDataset(t, f.Columns, f.Cases[0])
	var held *WAPBBSVoteList
	list, err := MapWAPBBSVoteListDataset(dataset, WAPBBSVoteDatasetOptions{
		Formatting: WAPBBSVoteFormattingZhCN(),
		Observe: func(e *WAPBBSVoteEvent) error {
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
		t.Fatal("public vote mapper identity/defaults", list, err)
	}
}
