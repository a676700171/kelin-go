package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type styleOracleParameter struct {
	Name         string `json:"name"`
	SQLType      int    `json:"sql_type"`
	DeclaredSize int    `json:"declared_size"`
	Size         int    `json:"size"`
	Direction    int    `json:"direction"`
	Value        int64  `json:"value"`
	ValueType    string `json:"value_type"`
}
type styleOracleCommand struct {
	Connection  legacy.Text            `json:"connection"`
	CommandType int                    `json:"command_type"`
	SQL         legacy.Text            `json:"sql"`
	Parameters  []styleOracleParameter `json:"parameters"`
}
type styleOracleConnection struct {
	Instance   legacy.Text `json:"instance"`
	Connection legacy.Text `json:"connection"`
}
type styleOracleCase struct {
	Input struct {
		Name       string      `json:"name"`
		Mode       string      `json:"mode"`
		Instance   legacy.Text `json:"instance"`
		Connection legacy.Text `json:"connection"`
		Failure    string      `json:"failure"`
		ID         int64       `json:"id"`
		Site       int64       `json:"site"`
		Rows       []int       `json:"rows"`
		Twice      bool        `json:"twice"`
	} `json:"input"`
	Exception   *string                 `json:"exception"`
	Returned    any                     `json:"returned"`
	Events      []string                `json:"events"`
	Connections []styleOracleConnection `json:"connections"`
	Commands    []styleOracleCommand    `json:"commands"`
	Independent bool                    `json:"arrays_independent"`
}

