package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type fcountFlagOracleEvent struct {
	Stage        string
	Text, Result legacy.Text
	Integer      *int64
	Number       *int32
	Objects      []legacy.Text
	Integers     []int64
	Completed    bool
}
type fcountFlagOracleCulture struct {
	Negative legacy.Text `json:"negative_sign"`
	Positive legacy.Text `json:"positive_sign"`
}
type fcountFlagOracleCase struct {
	Name                   string
	Site, User, IP, Result legacy.Text
	Profile, Culture       int
	FailAt                 int `json:"fail_at"`
	Mutation               string
	MutationAfter          int `json:"mutation_after"`
	Exception              *struct{ Type, Message string }
	Events                 []fcountFlagOracleEvent
	AfterConnection        legacy.Text             `json:"connection_after"`
	BeforeCulture          fcountFlagOracleCulture `json:"culture_before"`
	AfterCulture           fcountFlagOracleCulture `json:"culture_after"`
}

func loadFcountFlagOracle(t *testing.T) []fcountFlagOracleCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_fcount_sub_money_flag.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "1E3021D760D7FF2FE267BA63CE233F12BB8CB1F9FFEED46F5685E7B8A69E870A" {
		t.Fatal("complete original fcount flag evidence changed", err)
	}
	var f struct {
		Source string `json:"source_sha256"`
		Shape  struct {
			Original int    `json:"original_instructions"`
			Probe    int    `json:"probe_instructions"`
			Handlers int    `json:"exception_handlers"`
			Hash     string `json:"il_sha256"`
			IL       []string
			Cctor    struct {
				Executed     bool
				Instructions int
			}
		}
		Cases []fcountFlagOracleCase
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.Shape.Original != 113 || f.Shape.Probe != 114 || f.Shape.Handlers != 0 || f.Shape.Hash != "4BF7FE4EF597EC2639D79D42F47E1DEEBB7F77E94DC3696DC688376B13B04E88" || len(f.Shape.IL) != 113 || f.Shape.Cctor.Executed || f.Shape.Cctor.Instructions != 56 || len(f.Cases) != 280 {
		t.Fatal("original fcount flag method/initializer scope incomplete", err)
	}
	return f.Cases
}

func fcountFlagErrorType(err error) string {
	if err == nil {
		return ""
	}
	var clr interface{ CLRType() string }
	if errors.As(err, &clr) {
		return clr.CLRType()
	}
	if errors.Is(err, legacy.ErrCLRFormat) {
		return "System.FormatException"
	}
	if errors.Is(err, legacy.ErrCLROverflow) {
		return "System.OverflowException"
	}
	return err.Error()
}

