package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type bbsAccessOriginalInput struct {
	Name, Method, Value, Config, SiteID, UserID, BBSID, Dataset, Failure legacy.Text
	ExpectedError                                                        legacy.Text `json:"expected_error"`
	ExpectedResult                                                       legacy.Text `json:"expected_result"`
	Rows                                                                 int
	FailureOrdinal                                                       int `json:"failure_ordinal"`
	ExpectedConfig                                                       int `json:"expected_config"`
	ExpectedSQL                                                          int `json:"expected_sql"`
}

type bbsAccessOriginalError struct {
	Type    string                  `json:"type"`
	Message legacy.Text             `json:"message"`
	Inner   *bbsAccessOriginalError `json:"inner"`
}

type bbsAccessOriginalEvent struct {
	Stage   string
	Details json.RawMessage
}

type bbsAccessOriginalCase struct {
	Name        string
	Input       bbsAccessOriginalInput
	Result      *string
	ResultType  *string `json:"result_type"`
	Error       *bbsAccessOriginalError
	ConfigCalls int `json:"config_calls"`
	QueryCalls  int `json:"query_calls"`
	ParseCalls  int `json:"parse_calls"`
	LowerCalls  int `json:"lower_calls"`
	IndexCalls  int `json:"index_calls"`
	CatchCalls  int `json:"native_catch_entries"`
	FaultHits   int `json:"injected_fault_hits"`
	Events      []bbsAccessOriginalEvent
}

type bbsAccessOriginalFault struct{ Stage string }

func (e *bbsAccessOriginalFault) Error() string { return "controlled:" + e.Stage }

// This formatter represents only the pinned CLR intrinsic error messages in
// these records. It is not an assertion that Go error.Error has a CLR stack.
func bbsAccessOriginalCause(t *testing.T, err error) *bbsAccessOriginalError {
	t.Helper()
	if err == nil {
		return nil
	}
	txt := legacy.TextFromString
	var fault *bbsAccessOriginalFault
	if errors.As(err, &fault) {
		return &bbsAccessOriginalError{Type: "System.InvalidOperationException", Message: txt(fault.Error())}
	}
	var index *WAPCounterDataIndexError
	if errors.As(err, &index) {
		message := "\u7d22\u5f15\u8d85\u51fa\u4e86\u6570\u7ec4\u754c\u9650\u3002"
		if index.Collection == "DataTableCollection" {
			message = "\u65e0\u6cd5\u627e\u5230\u8868 " + strconv.FormatInt(int64(index.Index), 10) + "\u3002"
		}
		return &bbsAccessOriginalError{Type: "System.IndexOutOfRangeException", Message: txt(message)}
	}
	switch {
	case errors.Is(err, legacy.ErrCLRNullString):
		return &bbsAccessOriginalError{Type: "System.NullReferenceException", Message: txt("\u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002")}
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		return &bbsAccessOriginalError{Type: "System.ArgumentNullException", Message: txt("\u503c\u4e0d\u80fd\u4e3a null\u3002\r\n\u53c2\u6570\u540d: String")}
	case errors.Is(err, legacy.ErrCLRFormat):
		return &bbsAccessOriginalError{Type: "System.FormatException", Message: txt("\u8f93\u5165\u5b57\u7b26\u4e32\u7684\u683c\u5f0f\u4e0d\u6b63\u786e\u3002")}
	case errors.Is(err, legacy.ErrCLROverflow):
		return &bbsAccessOriginalError{Type: "System.OverflowException", Message: txt("\u503c\u5bf9\u4e8e Int64 \u592a\u5927\u6216\u592a\u5c0f\u3002")}
	}
	t.Fatalf("unmapped BBS leaf error: %T %v", err, err)
	return nil
}

func bbsAccessOriginalDataset(in bbsAccessOriginalInput) *WAPBBSReplyDataset {
	if textEqual(in.Dataset, "null") {
		return nil
	}
	if textEqual(in.Dataset, "no-tables") {
		return &WAPBBSReplyDataset{Tables: &WAPCounterTables{}}
	}
	rows := make([]*WAPCounterRow, in.Rows)
	for i := range rows {
		var value any = int64(101 + i)
		if textEqual(in.Dataset, "dbnull") {
			value = &WAPCountDBNull{}
		}
		rows[i] = &WAPCounterRow{Cells: map[string]any{"id": value}}
	}
	return NewWAPCounterDataset(rows)
}

