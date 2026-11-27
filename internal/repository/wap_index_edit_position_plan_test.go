package repository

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

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWapIndexEditPositionPlanOriginalCorpus(t *testing.T) {
	data, err := os.ReadFile("../auth/testdata/csharp_wap_index_edit_position.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if strings.ToUpper(hex.EncodeToString(hash[:])) != "2C271F85D1647AAD9F88537CE17C030DC6515F071AEEA27E0D1D40D678204817" {
		t.Fatal("independent original position corpus changed")
	}
	var fixture struct {
		Cases []struct {
			Site       string      `json:"site"`
			Class      string      `json:"class"`
			Position   legacy.Text `json:"position"`
			Connection legacy.Text `json:"connection"`
			Commands   []struct {
				Type       int         `json:"command_type"`
				SQL        legacy.Text `json:"sql"`
				Parameters []struct {
					Name         string      `json:"name"`
					Type         int         `json:"sql_type"`
					DeclaredSize int         `json:"declared_size"`
					Size         int         `json:"size"`
					Direction    int         `json:"direction"`
					Text         legacy.Text `json:"text"`
					Number       *string     `json:"number"`
				} `json:"parameters"`
			} `json:"commands"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	count := 0
	for n, tc := range fixture.Cases {
		if len(tc.Commands) == 0 {
			continue
		}
		count++
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			original := tc.Commands[0]
			command := auth.WapIndexEditPositionCommand{Connection: tc.Connection, CommandType: original.Type, SQL: original.SQL}
			for _, parameter := range original.Parameters {
				var value any = parameter.Text
				if parameter.Number != nil {
					parsed, err := strconv.ParseInt(*parameter.Number, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					value = parsed
				}
				command.Parameters = append(command.Parameters, auth.WapIndexEditPositionParameter{Name: parameter.Name, SQLType: parameter.Type, DeclaredSize: parameter.DeclaredSize, Size: parameter.Size, Direction: parameter.Direction, Value: value})
			}
			plan, err := ParseWapIndexEditPositionPlan(command)
			if err != nil || !reflect.DeepEqual(plan.Position, tc.Position) || strconv.FormatInt(plan.SiteID, 10) != tc.Site || plan.HasClassID != (tc.Class != "0") {
				t.Fatal("original parameterized shape/raw UTF16 was changed", plan, err)
			}
			if plan.HasClassID {
				if plan.Table != "class" || plan.Column != "position" || plan.Query != "UPDATE `class` SET `position`=? WHERE `userid`=? AND `classid`=?" || strconv.FormatInt(plan.ClassID, 10) != tc.Class {
					t.Fatal("non-root original predicate changed", plan)
				}
			} else if plan.Table != "user" || plan.Column != "siteposition" || plan.Query != "UPDATE `user` SET `siteposition`=? WHERE `userid`=?" {
				t.Fatal("root original userid (not siteid) predicate changed", plan)
			}
		})
	}
	if count != 178 {
		t.Fatal("original successful command corpus changed", count)
	}
}

func TestWapIndexEditPositionPlanRejectsUnwitnessedShapes(t *testing.T) {
	mutations := map[string]func(*auth.WapIndexEditPositionCommand){
		"command type":   func(c *auth.WapIndexEditPositionCommand) { c.CommandType = 4 },
		"SQL null":       func(c *auth.WapIndexEditPositionCommand) { c.SQL = nil },
		"SQL surrogate":  func(c *auth.WapIndexEditPositionCommand) { c.SQL = append(c.SQL, 0xd800) },
		"SQL whitespace": func(c *auth.WapIndexEditPositionCommand) { c.SQL = append(c.SQL, ' ') },
		"SQL batch": func(c *auth.WapIndexEditPositionCommand) {
			c.SQL = append(c.SQL, legacy.TextFromString(";delete from [user]")...)
		},
		"siteid instead userid": func(c *auth.WapIndexEditPositionCommand) {
			c.SQL = legacy.TextFromString(strings.Replace(c.SQL.String(), "userid=", "siteid=", 1))
		},
		"no params":               func(c *auth.WapIndexEditPositionCommand) { c.Parameters = nil },
		"extra params":            func(c *auth.WapIndexEditPositionCommand) { c.Parameters = append(c.Parameters, c.Parameters[0]) },
		"wrong name":              func(c *auth.WapIndexEditPositionCommand) { c.Parameters[0].Name = "@position" },
		"non-N type":              func(c *auth.WapIndexEditPositionCommand) { c.Parameters[0].SQLType = 22 },
		"declared width":          func(c *auth.WapIndexEditPositionCommand) { c.Parameters[0].DeclaredSize = 10 },
		"incorrect inferred size": func(c *auth.WapIndexEditPositionCommand) { c.Parameters[0].Size = 1 },
		"output direction":        func(c *auth.WapIndexEditPositionCommand) { c.Parameters[0].Direction = 2 },
		"nil interface":           func(c *auth.WapIndexEditPositionCommand) { c.Parameters[0].Value = nil },
		"string lossy wire":       func(c *auth.WapIndexEditPositionCommand) { c.Parameters[0].Value = "right" },
		"site textual bigint":     func(c *auth.WapIndexEditPositionCommand) { c.Parameters[1].Value = legacy.TextFromString("1000") },
		"site narrow int":         func(c *auth.WapIndexEditPositionCommand) { c.Parameters[1].Value = 1000 },
		"site bigint width":       func(c *auth.WapIndexEditPositionCommand) { c.Parameters[1].Size = 8 },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			command := auth.BuildWapIndexEditPositionCommand(nil, 1000, 0, legacy.TextFromString("right"))
			mutate(&command)
			plan, err := ParseWapIndexEditPositionPlan(command)
			if !errors.Is(err, ErrWapIndexEditPositionPlanPending) || !reflect.DeepEqual(plan, WapIndexEditPositionPlan{}) {
				t.Fatal("unproved write shape admitted", plan, err)
			}
		})
	}
	command := auth.BuildWapIndexEditPositionCommand(nil, 1000, 7, nil)
	command.Parameters[2].Value = int64(0)
	if _, err := ParseWapIndexEditPositionPlan(command); !errors.Is(err, ErrWapIndexEditPositionPlanPending) {
		t.Fatal("non-root statement was retargeted to root", err)
	}
}

func TestWapIndexEditPositionPlanOwnsRawText(t *testing.T) {
	command := auth.BuildWapIndexEditPositionCommand(nil, 1000, 0, legacy.Text{0xd800, 0, '\'', 0xdc00})
	plan, err := ParseWapIndexEditPositionPlan(command)
	if err != nil {
		t.Fatal(err)
	}
	command.Parameters[0].Value.(legacy.Text)[0] = 'x'
	if !reflect.DeepEqual(plan.Position, legacy.Text{0xd800, 0, '\'', 0xdc00}) {
		t.Fatal("plan lost original raw immutable NVarChar value", plan.Position)
	}
}
