package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type wapAllCountValue struct {
	Kind   string      `json:"kind"`
	ID     int         `json:"id"`
	Text   legacy.Text `json:"text"`
	Scalar string      `json:"scalar"`
}

type wapAllCountEvent struct {
	Stage string             `json:"stage"`
	Phase string             `json:"phase"`
	Args  []wapAllCountValue `json:"args"`
	Value *wapAllCountValue  `json:"value"`
}

type wapAllCountException struct {
	Type    string                `json:"type"`
	Message string                `json:"message"`
	Inner   *wapAllCountException `json:"inner"`
}

func (e *wapAllCountException) Error() string   { return e.Message }
func (e *wapAllCountException) CLRType() string { return e.Type }

type wapAllCountCase struct {
	Name      string                `json:"name"`
	FailAt    string                `json:"fail_at"`
	Mutation  string                `json:"mutation"`
	Result    legacy.Text           `json:"result"`
	Exception *wapAllCountException `json:"exception"`
	Events    []wapAllCountEvent    `json:"events"`
	Before    json.RawMessage       `json:"before"`
	After     json.RawMessage       `json:"after"`
}

type wapAllCountFixture struct {
	AssemblySHA256            string            `json:"assembly_sha256"`
	MethodILSHA256            string            `json:"method_il_sha256"`
	Instructions              int               `json:"instructions"`
	DerivedInstructions       int               `json:"derived_instructions"`
	ExceptionHandlers         int               `json:"exception_handlers"`
	IsolatedCctorInstructions int               `json:"isolated_cctor_instructions"`
	BaseCases                 int               `json:"base_cases"`
	FailureCases              int               `json:"failure_cases"`
	SQL                       legacy.Text       `json:"sql"`
	Cases                     []wapAllCountCase `json:"cases"`
}

func loadWAPAllCountFixture(t *testing.T) wapAllCountFixture {
	t.Helper()
	// Lock the coordinator's first actual Framework generation, not a placeholder.
	raw, err := os.ReadFile("testdata/csharp_wap_all_count.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "87BB53F978E6E533E85BD9C7ED7316C6F73648C58F7098ACD77DF82CB9E6607F" {
		t.Fatal("original GetAllCount evidence is missing or changed", err)
	}
	var fixture wapAllCountFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		fixture.Instructions != 79 || fixture.DerivedInstructions != 80 || fixture.ExceptionHandlers != 0 ||
		fixture.IsolatedCctorInstructions != 56 || fixture.BaseCases != 42 || fixture.FailureCases != 12 || len(fixture.Cases) != 54 ||
		!reflect.DeepEqual(fixture.SQL, legacy.TextFromString("select  sum(vtotal) as mm  from vcount")) {
		t.Fatal("incomplete original GetAllCount scope")
	}
	ilHash, err := hex.DecodeString(fixture.MethodILSHA256)
	if err != nil || len(ilHash) != sha256.Size {
		t.Fatal("original GetAllCount IL fingerprint is missing")
	}
	seen := map[string]bool{}
	for _, c := range fixture.Cases {
		if seen[c.Name] || len(c.Events) == 0 || !json.Valid(c.Before) || !json.Valid(c.After) {
			t.Fatal("invalid GetAllCount state", c.Name)
		}
		seen[c.Name] = true
	}
	for _, name := range []string{"null-dataset", "zero-tables", "zero-rows", "missing-mm-empty", "missing-mm-row", "dbnull", "assigned-null", "connection-null", "connection-empty", "custom-null", "custom-throw", "column-ambiguous-False", "column-ambiguous-True", "column-exact-wins", "mutation-tables-after-first", "mutation-rows-after-count", "mutation-replace-after-count", "mutation-row-after-cell", "mutation-failure-connection", "mutation-failure-count"} {
		if !seen[name] {
			t.Fatal("missing original GetAllCount boundary", name)
		}
	}
	return fixture
}