func bbsAccessOriginalDataShape(t *testing.T, data *WAPBBSReplyDataset) any {
	t.Helper()
	if data == nil {
		return nil
	}
	tables := make([]any, 0, len(data.Tables.Values))
	for _, table := range data.Tables.Values {
		rows := make([]any, 0, len(table.Rows.Values))
		for _, row := range table.Rows.Values {
			var cell any
			switch value := row.Cells["id"].(type) {
			case int64:
				cell = strconv.FormatInt(value, 10)
			case *WAPCountDBNull:
				cell = nil
			default:
				t.Fatalf("unsupported original fixture cell %T", value)
			}
			rows = append(rows, []any{cell})
		}
		tables = append(tables, map[string]any{"columns": []any{map[string]any{"name": legacy.TextFromString("id"), "type": "System.Int64"}}, "rows": rows})
	}
	return map[string]any{"tables": tables}
}

func TestWAPBBSAccessLeavesOriginalRetainedIL(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	prefix, err := os.ReadFile(os.Getenv("KELIN_TEST_CLR_PREFIX"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(prefix)) != "705AA1611D5E29A844B1E0F4E060B8E6193E67F1B887F7584D94E8283FF682DF" {
		t.Fatal("original CLR prefix prerequisite missing or changed", err)
	}
	f, err := os.Open("testdata/csharp_wap_bbs_access_leaves_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := sha256.New()
	stream := io.TeeReader(r, h)
	var receipt struct {
		Version  int
		ClassSHA string `json:"class_sha256"`
		Culture  string
		Audit    struct {
			Shapes []struct {
				Method       string
				Instructions int
				SHA          string `json:"il_sha256_utf8"`
				IL           []string
			}
			Hooks        []json.RawMessage
			CatchEdges   []json.RawMessage `json:"native_catch_edges"`
			StaticRan    bool              `json:"original_static_initializer_executed"`
			WholeMethods bool              `json:"whole_selected_methods_retained"`
			Connection   string            `json:"prepared_connection"`
		}
		Cases    []bbsAccessOriginalCase
		Scope    string
		Boundary string
	}
	d := json.NewDecoder(stream)
	if err := d.Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		t.Fatal("original access leaves trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", h.Sum(nil)) != "D5D3A04E67DBAA16EBF3ABE637BC874E5F001C6ED01AFBC802F02EF2B9060E7C" || receipt.Version != 1 || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || receipt.Culture != "zh-CN" {
		t.Fatal("complete original 109 access leaves identity differs")
	}
	a := receipt.Audit
	if len(receipt.Cases) != 109 || len(a.Shapes) != 4 || len(a.Hooks) != 13 || len(a.CatchEdges) != 4 || a.StaticRan || !a.WholeMethods || a.Connection != "fixture-connection-not-a-live-DSN" || !strings.Contains(receipt.Boundary, "modeled dependencies") {
		t.Fatal("original access leaves method/boundary accounting differs")
	}
	counts := []int{202, 165, 172, 121}
	hashes := []string{"F9E02EC48024C809339D0E6F3596473998A328EC8F219DAB39D53FD32CCE2859", "D2429E06B43E1B55AF5A3C69B1174E9D8D57D272265EEA30A46A879074E11140", "687B36843882F292A069CDDA016BE638FBC725816331618D96FE38B0490972D7", "DB5296D85BE3EA15606CF8ADB978E031DCEA9F2E803518A6A24F89455CE995E0"}
	for i, shape := range a.Shapes {
		hash := sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))
		if shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.SHA != hashes[i] || fmt.Sprintf("%X", hash) != hashes[i] {
			t.Fatal("original access leaf IL identity differs", shape.Method)
		}
	}
	methodCounts := map[string]int{}
	errorsCount, faultCount, catches := 0, 0, 0
	for _, c := range receipt.Cases {
		methodCounts[c.Input.Method.String()]++
		if c.Error != nil {
			errorsCount++
		}
		if len(c.Input.Failure) > 0 {
			faultCount++
		}
		catches += c.CatchCalls
		t.Run(c.Name, func(t *testing.T) { bbsAccessOriginalReplay(t, c, culture) })
	}
	if !reflect.DeepEqual(methodCounts, map[string]int{"isAllowUA": 35, "isAllowIP": 26, "IPToNum": 18, "isHasReply": 30}) || errorsCount != 19 || faultCount != 11 || catches != 11 {
		t.Fatal("original access leaves exact 109 outcome partition differs", methodCounts, errorsCount, faultCount, catches)
	}
}

