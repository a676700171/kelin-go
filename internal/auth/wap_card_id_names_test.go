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

// This is a reached-boundary conformance replay. The oracle separately uses
// real Framework RBTree enumerators; these tokens do not claim a Go slice or
// mock DataRowCollection has the original mutable-enumerator semantics.
func TestWAPCardIDNamesAgainstCompleteOriginalIL(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_card_id_names.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "8874866C3952607003AB89CF7B74D72AEB66C2CA76D4DADB31FCCF3FFB685798" {
		t.Fatal("original complete Card names evidence missing or changed", err)
	}
	type event struct {
		Stage             string
		Text, Value, Lang legacy.Text
		Number            *int32
		Flag              *bool
		Kind              *string
	}
	var fixture struct {
		Source string `json:"source_sha256"`
		Hash   string `json:"card_il_sha256"`
		Audit  []struct {
			Name         string
			Instructions int
			IL           []string
			Handlers     []json.RawMessage
		}
		Cases []struct {
			Name                    string
			Site, IDs, Lang, Result legacy.Text
			Profile, Steps          int
			FailAt                  int `json:"fail_at"`
			FinalFail               int `json:"final_fail"`
			Mutation                *string
			Exception, Message      *string
			Events                  []event
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Hash != "21B2F08EF3EC0A271B3E78AC8662BD80A29DAE50F62E90C3E85ECDEDC0516307" || len(fixture.Audit) != 4 || fixture.Audit[0].Instructions != 319 || len(fixture.Audit[0].IL) != 319 || len(fixture.Audit[0].Handlers) != 1 || len(fixture.Cases) != 258 {
		t.Fatal("incomplete original Card/pure leaf clone", err)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			position, step := 0, 0
			natural := errors.New("original Card native boundary error")
			controlled := map[string]error{}
			failure := func(stage string) error {
				message := "controlled Card failure: " + stage
				if controlled[message] == nil {
					controlled[message] = errors.New(message)
				}
				return controlled[message]
			}
			consume := func(stage string, primary bool) (event, error) {
				if position >= len(c.Events) || c.Events[position].Stage != stage {
					t.Fatalf("unexpected %s at event %d; original=%#v", stage, position, c.Events)
				}
				e := c.Events[position]
				position++
				if primary {
					step++
					if c.FailAt == step || (c.FinalFail == 1 && stage == "disposable") || (c.FinalFail == 2 && stage == "dispose") {
						return e, failure(stage)
					}
				}
				return e, nil
			}
			checkText := func(actual, expected legacy.Text) {
				if !reflect.DeepEqual(actual, expected) {
					t.Fatal("original UTF16 input differs", actual, expected)
				}
			}
			token := &struct{ Name string }{"opaque recorded CLR owner"}
			p := WAPCardIDNamesSteps{}
			p.Trim = func(v legacy.Text) (legacy.Text, error) {
				e, err := consume("trim", true)
				checkText(v, e.Text)
				return e.Value, err
			}
			p.Numeric = func(v legacy.Text) (bool, error) {
				e, err := consume("numeric", true)
				checkText(v, e.Text)
				return e.Flag != nil && *e.Flag, err
			}
			p.Connection = func() (any, error) { e, err := consume("connection", true); return e.Text, err }
			p.ExecuteDataset = func(owner any, command int32, sql legacy.Text) (any, error) {
				e, err := consume("execute", true)
				checkText(sql, e.Text)
				if !reflect.DeepEqual(owner, e.Value) || e.Number == nil || command != *e.Number {
					t.Fatal("original saved owner/CommandType differs", owner, e.Value, command)
				}
				if c.Profile == 0 {
					return nil, err
				}
				return token, err
			}
			p.Tables = func(any) (any, error) { _, err := consume("tables", true); return token, err }
			p.TableCount = func(any) (int32, error) { e, err := consume("table-count", true); return *e.Number, err }
			p.Table = func(_ any, index int32) (any, error) {
				e, err := consume("table", true)
				if e.Number == nil || index != *e.Number {
					t.Fatal("original table index differs", index, e.Number)
				}
				if err == nil && c.Mutation != nil && *c.Mutation == "tables-clear-after-count" {
					err = natural
				}
				return token, err
			}
			p.Rows = func(any) (any, error) { _, err := consume("rows", true); return token, err }
			p.RowCount = func(any) (int32, error) { e, err := consume("row-count", true); return *e.Number, err }
			p.GetEnumerator = func(any) (any, error) {
				e, err := consume("enumerator", true)
				if e.Kind == nil {
					return nil, err
				}
				return token, err
			}
			p.MoveNext = func(any) (bool, error) {
				_, err := consume("move", true)
				if err != nil {
					return false, err
				}
				if position >= len(c.Events) || c.Events[position].Stage != "move-result" {
					return false, natural
				}
				e, err := consume("move-result", false)
				return *e.Flag, err
			}
			p.Current = func(any) (any, error) {
				_, err := consume("current", true)
				if c.Profile == 13 {
					return nil, err
				}
				return token, err
			}
			p.CastRow = func(any) (any, error) {
				e, err := consume("cast-row", true)
				if err == nil && c.Profile == 12 {
					err = natural
				}
				if e.Kind == nil {
					return nil, err
				}
				return token, err
			}
			p.Cell = func(_ any, name legacy.Text) (any, error) {
				e, err := consume("cell", true)
				checkText(name, e.Text)
				if err == nil && (c.Profile == 9 || (c.Mutation != nil && (*c.Mutation == "rows-clear-after-move" || *c.Mutation == "rows-remove-after-move" || *c.Mutation == "rows-clear-after-current"))) {
					err = natural
				}
				return token, err
			}
			p.ToString = func(any) (legacy.Text, error) {
				_, err := consume("to-string", true)
				if err != nil {
					return nil, err
				}
				if c.Profile == 8 {
					return nil, failure("native-cell")
				}
				e, err := consume("string-result", false)
				return e.Value, err
			}
			p.MyID = func(name, lang legacy.Text) (legacy.Text, error) {
				e, err := consume("my-id", true)
				checkText(name, e.Text)
				checkText(lang, e.Lang)
				if err != nil {
					return nil, err
				}
				e, err = consume("my-id-result", false)
				return e.Value, err
			}
			p.Disposable = func(any) (any, error) {
				e, err := consume("disposable", true)
				if e.Flag == nil || !*e.Flag {
					return nil, err
				}
				return token, err
			}
			p.Dispose = func(any) error { _, err := consume("dispose", true); return err }
			actual, err := GetWAPCardIDNames(c.Site, c.IDs, c.Lang, p)
			if position != len(c.Events) || step != c.Steps {
				t.Fatal("original lazy/repeated getters or finally boundaries skipped", position, len(c.Events), step, c.Steps)
			}
			if c.Exception == nil {
				if err != nil || !reflect.DeepEqual(actual, c.Result) {
					t.Fatal("original Card spacing/member output differs", actual, c.Result, err)
				}
				return
			}
			expected := natural
			if *c.Exception == "System.NullReferenceException" {
				expected = legacy.ErrCLRNullString
			} else if *c.Exception == "LegacyWapCardIDNamesOracle+ProbeException" {
				expected = controlled[*c.Message]
				if expected == nil {
					t.Fatal("missing original controlled exception boundary", *c.Message)
				}
			}
			if err != expected || actual != nil {
				t.Fatal("original body/finally exception precedence differs", actual, expected, err)
			}
		})
	}
}

