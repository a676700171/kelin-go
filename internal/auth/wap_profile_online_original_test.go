package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const profileOnlineOriginalRawSHA = "6CB7254EAE117F8BCA5E58EF20367B0EF9925DF68C0E870C3D5376EFCE2432D3"

type profileOnlineOriginalConversion struct {
	Input     legacy.Text
	Result    *int32
	Exception *string
}

type profileOnlineOriginalCase struct {
	Method, Culture string
	HTTPStart       legacy.Text `json:"http_start"`
	Flag, Sex       legacy.Text
	Level           legacy.Text `json:"lvl_time_img"`
	Times           int64       `json:"my_times"`
	FailAt          int         `json:"fail_at"`
	OverrideAt      int         `json:"override_at"`
	OverrideValue   int32       `json:"override_value"`
	FailureKind     *string     `json:"failure_kind"`
	Output          struct {
		Result    legacy.Text
		Exception *string
	}
	Events []profileOnlineOriginalConversion
}

type profileOnlineOriginalReceipt struct {
	Version int
	Source  string `json:"source_sha256"`
	Culture string `json:"culture_boundary"`
	Audit   struct {
		WholeBodies bool   `json:"whole_original_bodies"`
		NoCctor     bool   `json:"source_static_initializer_not_copied"`
		NoFields    bool   `json:"no_fields"`
		NoVendor    bool   `json:"no_vendor_dependencies"`
		Hook        string `json:"converter_only_hook"`
		Boundary    string
		Shapes      []struct {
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
	}
	Cases       []profileOnlineOriginalCase
	Conversions []profileOnlineOriginalConversion `json:"conversion_leaf_cases"`
}

func readProfileOnlineOriginal(t *testing.T) profileOnlineOriginalReceipt {
	t.Helper()
	raw := replyCacheFrozenRaw(t, "testdata/csharp_wap_profile_online_v1.json.gz", profileOnlineOriginalRawSHA)
	var receipt profileOnlineOriginalReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(receipt.Cases) != 1185 || len(receipt.Conversions) != 21 {
		t.Fatal("profile online original source/case identity differs")
	}
	a := receipt.Audit
	if !a.WholeBodies || !a.NoCctor || !a.NoFields || !a.NoVendor || len(a.Shapes) != 2 || a.Hook != "System.Int32 System.Convert::ToInt32(System.String)" || !strings.Contains(a.Boundary, "all IL/opcodes/offsets/branches/literals/EH retained") || !strings.Contains(a.Boundary, "No source .cctor/config/SQL/HTTP/network/Go") || !strings.Contains(receipt.Culture, "custom NumberFormat needs an explicit compatible converter") {
		t.Fatal("profile online original full-body/side-effect boundary incomplete")
	}
	counts, stacks := []int{88, 181}, []int{3, 4}
	hashes := []string{"C0B030234F219881603A26D03CFC8434E4F9506614D880BC8B7C2D425D5B9EDA", "44F61C6332C8CFF25412051BC96503569A746E6ADD14700F08A18E4B10C21F35"}
	methods := []string{"System.String KeLin.ClassManager.Tool.WapTool::GetOnline(System.String,System.String,System.String)", "System.String KeLin.ClassManager.Tool.WapTool::GetOLtimePic(System.String,System.String,System.Int64)"}
	locals := [][]string{{"System.String", "System.Boolean", "System.String[]", "System.Int32"}, {"System.String", "System.String[]", "System.String[]", "System.Int32", "System.Exception", "System.String", "System.Boolean", "System.Char[]", "System.String[]", "System.Int32"}}
	for i, shape := range a.Shapes {
		hash := sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))
		if shape.Method != methods[i] || shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.SHA != hashes[i] || fmt.Sprintf("%X", hash) != hashes[i] || shape.Stack != stacks[i] || !shape.InitLocals || !reflect.DeepEqual(shape.Locals, locals[i]) {
			t.Fatal("full original profile online IL/frame identity differs", i)
		}
		for _, call := range shape.Calls {
			if !strings.HasPrefix(call.Target, "System.") || !strings.Contains(strings.Join(shape.IL, "\n"), fmt.Sprintf("IL_%04x: %s %s", call.Offset, call.Opcode, call.Target)) {
				t.Fatal("original profile online call escaped recorded IL", call)
			}
		}
	}
	if len(a.Shapes[0].Calls) != 3 || len(a.Shapes[0].Handlers) != 0 || len(a.Shapes[1].Calls) != 7 || len(a.Shapes[1].Handlers) != 1 {
		t.Fatal("profile online complete original call/EH accounting differs")
	}
	h := a.Shapes[1].Handlers[0]
	if h.Kind != "Catch" || h.Start != 0x10 || h.End != 0x1e2 || h.Handler != 0x1e2 || h.Last != 0x1eb || h.Catch != "System.Exception" {
		t.Fatal("OLTime original catch differs")
	}
	il := strings.Join(a.Shapes[1].IL, "\n")
	if !strings.Contains(il, "IL_011e: call System.Int32 System.Convert::ToInt32(System.String)\nIL_0123: ldc.i4 86400\nIL_0128: mul\nIL_0129: conv.i8\nIL_012a: cgt") {
		t.Fatal("original Int32 mul/Int64 strict comparison changed")
	}
	return receipt
}

