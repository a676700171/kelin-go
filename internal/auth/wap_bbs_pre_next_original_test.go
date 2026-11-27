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
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type bbsPreNextResponse struct {
	Mode      string
	IDKind    string `json:"id_kind"`
	TitleKind string `json:"title_kind"`
	ID, Title legacy.Text
	Rows      int
}

type bbsPreNextInput struct {
	Ver, Lang, SiteID, ClassID, ID, MyOrder legacy.Text
	HTTPStart                               legacy.Text `json:"http_start"`
	First, Second                           bbsPreNextResponse
	Failure                                 string
	FailureOrdinal                          int `json:"failure_ordinal"`
	ExpectedQueries                         int `json:"expected_queries"`
}

type bbsPreNextOriginalCase struct {
	Name           string
	Input          bbsPreNextInput
	Result         legacy.Text
	Error          *bbsAccessOriginalError
	PartialBuilder legacy.Text `json:"partial_builder"`
	QueryCalls     int         `json:"query_calls"`
	FaultHits      int         `json:"injected_fault_hits"`
	Events         []WAPBBSPreNextEvent
}

type bbsPreNextFault struct{ Stage string }

func (e *bbsPreNextFault) Error() string { return "controlled:" + e.Stage }
func (*bbsPreNextFault) CLRType() string { return "System.InvalidOperationException" }

type bbsPreNextThrowBox struct{}

