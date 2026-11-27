package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type positionOracleParameter struct {
	Name         string      `json:"name"`
	Type         int         `json:"sql_type"`
	DeclaredSize int         `json:"declared_size"`
	Size         int         `json:"size"`
	Direction    int         `json:"direction"`
	IsNull       bool        `json:"is_null"`
	IsDBNull     bool        `json:"is_dbnull"`
	Text         legacy.Text `json:"text"`
	Number       *string     `json:"number"`
}

type positionOracleCommand struct {
	Connection legacy.Text               `json:"connection"`
	Type       int                       `json:"command_type"`
	SQL        legacy.Text               `json:"sql"`
	Parameters []positionOracleParameter `json:"parameters"`
}

type positionOracleCase struct {
	Site       string                  `json:"site"`
	Class      string                  `json:"class"`
	Position   legacy.Text             `json:"position"`
	Connection legacy.Text             `json:"connection"`
	Failure    string                  `json:"failure"`
	Events     []string                `json:"events"`
	Commands   []positionOracleCommand `json:"commands"`
	Exception  *string                 `json:"exception"`
}

func loadPositionOracle(t *testing.T) []positionOracleCase {
	t.Helper()
	data, err := os.ReadFile("testdata/csharp_wap_index_edit_position.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "2C271F85D1647AAD9F88537CE17C030DC6515F071AEEA27E0D1D40D678204817" {
		t.Fatal("independent original position evidence hash changed")
	}
	var fixture struct {
		Hash   string `json:"source_sha256"`
		Method struct {
			Instructions int      `json:"instructions"`
			Handlers     int      `json:"handlers"`
			IL           []string `json:"il"`
		} `json:"method"`
		Cases []positionOracleCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Hash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Method.Instructions != 151 || len(fixture.Method.IL) != 151 || fixture.Method.Handlers != 0 || len(fixture.Cases) != 200 {
		t.Fatal("position original full-IL/corpus identity changed")
	}
	return fixture.Cases
}

func positionCommandSnapshot(t *testing.T, command WapIndexEditPositionCommand) positionOracleCommand {
	t.Helper()
	result := positionOracleCommand{Connection: command.Connection, Type: command.CommandType, SQL: command.SQL}
	for _, p := range command.Parameters {
		value := positionOracleParameter{Name: p.Name, Type: p.SQLType, DeclaredSize: p.DeclaredSize, Size: p.Size, Direction: p.Direction}
		switch v := p.Value.(type) {
		case legacy.Text:
			value.Text, value.IsNull = v, v == nil
		case int64:
			s := strconv.FormatInt(v, 10)
			value.Number = &s
		default:
			t.Fatalf("unwitnessed original position parameter value %T", p.Value)
		}
		result.Parameters = append(result.Parameters, value)
	}
	return result
}

func TestWapIndexEditPositionOriginalIL(t *testing.T) {
	probe := errors.New("original position probe")
	for n, tc := range loadPositionOracle(t) {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			site, err := strconv.ParseInt(tc.Site, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			column, err := strconv.ParseInt(tc.Class, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			events := []string{}
			commands := []positionOracleCommand{}
			err = RunWapIndexEditPosition(tc.Connection, site, column, tc.Position, WapIndexEditPositionSteps{
				Event: func(name string) error {
					events = append(events, name)
					if name == tc.Failure {
						return probe
					}
					return nil
				},
				Execute: func(command WapIndexEditPositionCommand) (int, error) {
					commands = append(commands, positionCommandSnapshot(t, command))
					return -1, nil
				},
			})
			if !reflect.DeepEqual(events, tc.Events) || !reflect.DeepEqual(commands, tc.Commands) {
				t.Fatalf("original events/commands differ: events=%v want=%v commands=%v want=%v", events, tc.Events, commands, tc.Commands)
			}
			if tc.Exception == nil {
				if err != nil {
					t.Fatal(err)
				}
				if len(tc.Commands) != 1 || !reflect.DeepEqual(positionCommandSnapshot(t, BuildWapIndexEditPositionCommand(tc.Connection, site, column, tc.Position)), tc.Commands[0]) {
					t.Fatal("passive builder differs from original executed command")
				}
			} else if *tc.Exception != "LegacyWapIndexEditPositionOracle+ProbeException" || !errors.Is(err, probe) {
				t.Fatal("original external failure stop changed", tc.Exception, err)
			}
		})
	}
}

func TestWapIndexEditPositionPendingAndExecuteFailure(t *testing.T) {
	var events []string
	err := RunWapIndexEditPosition(nil, 1000, 0, nil, WapIndexEditPositionSteps{Event: func(name string) error { events = append(events, name); return nil }})
	if !errors.Is(err, ErrWapIndexEditPositionPending) || events[len(events)-1] != "execute" {
		t.Fatal("missing executor must remain pending at original call", events, err)
	}
	probe := errors.New("storage probe")
	for _, result := range []int{-1, 0, 1, 2} {
		calls := 0
		for _, failure := range []error{nil, probe} {
			err := RunWapIndexEditPosition(nil, 1000, 7, legacy.Text{'\'', 0xd800}, WapIndexEditPositionSteps{Execute: func(WapIndexEditPositionCommand) (int, error) { calls++; return result, failure }})
			if !errors.Is(err, failure) {
				t.Fatal("ExecuteNonQuery result was interpreted or exception swallowed", result, err)
			}
		}
		if calls != 2 {
			t.Fatal("original one-statement execution changed", calls)
		}
	}
}

func TestWapIndexEditPositionOwnsRawText(t *testing.T) {
	connection, value := legacy.Text{'c', 0xd800}, legacy.Text{0xd800, '\'', 0, 0xdc00}
	command := BuildWapIndexEditPositionCommand(connection, 1000, 0, value)
	connection[0], value[0] = 'x', 'x'
	if command.Connection[0] != 'c' || command.Parameters[0].Value.(legacy.Text)[0] != 0xd800 {
		t.Fatal("mutable Go inputs retargeted original immutable CLR strings")
	}
	for _, input := range []legacy.Text{nil, {}} {
		got := BuildWapIndexEditPositionCommand(nil, 1000, 0, input).Parameters[0].Value.(legacy.Text)
		if !reflect.DeepEqual(got, input) {
			t.Fatal("null and empty NVarChar values conflated", got, input)
		}
	}
}