func TestWapIndexEditStyleOriginalIL(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_wap_index_edit_style.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []styleOracleCase `json:"cases"`
		Audit []struct {
			Method, Returns string
			Handlers        int
			IL              []string
		} `json:"audit"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 56 {
		t.Fatalf("case count %d", len(fixture.Cases))
	}
	found := false
	for _, audit := range fixture.Audit {
		if strings.Contains(audit.Method, "DAL.wap2_style_DAL::setDefault") {
			found = true
			if audit.Returns != "System.Void" || audit.Handlers != 0 {
				t.Fatalf("original control shape: %+v", audit)
			}
			calls := 0
			for n, line := range audit.IL {
				if strings.Contains(line, "DbHelperSQL::ExecuteNonQuery") {
					calls++
					if n+1 >= len(audit.IL) || !strings.HasSuffix(audit.IL[n+1], ": pop") {
						t.Fatal("rows not ignored")
					}
				}
			}
			if calls != 4 {
				t.Fatalf("execute call sites %d", calls)
			}
		}
	}
	if !found {
		t.Fatal("missing original IL")
	}
	for n, tc := range fixture.Cases {
		t.Run(strconv.Itoa(n)+":"+tc.Input.Name, func(t *testing.T) {
			events := []string{}
			commands := []styleOracleCommand{}
			connections := []styleOracleConnection{}
			probe := errors.New("probe")
			failure := tc.Input.Failure
			event := func(name string) error {
				events = append(events, name)
				if name == failure {
					return probe
				}
				return nil
			}
			executeAt := 0
			runAt := 0
			run := func(connection legacy.Text, id, site int64) error {
				offset := runAt * 2
				runAt++
				return RunWapIndexEditStyle(connection, id, site, WapIndexEditStyleSteps{
					Event: func(name string) error {
						if strings.HasPrefix(name, "execute:") {
							local, _ := strconv.Atoi(strings.TrimPrefix(name, "execute:"))
							name = "execute:" + strconv.Itoa(local+offset)
						}
						return event(name)
					},
					Execute: func(command WapIndexEditStyleCommand) (int, error) {
						captured := styleOracleCommand{Connection: command.Connection, CommandType: command.CommandType, SQL: command.SQL, Parameters: []styleOracleParameter{}}
						for _, p := range command.Parameters {
							captured.Parameters = append(captured.Parameters, styleOracleParameter{Name: p.Name, SQLType: p.SQLType, DeclaredSize: p.DeclaredSize, Size: p.Size, Direction: p.Direction, Value: p.Value, ValueType: "System.Int64"})
						}
						commands = append(commands, captured)
						at := executeAt
						executeAt++
						if at >= len(tc.Input.Rows) {
							at = len(tc.Input.Rows) - 1
						}
						return tc.Input.Rows[at], nil
					},
				})
			}
			instance, connection := tc.Input.Instance, tc.Input.Connection
			tool := func() error {
				return RunWapIndexEditStyleTool(tc.Input.ID, tc.Input.Site, WapIndexEditStyleToolSteps[legacy.Text]{
					Config: func(key legacy.Text) (legacy.Text, error) {
						if err := event("config:" + key.String()); err != nil {
							return nil, err
						}
						return instance, nil
					},
					NewDAL: func(name legacy.Text) (legacy.Text, error) {
						if err := event("connection"); err != nil {
							return nil, err
						}
						connections = append(connections, styleOracleConnection{Instance: name, Connection: connection})
						return styleTextClone(connection), nil
					},
					SetDefault: run,
				})
			}
			var err error
			if tc.Input.Mode == "tool" {
				err = tool()
			} else {
				err = run(legacy.TextFromString("saved-style-provider"), tc.Input.ID, tc.Input.Site)
			}
			if err == nil && tc.Input.Twice {
				failure = ""
				instance, connection = legacy.TextFromString("second-owner"), legacy.TextFromString("second-provider")
				if tc.Input.Mode == "tool" {
					err = tool()
				} else {
					err = run(legacy.TextFromString("saved-style-provider"), tc.Input.ID, tc.Input.Site)
				}
			}
			if (err != nil) != (tc.Exception != nil) {
				t.Fatalf("exception %v / %v", err, tc.Exception)
			}
			if err != nil && (!errors.Is(err, probe) || *tc.Exception != "System.InvalidOperationException") {
				t.Fatalf("exception boundary %v / %v", err, tc.Exception)
			}
			if !reflect.DeepEqual(events, tc.Events) {
				t.Fatalf("events\n%v\n%v", events, tc.Events)
			}
			if !reflect.DeepEqual(commands, tc.Commands) {
				t.Fatalf("commands\n%+v\n%+v", commands, tc.Commands)
			}
			if !reflect.DeepEqual(connections, tc.Connections) {
				t.Fatalf("connections %+v / %+v", connections, tc.Connections)
			}
			if tc.Returned != nil || !tc.Independent {
				t.Fatal("void/independent arrays")
			}
		})
	}
}

func TestWapIndexEditStyleIndependentCommands(t *testing.T) {
	connection := legacy.TextFromString("saved")
	count := 0
	err := RunWapIndexEditStyle(connection, 73, 1000, WapIndexEditStyleSteps{Execute: func(command WapIndexEditStyleCommand) (int, error) {
		count++
		if command.Parameters[0].Value != 73 || command.Connection.String() != "saved" {
			t.Fatal("previous command mutated new command")
		}
		command.Connection[0] = 'x'
		command.Parameters[0].Value = 0
		command.SQL[0] = 'x'
		return 0, nil
	}})
	if err != nil || count != 2 || connection.String() != "saved" {
		t.Fatalf("%v count=%d connection=%s", err, count, connection.String())
	}
}

func TestWapIndexEditStylePendingOrder(t *testing.T) {
	events := []string{}
	err := RunWapIndexEditStyle(nil, 0, 0, WapIndexEditStyleSteps{Event: func(s string) error { events = append(events, s); return nil }})
	if !errors.Is(err, ErrWapIndexEditStylePending) || events[len(events)-1] != "execute:1" {
		t.Fatalf("%v %v", err, events)
	}
	count := 0
	err = RunWapIndexEditStyleTool(0, 0, WapIndexEditStyleToolSteps[int]{Config: func(legacy.Text) (legacy.Text, error) { count++; return nil, nil }})
	if !errors.Is(err, ErrWapIndexEditStylePending) || count != 1 {
		t.Fatalf("%v count %d", err, count)
	}
}