func bbsAccessOriginalReplay(t *testing.T, c bbsAccessOriginalCase, culture WAPCultureSteps) {
	t.Helper()
	in := c.Input
	inputBefore, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var events []bbsAccessOriginalEvent
	record := func(stage string, details any) {
		raw, err := json.Marshal(details)
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, bbsAccessOriginalEvent{Stage: stage, Details: raw})
	}
	configCalls, queryCalls, parseCalls, lowerCalls, indexCalls, catchCalls, faults := 0, 0, 0, 0, 0, 0, 0
	connectionCalls, connectionBegins, connectionEnds, queryProviderCalls := 0, 0, 0, 0
	connection := &struct{ Name legacy.Text }{legacy.TextFromString("fixture-connection-not-a-live-DSN")}
	data := bbsAccessOriginalDataset(in)
	p := WAPBBSAccessSteps{IndexOf: culture.IndexOf}
	p.Config = func(name legacy.Text) (legacy.Text, error) {
		expected := "KL_Allow_IP"
		if textEqual(in.Method, "isAllowUA") {
			expected = "KL_Allow_UA"
		}
		if !textEqual(name, expected) {
			t.Fatal("wrong original config key", name.String())
		}
		return in.Config, nil
	}
	p.Connection = func() (any, error) { connectionCalls++; return connection, nil }
	p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (*WAPBBSReplyDataset, error) {
		queryProviderCalls++
		if owner != connection || command != 1 {
			t.Fatal("HasReply lost original saved connection/CommandType.Text")
		}
		return data, nil
	}
	p.Observe = func(e *WAPBBSAccessEvent) error {
		switch e.Stage {
		case "connection":
			connectionBegins++
			if len(events) != 0 || parseCalls != 0 {
				t.Fatal("original _ConnStr read moved after query argument parsing")
			}
			return nil
		case "config":
			configCalls++
			record(e.Stage, map[string]any{"name": e.Args[0], "ordinal": configCalls})
		case "lower":
			lowerCalls++
			record(e.Stage, map[string]any{"source": e.Args[0], "ordinal": lowerCalls})
		case "index":
			indexCalls++
			record(e.Stage, map[string]any{"source": e.Args[0], "value": e.Args[1], "ordinal": indexCalls})
		case "parse":
			parseCalls++
			record(e.Stage, map[string]any{"source": e.Args[0], "ordinal": parseCalls})
		case "split":
			record(e.Stage, map[string]any{"source": e.Args[0], "separators": []uint16{e.Args[1].(uint16)}})
		case "query":
			queryCalls++
			if e.Args[0] != connection {
				t.Fatal("original query receiver changed")
			}
			record(e.Stage, map[string]any{"connection": connection.Name, "command_type": e.Args[1], "command": e.Args[2], "parameters_null": true, "parameters": 0, "ordinal": queryCalls})
		case "native-entry":
			record(e.Stage, map[string]any{"method": e.Method, "value": e.Args[0]})
		case "native-return":
			kind, result := "bool", e.Value
			if number, ok := e.Value.(int64); ok {
				kind, result = "int64", strconv.FormatInt(number, 10)
			}
			record(e.Stage, map[string]any{"method": e.Method, "kind": kind, "result": result})
		case "native-catch":
			catchCalls++
			record(e.Stage, map[string]any{"method": e.Method, "original_offset": e.Offset, "cause": bbsAccessOriginalCause(t, e.Args[0].(error))})
		default:
			t.Fatal("unmapped original leaf operation", e.Stage)
		}
		if in.Failure.String() == e.Stage {
			faults++
			if faults == in.FailureOrdinal {
				return &bbsAccessOriginalFault{Stage: e.Stage}
			}
		}
		return nil
	}
	p.AfterOperation = func(e *WAPBBSAccessEvent) error {
		if !e.Completed {
			t.Fatal("original leaf operation completed before its action")
		}
		switch e.Stage {
		case "connection":
			connectionEnds++
			if e.Value != connection {
				t.Fatal("original connection getter value lost")
			}
		case "parse":
			record(e.Stage+"-completed", map[string]any{"result": strconv.FormatInt(e.Value.(int64), 10)})
		case "query":
			if e.Value.(*WAPBBSReplyDataset) != data {
				t.Fatal("original query DataSet identity changed")
			}
			record(e.Stage+"-completed", map[string]any{"result": bbsAccessOriginalDataShape(t, e.Value.(*WAPBBSReplyDataset))})
		case "config", "lower", "index", "split":
			record(e.Stage+"-completed", map[string]any{"result": e.Value})
		default:
			t.Fatal("unmapped original completed operation", e.Stage)
		}
		return nil
	}
	// Lower, Split and Parse remain nil: real production pure-Go CLR models,
	// not fixture-produced numeric/search/string results, perform all work.
	var result any
	switch in.Method.String() {
	case "isAllowUA":
		result, err = IsWAPBBSAllowUA(in.Value, p)
	case "isAllowIP":
		result, err = IsWAPBBSAllowIP(in.Value, p)
	case "IPToNum":
		result, err = WAPBBSIPToNum(in.Value, p)
	case "isHasReply":
		result, err = IsWAPBBSHasReply(in.SiteID, in.UserID, in.BBSID, p)
	default:
		t.Fatal("unmapped original access method", in.Method.String())
	}
	var text, resultType *string
	if err == nil {
		value, kind := fmt.Sprint(result), "System.Boolean"
		if _, ok := result.(int64); ok {
			kind = "System.Int64"
		}
		text, resultType = &value, &kind
	}
	viewPreludeEqual(t, text, c.Result, "original access result")
	viewPreludeEqual(t, resultType, c.ResultType, "original access result CLR type")
	viewPreludeEqual(t, bbsAccessOriginalCause(t, err), c.Error, "original access CLR error chain")
	viewPreludeEqual(t, events, c.Events, "complete original 109 access operation/catch/return traces")
	if configCalls != c.ConfigCalls || queryCalls != c.QueryCalls || parseCalls != c.ParseCalls || lowerCalls != c.LowerCalls || indexCalls != c.IndexCalls || catchCalls != c.CatchCalls || faults != c.FaultHits {
		t.Fatal("original access per-case full call accounting differs", configCalls, queryCalls, parseCalls, lowerCalls, indexCalls, catchCalls, faults)
	}
	wantConnection := 0
	if textEqual(in.Method, "isHasReply") && !textEqual(in.UserID, "0") {
		wantConnection = 1
	}
	wantQueryProvider := c.QueryCalls
	if textEqual(in.Failure, "query") {
		wantQueryProvider = 0
	}
	if connectionCalls != wantConnection || connectionBegins != wantConnection || connectionEnds != wantConnection || queryProviderCalls != wantQueryProvider {
		t.Fatal("original connection/provider lazy boundary differs")
	}
	inputAfter, err := json.Marshal(in)
	if err != nil || !reflect.DeepEqual(inputBefore, inputAfter) {
		t.Fatal("original access input UTF16/null snapshot was mutated", err)
	}
}