func bbsPreNextFixtureDataset(t *testing.T, input bbsPreNextResponse) *WAPCounterDataset {
	t.Helper()
	if input.Mode == "null" {
		return nil
	}
	if input.Mode == "no-tables" {
		return &WAPCounterDataset{Tables: &WAPCounterTables{}}
	}
	box := func(kind string, text legacy.Text) any {
		switch kind {
		case "string":
			return &WAPCountString{Value: text}
		case "dbnull":
			return &WAPCountDBNull{}
		case "null-text":
			return legacy.Text(nil)
		case "throw-text":
			return &bbsPreNextThrowBox{}
		case "int64", "int32", "int16":
			n, err := strconv.ParseInt(text.String(), 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "int32" {
				return &WAPCounterInt32{Value: int32(n)}
			}
			if kind == "int16" {
				return &WAPBBSListInt16{Value: int16(n)}
			}
			return &WAPCountInt64{Value: n}
		default:
			t.Fatalf("unknown original pre-next cell kind %q", kind)
			return nil
		}
	}
	rows := make([]*WAPCounterRow, input.Rows)
	for i := range rows {
		id, title := input.ID, input.Title
		if i != 0 {
			id, title = legacy.TextFromString("999"), legacy.TextFromString("ignored second row")
		}
		cells := map[string]any{
			"userid":       &WAPCountInt64{Value: 1000},
			"book_classid": &WAPCountInt64{Value: 1000},
		}
		idName, titleName := "id", "book_title"
		if input.Mode == "casefold" {
			idName, titleName = "ID", "BOOK_TITLE"
		}
		if input.Mode != "missing-id" {
			if input.Mode == "ambiguous" {
				cells["ID"], cells["Id"] = box(input.IDKind, id), box(input.IDKind, id)
			} else {
				cells[idName] = box(input.IDKind, id)
			}
		}
		if input.Mode != "missing-title" {
			cells[titleName] = box(input.TitleKind, title)
		}
		rows[i] = &WAPCounterRow{Cells: cells}
	}
	return NewWAPCounterDataset(rows)
}

func bbsPreNextCLRType(err error) string {
	if err == nil {
		return ""
	}
	var typed interface{ CLRType() string }
	if errors.As(err, &typed) {
		return typed.CLRType()
	}
	switch {
	case errors.Is(err, legacy.ErrCLRNullString):
		return "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		return "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		return "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		return "System.OverflowException"
	default:
		return fmt.Sprintf("unmapped:%T", err)
	}
}

func TestWAPBBSPreNextOriginalRetainedIL(t *testing.T) {
	f, err := os.Open("testdata/csharp_wap_bbs_pre_next_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	bytes, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(bytes)) != "7AED96EBD87F588BEA8688697FC475A07C127754829CABAA31346B4FDFE01B25" {
		t.Fatal("original complete GetPreNextTitle receipt identity differs")
	}
	var receipt struct {
		Version int
		SHA     string `json:"original_sha256"`
		Culture string
		Prepare struct {
			DAL, BLL struct {
				Instructions int
				SHA          string `json:"il_sha256_utf8"`
				IL           []string
				Handlers     []json.RawMessage
			}
			StaticRan    bool `json:"original_static_initializers_executed"`
			Constructors bool `json:"original_constructors_executed"`
			Whole        bool `json:"whole_selected_methods_retained"`
			SQLHTTP      bool `json:"sql_or_http_executed"`
		}
		Cases []bbsPreNextOriginalCase
	}
	if err := json.Unmarshal(bytes, &receipt); err != nil {
		t.Fatal(err)
	}
	a := receipt.Prepare
	if receipt.Version != 1 || receipt.SHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || receipt.Culture != "zh-CN" || len(receipt.Cases) != 63 || a.StaticRan || a.Constructors || a.SQLHTTP || !a.Whole {
		t.Fatal("original GetPreNextTitle scope or case accounting differs")
	}
	if a.DAL.Instructions != 404 || len(a.DAL.IL) != 404 || len(a.DAL.Handlers) != 0 || a.DAL.SHA != "49266ACEEC72EED3EBE95E1EAB61EA7985F8AE7289CD5A7FB7F0C5C50AEA73B7" || fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(a.DAL.IL, "\n")))) != a.DAL.SHA || a.BLL.Instructions != 20 || len(a.BLL.IL) != 20 || len(a.BLL.Handlers) != 0 || a.BLL.SHA != "C48D42B4E2EB9C841F4D47D665DB9B11A0A01665D8384D64E9FDA45DDF471742" || fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(a.BLL.IL, "\n")))) != a.BLL.SHA {
		t.Fatal("complete original DAL/BLL method identity differs")
	}
	for _, original := range receipt.Cases {
		t.Run(original.Name, func(t *testing.T) {
			in := original.Input
			var events []WAPBBSPreNextEvent
			queries, hits := 0, 0
			format := WAPBBSListFormattingZhCN()
			nativeText := WAPCounterDatasetSteps(format).ToString
			p := WAPBBSPreNextSteps{
				Formatting: format,
				Connection: func() (any, error) { return "fixture-connection-not-a-live-DSN", nil },
				ExecuteDataset: func(owner any, kind int32, command legacy.Text, parameters []*WAPCounterParameter) (*WAPCounterDataset, error) {
					queries++
					if owner != "fixture-connection-not-a-live-DSN" || kind != 1 || parameters == nil || len(parameters) != 0 || queries > 2 {
						t.Fatal("original controlled ExecuteDataset shape differs")
					}
					response := in.First
					if queries == 2 {
						response = in.Second
					}
					return bbsPreNextFixtureDataset(t, response), nil
				},
				ToString: func(value any) (legacy.Text, error) {
					if _, ok := value.(*bbsPreNextThrowBox); ok {
						return nil, &bbsPreNextFault{Stage: "object-ToString"}
					}
					return nativeText(value)
				},
				Observe: func(e *WAPBBSPreNextEvent) error {
					events = append(events, *e)
					if e.Stage == in.Failure {
						hits++
						if hits == in.FailureOrdinal {
							return &bbsPreNextFault{Stage: e.Stage}
						}
					}
					return nil
				},
			}
			result, err := WAPBBSGetPreNextTitle(in.Ver, in.Lang, in.HTTPStart, in.SiteID, in.ClassID, in.ID, in.MyOrder, p)
			expectedType := ""
			if original.Error != nil {
				expectedType = original.Error.Type
			}
			if !reflect.DeepEqual(result, original.Result) || bbsPreNextCLRType(err) != expectedType {
				t.Fatalf("original output/error differs: got=%v err=%T %v want=%v type=%s", result, err, err, original.Result, expectedType)
			}
			if !reflect.DeepEqual(events, original.Events) {
				for i := 0; i < len(events) && i < len(original.Events); i++ {
					if !reflect.DeepEqual(events[i], original.Events[i]) {
						t.Fatalf("original operation/partial builder differs at event %d: got=%+v want=%+v", i, events[i], original.Events[i])
					}
				}
				t.Fatalf("original event length differs: got=%d want=%d", len(events), len(original.Events))
			}
			var partial legacy.Text
			if len(events) > 0 {
				partial = events[len(events)-1].Builder
			}
			if !reflect.DeepEqual(partial, original.PartialBuilder) || hits != original.FaultHits {
				t.Fatal("original failure partial builder or fault accounting differs")
			}
			queryAttempts := 0
			for _, e := range events {
				if e.Stage == "query" {
					queryAttempts++
				}
			}
			if queryAttempts != original.QueryCalls || queries != original.QueryCalls && in.Failure != "query" {
				t.Fatal("original query attempts/completions differ")
			}
		})
	}
}

func TestWAPBBSPreNextPendingIsNotEmptySuccess(t *testing.T) {
	txt := legacy.TextFromString
	_, err := WAPBBSGetPreNextTitle(txt("2"), txt("zh"), txt("/fixture"), txt("1000"), txt("42"), txt("101"), txt("desc"), WAPBBSPreNextSteps{Formatting: WAPBBSListFormattingZhCN()})
	if !errors.Is(err, ErrWAPBBSPreNextPending) {
		t.Fatal("missing saved connection cannot become empty success", err)
	}
}
