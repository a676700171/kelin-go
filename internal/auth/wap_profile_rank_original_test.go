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

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

const profileRankOriginalRawSHA = "4EC2C367DC90A9C5D70845CDB4024282EB1E40E0360D689D6C679D039108C032"

type profileRankOriginalEvent struct {
	Stage         string
	Input, Needle legacy.Text
	Result        *int64
	Exception     *string
}

type profileRankOriginalCase struct {
	Method, Culture string
	Level, Typ      legacy.Text
	Expr, Money     int64
	Medals          legacy.Text
	HTTPStart       legacy.Text `json:"http_start"`
	FailAt          int         `json:"fail_at"`
	OverrideAt      int         `json:"override_at"`
	OverrideValue   int64       `json:"override_value"`
	FailureKind     *string     `json:"failure_kind"`
	Output          struct {
		Result    legacy.Text
		Exception *string
	}
	Events []profileRankOriginalEvent
}

type profileRankOriginalShape struct {
	Method       string
	Instructions int
	SHA          string `json:"il_sha256_utf8"`
	IL           []string
	Stack        int  `json:"max_stack"`
	InitLocals   bool `json:"init_locals"`
	Locals       []string
	Calls        []struct {
		Offset         int
		Opcode, Target string
	}
	Handlers []struct {
		Kind    string
		Start   int    `json:"try_start"`
		End     int    `json:"try_end"`
		Handler int    `json:"handler_start"`
		Last    int    `json:"handler_end"`
		Catch   string `json:"catch_type"`
	}
}

func readProfileRankOriginal(t *testing.T) []profileRankOriginalCase {
	t.Helper()
	raw := replyCacheFrozenRaw(t, "testdata/csharp_wap_profile_rank_v1.json.gz", profileRankOriginalRawSHA)
	var receipt struct {
		Version int
		Source  string `json:"source_sha256"`
		Culture string `json:"culture_boundary"`
		Audit   struct {
			WholeBodies bool `json:"whole_original_bodies"`
			NoCctor     bool `json:"source_static_initializer_not_copied"`
			NoFields    bool `json:"no_fields"`
			NoVendor    bool `json:"no_vendor_dependencies"`
			Hooks       []string
			Boundary    string
			Shapes      []profileRankOriginalShape
		}
		Cases []profileRankOriginalCase
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(receipt.Cases) != 7394 {
		t.Fatal("profile rank original source/case identity differs")
	}
	a := receipt.Audit
	if !a.WholeBodies || !a.NoCctor || !a.NoFields || !a.NoVendor || len(a.Shapes) != 3 || !reflect.DeepEqual(a.Hooks, []string{"System.Int64 System.Int64::Parse(System.String)", "System.Int32 System.String::IndexOf(System.String)"}) || !strings.Contains(a.Boundary, "all original IL/offsets/branches/literals/EH retained") || !strings.Contains(a.Boundary, "No source .cctor/config/SQL/HTTP/network/Go") || !strings.Contains(receipt.Culture, "no ordinal fallback") {
		t.Fatal("profile rank original full-body/side-effect/culture boundary incomplete")
	}
	counts := []int{193, 193, 190}
	hashes := []string{"1C62157885C328025A03C5E1C7E738DACDFC81063AF0CFE146123AFAC1C31B39", "CB9360578F8DF90B7F45922F4CF094045747E7897DA4A7675889FAE77B7B745B", "C52F7F673E414F1C52F28A6A6D76F1EFAE4BC37A138BCA31BEAF076E5D4DC273"}
	methods := []string{"System.String KeLin.ClassManager.Tool.WapTool::GetHandle(System.String,System.Int64,System.Int64,System.String)", "System.String KeLin.ClassManager.Tool.WapTool::GetLevl(System.String,System.Int64,System.Int64,System.String)", "System.String KeLin.ClassManager.Tool.WapTool::GetMedal(System.String,System.String)"}
	rankLocals := []string{"System.Int64", "System.String", "System.String[]", "System.String[]", "System.Int32", "System.Exception", "System.String", "System.Boolean", "System.Char[]", "System.Int32"}
	medalLocals := []string{"System.String", "System.String[]", "System.String", "System.String", "System.Boolean", "System.Char[]", "System.String[]", "System.Int32", "System.String[]", "System.Int32"}
	for i, shape := range a.Shapes {
		hash := sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))
		locals := rankLocals
		if i == 2 {
			locals = medalLocals
		}
		if shape.Method != methods[i] || shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.SHA != hashes[i] || fmt.Sprintf("%X", hash) != hashes[i] || shape.Stack != 4 || !shape.InitLocals || !reflect.DeepEqual(shape.Locals, locals) {
			t.Fatal("full original rank IL/frame identity differs", i)
		}
		for _, call := range shape.Calls {
			if !strings.HasPrefix(call.Target, "System.") || !strings.Contains(strings.Join(shape.IL, "\n"), fmt.Sprintf("IL_%04x: %s %s", call.Offset, call.Opcode, call.Target)) {
				t.Fatal("original rank call escaped recorded IL", call)
			}
		}
	}
	for i, shape := range a.Shapes[:2] {
		if len(shape.Calls) != 7 || len(shape.Handlers) != 1 {
			t.Fatal("rank complete original call/EH accounting differs")
		}
		h := shape.Handlers[0]
		start, end, last := []int{0x5d, 0x55}[i], []int{0x1f2, 0x1ea}[i], []int{0x1f8, 0x1f0}[i]
		if h.Kind != "Catch" || h.Start != start || h.End != end || h.Handler != end || h.Last != last || h.Catch != "System.Exception" {
			t.Fatal("original rank catch differs", i)
		}
		if !strings.Contains(strings.Join(shape.IL, "\n"), "call System.Int64 System.Int64::Parse(System.String)") || !strings.Contains(strings.Join(shape.IL, "\n"), ": cgt") {
			t.Fatal("rank lost raw parse/strict Int64 comparison")
		}
	}
	if len(a.Shapes[2].Calls) != 6 || len(a.Shapes[2].Handlers) != 0 {
		t.Fatal("Medal incorrectly added catch or lost original calls")
	}
	return receipt.Cases
}

