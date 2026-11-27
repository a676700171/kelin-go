package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
)

func TestWAPDateDiffOriginalWholeMethod(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_date_diff_v1.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "DCF4BEAA8D48E7EA45F949243738428C584EA416AC1E942E41BC01E746EBE17C" {
		t.Fatal("original DateDiff receipt changed", err)
	}
	var fixture struct {
		ClassSHA string `json:"class_sha256"`
		WebSHA   string `json:"website_sha256"`
		Culture  string
		Audit    struct {
			Method       string
			Instructions []string
			Hash         string `json:"il_sha256"`
			Count        int    `json:"instruction_count"`
			Catch        string `json:"catch_type"`
			TryStart     int    `json:"try_start"`
			TryEnd       int    `json:"try_end"`
			HandlerStart int    `json:"handler_start"`
			HandlerEnd   int    `json:"handler_end"`
		}
		Callers []struct {
			Caller, Original, Selector string
			Offset                     int
			Prefix                     []string
		}
		Cases []struct {
			Name      string
			NowTicks  *string `json:"now_ticks"`
			SubTicks  *string `json:"sub_ticks"`
			NowKind   int32   `json:"now_kind"`
			SubKind   int32   `json:"sub_kind"`
			Selector  Text
			NullNow   bool `json:"null_now"`
			NullSub   bool `json:"null_sub"`
			Result    *string
			Exception *string
			Stage     string
			Span      *string `json:"duration_ticks"`
			Bits      *string `json:"total_double_bits"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.WebSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Culture != "zh-CN" || len(fixture.Cases) != 173 {
		t.Fatal("original DateDiff source/culture/case count changed")
	}
	a := fixture.Audit
	if a.Method != "System.Int64 KeLin.ClassManager.Tool.WapTool::DateDiff(System.DateTime,System.DateTime,System.String)" || a.Hash != "705FD2AD3C8EB77296868455053B5FF36BC2A4D52C5830C3BE938CB26A761A77" || a.Count != 141 || len(a.Instructions) != 141 || a.Catch != "System.Object" || a.TryStart != 0x14 || a.TryEnd != 0x1f0 || a.HandlerStart != 0x1f0 || a.HandlerEnd != 0x1f8 {
		t.Fatal("complete original DateDiff IL/catch boundary changed")
	}
	if len(fixture.Callers) != 2 || fixture.Callers[0].Caller != "System.Void KeLin.WebSite.bbs.Book_Re::add()" || fixture.Callers[0].Offset != 0x08f6 || fixture.Callers[1].Caller != "System.Void KeLin.WebSite.bbs.Book_View_add::Page_Load(System.Object,System.EventArgs)" || fixture.Callers[1].Offset != 0x05f0 {
		t.Fatal("original forum post/reply caller changed")
	}
	for _, caller := range fixture.Callers {
		if caller.Original != a.Method || caller.Selector != "MM" || len(caller.Prefix) != 5 {
			t.Fatal("original MM caller changed")
		}
		if caller.Prefix[0] != "IL_08e1: call System.DateTime System.DateTime::get_Now()" && caller.Prefix[0] != "IL_05db: call System.DateTime System.DateTime::get_Now()" {
			t.Fatal("original caller no longer samples now before RegTime")
		}
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			value := func(ticks *string, kind int32, null bool) CLRDateTimeValue {
				if null {
					return CLRDateTimeValue{}
				}
				n, err := strconv.ParseInt(*ticks, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				return CLRDateTimeValue{Ticks: n, Kind: kind}
			}
			now, sub := value(c.NowTicks, c.NowKind, c.NullNow), value(c.SubTicks, c.SubKind, c.NullSub)
			before := slices.Clone(c.Selector)
			got, err := WAPDateDiff(now, sub, c.Selector)
			if !slices.Equal(c.Selector, before) {
				t.Fatal("selector mutated")
			}
			if c.Exception != nil {
				matching := *c.Exception == "System.ArgumentOutOfRangeException" && errors.Is(err, ErrLegacyDateRange) || *c.Exception == "System.ArgumentException" && errors.Is(err, ErrCLRDateTimeKind)
				if c.Stage != "construct" || !matching {
					t.Fatal("invalid typed DateTime fabricated original catch-zero success", c.Exception, err)
				}
				return
			}
			if err != nil || c.Result == nil || c.Span == nil || c.Bits == nil || strconv.FormatInt(got, 10) != *c.Result {
				t.Fatal("original absolute duration/Convert.ToInt64 differs", got, c.Result, err)
			}
			ticks := now.Ticks - sub.Ticks
			if ticks < 0 {
				ticks = -ticks
			}
			if strconv.FormatInt(ticks, 10) != *c.Span {
				t.Fatal("original civil/Kind-ignoring Duration differs")
			}
			factor := map[string]float64{"DD": 1.1574074074074074e-12, "HH": 2.7777777777777777e-11, "MM": 1.6666666666666667e-9, "SS": 1e-7}[c.Selector.String()]
			bits := math.Float64bits(float64(ticks) * factor)
			if fmt.Sprintf("%016X", bits) != *c.Bits {
				t.Fatal("Framework Total* multiplication changed into integer division", c.Selector.String(), fmt.Sprintf("%016X", bits), *c.Bits)
			}
		})
	}
}

func TestWAPDateDiffRegistrationMinutesNotTruncatedOrSigned(t *testing.T) {
	for _, c := range []struct{ ticks, want int64 }{
		{300000000 - 1, 0}, {300000000, 0}, {300000000 + 1, 1},
		{900000000 - 1, 1}, {900000000, 2}, {900000000 + 1, 2},
		{1500000000, 2}, {2100000000, 4},
	} {
		for _, reverse := range []bool{false, true} {
			now, sub := CLRDateTimeValue{Ticks: c.ticks, Kind: 1}, CLRDateTimeValue{Kind: 2}
			if reverse {
				now, sub = sub, now
			}
			if got, err := WAPDateDiff(now, sub, TextFromString("MM")); err != nil || got != c.want {
				t.Fatal("registration wait changed original half-even/absolute minutes", c, reverse, got, err)
			}
		}
	}
}
