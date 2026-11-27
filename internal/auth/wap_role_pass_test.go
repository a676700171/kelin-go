package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type rolePassEvent struct {
	Stage      string      `json:"stage"`
	Connection legacy.Text `json:"connection"`
	SQL        legacy.Text `json:"sql"`
	Command    int         `json:"command"`
	Count      *int32      `json:"count"`
	Completed  bool        `json:"completed"`
}

type rolePassSnapshot struct {
	Connection  legacy.Text `json:"connection"`
	Instance    legacy.Text `json:"instance"`
	DatasetRows []int       `json:"dataset_rows"`
	CellCalls   []int       `json:"cell_calls"`
}

type rolePassOracleCase struct {
	Name       string      `json:"name"`
	User       legacy.Text `json:"user"`
	Class      legacy.Text `json:"class"`
	Connection legacy.Text `json:"connection"`
	Instance   legacy.Text `json:"instance"`
	Profile    int         `json:"profile"`
	FailAt     string      `json:"fail_at"`
	Mutation   string      `json:"mutation"`
	Result     *bool       `json:"result"`
	Exception  *struct {
		Type string `json:"type"`
	} `json:"exception"`
	Events []rolePassEvent  `json:"events"`
	Before rolePassSnapshot `json:"before"`
	After  rolePassSnapshot `json:"after"`
}

type rolePassRows struct{ count int32 }
type rolePassTable struct{ rows *rolePassRows }
type rolePassTables struct{ tables []*rolePassTable }
type rolePassData struct{ tables *rolePassTables }

func newRolePassData(profile int) *rolePassData {
	if profile == 0 {
		return nil
	}
	data := &rolePassData{tables: &rolePassTables{}}
	if profile == 1 {
		return data
	}
	count := int32(1)
	if profile == 2 || profile == 6 {
		count = 0
	} else if profile == 5 {
		count = 2
	}
	data.tables.tables = append(data.tables.tables, &rolePassTable{rows: &rolePassRows{count}})
	if profile == 6 {
		data.tables.tables = append(data.tables.tables, &rolePassTable{rows: &rolePassRows{1}})
	} else if profile == 8 {
		data.tables.tables = append(data.tables.tables, &rolePassTable{rows: &rolePassRows{0}})
	}
	return data
}