type profileRankOriginalProbeError struct{}

func (*profileRankOriginalProbeError) Error() string { return "controlled original rank leaf" }

func profileRankOriginalError(t *testing.T, err error) *string {
	t.Helper()
	if err == nil {
		return nil
	}
	var probe *profileRankOriginalProbeError
	name := ""
	switch {
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	case errors.As(err, &probe):
		name = "LegacyWapProfileRankOracle+ProbeException"
	default:
		t.Fatal("unmapped original profile rank exception", err)
	}
	return &name
}

func TestWAPProfileRankOriginalFrozenEvidence(t *testing.T) {
	methods, cultures, exceptions := map[string]int{}, map[string]int{}, map[string]int{}
	controlled := 0
	for _, c := range readProfileRankOriginal(t) {
		methods[c.Method]++
		cultures[c.Culture]++
		if c.FailAt != 0 || c.OverrideAt != 0 {
			controlled++
		}
		if c.Output.Exception != nil {
			if c.Method != "GetMedal" || c.Output.Result != nil {
				t.Fatal("original rank catch/Medal exception partition differs")
			}
			exceptions[*c.Output.Exception]++
		} else if c.Output.Result == nil {
			t.Fatal("original rank returned null instead of nonnull text")
		}
	}
	if !reflect.DeepEqual(methods, map[string]int{"GetHandle": 3405, "GetLevl": 3405, "GetMedal": 584}) || !reflect.DeepEqual(cultures, map[string]int{"zh-CN": 6932, "en-US": 154, "tr-TR": 154, "": 154}) || !reflect.DeepEqual(exceptions, map[string]int{"LegacyWapProfileRankOracle+ProbeException": 3, "System.FormatException": 3, "System.OverflowException": 3}) || controlled != 72 {
		t.Fatal("original rank exact case partitions differ", methods, cultures, exceptions, controlled)
	}
}