type profileOnlineOriginalProbeError struct{}

func (*profileOnlineOriginalProbeError) Error() string {
	return "controlled original online conversion"
}

func profileOnlineOriginalError(err error) *string {
	if err == nil {
		return nil
	}
	name := ""
	switch {
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	default:
		name = "LegacyWapProfileOnlineOracle+ProbeException"
	}
	return &name
}

func TestWAPProfileOnlineOriginalFrozenEvidence(t *testing.T) {
	r := readProfileOnlineOriginal(t)
	methods, cultures := map[string]int{}, map[string]int{}
	controlled := 0
	for _, c := range r.Cases {
		methods[c.Method]++
		cultures[c.Culture]++
		if c.Output.Exception != nil || c.Output.Result == nil {
			t.Fatal("original profile helper lost nonnull returned string", c.Method)
		}
		if c.Method == "GetOnline" && len(c.Events) != 0 {
			t.Fatal("ordinal online unexpectedly converted a number")
		}
		if c.FailAt != 0 || c.OverrideAt != 0 {
			controlled++
		}
	}
	if !reflect.DeepEqual(methods, map[string]int{"GetOnline": 405, "GetOLtimePic": 780}) || !reflect.DeepEqual(cultures, map[string]int{"zh-CN": 1161, "en-US": 8, "tr-TR": 8, "": 8}) || controlled != 27 {
		t.Fatal("original profile exact case partitions differ", methods, cultures, controlled)
	}
}

func TestWAPProfileOnlineOriginalGate(t *testing.T) {
	for i, c := range readProfileOnlineOriginal(t).Cases {
		t.Run(fmt.Sprintf("%s-%04d", c.Method, i), func(t *testing.T) {
			events := []profileOnlineOriginalConversion{}
			p := WAPProfileOnlineSteps{ConvertInt32: func(input legacy.Text) (int32, error) {
				ordinal := len(events) + 1
				value, err := int32(0), error(nil)
				if ordinal == c.FailAt {
					if c.FailureKind == nil {
						t.Fatal("native controlled failure kind missing")
					}
					switch *c.FailureKind {
					case "format":
						err = legacy.ErrCLRFormat
					case "overflow":
						err = legacy.ErrCLROverflow
					case "probe":
						err = &profileOnlineOriginalProbeError{}
					default:
						t.Fatal("unknown original controlled conversion")
					}
				} else if ordinal == c.OverrideAt {
					value = c.OverrideValue
				} else {
					value, err = ConvertWAPProfileOnlineInt32ZhCN(input)
				}
				event := profileOnlineOriginalConversion{Input: input, Exception: profileOnlineOriginalError(err)}
				if err == nil {
					event.Result = &value
				}
				events = append(events, event)
				return value, err
			}}
			var result legacy.Text
			var err error
			switch c.Method {
			case "GetOnline":
				result, err = GetWAPProfileOnline(c.HTTPStart, c.Flag, c.Sex)
			case "GetOLtimePic":
				result, err = GetWAPProfileOLTimePic(c.HTTPStart, c.Level, c.Times, p)
			default:
				t.Fatal("unknown original profile helper")
			}
			if err != nil || !reflect.DeepEqual(result, c.Output.Result) || !reflect.DeepEqual(events, c.Events) {
				t.Fatalf("complete original profile result/conversion order differs: result=%v want=%v events=%+v want=%+v err=%v", result, c.Output.Result, events, c.Events, err)
			}
		})
	}
}

func TestWAPProfileOnlineOriginalConversionLeaves(t *testing.T) {
	for i, c := range readProfileOnlineOriginal(t).Conversions {
		value, err := ConvertWAPProfileOnlineInt32ZhCN(c.Input)
		var got *int32
		if err == nil {
			got = &value
		}
		if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(profileOnlineOriginalError(err), c.Exception) {
			t.Fatal("native captured Int32 conversion differs", i, c.Input, value, err, c)
		}
	}
}
