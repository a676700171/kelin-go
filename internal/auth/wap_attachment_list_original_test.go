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

type wapAttachmentOracleValue struct {
	Kind, Number string
	Text         legacy.Text
	Texts        []legacy.Text
}

type wapAttachmentOracleParameter struct {
	Name  legacy.Text
	Type  int32
	Value wapAttachmentOracleValue
}

type wapAttachmentOracleQuery struct {
	Owner, SQL legacy.Text
	Command    int32
	Parameters []wapAttachmentOracleParameter
}

type wapAttachmentOracleCase struct {
	Name, Missing, Casing, Iterator, Exception string
	Size, Index, Total                         string
	Where, Fields, Order                       legacy.Text
	Typ                                        int32
	Profile                                    int
	FailAt                                     int      `json:"fail_at"`
	ColumnNames                                []string `json:"column_names"`
	Rows                                       [][]wapAttachmentOracleValue
	Queries                                    []wapAttachmentOracleQuery
	Events                                     []wapBBSOracleEvent
	Models, Result                             []map[string]wapAttachmentOracleValue
}

type wapAttachmentOracleFixture struct {
	SourceHash string `json:"source_sha256"`
	Columns    []string
	Defaults   map[string]wapAttachmentOracleValue
	Cases      []wapAttachmentOracleCase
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

func loadWAPAttachmentOracle(t *testing.T) wapAttachmentOracleFixture {
	t.Helper()
	path := os.Getenv("KELIN_ATTACHMENT_LIST_ORIGINAL")
	if path == "" {
		path = "testdata/csharp_wap_attachment_list_v1.json.gz"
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
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "306606DCAE363ED971176BBEFAC1F8F3D0B69DB1C567D85723F1BCC9ED1E1A44" {
		t.Fatal("new independent vote receipt identity changed")
	}
	var f wapAttachmentOracleFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.SourceHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Cases) != 238 || len(f.Columns) != 15 || len(f.Shape.Original) != 5 {
		t.Fatal("original complete vote fixture shape changed")
	}
	method := f.Shape.Original[0]
	if method.Token != 100668450 || method.Instructions != 336 || len(method.IL) != 336 || len(method.Handlers) != 1 || method.Handlers[0].Kind != "Finally" {
		t.Fatal("original attachment DAL shape")
	}
	if f.Shape.Original[1].Token != 100667155 || f.Shape.Original[1].Instructions != 9 {
		t.Fatal("original attachment BLL shape")
	}
	return f
}

func wapAttachmentModelSnapshot(m *WAPAttachmentModel) map[string]wapAttachmentOracleValue {
	if m == nil {
		return nil
	}
	r := map[string]wapAttachmentOracleValue{}
	for name, n := range map[string]int64{
		"ID": m.ID, "siteid": m.SiteID, "userid": m.UserID, "book_id": m.BookID, "book_click": m.BookClick,
	} {
		r[name] = wapAttachmentOracleValue{Kind: "number", Number: strconv.FormatInt(n, 10)}
	}
	for name, text := range map[string]legacy.Text{
		"book_title": m.BookTitle, "book_ext": m.BookExt, "book_size": m.BookSize, "book_type": m.BookType, "book_file": m.BookFile, "book_content": m.BookContent,
		"platform": m.Platform, "screen": m.Screen, "serial": m.Serial, "manual": m.Manual,
	} {
		r[name] = wapAttachmentOracleValue{Kind: "text", Text: text}
	}
	return r
}

type wapAttachmentProbeError struct{}

func (*wapAttachmentProbeError) Error() string { return "vote observed failure" }
func (*wapAttachmentProbeError) CLRType() string {
	return "LegacyWapAttachmentListOracle+ProbeException"
}

type wapAttachmentDisposeProbeError struct{}

func (*wapAttachmentDisposeProbeError) Error() string { return "vote dispose failure" }
func (*wapAttachmentDisposeProbeError) CLRType() string {
	return "LegacyWapAttachmentListOracle+DisposeProbeException"
}

type wapAttachmentSequence struct {
	values []legacy.Text
	index  int
}

func (s *wapAttachmentSequence) next() legacy.Text {
	i := s.index
	s.index++
	if i >= len(s.values) {
		i = len(s.values) - 1
	}
	return s.values[i]
}

type wapAttachmentPlainIterator struct {
	rows    *WAPCounterRows
	index   int
	profile string
}

func (e *wapAttachmentPlainIterator) MoveNext() (bool, error) {
	if e.profile == "move-throws" || e.profile == "move-dispose-throws" {
		return false, &wapAttachmentProbeError{}
	}
	e.index++
	return e.index < len(e.rows.Values), nil
}
func (e *wapAttachmentPlainIterator) Current() (any, error) {
	if e.profile == "wrong-current" {
		return int32(42), nil
	}
	if e.profile == "current-null" {
		return nil, nil
	}
	return e.rows.Values[e.index], nil
}

type wapAttachmentTestIterator struct{ *wapAttachmentPlainIterator }

func (e *wapAttachmentTestIterator) Dispose() error {
	if e.profile == "dispose-throws" || e.profile == "move-dispose-throws" {
		return &wapAttachmentDisposeProbeError{}
	}
	return nil
}

func wapAttachmentOracleBox(t *testing.T, v wapAttachmentOracleValue) any {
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
		return &wapAttachmentSequence{values: v.Texts}
	default:
		t.Fatal("unknown original attachment box", v.Kind)
		return nil
	}
}