// Real CLR accessors decide lookup/DBNull/ToString outcomes in the fixture.
// These opaque adapters replay those outcomes and check only Go leaf scheduling,
// argument/object identity and error propagation, not a new Go DataSet engine.
func TestWAPAllCountOriginalDataSetBoundaries(t *testing.T) {
	fixture := loadWAPAllCountFixture(t)
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			cursor, tablesCalls, tableCalls, rowsCalls := 0, 0, 0, 0
			refs := map[int]*wapAllCountValue{}
			describe := func(value any) wapAllCountValue {
				switch v := value.(type) {
				case nil:
					return wapAllCountValue{Kind: "null"}
				case *wapAllCountValue:
					if v.ID != 0 && refs[v.ID] != v {
						t.Fatal("opaque reference identity changed", v)
					}
					return *v
				case legacy.Text:
					return wapAllCountValue{Kind: "System.String", Text: v}
				case int32:
					return wapAllCountValue{Kind: "System.Int32", Scalar: strconv.FormatInt(int64(v), 10)}
				default:
					t.Fatalf("unexpected leaf argument %T", value)
					return wapAllCountValue{}
				}
			}
			boundary := func(stage string, args ...any) (any, error) {
				t.Helper()
				actual := make([]wapAllCountValue, len(args))
				for i, arg := range args {
					actual[i] = describe(arg)
				}
				if cursor >= len(c.Events) || c.Events[cursor].Stage != stage || c.Events[cursor].Phase != "begin" || !reflect.DeepEqual(c.Events[cursor].Args, actual) {
					t.Fatalf("original boundary %d differs: %s args=%#v", cursor, stage, actual)
				}
				cursor++
				if cursor >= len(c.Events) || c.Events[cursor].Stage != stage || c.Events[cursor].Phase != "end" {
					if cursor != len(c.Events) || c.Exception == nil {
						t.Fatal("invalid original failed boundary", stage)
					}
					return nil, c.Exception
				}
				value := c.Events[cursor].Value
				cursor++
				if value == nil {
					t.Fatal("missing original successful boundary value", stage)
				}
				if c.FailAt == stage {
					if c.Exception == nil || cursor != len(c.Events) {
						t.Fatal("invalid original injected failure", stage)
					}
					return nil, c.Exception
				}
				if value.Kind == "null" {
					return nil, nil
				}
				if value.ID != 0 {
					if existing := refs[value.ID]; existing != nil {
						if !reflect.DeepEqual(*existing, *value) {
							t.Fatal("original object identity changed kind", value)
						}
						return existing, nil
					}
					refs[value.ID] = value
				}
				return value, nil
			}
			stage := func(kind string, calls *int) string {
				*calls = *calls + 1
				if *calls == 1 {
					return kind + "-count"
				}
				return kind + "-read"
			}
			p := WAPAllCountSteps{
				Connection: func() (any, error) { return boundary("connection") },
				ExecuteDataset: func(conn any, command int32, sql legacy.Text) (any, error) {
					return boundary("execute", conn, command, sql)
				},
				Tables: func(data any) (any, error) { return boundary(stage("tables", &tablesCalls), data) },
				Table: func(tables any, index int32) (any, error) {
					return boundary(stage("table", &tableCalls), tables, index)
				},
				Rows: func(table any) (any, error) { return boundary(stage("rows", &rowsCalls), table) },
				Count: func(rows any) (int32, error) {
					value, err := boundary("count", rows)
					if err != nil {
						return 0, err
					}
					v := value.(*wapAllCountValue)
					if v.Kind != "System.Int32" {
						t.Fatal("row Count did not return Int32")
					}
					n, err := strconv.ParseInt(v.Scalar, 10, 32)
					if err != nil {
						t.Fatal(err)
					}
					return int32(n), nil
				},
				Row:  func(rows any, index int32) (any, error) { return boundary("row", rows, index) },
				Cell: func(row any, name legacy.Text) (any, error) { return boundary("cell", row, name) },
				ToString: func(cell any) (legacy.Text, error) {
					value, err := boundary("to-string", cell)
					if err != nil || value == nil {
						return nil, err
					}
					v := value.(*wapAllCountValue)
					if v.Kind != "System.String" {
						t.Fatal("Object.ToString did not return String/null")
					}
					return v.Text, nil
				},
			}
			result, err := GetWAPAllCount(p)
			if !reflect.DeepEqual(result, c.Result) || cursor != len(c.Events) || (c.Exception == nil && err != nil) || (c.Exception != nil && err != c.Exception) {
				t.Fatalf("original leaf differs: result=%v err=%v events=%d/%d", result, err, cursor, len(c.Events))
			}
		})
	}
}

