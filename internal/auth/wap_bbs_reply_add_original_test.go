package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type bbsReplyAddBox struct {
	Kind     string      `json:"kind"`
	Number   string      `json:"number,omitempty"`
	Text     legacy.Text `json:"text,omitempty"`
	DateKind int32       `json:"date_kind,omitempty"`
}
type bbsReplyAddEvent struct {
	Stage     string          `json:"stage"`
	Name      string          `json:"name"`
	Number    string          `json:"number"`
	Text      legacy.Text     `json:"text"`
	Value     *bbsReplyAddBox `json:"value"`
	Completed bool            `json:"completed"`
}
type bbsReplyAddParameter struct {
	Name      legacy.Text    `json:"name"`
	Type      int32          `json:"type"`
	Size      int            `json:"size"`
	Direction int            `json:"direction"`
	Value     bbsReplyAddBox `json:"value"`
}
type bbsReplyAddQuery struct {
	Owner      legacy.Text             `json:"owner"`
	Command    int32                   `json:"command"`
	SQL        legacy.Text             `json:"sql"`
	Raw        []*bbsReplyAddParameter `json:"raw"`
	Normalized []*bbsReplyAddParameter `json:"normalized"`
}
type bbsReplyAddCase struct {
	Name            string                    `json:"name"`
	Input           map[string]bbsReplyAddBox `json:"input"`
	Scalar          bbsReplyAddBox            `json:"scalar"`
	FailAt          int                       `json:"fail_at"`
	NullModel       bool                      `json:"null_model"`
	NullDAL         bool                      `json:"null_dal"`
	Mutate          bool                      `json:"mutate"`
	Owner           legacy.Text               `json:"owner"`
	Exception       string                    `json:"exception"`
	Result          *string                   `json:"result"`
	Events          []bbsReplyAddEvent        `json:"events"`
	Queries         []bbsReplyAddQuery        `json:"queries"`
	FinalModel      map[string]bbsReplyAddBox `json:"final_model"`
	FinalParameters []*bbsReplyAddParameter   `json:"final_parameters"`
}