func replayProfileRankOriginal(t *testing.T, number int, c profileRankOriginalCase) {
	t.Helper()
	events := []profileRankOriginalEvent{}
	leaf := func(stage string, input, needle legacy.Text) (int64, error) {
		ordinal := len(events) + 1
		var value int64
		var err error
		if ordinal == c.FailAt {
			if c.FailureKind == nil {
				t.Fatal("original failure kind missing")
			}
			switch *c.FailureKind {
			case "probe":
				err = &profileRankOriginalProbeError{}
			case "format":
				err = legacy.ErrCLRFormat
			case "overflow":
				err = legacy.ErrCLROverflow
			default:
				t.Fatal("unknown original controlled leaf")
			}
		} else if ordinal == c.OverrideAt {
			value = c.OverrideValue
		} else if stage == "parse" {
			value, err = legacy.ParseCLRInt64ZhCN(input)
		} else {
			if ordinal > len(c.Events) || c.Events[ordinal-1].Result == nil {
				t.Fatal("unexpected Medal original culture boundary", number, ordinal)
			}
			value = *c.Events[ordinal-1].Result
		}
		e := profileRankOriginalEvent{Stage: stage, Input: input, Needle: needle, Exception: profileRankOriginalError(t, err)}
		if err == nil {
			e.Result = &value
		}
		events = append(events, e)
		return value, err
	}
	var result legacy.Text
	var err error
	if c.Method == "GetMedal" {
		result, err = GetWAPProfileMedal(c.Medals, c.HTTPStart, WAPProfileMedalSteps{IndexOf: func(source, needle legacy.Text) (int, error) {
			value, e := leaf("index", source, needle)
			return int(value), e
		}})
	} else {
		part := 1
		if c.Method == "GetLevl" {
			part = 2
		} else if c.Method != "GetHandle" {
			t.Fatal("unknown original rank method")
		}
		result, err = wapProfileRank(c.Level, c.Expr, c.Money, c.Typ, part, wapProfileRankSteps{ParseInt64: func(source legacy.Text) (int64, error) { return leaf("parse", source, nil) }})
		if c.FailAt == 0 && c.OverrideAt == 0 {
			var ordinary legacy.Text
			var ordinaryErr error
			if part == 1 {
				ordinary, ordinaryErr = GetWAPProfileHandle(c.Level, c.Expr, c.Money, c.Typ)
			} else {
				ordinary, ordinaryErr = GetWAPProfileLevel(c.Level, c.Expr, c.Money, c.Typ)
			}
			if ordinaryErr != nil || !reflect.DeepEqual(ordinary, c.Output.Result) {
				t.Fatal("actual public rank default differs", number, ordinary, ordinaryErr, c.Output)
			}
		}
	}
	if !reflect.DeepEqual(result, c.Output.Result) || !reflect.DeepEqual(profileRankOriginalError(t, err), c.Output.Exception) || !reflect.DeepEqual(events, c.Events) {
		t.Fatalf("case %d %s original rank result/leaf order differs: result=%v want=%v err=%v events=%+v want=%+v", number, c.Method, result, c.Output.Result, err, events, c.Events)
	}
}

func TestWAPProfileRankOriginalGate(t *testing.T) {
	cases := readProfileRankOriginal(t)
	for _, method := range []string{"GetHandle", "GetLevl", "GetMedal"} {
		t.Run(method, func(t *testing.T) {
			for i, c := range cases {
				if c.Method == method {
					replayProfileRankOriginal(t, i, c)
				}
			}
		})
	}
}

func TestWAPProfileRankMedalOriginalLiveCulture(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit authorized private NLS table")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culture := NewWAPCultureSteps(engine)
	checked := 0
	for i, c := range readProfileRankOriginal(t) {
		if c.Method != "GetMedal" || c.Culture != "zh-CN" || c.FailAt != 0 || c.OverrideAt != 0 {
			continue
		}
		events := []profileRankOriginalEvent{}
		result, e := GetWAPProfileMedal(c.Medals, c.HTTPStart, WAPProfileMedalSteps{IndexOf: func(source, needle legacy.Text) (int, error) {
			index, e := culture.IndexOf(source, needle)
			if e != nil {
				t.Fatal("real original culture dependency failed", i, e)
			}
			number := int64(index)
			events = append(events, profileRankOriginalEvent{Stage: "index", Input: source, Needle: needle, Result: &number})
			return index, nil
		}})
		if e != nil || !reflect.DeepEqual(result, c.Output.Result) || !reflect.DeepEqual(events, c.Events) {
			t.Fatal("real Medal culture differs from native original", i, result, c.Output.Result, events, c.Events, e)
		}
		checked++
	}
	if checked != 140 {
		t.Fatal("real Medal culture case accounting differs", checked)
	}
}