func TestWAPAllCountReachedDependencies(t *testing.T) {
	if _, err := GetWAPAllCount(WAPAllCountSteps{}); !errors.Is(err, ErrWAPAllCountPending) {
		t.Fatal("missing connection was not pending", err)
	}
	reads := 0
	p := WAPAllCountSteps{Connection: func() (any, error) { reads++; return nil, nil }}
	if _, err := GetWAPAllCount(p); !errors.Is(err, ErrWAPAllCountPending) || reads != 1 {
		t.Fatal("query precheck moved before the connection read", reads, err)
	}
	p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return nil, nil }
	if result, err := GetWAPAllCount(p); err != nil || !reflect.DeepEqual(result, legacy.TextFromString("0")) {
		t.Fatal("null dataset reached unused data adapters", result, err)
	}
	ref := &struct{ Name string }{"dataset"}
	p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return ref, nil }
	if _, err := GetWAPAllCount(p); !errors.Is(err, ErrWAPAllCountPending) {
		t.Fatal("non-null dataset skipped missing Tables", err)
	}
	p.Tables = func(any) (any, error) { return ref, nil }
	p.Table = func(any, int32) (any, error) { return ref, nil }
	p.Rows = func(any) (any, error) { return ref, nil }
	p.Count = func(any) (int32, error) { return 0, nil }
	if result, err := GetWAPAllCount(p); err != nil || !reflect.DeepEqual(result, legacy.TextFromString("0")) {
		t.Fatal("zero rows reached unused Row/Cell/ToString", result, err)
	}
	failure := errors.New("connection boundary failed")
	p.Connection = func() (any, error) { return nil, failure }
	called := false
	p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { called = true; return nil, nil }
	if result, err := GetWAPAllCount(p); result != nil || err != failure || called {
		t.Fatal("connection error was wrapped, swallowed, or continued", result, err, called)
	}
}

func TestWAPAllCountRepeatedReadsAndDelayedToString(t *testing.T) {
	type object struct{ Name string }
	data, tables := &object{"data"}, &object{"tables"}
	firstTable, nextTable := &object{"first-table"}, &object{"next-table"}
	firstRows, nextRows := &object{"first-rows"}, &object{"next-rows"}
	row, loadedCell, changedCell := &object{"row"}, &object{"loaded-cell"}, &object{"changed-cell"}
	activeTable, storedCell := firstTable, loadedCell
	tablesReads, tableReads, rowsReads, stringCalls := 0, 0, 0, 0
	p := WAPAllCountSteps{
		Connection:     func() (any, error) { return &object{"owner"}, nil },
		ExecuteDataset: func(any, int32, legacy.Text) (any, error) { return data, nil },
		Tables: func(v any) (any, error) {
			if v != data {
				t.Fatal("DataSet reference changed")
			}
			tablesReads++
			return tables, nil
		},
		Table: func(v any, index int32) (any, error) {
			if v != tables || index != 0 {
				t.Fatal("table reference/index changed")
			}
			tableReads++
			return activeTable, nil
		},
		Rows: func(v any) (any, error) {
			rowsReads++
			if v == firstTable {
				return firstRows, nil
			}
			if v != nextTable {
				t.Fatal("unexpected table reference")
			}
			return nextRows, nil
		},
		Count: func(v any) (int32, error) {
			if v != firstRows {
				t.Fatal("count did not use first row collection")
			}
			activeTable = nextTable
			return 1, nil
		},
		Row: func(v any, index int32) (any, error) {
			if v != nextRows || index != 0 {
				t.Fatal("row used cached collections")
			}
			return row, nil
		},
		Cell: func(v any, name legacy.Text) (any, error) {
			if v != row || !reflect.DeepEqual(name, legacy.TextFromString("mm")) {
				t.Fatal("cell reference/name changed")
			}
			old := storedCell
			storedCell = changedCell
			return old, nil
		},
		ToString: func(v any) (legacy.Text, error) {
			stringCalls++
			if v != loadedCell {
				t.Fatal("ToString re-read or replaced the loaded cell")
			}
			return nil, nil
		},
	}
	result, err := GetWAPAllCount(p)
	if err != nil || result != nil || tablesReads != 2 || tableReads != 2 || rowsReads != 2 || stringCalls != 1 || storedCell != changedCell {
		t.Fatal("repeated reads, legal null ToString, or residual mutation differs", result, err, tablesReads, tableReads, rowsReads, stringCalls)
	}
	activeTable, storedCell = firstTable, loadedCell
	tablesReads = 0
	failure := errors.New("second Tables failed")
	p.Tables = func(any) (any, error) {
		tablesReads++
		if tablesReads == 2 {
			return nil, failure
		}
		return tables, nil
	}
	stringCalls = 0
	result, err = GetWAPAllCount(p)
	if result != nil || err != failure || activeTable != nextTable || stringCalls != 0 {
		t.Fatal("second-read failure lost the prior mutation or continued", result, err, stringCalls)
	}
}