func TestWAPBBSAccessLeavesOriginalLazyBinding(t *testing.T) {
	if value, err := IsWAPBBSAllowUA(nil, WAPBBSAccessSteps{}); !value || err != nil {
		t.Fatal("original null UA required unused dependencies", value, err)
	}
	if value, err := IsWAPBBSAllowIP(nil, WAPBBSAccessSteps{}); !value || err != nil {
		t.Fatal("original null IP required unused dependencies", value, err)
	}
	if value, err := IsWAPBBSHasReply(nil, legacy.TextFromString("0"), nil, WAPBBSAccessSteps{}); value || err != nil {
		t.Fatal("original literal guest required an unused query", value, err)
	}
	p := WAPBBSAccessSteps{Config: func(legacy.Text) (legacy.Text, error) { return nil, nil }}
	if value, err := IsWAPBBSAllowUA(legacy.Text{}, p); !value || err != nil {
		t.Fatal("original empty UA required lowercase/index dependencies", value, err)
	}
	if _, err := IsWAPBBSAllowUA(legacy.TextFromString("desktop"), p); !errors.Is(err, ErrWAPBBSAccessPending) {
		t.Fatal("missing Go culture adapter became an original allow/deny result", err)
	}
	pending := wapBBSAccessPending("controlled split adapter")
	p.Split = func(legacy.Text, uint16) ([]legacy.Text, error) { return nil, pending }
	if _, err := WAPBBSIPToNum(legacy.TextFromString("192.0.2.1"), p); err != pending {
		t.Fatal("missing Go split adapter was swallowed by original IPToNum catch", err)
	}
	parseCalls := 0
	p = WAPBBSAccessSteps{ParseInt64: func(value legacy.Text) (int64, error) { parseCalls++; return legacy.ParseCLRInt64ZhCN(value) }}
	if _, err := IsWAPBBSHasReply(nil, legacy.TextFromString("bad"), nil, p); !errors.Is(err, ErrWAPBBSAccessPending) || parseCalls != 0 {
		t.Fatal("original _ConnStr order moved behind user parsing", err, parseCalls)
	}
	first, second := new(int), new(int)
	owner := first
	p.Connection = func() (any, error) { return owner, nil }
	p.ParseInt64 = func(value legacy.Text) (int64, error) { owner = second; return legacy.ParseCLRInt64ZhCN(value) }
	p.ExecuteDataset = func(saved any, command int32, sql legacy.Text) (*WAPBBSReplyDataset, error) {
		if saved != first || owner != second || command != 1 {
			t.Fatal("HasReply reread its connection after argument parsing")
		}
		return NewWAPCounterDataset(nil), nil
	}
	if value, err := IsWAPBBSHasReply(nil, legacy.TextFromString("23"), legacy.TextFromString("101"), p); value || err != nil {
		t.Fatal("saved original query connection boundary changed", value, err)
	}
}
