package auth

import (
	"compress/gzip"
	"context"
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

type replyGuardOriginalInput struct {
	Site, User, Book, Count, Stype, ClassID, Owner, IP legacy.Text
	PageOwner                                          legacy.Text `json:"page_owner"`
	Dataset                                            string
	Rows                                               int
	Kinds                                              []string
	Values                                             []legacy.Text
	IPTime, Elapsed                                    string
	FailAt                                             int  `json:"fail_at"`
	NullMain                                           bool `json:"null_main"`
	MutateOwner                                        bool `json:"mutate_owner"`
}
type replyGuardOriginalEvent struct {
	Stage, Name, Number *string
	Text                legacy.Text
	Completed           bool
}
type replyGuardOriginalCase struct {
	Name, Method  string
	Input         replyGuardOriginalInput
	Result, Error *string
	Events        []replyGuardOriginalEvent
}
type replyGuardOriginalProbe struct{}

func (*replyGuardOriginalProbe) Error() string { return "controlled original guard boundary" }

type replyGuardNullText struct{}

func replyGuardOriginalError(err error) *string {
	if err == nil {
		return nil
	}
	var kind string
	var probe *replyGuardOriginalProbe
	var typed interface{ CLRType() string }
	switch {
	case errors.As(err, &probe):
		kind = "LegacyWapReplyGuardsOracle+ProbeException"
	case errors.Is(err, legacy.ErrCLRNullString):
		kind = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		kind = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		kind = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		kind = "System.OverflowException"
	case errors.As(err, &typed):
		kind = typed.CLRType()
	default:
		kind = err.Error()
	}
	return &kind
}
func TestWAPReplyGuardsOriginal(t *testing.T) {
	f, err := os.Open("testdata/csharp_wap_reply_guards_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	raw, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != "3045637A8DC7FE56CAC1CF14AEC13C603DC4C65AF9CAD7CA42FA754F064C8399" {
		t.Fatal("frozen original receipt differs", got)
	}
	var fixture struct {
		Version  int
		Strict   bool   `json:"strict_expectations"`
		ClassSHA string `json:"class_sha256"`
		WebSHA   string `json:"web_sha256"`
		Cases    []replyGuardOriginalCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || !fixture.Strict || len(fixture.Cases) != 247 || fixture.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.WebSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("original identity/strict case accounting differs")
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			in := tc.Input
			var events []*replyGuardOriginalEvent
			ptr := func(s string) *string { return &s }
			begin := func(stage string, name *string, text legacy.Text) (*replyGuardOriginalEvent, error) {
				e := &replyGuardOriginalEvent{Stage: ptr(stage), Name: name, Text: text}
				events = append(events, e)
				if len(events) == in.FailAt {
					return e, &replyGuardOriginalProbe{}
				}
				return e, nil
			}
			p := (*WAPCacheRuntime)(nil).ReplyGuardSteps(context.Background())
			owner := in.Owner
			p.Connection = func() (any, error) {
				e, err := begin("connection", nil, owner)
				if err != nil {
					return nil, err
				}
				saved := owner
				if in.MutateOwner {
					owner = legacy.TextFromString("replacement-tool")
				}
				e.Completed = true
				return saved, nil
			}
			value := func(i int) any {
				switch in.Kinds[i] {
				case "int32":
					n, _ := strconv.ParseInt(in.Values[i].String(), 10, 32)
					return &WAPCounterInt32{Value: int32(n)}
				case "int64":
					n, _ := strconv.ParseInt(in.Values[i].String(), 10, 64)
					return &WAPCountInt64{Value: n}
				case "dbnull":
					return &WAPCountDBNull{}
				case "null-text":
					return &replyGuardNullText{}
				default:
					return &WAPCountString{Value: in.Values[i]}
				}
			}
			p.ExecuteDataset = func(saved any, command int32, sql legacy.Text) (*WAPCounterDataset, error) {
				s, ok := saved.(legacy.Text)
				if !ok || command != 1 {
					t.Fatal("saved owner/command differs")
				}
				e, err := begin("query", ptr(s.String()), sql)
				if err != nil {
					return nil, err
				}
				var d *WAPCounterDataset
				if in.Dataset != "null" {
					d = &WAPCounterDataset{Tables: &WAPCounterTables{}}
					if in.Dataset != "no-tables" {
						d = NewWAPCounterDataset(nil)
						for j := 0; j < in.Rows; j++ {
							row := &WAPCounterRow{Cells: map[string]any{}}
							if in.Dataset != "missing-columns" {
								for i, n := range []string{"n", "lockdate", "dd"} {
									row.Cells[n] = value(i)
								}
							}
							d.Tables.Values[0].Rows.Values = append(d.Tables.Values[0].Rows.Values, row)
						}
					}
				}
				n := strconv.Itoa(in.Rows)
				if in.Dataset == "null" {
					n = "null"
				}
				e.Number = &n
				e.Completed = true
				return d, nil
			}
			tables, table, rows, count, row, cell, toString := p.Tables, p.Table, p.Rows, p.Count, p.Row, p.Cell, p.ToString
			p.Tables = func(v any) (any, error) {
				e, err := begin("tables", nil, nil)
				if err != nil {
					return nil, err
				}
				r, err := tables(v)
				if err == nil {
					e.Completed = true
				}
				return r, err
			}
			p.Table = func(v any, i int32) (any, error) {
				e, err := begin("table", nil, nil)
				if err != nil {
					return nil, err
				}
				e.Number = ptr(strconv.Itoa(int(i)))
				r, err := table(v, i)
				if err == nil {
					e.Completed = true
				}
				return r, err
			}
			p.Rows = func(v any) (any, error) {
				e, err := begin("rows", nil, nil)
				if err != nil {
					return nil, err
				}
				r, err := rows(v)
				if err == nil {
					e.Completed = true
				}
				return r, err
			}
			p.Count = func(v any) (int32, error) {
				e, err := begin("count", nil, nil)
				if err != nil {
					return 0, err
				}
				r, err := count(v)
				if err == nil {
					e.Number = ptr(strconv.Itoa(int(r)))
					e.Completed = true
				}
				return r, err
			}
			p.Row = func(v any, i int32) (any, error) {
				e, err := begin("row", nil, nil)
				if err != nil {
					return nil, err
				}
				e.Number = ptr(strconv.Itoa(int(i)))
				r, err := row(v, i)
				if err == nil {
					e.Completed = true
				}
				return r, err
			}
			p.Cell = func(v any, name legacy.Text) (any, error) {
				e, err := begin("cell", ptr(name.String()), nil)
				if err != nil {
					return nil, err
				}
				r, err := cell(v, name)
				if err == nil {
					e.Completed = true
				}
				return r, err
			}
			p.ToString = func(v any) (legacy.Text, error) {
				e, err := begin("to-string", nil, nil)
				if err != nil {
					return nil, err
				}
				var r legacy.Text
				if _, ok := v.(*replyGuardNullText); !ok {
					r, err = toString(v)
				}
				if err == nil {
					e.Text = r
					e.Completed = true
				}
				return r, err
			}
			p.ParseInt64 = func(v legacy.Text) (int64, error) {
				e, err := begin("parse", nil, v)
				if err != nil {
					return 0, err
				}
				n, err := legacy.ParseCLRInt64ZhCN(v)
				if err == nil {
					e.Number = ptr(strconv.FormatInt(n, 10))
					e.Completed = true
				}
				return n, err
			}
			p.IsNumeric = func(v legacy.Text) (bool, error) {
				e, err := begin("numeric", nil, v)
				if err != nil {
					return false, err
				}
				b, err := legacy.CLRIsNumericZhCN(v)
				if err == nil {
					n := "0"
					if b {
						n = "1"
					}
					e.Number = &n
					e.Completed = true
				}
				return b, err
			}
			var result *string
			var runErr error
			switch tc.Method {
			case "isHasReplyToday":
				var b bool
				b, runErr = IsWAPHasReplyToday(in.Site, in.User, in.Book, p)
				if runErr == nil {
					n := "0"
					if b {
						n = "1"
					}
					result = &n
				}
			case "CheckUserBBSCount":
				var b bool
				b, runErr = CheckWAPUserBBSCount(in.Site, in.User, in.Count, in.Stype, p)
				if runErr == nil {
					n := "0"
					if b {
						n = "1"
					}
					result = &n
				}
			case "isLockuser":
				var n int64
				n, runErr = IsWAPLockUser(in.Site, in.User, in.ClassID, p)
				if runErr == nil {
					result = ptr(strconv.FormatInt(n, 10))
				}
			case "isCheckIPTime":
				main := &struct{}{}
				steps := WAPCheckIPTimeSteps{MainBLL: func() (any, error) {
					e, err := begin("page-field", ptr("MainBll"), nil)
					if err != nil {
						return nil, err
					}
					e.Completed = true
					if in.NullMain {
						return nil, nil
					}
					e.Text = in.PageOwner
					return main, nil
				}, Text: func(name string) (legacy.Text, error) {
					e, err := begin("page-field", ptr(name), nil)
					if err != nil {
						return nil, err
					}
					r := in.IP
					if name == "siteid" {
						r = in.Site
					} else if name == "userid" {
						r = in.User
					}
					e.Text = r
					e.Completed = true
					return r, nil
				}, UserActionTime: func(saved any, site, user, ip, unit legacy.Text) (int64, error) {
					if saved != main || unit.String() != "ss" {
						t.Fatal("wrong saved MainBLL")
					}
					text := concatWAPGateText(site, legacy.TextFromString("|"), user, legacy.TextFromString("|"), ip, legacy.TextFromString("|"), unit)
					e, err := begin("action-time", ptr(in.PageOwner.String()), text)
					if err != nil {
						return 0, err
					}
					n, _ := strconv.ParseInt(in.Elapsed, 10, 64)
					e.Number = ptr(strconv.FormatInt(n, 10))
					e.Completed = true
					return n, nil
				}}
				iptime, _ := strconv.ParseInt(in.IPTime, 10, 64)
				var b bool
				b, runErr = IsWAPCheckIPTime(iptime, steps)
				if runErr == nil {
					n := "0"
					if b {
						n = "1"
					}
					result = &n
				}
			default:
				t.Fatal("unknown original method")
			}
			if !reflect.DeepEqual(result, tc.Result) || !reflect.DeepEqual(replyGuardOriginalError(runErr), tc.Error) {
				t.Fatalf("result/error got %v/%v want %v/%v", result, replyGuardOriginalError(runErr), tc.Result, tc.Error)
			}
			got := make([]replyGuardOriginalEvent, len(events))
			for i, e := range events {
				got[i] = *e
			}
			if !reflect.DeepEqual(got, tc.Events) {
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(tc.Events)
				t.Fatalf("native boundary trace differs\ngot %s\nwant %s", g, w)
			}
		})
	}
}
