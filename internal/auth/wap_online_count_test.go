package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Lock the first actual Framework generation; no environment or skip fallback.
const wapOnlineCountFixtureSHA256 = "BF7ACFAE82E6D24B610EB893D45A6299135F1AFA1C38C281D74584CA5E501FDE"

type wapOnlineCountCase struct {
	Name, FailAt, Mutation                       string
	Kind, Site, Connection, NegativeSign, Result legacy.Text
	Exception                                    *wapAllCountException
	Events                                       []wapAllCountEvent
	Before, After                                json.RawMessage
}

func loadWAPOnlineCountFixture(t *testing.T) []wapOnlineCountCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_online_count.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapOnlineCountFixtureSHA256 {
		t.Fatal("original OnlineCount fixture is missing or changed", err)
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		IL           string `json:"method_il_sha256"`
		Instructions int
		Derived      int  `json:"derived_instructions"`
		Handlers     int  `json:"exception_handlers"`
		Cctor        int  `json:"isolated_cctor_instructions"`
		Source       bool `json:"source_provider"`
		Base         int  `json:"base_cases"`
		Failures     int  `json:"failure_cases"`
		Cases        []struct {
			wapOnlineCountCase
			FailAt       string      `json:"fail_at"`
			NegativeSign legacy.Text `json:"negative_sign"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.IL) != 64 || fixture.Instructions != 137 || fixture.Derived != 138 || fixture.Handlers != 0 || fixture.Cctor != 56 || fixture.Source || fixture.Base != 124 || fixture.Failures != 12 || len(fixture.Cases) != 136 {
		t.Fatal("incomplete original OnlineCount evidence", err)
	}
	cases := make([]wapOnlineCountCase, len(fixture.Cases))
	for n, c := range fixture.Cases {
		c.wapOnlineCountCase.FailAt, c.wapOnlineCountCase.NegativeSign = c.FailAt, c.NegativeSign
		cases[n] = c.wapOnlineCountCase
	}
	return cases
}

// CLR DataSet access and culture decide the captured values. These opaque
// adapters prove leaf scheduling/arguments/reference reuse/error propagation,
// not a new Go DataTable engine or a SQL provider implementation.
func TestWAPOnlineCountOriginalReachedBoundaries(t *testing.T) {
	for _, c := range loadWAPOnlineCountFixture(t) {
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
					t.Fatalf("unexpected OnlineCount leaf argument %T", value)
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
					t.Fatalf("original OnlineCount boundary %d differs: %s %#v", cursor, stage, actual)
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
							t.Fatal("original reference kind changed")
						}
						return previous, nil
					}
					refs[value.ID] = value
				}
				return value, nil
			}
			stage := func(name string, calls *int) string {
				*calls = *calls + 1
				if *calls == 1 {
					return name + "-count"
				}
				return name + "-read"
			}
			p := WAPOnlineCountSteps{
				Connection: func() (any, error) { return boundary("connection") },
				ExecuteDataset: func(connection any, command int32, source legacy.Text) (any, error) {
					return boundary("execute", connection, command, source)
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
						t.Fatal("original Count did not return Int32")
					}
					n, err := strconv.ParseInt(v.Scalar, 10, 32)
					if err != nil {
						t.Fatal(err)
					}
					return int32(n), nil
				},
				Row:  func(rows any, index int32) (any, error) { return boundary("row", rows, index) },
				Cell: func(row any, index int32) (any, error) { return boundary("cell", row, index) },
				ToString: func(cell any) (legacy.Text, error) {
					value, err := boundary("to-string", cell)
					if err != nil || value == nil {
						return nil, err
					}
					v := value.(*wapAllCountValue)
					if v.Kind != "System.String" {
						t.Fatal("original ToString did not return String/null")
					}
					return v.Text, nil
				},
			}
			result, err := GetWAPOnlineCount(c.Kind, c.Site, p)
			if !reflect.DeepEqual(result, c.Result) || cursor != len(c.Events) || (c.Exception == nil && err != nil) || (c.Exception != nil && err != c.Exception) {
				t.Fatal("original OnlineCount leaf differs", result, c.Result, err, cursor, len(c.Events))
			}
		})
	}
}

func TestWAPOnlineCountSQLNullAndOrdinalBranches(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		kind, site legacy.Text
		want       string
	}{
		{nil, nil, "select  count(fid)  from fcount where  fuserid='' and classid="},
		{text(""), nil, "select  count(fid)  from fcount where  fuserid='' "},
		{text("0"), text("1000"), "select  count(fid)  from fcount where  fuserid='1000' "},
		{text("00"), text("x'y"), "select  count(fid)  from fcount where  fuserid='x'y' and classid=00"},
	} {
		if got := WAPOnlineCountSQL(c.kind, c.site); !reflect.DeepEqual(got, text(c.want)) {
			t.Fatal("null/empty/0 or raw original SQL concat was changed", got, c.want)
		}
	}
	if _, err := GetWAPOnlineCount(nil, nil, WAPOnlineCountSteps{}); !errors.Is(err, ErrWAPOnlineCountPending) {
		t.Fatal("missing reached connection was not pending", err)
	}
	p := WAPOnlineCountSteps{Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(any, int32, legacy.Text) (any, error) { return nil, nil }}
	if result, err := GetWAPOnlineCount(nil, nil, p); err != nil || !reflect.DeepEqual(result, text("0")) {
		t.Fatal("null DataSet reached unused data dependencies", result, err)
	}
}