func bbsReplyAddOriginal(t *testing.T) []bbsReplyAddCase {
	t.Helper()
	f, err := os.Open("testdata/csharp_wap_bbs_reply_add_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	raw, err := io.ReadAll(g)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "5C449F39ED9EE79E0BBF8C159A6ADF7A412463DA115882912ECB9F0F5696AE8F" {
		t.Fatal("original receipt identity differs")
	}
	var receipt struct {
		Version int
		Strict  bool   `json:"strict_expectations"`
		Source  string `json:"source_sha256"`
		Cases   []bbsReplyAddCase
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || !receipt.Strict || len(receipt.Cases) != 160 || receipt.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("original shape differs")
	}
	return receipt.Cases
}
func bbsReplyAddValue(b bbsReplyAddBox) any {
	n, _ := strconv.ParseInt(b.Number, 10, 64)
	switch b.Kind {
	case "null":
		return nil
	case "text":
		return b.Text
	case "date":
		return legacy.CLRDateTimeValue{Ticks: n, Kind: b.DateKind}
	case "System.Int64":
		return n
	case "System.Int32":
		return int32(n)
	case "System.Int16":
		return int16(n)
	case "System.Byte":
		return uint8(n)
	case "bool":
		return b.Number == "1"
	case "dbnull":
		return &WAPCountDBNull{}
	default:
		return b
	}
}
func bbsReplyAddBoxValue(v any) bbsReplyAddBox {
	b := bbsReplyAddBox{Kind: "null"}
	switch value := v.(type) {
	case legacy.Text:
		if value != nil {
			b.Kind, b.Text = "text", value
		}
	case legacy.CLRDateTimeValue:
		b.Kind, b.Number, b.DateKind = "date", strconv.FormatInt(value.Ticks, 10), value.Kind
	case int64:
		b.Kind, b.Number = "System.Int64", strconv.FormatInt(value, 10)
	case int32:
		b.Kind, b.Number = "System.Int32", strconv.FormatInt(int64(value), 10)
	case int16:
		b.Kind, b.Number = "System.Int16", strconv.FormatInt(int64(value), 10)
	case uint8:
		b.Kind, b.Number = "System.Byte", strconv.FormatInt(int64(value), 10)
	case bool:
		b.Kind, b.Number = "bool", "0"
		if value {
			b.Number = "1"
		}
	case *WAPCountDBNull:
		b.Kind = "dbnull"
	case bbsReplyAddBox:
		return value
	}
	return b
}
func bbsReplyAddModelSet(m *WAPBBSReplyModel, name string, value any) {
	text, _ := value.(legacy.Text)
	n, _ := value.(int64)
	switch name {
	case "devid":
		m.DevID = text
	case "userid":
		m.UserID = n
	case "nickname":
		m.Nickname = text
	case "classid":
		m.ClassID = n
	case "bookid":
		m.BookID = n
	case "content":
		m.Content = text
	case "redate":
		m.ReDate = value.(legacy.CLRDateTimeValue)
	case "myGetMoney":
		m.MyGetMoney = n
	case "book_top":
		m.BookTop = n
	case "HangBiaoShi":
		m.HangBiaoShi = n
	case "ischeck":
		m.IsCheck = n
	case "isdown":
		m.IsDown = n
	case "reply":
		m.Reply = n
	}
}
func bbsReplyAddModelSnapshot(m *WAPBBSReplyModel) map[string]bbsReplyAddBox {
	if m == nil {
		return nil
	}
	values := []any{m.DevID, m.UserID, m.Nickname, m.ClassID, m.BookID, m.Content, m.ReDate, m.MyGetMoney, m.BookTop, m.HangBiaoShi, m.IsCheck, m.IsDown, m.Reply}
	names := []string{"devid", "userid", "nickname", "classid", "bookid", "content", "redate", "myGetMoney", "book_top", "HangBiaoShi", "ischeck", "isdown", "reply"}
	r := make(map[string]bbsReplyAddBox)
	for i, n := range names {
		r[n] = bbsReplyAddBoxValue(values[i])
	}
	return r
}
func bbsReplyAddParametersSnapshot(ps []*WAPBBSReplyParameter) []*bbsReplyAddParameter {
	if ps == nil {
		return nil
	}
	r := make([]*bbsReplyAddParameter, len(ps))
	for i, p := range ps {
		if p == nil {
			continue
		}
		size := 0
		if text, ok := p.Value.(legacy.Text); ok {
			size = len(text)
		}
		r[i] = &bbsReplyAddParameter{Name: p.Name, Type: p.Type, Size: size, Direction: 1, Value: bbsReplyAddBoxValue(p.Value)}
	}
	return r
}
func TestWAPBBSReplyAddOriginal(t *testing.T) {
	probe := errors.New("controlled original ProbeException")
	names := []string{"devid", "userid", "nickname", "classid", "bookid", "content", "redate", "myGetMoney", "book_top", "HangBiaoShi", "ischeck", "isdown", "reply"}
	for _, c := range bbsReplyAddOriginal(t) {
		t.Run(c.Name, func(t *testing.T) {
			var model *WAPBBSReplyModel
			if !c.NullModel {
				model = NewWAPBBSReplyModel()
				for n, v := range c.Input {
					bbsReplyAddModelSet(model, n, bbsReplyAddValue(v))
				}
			}
			var events []*WAPBBSReplyAddEvent
			queries := []bbsReplyAddQuery{}
			steps := WAPBBSReplyAddSteps{
				Connection: func() (any, error) { return c.Owner, nil },
				Observe: func(e *WAPBBSReplyAddEvent) error {
					if c.Mutate && e.Stage == "parameter-value" {
						for i, n := range names {
							if "@"+n == e.Name && i+1 < len(names) {
								next := names[i+1]
								var v any = int64(1000 + i)
								if next == "redate" {
									v = legacy.CLRDateTimeValue{Ticks: 638500000000000000 + int64(i), Kind: 1}
								} else if next == "devid" || next == "nickname" || next == "content" {
									v = legacy.TextFromString("mutated-" + n)
								}
								bbsReplyAddModelSet(model, next, v)
							}
						}
					}
					events = append(events, e)
					if len(events) == c.FailAt {
						return probe
					}
					return nil
				},
				ExecuteScalar: func(owner any, cmd int32, source legacy.Text, ps []*WAPBBSReplyParameter) (any, error) {
					q := bbsReplyAddQuery{Owner: owner.(legacy.Text), Command: cmd, SQL: source, Raw: bbsReplyAddParametersSnapshot(ps)}
					if err := WAPBBSReplyAddPrepareParameters(ps); err != nil {
						return nil, err
					}
					q.Normalized = bbsReplyAddParametersSnapshot(ps)
					queries = append(queries, q)
					return bbsReplyAddValue(c.Scalar), nil
				},
			}
			// Exotic IConvertible is an explicit controlled boundary, not a Go
			// default converter claim. The original converter outcome is frozen.
			if c.Scalar.Kind == "System.Decimal" || c.Scalar.Kind == "System.Double" {
				steps.ConvertInt64 = func(any) (int64, error) {
					if c.Exception != "" {
						return 0, errors.New(c.Exception)
					}
					return strconv.ParseInt(*c.Result, 10, 64)
				}
			}
			var result int64
			var err error
			if c.NullDAL {
				err = legacy.ErrCLRNullString
			} else {
				result, err = WAPBBSReplyAdd(model, steps)
			}
			if c.Result != nil {
				if err != nil || strconv.FormatInt(result, 10) != *c.Result {
					t.Fatal("original return differs", result, err)
				}
			} else if err == nil {
				t.Fatal("original exception lost")
			}
			if c.FailAt > 0 && !errors.Is(err, probe) {
				t.Fatal("controlled failure lost", err)
			}
			if c.Scalar.Kind == "text" && c.Exception == "System.FormatException" && !errors.Is(err, legacy.ErrCLRFormat) {
				t.Fatal("original string FormatException differs", err)
			}
			if c.Scalar.Kind == "text" && c.Exception == "System.OverflowException" && !errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal("original string OverflowException differs", err)
			}
			if (c.NullModel || c.NullDAL) && !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("original NullReferenceException differs", err)
			}
			if (c.Scalar.Kind == "date" || c.Scalar.Kind == "dbnull") && !errors.Is(err, ErrWAPBBSReplyAddInvalidCast) {
				t.Fatal("original InvalidCastException differs", err)
			}
			got := []bbsReplyAddEvent{}
			var ps []*WAPBBSReplyParameter
			for _, e := range events {
				v := (*bbsReplyAddBox)(nil)
				if e.Value != nil {
					box := bbsReplyAddBoxValue(e.Value)
					v = &box
				}
				got = append(got, bbsReplyAddEvent{e.Stage, e.Name, e.Number, e.Text, v, e.Completed})
				if e.Stage == "parameter-array-new" && e.Completed {
					ps = make([]*WAPBBSReplyParameter, 13)
				}
				if e.Stage == "parameter-new" && e.Completed {
					for i, n := range names {
						if "@"+n == e.Name {
							ps[i] = e.Parameter
						}
					}
				}
			}
			if !reflect.DeepEqual(got, c.Events) {
				t.Fatalf("original ordered trace differs\ngot %#v\nwant %#v", got, c.Events)
			}
			if !reflect.DeepEqual(queries, c.Queries) || !reflect.DeepEqual(bbsReplyAddParametersSnapshot(ps), c.FinalParameters) || !reflect.DeepEqual(bbsReplyAddModelSnapshot(model), c.FinalModel) {
				t.Fatal("original query/parameters/model differs", queries, c.Queries, bbsReplyAddParametersSnapshot(ps), c.FinalParameters, bbsReplyAddModelSnapshot(model), c.FinalModel)
			}
		})
	}
}

func TestWAPBBSReplyAddPendingBoundaries(t *testing.T) {
	_, err := WAPBBSReplyAdd(NewWAPBBSReplyModel(), WAPBBSReplyAddSteps{})
	if !errors.Is(err, ErrWAPBBSReplyAddPending) {
		t.Fatal(err)
	}
	for _, v := range []any{bbsReplyAddBox{Kind: "System.Decimal"}, float64(2.5)} {
		if _, err := WAPBBSReplyAddConvertInt64(v); !errors.Is(err, ErrWAPBBSReplyAddPending) {
			t.Fatal("unproven converter defaulted", v, err)
		}
	}
	id, err := WAPBBSReplyAdd(NewWAPBBSReplyModel(), WAPBBSReplyAddSteps{
		Connection:    func() (any, error) { return nil, nil },
		ExecuteScalar: func(any, int32, legacy.Text, []*WAPBBSReplyParameter) (any, error) { return legacy.Text(nil), nil },
		ConvertInt64:  func(any) (int64, error) { t.Fatal("CLR null scalar reached Convert"); return 0, nil },
	})
	if id != 1 || err != nil {
		t.Fatal("typed null scalar is not CLR null", id, err)
	}
}
