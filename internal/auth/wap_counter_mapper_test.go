package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type counterMapperEvent struct {
	Stage     string      `json:"stage"`
	Name      *string     `json:"name"`
	Number    *string     `json:"number"`
	Text      legacy.Text `json:"text"`
	Completed bool        `json:"completed"`
}

type counterMapperValue struct {
	Kind   string      `json:"kind"`
	Number string      `json:"number"`
	Text   legacy.Text `json:"text"`
}

type counterMapperTestError struct{ clr string }

func (e counterMapperTestError) Error() string { return e.clr }

func counterMapperPointer(v string) *string { return &v }

func TestWAPCounterMapperOriginal(t *testing.T) {
	data, err := os.ReadFile("wap_counter_mapper_verified_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Source string `json:"source_sha256"`
		Shape  struct {
			Original []struct {
				Instructions int
				Hash         string `json:"il_sha256"`
			}
		}
		Cases []struct {
			Name      string
			Profile   int
			Exception *string
			Row       []counterMapperValue
			Events    []counterMapperEvent
			Result    map[string]counterMapperValue
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Cases) != 467 || len(fixture.Shape.Original) != 5 || fixture.Shape.Original[0].Instructions != 842 || fixture.Shape.Original[0].Hash != "E22041509387F30A9CA47592591659C566A4820EE055247199BC1849332B2D77" {
		t.Fatal("original counter shape changed")
	}
	for _, item := range fixture.Cases {
		t.Run(item.Name, func(t *testing.T) {
			index := 0
			consume := func(stage string, name, number *string, text legacy.Text, checkText bool) (counterMapperEvent, error) {
				if index >= len(item.Events) {
					t.Fatalf("extra callback %s", stage)
				}
				e := item.Events[index]
				index++
				// Begin can throw before the oracle records arguments/results.
				// Compare every field it actually captured, not invented values.
				if e.Stage != stage || (e.Completed || e.Name != nil) && !reflect.DeepEqual(e.Name, name) || number != nil && e.Number != nil && !reflect.DeepEqual(e.Number, number) || checkText && (e.Completed || e.Text != nil) && !reflect.DeepEqual(e.Text, text) {
					t.Fatalf("event %d mismatch: %s/%v/%v/%v expected %+v", index, stage, name, number, text, e)
				}
				if !e.Completed {
					if item.Exception == nil {
						t.Fatal("incomplete event without original exception")
					}
					return e, counterMapperTestError{*item.Exception}
				}
				return e, nil
			}
			model := make(map[string]counterMapperValue)
			for _, name := range []string{"startcount", "vid", "vtoday", "vyestaday", "vtotal", "vtotal1", "vnowmonth", "vpremonth", "vnowyear", "vweek", "HangBiaoShi"} {
				model[name] = counterMapperValue{Kind: "number", Number: "0"}
			}
			for _, name := range []string{"vstarttime", "vdate", "vregtime"} {
				model[name] = counterMapperValue{Kind: "date", Number: "0"}
			}
			for _, name := range []string{"vip", "vmonth", "vyear", "vweeknum", "vuser", "vpass", "vemail", "vtitle", "vurl", "vcontent", "vbanzhu"} {
				model[name] = counterMapperValue{Kind: "text"}
			}
			marker := &struct{}{}
			cells := make(map[string]*counterMapperValue)
			for i, name := range []string{"startcount", "vid", "vtoday", "vyestaday", "vtotal", "vstarttime", "vdate", "vtotal1", "vip", "vmonth", "vnowmonth", "vpremonth", "vyear", "vnowyear", "vweek", "vweeknum", "vuser", "vpass", "vemail", "vtitle", "vurl", "vcontent", "vbanzhu", "vregtime", "HangBiaoShi"} {
				cells[name] = &item.Row[i]
			}
			p := WAPCounterMapperSteps{
				NewParameter: func(name legacy.Text, typ, size int32) (any, error) {
					_, e := consume("parameter", counterMapperPointer(name.String()), counterMapperPointer(fmt.Sprintf("%d:%d", typ, size)), nil, false)
					return marker, e
				},
				SetValue: func(_ any, text legacy.Text) error {
					_, e := consume("value", counterMapperPointer("@UserName"), nil, text, true)
					return e
				},
				NewModel:   func() (any, error) { _, e := consume("new-model", nil, nil, nil, false); return &model, e },
				Connection: func() (any, error) { e, err := consume("connection", nil, nil, nil, false); return e.Text, err },
				SQLText: func(text legacy.Text) (legacy.Text, error) {
					_, e := consume("to-string", nil, nil, text, true)
					return text, e
				},
				ExecuteDataset: func(owner any, command int32, sql legacy.Text, params []any) (any, error) {
					if len(params) != 1 || params[0] != marker {
						t.Fatal("parameter reference changed")
					}
					_, e := consume("execute", counterMapperPointer(owner.(legacy.Text).String()), counterMapperPointer(strconv.Itoa(int(command))), sql, true)
					if item.Profile == 1 {
						return nil, e
					}
					return marker, e
				},
				Tables: func(any) (any, error) { _, e := consume("tables", nil, nil, nil, false); return marker, e },
				Table: func(_ any, n int32) (any, error) {
					_, e := consume("table", nil, counterMapperPointer(strconv.Itoa(int(n))), nil, false)
					return marker, e
				},
				Rows: func(any) (any, error) { _, e := consume("rows", nil, nil, nil, false); return marker, e },
				Count: func(any) (int32, error) {
					e, err := consume("count", nil, nil, nil, false)
					if err != nil {
						return 0, err
					}
					n, _ := strconv.ParseInt(*e.Number, 10, 32)
					return int32(n), nil
				},
				Row: func(_ any, n int32) (any, error) {
					_, e := consume("row", nil, counterMapperPointer(strconv.Itoa(int(n))), nil, false)
					return marker, e
				},
				Cell: func(_ any, name legacy.Text) (any, error) {
					_, e := consume("cell", counterMapperPointer(name.String()), nil, nil, false)
					return cells[name.String()], e
				},
				ToString: func(cell any) (legacy.Text, error) {
					e, err := consume("to-string", nil, nil, nil, false)
					if err != nil {
						return nil, err
					}
					value := cell.(*counterMapperValue)
					var text legacy.Text
					switch value.Kind {
					case "text":
						text = value.Text
					case "dbnull":
						text = legacy.Text{}
					case "null-box":
					case "number":
						n, parseErr := strconv.ParseInt(value.Number, 10, 64)
						if parseErr != nil {
							t.Fatal(parseErr)
						}
						text, err = legacy.FormatCLRMembershipInt64ZhCN(n)
					case "date":
						n, parseErr := strconv.ParseInt(value.Number, 10, 64)
						if parseErr != nil {
							t.Fatal(parseErr)
						}
						text, err = legacy.FormatCLRVisitGeneralDateZhCN(legacy.CLRDateTimeValue{Ticks: n})
					default:
						t.Fatalf("unverified box %q", value.Kind)
					}
					if err != nil || !reflect.DeepEqual(e.Text, text) {
						t.Fatalf("real boxed ToString mismatch: %v", err)
					}
					return text, nil
				},
				ParseInt64: func(text legacy.Text) (int64, error) {
					e, err := consume("parse-number", nil, nil, text, true)
					if err != nil {
						return 0, err
					}
					n, _ := strconv.ParseInt(*e.Number, 10, 64)
					actual, parseErr := legacy.ParseInt64(text.String())
					if parseErr != nil || actual != n {
						t.Fatalf("real Int64 parser mismatch: %v", parseErr)
					}
					return n, nil
				},
				ParseDate: func(text legacy.Text) (legacy.CLRDateTimeValue, error) {
					e, err := consume("parse-date", nil, nil, text, true)
					if err != nil {
						return legacy.CLRDateTimeValue{}, err
					}
					n, _ := strconv.ParseInt(*e.Number, 10, 64)
					actual, parseErr := legacy.ParseCLRVisitGeneralDateZhCN(text)
					if parseErr != nil || actual.Ticks != n || actual.Kind != 0 {
						t.Fatalf("real general date parser mismatch: %v", parseErr)
					}
					return actual, nil
				},
				SetNumber: func(receiver any, name string, n int64) error {
					if receiver != &model {
						t.Fatal("model reference changed")
					}
					_, e := consume("set-number", counterMapperPointer(name), counterMapperPointer(strconv.FormatInt(n, 10)), nil, false)
					if e == nil {
						model[name] = counterMapperValue{Kind: "number", Number: strconv.FormatInt(n, 10)}
					}
					return e
				},
				SetDate: func(receiver any, name string, date legacy.CLRDateTimeValue) error {
					if receiver != &model {
						t.Fatal("model reference changed")
					}
					_, e := consume("set-date", counterMapperPointer(name), counterMapperPointer(strconv.FormatInt(date.Ticks, 10)), nil, false)
					if e == nil {
						model[name] = counterMapperValue{Kind: "date", Number: strconv.FormatInt(date.Ticks, 10)}
					}
					return e
				},
				SetText: func(receiver any, name string, text legacy.Text) error {
					if receiver != &model {
						t.Fatal("model reference changed")
					}
					_, e := consume("set-text", counterMapperPointer(name), nil, text, true)
					if e == nil {
						model[name] = counterMapperValue{Kind: "text", Text: text}
					}
					return e
				},
			}
			result, err := GetWAPCounterModel2(legacy.TextFromString("wap"), p)
			if index != len(item.Events) {
				t.Fatalf("consumed %d/%d events: %v", index, len(item.Events), err)
			}
			if item.Exception != nil {
				if err == nil || result != nil {
					t.Fatal("original exception lost")
				}
				if errors.Is(err, legacy.ErrCLRNullString) {
					if *item.Exception != "System.NullReferenceException" {
						t.Fatal("exception mismatch")
					}
				} else if err.Error() != *item.Exception {
					t.Fatalf("exception mismatch: %v", err)
				}
			} else if err != nil || item.Result == nil && result != nil || item.Result != nil && (result != &model || !reflect.DeepEqual(item.Result, model)) {
				t.Fatalf("model mismatch: %v", err)
			}
		})
	}
}

func TestWAPCounterMapperPending(t *testing.T) {
	if _, err := GetWAPCounterModel2(nil, WAPCounterMapperSteps{}); !errors.Is(err, ErrWAPCounterMapperPending) {
		t.Fatal("missing migration dependency not explicit")
	}
}