func TestWAPCardEnumeratorEvidenceUsesActualFrameworkCollection(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_card_enumerator.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "D5465D04ECEE6EE3FFA5A553AFE966C76E24F8ACABD6511C7D3ABA5F79D5369B" {
		t.Fatal("actual Framework DataRowCollection primitive evidence missing or changed", err)
	}
	var fixture struct{ Cases []json.RawMessage }
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 54 {
		t.Fatal("incomplete Framework Current/MoveNext/Dispose mutation matrix", err)
	}
}

func TestWAPCardIDNamesDependenciesRemainReachedAndLazy(t *testing.T) {
	text := legacy.TextFromString
	if _, err := GetWAPCardIDNames(nil, nil, nil, WAPCardIDNamesSteps{}); err != legacy.ErrCLRNullString {
		t.Fatal("null ids must fail at original Split before any dependency", err)
	}
	if _, err := GetWAPCardIDNames(nil, text(""), nil, WAPCardIDNamesSteps{}); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("empty segment still reaches original Trim", err)
	}
	p := WAPCardIDNamesSteps{Trim: func(v legacy.Text) (legacy.Text, error) { return v, nil }}
	if actual, err := GetWAPCardIDNames(nil, text("||"), nil, p); err != nil || actual == nil || len(actual) != 0 {
		t.Fatal("all empty segments return empty without Numeric or connection", actual, err)
	}
	if _, err := GetWAPCardIDNames(nil, text("1"), nil, p); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("nonempty segment must retain explicit IsNumeric dependency", err)
	}
	p.Numeric = func(legacy.Text) (bool, error) { return false, nil }
	if actual, err := GetWAPCardIDNames(nil, text("x"), nil, p); err != nil || actual == nil || len(actual) != 0 {
		t.Fatal("no numeric IDs return empty without connection", actual, err)
	}
	p.Numeric = func(legacy.Text) (bool, error) { return true, nil }
	if _, err := GetWAPCardIDNames(nil, text("1"), nil, p); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("valid numeric IDs reach saved original connection", err)
	}
	p.Connection = func() (any, error) { return nil, nil }
	p.ExecuteDataset = func(owner any, command int32, sql legacy.Text) (any, error) {
		if owner != nil || command != 1 || !reflect.DeepEqual(sql, text("select * from [wap2_smallType] where siteid =  and systype='card' and id in (1,0)")) {
			t.Fatal("original null-site concat/SQL/CommandType changed", owner, command, sql)
		}
		return nil, nil
	}
	if actual, err := GetWAPCardIDNames(nil, text("1"), nil, p); err != nil || !reflect.DeepEqual(actual, text(" ")) {
		t.Fatal("null dataset returns single space without Tables", actual, err)
	}
}
