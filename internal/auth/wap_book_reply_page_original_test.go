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

type replyPageInput struct {
	Name, ClassID, Path, Version, Action, ID, LPage, OT, Reply, SendMsg legacy.Text
	Instance, Limit, Interval, Tip, Continuation, Failure               legacy.Text
	ColumnNull                                                          bool `json:"column_null"`
	SiteNull                                                            bool `json:"site_null"`
	InitialBook                                                         bool `json:"initial_book"`
	MissingBook                                                         bool `json:"missing_book"`
	FailureOrdinal                                                      int  `json:"failure_ordinal"`
}

type replyPageOriginalCase struct {
	Name        string
	Input       replyPageInput
	Constructor bool
	Error       struct{ Exception, Terminal *string }
	ConfigReads int `json:"config_reads"`
	ListCalls   int `json:"list_calls"`
	AddCalls    int `json:"add_calls"`
	Events      []json.RawMessage
	State       json.RawMessage
}

type replyPageProbeError struct {
	Stage    string
	Terminal bool
}

func (e *replyPageProbeError) Error() string { return "controlled reply page: " + e.Stage }

func replyPageValue(value any) any {
	if value == nil {
		return nil
	}
	v := reflect.ValueOf(value)
	if (v.Kind() == reflect.Pointer || v.Kind() == reflect.Slice) && v.IsNil() {
		return nil
	}
	switch x := value.(type) {
	case legacy.Text:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case uint16:
		return int(x)
	case *legacy.Text:
		return map[string]any{"text": *x, "length": len(*x), "capacity": cap(*x)}
	case *WAPBBSModel:
		return map[string]any{"id": strconv.FormatInt(x.ID, 10), "book_classid": strconv.FormatInt(x.BookClassID, 10)}
	case *struct{}:
		return "saved-bbs-bll"
	default:
		return value
	}
}

func replyPageState(s *WAPBookReplyState) any {
	values := map[string]any{
		"a": s.InstanceName, "action": s.Action, "linkURL": s.LinkURL, "condition": s.Condition,
		"ERROR": s.ERROR, "INFO": s.INFO, "id": s.ID, "lpage": s.LPage, "ot": s.OT,
		"facelist": s.Faces, "facelistImg": s.FaceImages, "reShowInfo": s.ReplyShowInfo,
		"listVo": s.ReplyList, "listVoTop": s.ReplyListTop, "bookVo": s.Book, "bbsbll": s.BBSBLL,
		"strhtml": s.HTML, "kk": s.K, "index": s.Index, "total": s.Total,
		"pageSize": s.PageSize, "CurrentPage": s.CurrentPage, "getmoney": s.GetMoney,
		"getexpr": s.GetExpr, "getTodayMoney": s.GetTodayMoney, "allMoney": s.AllMoney,
		"reply": s.Reply, "KL_CheckBBSreCount": s.CheckBBSReCount, "KL_CheckIPTime": s.CheckIPTime,
		"needpwFlag": s.NeedPasswordFlag, "contentmax": s.ContentMax, "sendmsg": s.SendMsg,
	}
	for name, value := range values {
		values[name] = replyPageValue(value)
	}
	return values
}

func replyPageJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	result, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func replyPageEqual(t *testing.T, got any, want json.RawMessage, label string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(replyPageJSON(t, got), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("%s differs\ngot %s\nwant %s", label, replyPageJSON(t, got), want)
	}
}

