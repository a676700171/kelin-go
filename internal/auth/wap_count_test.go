package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Filled only from the coordinator's first actual Framework generation.
const wapCountFixtureSHA256 = "A57044BDB4E5DCDCEE74C0F41424FC9F017E0B6ABBF99A3E0DB916E188CF9921"

type wapCountCase struct {
	Name         string                `json:"name"`
	FailAt       string                `json:"fail_at"`
	Mutation     string                `json:"mutation"`
	Kind         legacy.Text           `json:"kind"`
	Site         legacy.Text           `json:"site"`
	Connection   legacy.Text           `json:"connection"`
	NegativeSign legacy.Text           `json:"negative_sign"`
	Result       legacy.Text           `json:"result"`
	Exception    *wapAllCountException `json:"exception"`
	Events       []wapAllCountEvent    `json:"events"`
	Before       json.RawMessage       `json:"before"`
	After        json.RawMessage       `json:"after"`
}

func loadWAPCountFixture(t *testing.T) []wapCountCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_count.json")
	if err != nil || wapCountFixtureSHA256 == "" || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapCountFixtureSHA256 {
		t.Fatal("original GetCount evidence has not been generated and pinned, or changed", err)
	}
	var f struct {
		Assembly     string         `json:"assembly_sha256"`
		IL           string         `json:"method_il_sha256"`
		Instructions int            `json:"instructions"`
		Derived      int            `json:"derived_instructions"`
		Handlers     int            `json:"exception_handlers"`
		Cctor        int            `json:"isolated_cctor_instructions"`
		Source       bool           `json:"source_provider"`
		Base         int            `json:"base_cases"`
		Failures     int            `json:"failure_cases"`
		DataCalls    int            `json:"data_calls"`
		StringCalls  int            `json:"string_calls"`
		Fields       int            `json:"fields"`
		Cases        []wapCountCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		f.IL != "FFD1FD87937F7786764B5C5451C715DE3FEB89DCB517D0A81FCA27B91842BBE9" || f.Instructions != 218 || f.Derived != 219 || f.Handlers != 0 || f.Cctor != 56 ||
		f.Source || f.Base != 314 || f.Failures != 60 || f.DataCalls != 35 || f.StringCalls != 6 || f.Fields != 1 || len(f.Cases) != 374 {
		t.Fatal("incomplete original GetCount evidence", err)
	}
	seen := map[string]bool{}
	for _, c := range f.Cases {
		if seen[c.Name] || len(c.Events) == 0 || !json.Valid(c.Before) || !json.Valid(c.After) {
			t.Fatal("invalid original GetCount state", c.Name)
		}
		seen[c.Name] = true
	}
	return f.Cases
}

// The original Framework decides DataTable lookup, culture, mutations and
// errors. This replay checks leaf scheduling, arguments and reference identity.
func TestWAPCountOriginalReachedBoundaries(t *testing.T) {
	for _, c := range loadWAPCountFixture(t) {
		t.Run(c.Name, func(t *testing.T) {
			cursor, tablesCalls, tableCalls, rowsCalls := 0, 0, 0, 0
			refs := map[int]*wapAllCountValue{}
			describe := func(value any) wapAllCountValue {
				switch v := value.(type) {
				case nil:
					return wapAllCountValue{Kind: "null"}
				case *wapAllCountValue:
					if v.ID != 0 && refs[v.ID] != v {
						t.Fatal("opaque CLR reference changed")
					}
					return *v
				case legacy.Text:
					return wapAllCountValue{Kind: "System.String", Text: v}
				case int32:
					return wapAllCountValue{Kind: "System.Int32", Scalar: strconv.FormatInt(int64(v), 10)}
				default:
					t.Fatalf("unexpected GetCount argument %T", value)
					return wapAllCountValue{}
				}
			}
			boundary := func(stage string, args ...any) (any, error) {
				t.Helper()
				actual := make([]wapAllCountValue, len(args))
				for n, arg := range args {
					actual[n] = describe(arg)
				}
				if cursor >= len(c.Events) || c.Events[cursor].Stage != stage || c.Events[cursor].Phase != "begin" || !reflect.DeepEqual(actual, c.Events[cursor].Args) {
					t.Fatalf("original GetCount boundary %d differs: %s %#v", cursor, stage, actual)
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
					t.Fatal("missing original successful value", stage)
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
					if previous := refs[value.ID]; previous != nil {
						if !reflect.DeepEqual(*previous, *value) {
							t.Fatal("original reference changed kind")
						}
						return previous, nil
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
			p := WAPCountSteps{
				Connection: func() (any, error) { return boundary("connection") },
				ExecuteDataset: func(owner any, command int32, source legacy.Text) (any, error) {
					return boundary("execute", owner, command, source)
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
						t.Fatal("DataRow Count was not Int32")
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
						t.Fatal("Object.ToString was not String/null")
					}
					return v.Text, nil
				},
			}
			result, err := GetWAPCount(c.Kind, c.Site, p)
			if !reflect.DeepEqual(result, c.Result) || cursor != len(c.Events) || (c.Exception == nil && err != nil) || (c.Exception != nil && err != c.Exception) {
				t.Fatalf("original GetCount leaf differs: result=%v err=%v events=%d/%d", result, err, cursor, len(c.Events))
			}
		})
	}
}