func TestWAPRolePassAgainstCompleteOriginal(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_role_pass.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "475ADB2FBF8673A4A77206847A3AC6F056BE50F152AAB1539978EFA35A64D0F0" {
		t.Fatal("original RolePass capture hash changed")
	}
	var fixture struct {
		Assembly          string `json:"assembly_sha256"`
		ILHash            string `json:"method_il_sha256"`
		Instructions      int    `json:"instructions"`
		Derived           int    `json:"derived_instructions"`
		ExceptionHandlers int    `json:"exception_handlers"`
		Fields            int    `json:"fields"`
		DataCalls         int    `json:"data_calls"`
		StringCalls       int    `json:"string_calls"`
		Cctor             struct {
			Instructions int    `json:"instructions"`
			Hash         string `json:"il_sha256"`
			Executed     bool   `json:"executed"`
		} `json:"cctor_audit"`
		Cases []rolePassOracleCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.ILHash != "7B03830CF868E2400CC91657652192463F6574C4A56DD2F0E86D9074C561656D" || fixture.Instructions != 157 || fixture.Derived != 158 || fixture.ExceptionHandlers != 0 || fixture.Fields != 1 || fixture.DataCalls != 5 || fixture.StringCalls != 5 || fixture.Cctor.Instructions != 56 || fixture.Cctor.Hash != "EC632ACA0A10E3B50B9D4167CEF95A04B72432C8CF07BC20EDCA94D04290ED43" || fixture.Cctor.Executed || len(fixture.Cases) != 592 {
		t.Fatal("complete original RolePass/uncctor evidence is incomplete")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			data := newRolePassData(c.Profile)
			connection, instance := c.Connection, c.Instance
			cellCalls := []int{}
			if c.Profile == 7 {
				cellCalls = []int{0}
			}
			snapshot := func() rolePassSnapshot {
				var counts []int
				if data != nil {
					counts = []int{}
					for _, table := range data.tables.tables {
						counts = append(counts, int(table.rows.count))
					}
				}
				return rolePassSnapshot{connection, instance, counts, cellCalls}
			}
			if !reflect.DeepEqual(snapshot(), c.Before) {
				t.Fatal("fixture profile construction differs")
			}
			var events []rolePassEvent
			mutated := false
			end := func(e *rolePassEvent) {
				e.Completed = true
				if mutated {
					return
				}
				apply := c.Mutation == "connection-after-read" && e.Stage == "connection" || c.Mutation == "instance-after-read" && e.Stage == "connection" || (c.Mutation == "connection-after-execute" || c.Mutation == "dataset-after-execute") && e.Stage == "execute" || (c.Mutation == "tables-after-tables" || c.Mutation == "replace-table-after-tables") && e.Stage == "tables" || c.Mutation == "tables-after-table" && e.Stage == "table" || (c.Mutation == "rows-after-rows" || c.Mutation == "replace-table-after-rows") && e.Stage == "rows" || c.Mutation == "rows-after-count" && e.Stage == "count"
				if !apply {
					return
				}
				mutated = true
				switch c.Mutation {
				case "connection-after-read", "connection-after-execute":
					connection = legacy.TextFromString("changed-owner")
				case "instance-after-read":
					instance = legacy.TextFromString("changed-instance")
				case "dataset-after-execute":
					data = newRolePassData(1)
				case "tables-after-tables", "tables-after-table":
					data.tables.tables = nil
				case "replace-table-after-tables", "replace-table-after-rows":
					data.tables.tables = []*rolePassTable{{rows: &rolePassRows{0}}}
				case "rows-after-rows", "rows-after-count":
					data.tables.tables[0].rows.count = 0
				}
			}
			stop := errors.New("controlled original reached failure")
			indexError := errors.New("original DataTableCollection index error")
			begin := func(stage string) (*rolePassEvent, error) {
				events = append(events, rolePassEvent{Stage: stage})
				e := &events[len(events)-1]
				if c.FailAt == stage {
					return e, stop
				}
				return e, nil
			}
			p := WAPRolePassSteps{
				Connection: func() (any, error) {
					value := connection
					e, err := begin("connection")
					e.Connection = value
					if err == nil {
						end(e)
					}
					return value, err
				},
				ExecuteDataset: func(owner any, command int32, source legacy.Text) (any, error) {
					e, err := begin("execute")
					e.Connection, e.Command, e.SQL = owner.(legacy.Text), int(command), source
					value := data
					if err == nil {
						end(e)
					}
					if value == nil {
						return nil, err
					}
					return value, err
				},
				Tables: func(value any) (any, error) {
					e, err := begin("tables")
					result := value.(*rolePassData).tables
					if err == nil {
						end(e)
					}
					return result, err
				},
				Table: func(value any, index int32) (any, error) {
					e, err := begin("table")
					if err != nil {
						return nil, err
					}
					tables := value.(*rolePassTables).tables
					if index != 0 {
						t.Fatal("original helper changed its table index")
					}
					if len(tables) == 0 {
						return nil, indexError
					}
					result := tables[0]
					end(e)
					return result, nil
				},
				Rows: func(value any) (any, error) {
					e, err := begin("rows")
					result := value.(*rolePassTable).rows
					if err == nil {
						end(e)
					}
					return result, err
				},
				Count: func(value any) (int32, error) {
					e, err := begin("count")
					if err != nil {
						return 0, err
					}
					result := value.(*rolePassRows).count
					e.Count = &result
					end(e)
					return result, nil
				},
			}
			result, err := IsWAPUserRightPASS(c.User, c.Class, p)
			if c.Exception == nil {
				if err != nil || c.Result == nil || result != *c.Result {
					t.Fatal("original result differs", result, err)
				}
			} else {
				want := stop
				if c.Exception.Type == "System.IndexOutOfRangeException" {
					want = indexError
				} else if c.Exception.Type != "LegacyWapRolePassOracle+ProbeException" {
					t.Fatal("unrecognized original exception", c.Exception.Type)
				}
				if !errors.Is(err, want) || c.Result != nil {
					t.Fatal("original reached exception was lost", err)
				}
			}
			if len(events) == 0 {
				events = []rolePassEvent{}
			}
			if !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(snapshot(), c.After) {
				t.Fatalf("original exact events/mutations differ: events=%+v expected=%+v after=%+v expectedAfter=%+v", events, c.Events, snapshot(), c.After)
			}
		})
	}
}

func TestWAPRolePassMissingReachedDependencies(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		user, class legacy.Text
		result      bool
	}{
		{nil, text(""), true}, {nil, text("0"), true}, {text("0"), nil, false}, {text(""), text("7"), false},
	} {
		if got, err := IsWAPUserRightPASS(c.user, c.class, WAPRolePassSteps{}); err != nil || got != c.result {
			t.Fatal("original shortcut reached a dependency", got, err)
		}
	}
	for reached := 0; reached < 6; reached++ {
		p := WAPRolePassSteps{}
		if reached > 0 {
			p.Connection = func() (any, error) { return nil, nil }
		}
		if reached > 1 {
			p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return &rolePassData{}, nil }
		}
		if reached > 2 {
			p.Tables = func(any) (any, error) { return nil, nil }
		}
		if reached > 3 {
			p.Table = func(any, int32) (any, error) { return nil, nil }
		}
		if reached > 4 {
			p.Rows = func(any) (any, error) { return nil, nil }
		}
		if _, err := IsWAPUserRightPASS(nil, nil, p); !errors.Is(err, ErrWAPRolePassPending) {
			t.Fatal("missing reached dependency fabricated a permission result", reached, err)
		}
	}
	p := WAPRolePassSteps{Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(any, int32, legacy.Text) (any, error) { return nil, nil }}
	if got, err := IsWAPUserRightPASS(nil, nil, p); err != nil || got {
		t.Fatal("original null Dataset should not reach Tables", got, err)
	}
}