func TestWAPFcountSubMoneyFlagAgainstCompleteOriginalIL(t *testing.T) {
	for _, c := range loadFcountFlagOracle(t) {
		t.Run(c.Name, func(t *testing.T) {
			position, parses := 0, 0
			negative, positive := c.BeforeCulture.Negative.String(), c.BeforeCulture.Positive.String()
			connection := legacy.TextFromString("original-conn")
			controlled := errors.New("controlled original fcount flag boundary failure")
			native := errors.New("original observed dataset/box exception")
			mutated := false
			take := func(stage string) (fcountFlagOracleEvent, error) {
				if position >= len(c.Events) || c.Events[position].Stage != stage {
					t.Fatalf("unexpected %s at %d, original=%+v", stage, position, c.Events)
				}
				e := c.Events[position]
				position++
				if c.FailAt == position {
					return e, controlled
				}
				return e, nil
			}
			finish := func() {
				if mutated || c.Mutation == "" || c.MutationAfter != position {
					return
				}
				mutated = true
				if c.Mutation == "negative-sign" {
					negative = "NEG"
				}
				if c.Mutation == "connection" {
					connection = legacy.TextFromString("changed-conn")
				}
			}
			checkText := func(got, want legacy.Text) {
				if !reflect.DeepEqual(got, want) {
					t.Fatal("original UTF16 argument changed", got, want)
				}
			}
			parsed, formatted := []int64{}, []int64{}
			token := &struct{}{}
			p := WAPFcountSubMoneyFlagSteps{
				ParseInt64: func(value legacy.Text) (int64, error) {
					stage := "site-parse"
					parses++
					if parses == 2 {
						stage = "user-parse"
					}
					e, err := take(stage)
					if err != nil {
						return 0, err
					}
					checkText(value, e.Text)
					text := value.String()
					if value != nil {
						if negative != "" && strings.HasPrefix(text, negative) {
							text = "-" + strings.TrimPrefix(text, negative)
						} else if negative != "-" && strings.HasPrefix(text, "-") {
							return 0, legacy.ErrCLRFormat
						}
						if positive != "" && strings.HasPrefix(text, positive) {
							text = "+" + strings.TrimPrefix(text, positive)
						} else if positive != "+" && strings.HasPrefix(text, "+") {
							return 0, legacy.ErrCLRFormat
						}
						value = legacy.TextFromString(text)
					}
					result, err := ParseWAPFcountSubMoneyFlagInt64ZhCN(value)
					if e.Completed && (err != nil || e.Integer == nil || result != *e.Integer) {
						t.Fatal("real Int64.Parse differs from original", result, e.Integer, err)
					}
					if err != nil {
						return 0, err
					}
					parsed = append(parsed, result)
					finish()
					return result, nil
				},
				Int64Text: func(value int64) (legacy.Text, error) {
					if len(parsed) != 2 || len(formatted) >= 2 || value != parsed[len(formatted)] {
						t.Fatal("boxed formatting occurred before both original parses")
					}
					formatted = append(formatted, value)
					text, err := legacy.FormatCLRMembershipInt64ZhCN(value)
					if value < 0 {
						text = legacy.TextFromString(negative + strings.TrimPrefix(text.String(), "-"))
					}
					return text, err
				},
				ObservedConcat: func(sql legacy.Text) error {
					e, err := take("concat")
					if err != nil {
						return err
					}
					if !reflect.DeepEqual(formatted, e.Integers) {
						t.Fatal("original boxed Concat integer arguments changed", formatted, e.Integers)
					}
					checkText(sql, e.Result)
					wantObjects := []legacy.Text{legacy.TextFromString("select SubMoneyFlag from fcount where fip='"), c.IP, legacy.TextFromString("' and fuserid="), nil, legacy.TextFromString(" and userid="), nil}
					if !reflect.DeepEqual(wantObjects, e.Objects) {
						t.Fatal("original object-array Concat shape changed")
					}
					finish()
					return nil
				},
				Connection: func() (any, error) {
					e, err := take("connection")
					if err != nil {
						return nil, err
					}
					value := connection
					checkText(value, e.Text)
					finish()
					return value, nil
				},
				ExecuteDataset: func(owner any, command int32, source legacy.Text) (any, error) {
					e, err := take("execute")
					if err != nil {
						return nil, err
					}
					checkText(owner.(legacy.Text), e.Text)
					checkText(source, e.Result)
					if e.Number == nil || command != *e.Number {
						t.Fatal("original CommandType.Text changed")
					}
					finish()
					if c.Profile == 0 {
						return nil, nil
					}
					return token, nil
				},
			}
			access := func(stage string, v any) (fcountFlagOracleEvent, error) {
				if v != token {
					t.Fatal("original saved dataset/collection reference changed", stage)
				}
				e, err := take(stage)
				if err != nil {
					return e, err
				}
				if !e.Completed {
					return e, native
				}
				finish()
				return e, nil
			}
			p.Tables = func(v any) (any, error) { _, err := access("tables", v); return token, err }
			p.Table = func(v any, index int32) (any, error) {
				e, err := access("table", v)
				if index != 0 || e.Number != nil && index != *e.Number {
					t.Fatal("original table index changed")
				}
				return token, err
			}
			p.Rows = func(v any) (any, error) { _, err := access("rows", v); return token, err }
			p.Count = func(v any) (int32, error) {
				e, err := access("count", v)
				if e.Number == nil {
					return 0, err
				}
				return *e.Number, err
			}
			p.Row = func(v any, index int32) (any, error) {
				e, err := access("row", v)
				if index != 0 || e.Number != nil && index != *e.Number {
					t.Fatal("original row index changed")
				}
				return token, err
			}
			p.Cell = func(v any, name legacy.Text) (any, error) {
				e, err := access("cell", v)
				if e.Text != nil {
					checkText(name, e.Text)
				}
				return token, err
			}
			p.ToString = func(v any) (legacy.Text, error) { e, err := access("to-string", v); return e.Result, err }
			result, err := GetWAPFcountSubMoneyFlag(c.Site, c.User, c.IP, p)
			if c.Exception == nil {
				if err != nil || !reflect.DeepEqual(result, c.Result) {
					t.Fatal("complete original fcount flag result differs", result, c.Result, err)
				}
			} else {
				kind := fcountFlagErrorType(err)
				if errors.Is(err, controlled) {
					kind = "LegacyWapFcountSubMoneyFlagOracle+ProbeException"
				}
				if errors.Is(err, native) {
					kind = c.Exception.Type
				}
				if kind != c.Exception.Type || result != nil {
					t.Fatal("original fcount flag exception propagation differs", kind, c.Exception.Type, result)
				}
			}
			if position != len(c.Events) || negative != c.AfterCulture.Negative.String() || positive != c.AfterCulture.Positive.String() || !reflect.DeepEqual(connection, c.AfterConnection) {
				t.Fatal("original reached boundary or scalar mutation state differs", position, len(c.Events))
			}
		})
	}
}

func TestWAPFcountSubMoneyFlagMissingDependenciesStayReachedPending(t *testing.T) {
	text := legacy.TextFromString
	p := WAPFcountSubMoneyFlagSteps{}
	if _, err := GetWAPFcountSubMoneyFlag(text("7"), text("8"), nil, p); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("missing Parse fabricated IDs", err)
	}
	p.ParseInt64 = ParseWAPFcountSubMoneyFlagInt64ZhCN
	if _, err := GetWAPFcountSubMoneyFlag(text("bad"), nil, nil, p); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("site Parse error was hidden by later missing dependency", err)
	}
	if _, err := GetWAPFcountSubMoneyFlag(text("7"), nil, nil, p); fcountFlagErrorType(err) != "System.ArgumentNullException" {
		t.Fatal("user null Parse became empty or pending", err)
	}
	if _, err := GetWAPFcountSubMoneyFlag(text("7"), text("8"), nil, p); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("missing boxed culture fabricated SQL", err)
	}
	p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	if _, err := GetWAPFcountSubMoneyFlag(text("7"), text("8"), nil, p); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("missing saved connection fabricated provider", err)
	}
	p.Connection = func() (any, error) { return nil, nil }
	p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return nil, nil }
	result, err := GetWAPFcountSubMoneyFlag(text("7"), text("8"), nil, p)
	if err != nil || result == nil || len(result) != 0 {
		t.Fatal("null dataset reached missing getters or returned null", result, err)
	}
}