func TestWAPBookReplyPageOriginal(t *testing.T) {
	file, err := os.Open("testdata/csharp_wap_book_reply_page_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer zipped.Close()
	raw, err := io.ReadAll(zipped)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "626BB34F6FE075FD39FB80C45360EF80B5FE52EC5FE5BBA8932373ADC134706E" {
		t.Fatal("original reply-page receipt changed")
	}
	var receipt struct {
		WebsiteSHA string `json:"website_sha256"`
		ClassSHA   string `json:"class_sha256"`
		Audit      struct {
			Shapes []struct {
				Method       string
				Instructions int
				Handlers     int
				IL           []string
			}
		}
		Constructors, Cases []replyPageOriginalCase
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(receipt.Constructors) != 13 || len(receipt.Cases) != 186 || len(receipt.Audit.Shapes) != 4 {
		t.Fatal("original receipt identity/accounting changed")
	}
	for i, count := range []int{101, 265, 37, 64} {
		shape := receipt.Audit.Shapes[i]
		if shape.Instructions != count || len(shape.IL) != count || (i < 2 && shape.Handlers != 0) {
			t.Fatal("original complete IL/handler evidence changed", shape.Method)
		}
	}
	for _, c := range append(receipt.Constructors, receipt.Cases...) {
		t.Run(c.Name, func(t *testing.T) {
			var state *WAPBookReplyState
			var got []json.RawMessage
			failures, configReads, lists, adds := 0, 0, 0, 0
			observe := func(e *WAPBookReplyEvent) error {
				args := make([]any, len(e.Args))
				for i, value := range e.Args {
					args[i] = replyPageValue(value)
				}
				got = append(got, replyPageJSON(t, map[string]any{"stage": e.Stage, "name": e.Name, "value": replyPageValue(e.Value), "args": args, "state": replyPageState(state)}))
				if e.Stage == "config" {
					configReads++
				}
				if e.Stage == "showclass" {
					lists++
				}
				if e.Stage == "add" {
					adds++
				}
				if c.Input.Failure.String() == e.Stage {
					failures++
					if failures == c.Input.FailureOrdinal {
						return &replyPageProbeError{Stage: e.Stage}
					}
				}
				return nil
			}
			config := func(name legacy.Text) (legacy.Text, error) {
				switch name.String() {
				case "InstanceName":
					return c.Input.Instance, nil
				case "KL_CheckBBSreCount":
					return c.Input.Limit, nil
				case "KL_CheckIPTime":
					return c.Input.Interval, nil
				}
				t.Fatal("unexpected config", name.String())
				return nil, nil
			}
			var runErr error
			if c.Constructor {
				state, runErr = newWAPBookReplyState(config, &wapBookReplyConstructorHooks{Before: func(s *WAPBookReplyState) { state = s }, Observe: observe})
			} else {
				state, runErr = NewWAPBookReplyState(func(name legacy.Text) (legacy.Text, error) {
					values := map[string]string{"InstanceName": "instance-A", "KL_CheckBBSreCount": "4", "KL_CheckIPTime": "30"}
					return legacy.TextFromString(values[name.String()]), nil
				})
				if runErr != nil {
					t.Fatal(runErr)
				}
				state.SiteID, state.ClassID = legacy.TextFromString("1000"), c.Input.ClassID
				state.Class = &WAPClassModel{TypePath: c.Input.Path}
				if c.Input.ColumnNull {
					state.Class = nil
				}
				site := NewWAPUserModel()
				site.Version, state.Site = c.Input.Version, site
				if c.Input.SiteNull {
					state.Site = (*WAPUserModel)(nil)
				}
				if c.Input.InitialBook {
					state.Book = NewWAPBBSModel()
					state.Book.ID, state.Book.BookClassID = 201, 43
				}
				mode := func(stage string, setting legacy.Text) error {
					if textEqual(setting, "terminal") {
						return &replyPageProbeError{Stage: stage, Terminal: true}
					}
					if textEqual(setting, "throw") {
						return &replyPageProbeError{Stage: stage}
					}
					return nil
				}
				bll := &struct{}{}
				steps := WAPBookReplyPageSteps{
					Observe: observe,
					RequestValue: func(name legacy.Text) (legacy.Text, error) {
						values := map[string]legacy.Text{"action": c.Input.Action, "id": c.Input.ID, "lpage": c.Input.LPage, "ot": c.Input.OT, "reply": c.Input.Reply, "sendmsg": c.Input.SendMsg}
						return values[name.String()], nil
					},
					NewBBSBLL: func(legacy.Text) (any, error) { return bll, nil },
					GetModel: func(owner any, id int64) (*WAPBBSModel, error) {
						if owner != bll {
							t.Fatal("saved GetModel receiver changed")
						}
						if c.Input.MissingBook {
							return nil, nil
						}
						book := NewWAPBBSModel()
						book.ID, book.BookClassID = 101, 42
						return book, nil
					},
					ShowTip:   func(legacy.Text, legacy.Text) error { return mode("tip", c.Input.Tip) },
					ShowClass: func(*WAPBookReplyState) error { return mode("showclass", c.Input.Continuation) },
					Add:       func(*WAPBookReplyState) error { return mode("add", c.Input.Continuation) },
				}
				steps.Model.UserText = func(model any, name string) (legacy.Text, error) {
					if model != site || name != "Version" {
						t.Fatal("wrong site getter", name)
					}
					return site.Version, nil
				}
				runErr = LoadWAPBookReplyPage(state, steps)
			}
			var exception, terminal *string
			if runErr != nil {
				kind := "unmapped"
				var probe *replyPageProbeError
				switch {
				case errors.As(runErr, &probe):
					kind = "System.InvalidOperationException"
					if probe.Terminal {
						kind, terminal = "LegacyWapBookReplyPageOracle+Terminal", &probe.Stage
					}
				case errors.Is(runErr, legacy.ErrCLRNullString):
					kind = "System.NullReferenceException"
				case errors.Is(runErr, legacy.ErrCLRInt64ArgumentNull):
					kind = "System.ArgumentNullException"
				case errors.Is(runErr, legacy.ErrCLRFormat):
					kind = "System.FormatException"
				case errors.Is(runErr, legacy.ErrCLROverflow):
					kind = "System.OverflowException"
				}
				exception = &kind
			}
			if !reflect.DeepEqual(exception, c.Error.Exception) || !reflect.DeepEqual(terminal, c.Error.Terminal) || configReads != c.ConfigReads || lists != c.ListCalls || adds != c.AddCalls {
				t.Fatal("original error/continuation accounting changed", runErr, exception, c.Error, configReads, lists, adds)
			}
			if len(got) != len(c.Events) {
				t.Fatal("original event count differs", len(got), len(c.Events), runErr)
			}
			for i := range got {
				replyPageEqual(t, got[i], c.Events[i], fmt.Sprintf("event %d", i))
			}
			replyPageEqual(t, replyPageState(state), c.State, "final derived state")
		})
	}
}