func wapAttachmentOracleDataset(t *testing.T, columns []string, c wapAttachmentOracleCase) *WAPCounterDataset {
	t.Helper()
	var rows []*WAPCounterRow
	for _, values := range c.Rows {
		row := &WAPCounterRow{Cells: map[string]any{}}
		for i, v := range values {
			if columns[i] != c.Missing {
				row.Cells[c.ColumnNames[i]] = wapAttachmentOracleBox(t, v)
			}
		}
		if c.Casing == "ambiguous" {
			row.Cells["BOOK_TITLE"] = &WAPCountInt64{Value: 123}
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
		t.Fatal("unknown original attachment dataset profile", c.Profile)
		return nil
	}
}

func wapAttachmentOracleParameterValue(t *testing.T, value any) wapAttachmentOracleValue {
	t.Helper()
	switch v := value.(type) {
	case legacy.Text:
		if v == nil {
			return wapAttachmentOracleValue{Kind: "null"}
		}
		return wapAttachmentOracleValue{Kind: "text", Text: v}
	case int64:
		return wapAttachmentOracleValue{Kind: "number", Number: strconv.FormatInt(v, 10)}
	case int32:
		return wapAttachmentOracleValue{Kind: "int32", Number: strconv.FormatInt(int64(v), 10)}
	default:
		t.Fatalf("original boxed parameter type changed: %T", value)
		return wapAttachmentOracleValue{}
	}
}

func TestWAPAttachmentCompleteOriginalDefaults(t *testing.T) {
	f := loadWAPAttachmentOracle(t)
	if got := wapAttachmentModelSnapshot(NewWAPAttachmentModel()); !reflect.DeepEqual(got, f.Defaults) {
		t.Fatalf("original complete vote defaults differ: %#v", got)
	}
}

func TestWAPAttachmentCompleteOriginalBLLDAL(t *testing.T) {
	f := loadWAPAttachmentOracle(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			dataset := wapAttachmentOracleDataset(t, f.Columns, c)
			var events []*WAPAttachmentEvent
			models := []*WAPAttachmentModel{}
			queries := []wapAttachmentOracleQuery{}
			steps := WAPAttachmentListSteps{
				Formatting: WAPAttachmentFormattingZhCN(),
				Observe: func(e *WAPAttachmentEvent) error {
					events = append(events, e)
					if len(events) == c.FailAt {
						return &wapAttachmentProbeError{}
					}
					return nil
				},
				NewModel:   func(m *WAPAttachmentModel) { models = append(models, m) },
				Connection: func() (any, error) { return legacy.TextFromString("saved-original"), nil },
				ExecuteDataset: func(owner any, command int32, sql legacy.Text) (*WAPCounterDataset, error) {
					query := wapAttachmentOracleQuery{Owner: owner.(legacy.Text), Command: command, SQL: sql}
					queries = append(queries, query)
					return dataset, nil
				},
				GetEnumerator: func(rows *WAPCounterRows) (WAPAttachmentEnumerator, error) {
					if c.Iterator == "enum-throws" {
						return nil, &wapAttachmentProbeError{}
					}
					if c.Iterator == "null" {
						return (*wapAttachmentTestIterator)(nil), nil
					}
					base := &wapAttachmentPlainIterator{rows: rows, index: -1, profile: c.Iterator}
					if c.Iterator == "non-disposable" {
						return base, nil
					}
					return &wapAttachmentTestIterator{base}, nil
				},
				ToString: func(value any) (legacy.Text, error) {
					if sequence, ok := value.(*wapAttachmentSequence); ok {
						return sequence.next(), nil
					}
					mapper := wapBBSListMapper{steps: WAPCounterDatasetSteps(WAPAttachmentFormattingZhCN())}
					return mapper.cell(&WAPCounterRow{Cells: map[string]any{"value": value}}, "value")
				},
			}
			result, err := WAPAttachmentGetListVo(c.Where, steps)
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
			actualModels := make([]map[string]wapAttachmentOracleValue, len(models))
			for i, m := range models {
				actualModels[i] = wapAttachmentModelSnapshot(m)
			}
			if !reflect.DeepEqual(actualModels, c.Models) {
				t.Fatalf("original constructed/partial models differ: got %#v, original %#v", actualModels, c.Models)
			}
			var actualResult []map[string]wapAttachmentOracleValue
			if result != nil {
				actualResult = make([]map[string]wapAttachmentOracleValue, len(result.Rows))
				for i, m := range result.Rows {
					actualResult[i] = wapAttachmentModelSnapshot(m)
				}
			}
			if !reflect.DeepEqual(actualResult, c.Result) {
				t.Fatal("original returned List/null differs")
			}
		})
	}
}

func TestWAPAttachmentPublicMapperLazyAndHolderIdentity(t *testing.T) {
	for _, dataset := range []*WAPCounterDataset{nil, {Tables: &WAPCounterTables{}}, NewWAPCounterDataset(nil)} {
		if list, err := MapWAPAttachmentListDataset(dataset, WAPAttachmentDatasetOptions{}); list != nil || err != nil {
			t.Fatal("empty mapper required parsing or returned non-null", list, err)
		}
	}
	f := loadWAPAttachmentOracle(t)
	dataset := wapAttachmentOracleDataset(t, f.Columns, f.Cases[0])
	var held *WAPAttachmentList
	list, err := MapWAPAttachmentListDataset(dataset, WAPAttachmentDatasetOptions{
		Formatting: WAPAttachmentFormattingZhCN(),
		Observe: func(e *WAPAttachmentEvent) error {
			if e.List != nil {
				if held != nil && held != e.List {
					t.Fatal("List holder identity changed")
				}
				held = e.List
			}
			return nil
		},
	})
	if err != nil || list != held || len(list.Rows) != 1 {
		t.Fatal("public vote mapper identity/defaults", list, err)
	}
}
