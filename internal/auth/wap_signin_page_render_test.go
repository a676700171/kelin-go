package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func signinRendererLiterals(t *testing.T) map[string]map[int]legacy.Text {
	t.Helper()
	encoded, err := os.ReadFile("../../docs/layout-signin-renderer-slot-literals-20261112.b64")
	if err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if len(data) != 1513 || hex.EncodeToString(hash[:]) != "7e78844aca45ed94478ebae760b7d42449ce2b9ceac554ac080acdd5de48c4c5" {
		t.Fatal("independent F literal packet differs")
	}
	var packet struct {
		Format string
		Groups map[string][][]json.RawMessage
	}
	if err := json.Unmarshal(data, &packet); err != nil || packet.Format != "slot-literals-v1" || len(packet.Groups) != 8 {
		t.Fatal("packet structure differs", err)
	}
	out, count := map[string]map[int]legacy.Text{}, 0
	for group, entries := range packet.Groups {
		out[group] = map[int]legacy.Text{}
		for _, entry := range entries {
			var i int
			var text string
			if len(entry) != 2 || json.Unmarshal(entry[0], &i) != nil || json.Unmarshal(entry[1], &text) != nil {
				t.Fatal("literal entry differs")
			}
			if _, exists := out[group][i]; exists {
				t.Fatal("duplicate slot")
			}
			out[group][i] = legacy.TextFromString(text)
			count++
		}
	}
	if count != 54 {
		t.Fatal("literal count differs")
	}
	return out
}

func TestWAPSigninRenderLiterals(t *testing.T) {
	packet := signinRendererLiterals(t)
	for _, test := range []struct {
		group string
		size  int
	}{{"NewOrdinary", 16}, {"NewManager", 26}, {"Feng", 14}, {"PagerHeader", 7}, {"PagerNext", 12}, {"PagerPrev", 12}, {"WMLJump", 10}, {"HTMLJump", 10}} {
		t.Run(test.group, func(t *testing.T) {
			parts := signinRenderSlots(test.group, test.size)
			for i, value := range parts {
				want, literal := packet[test.group][i]
				if literal {
					if got, ok := value.(legacy.Text); !ok || !slices.Equal(got, want) {
						t.Fatalf("slot%d literal differs: %#v", i, value)
					}
				} else if value != nil {
					t.Fatalf("slot%d prematurely filled", i)
				}
			}
		})
	}
}

type signinRenderFixture struct {
	t           *testing.T
	in          WAPSigninRenderInput
	ctx         context.Context
	steps       WAPSigninRenderSteps
	trace       []string
	counts      map[string]int
	objects     map[string][][]any
	strings     map[string][][]legacy.Text
	levels      []legacy.Text
	version     legacy.Text
	q           int64
	fail        string
	nilAt       string
	marker      error
	lits        map[string]map[int]legacy.Text
	modelOrder  []*WAPSigninModel
	modelValues []WAPSigninModel
	modelBase   **WAPSigninModel
}

func newSigninRenderFixture(t *testing.T) *signinRenderFixture {
	f := &signinRenderFixture{t: t, ctx: context.WithValue(context.Background(), struct{}{}, "renderer"),
		counts: map[string]int{}, objects: map[string][][]any{}, strings: map[string][][]legacy.Text{},
		levels: []legacy.Text{legacy.TextFromString("02"), legacy.TextFromString("02")}, version: legacy.TextFromString("1"), q: 3,
		marker: errors.New("exact renderer marker"), lits: signinRendererLiterals(t)}
	f.in = WAPSigninRenderInput{SiteID: legacy.Text{83, 38, 0xd800}, SID: legacy.Text{68, 63, 0xdc00}, Action: legacy.TextFromString("New&x=1"),
		Mod: legacy.TextFromString("Feng Y"), Page: 2, Total: 7, Size: 3,
		Models: []*WAPSigninModel{{}}, Rows: legacy.TextFromString("oldRows"), Pager: legacy.TextFromString("oldPager")}
	f.steps.ManagerLevel = func() (legacy.Text, error) {
		if err := f.hit("role"); err != nil {
			return nil, err
		}
		return f.levels[f.counts["role"]-1], nil
	}
	f.steps.ListCount = func(models []*WAPSigninModel) (int32, error) {
		if err := f.hit("count"); err != nil {
			return 0, err
		}
		f.assertModels(models)
		return int32(len(models)), nil
	}
	f.steps.ListItem = func(models []*WAPSigninModel, i int32) (*WAPSigninModel, error) {
		if err := f.hit("item"); err != nil {
			return nil, err
		}
		f.assertModels(models)
		if i < 0 || int(i) >= len(models) || models[i] != f.modelOrder[i] {
			t.Fatal("fresh item index/identity differs")
		}
		if f.nilAt == fmt.Sprintf("item%d", f.counts["item"]) {
			return nil, nil
		}
		n := int64(f.counts["item"])
		return &WAPSigninModel{ID: 100 + n, UserID: 200 + n, IDNum: 300 + n,
			Content: legacy.Text{uint16(400 + n), 0xd800}, Date: legacy.CLRDateTimeValue{Ticks: 500 + n, Kind: int32(n % 3)}}, nil
	}
	f.steps.Duser = func(ctx context.Context, id int64) (*WAPSigninUserModel, error) {
		if err := f.hit("user"); err != nil {
			return nil, err
		}
		if ctx != f.ctx || id != 200+int64(f.counts["item"]) {
			t.Fatal("Duser ctx/fresh userid differs")
		}
		if f.nilAt == "user1" {
			return nil, nil
		}
		return &WAPSigninUserModel{Nickname: legacy.TextFromString("nick" + strconv.FormatInt(id, 10))}, nil
	}
	f.steps.TotalSignins2 = func(ctx context.Context, id int64) (*WAPSigninTotalModel, error) {
		if err := f.hit("total"); err != nil {
			return nil, err
		}
		if ctx != f.ctx || id != 200+int64(f.counts["item"]) {
			t.Fatal("TotalSignins2 ctx/fresh userid differs")
		}
		if f.nilAt == "total1" {
			return nil, nil
		}
		return &WAPSigninTotalModel{IDNum: id + 1000}, nil
	}
	f.steps.ImgUBB = func(text legacy.Text) (legacy.Text, error) {
		if err := f.hit("img"); err != nil {
			return nil, err
		}
		if !slices.Equal(text, legacy.Text{uint16(400 + f.counts["item"]), 0xd800}) {
			t.Fatal("fresh content differs")
		}
		return append(legacy.TextFromString("img"), text...), nil
	}
	f.steps.Int64Text = func(n int64) (legacy.Text, error) {
		if err := f.hit("idtext"); err != nil {
			return nil, err
		}
		if n != 100+int64(f.counts["item"]) {
			t.Fatal("explicit delete ID differs")
		}
		return legacy.TextFromString("ID" + strconv.FormatInt(n, 10)), nil
	}
	f.steps.ObjectConcat = func(parts []any) (legacy.Text, error) {
		group, name := "", ""
		switch len(parts) {
		case 16:
			group, name = "NewOrdinary", "rowconcat"
		case 26:
			group, name = "NewManager", "rowconcat"
		case 14:
			group, name = "Feng", "rowconcat"
		case 7:
			group, name = "PagerHeader", "header"
		case 12:
			group, name = "PagerNext", "next"
			if reflect.DeepEqual(parts[11], f.lits["PagerPrev"][11]) {
				group, name = "PagerPrev", "prev"
			}
		default:
			t.Fatal("ObjectConcat length differs", len(parts))
		}
		for i, want := range f.lits[group] {
			if !reflect.DeepEqual(parts[i], want) {
				t.Fatalf("%s literal slot%d differs", group, i)
			}
		}
		f.objects[group] = append(f.objects[group], cloneSigninRenderObjects(parts))
		if err := f.hit(name); err != nil {
			return nil, err
		}
		return legacy.TextFromString(fmt.Sprintf("%s%d", name, f.counts[name])), nil
	}
	f.steps.StringConcat = func(parts []legacy.Text) (legacy.Text, error) {
		name := "jump"
		if len(parts) != 10 {
			t.Fatal("StringConcat shape differs")
		}
		copyParts := make([]legacy.Text, len(parts))
		for i := range parts {
			copyParts[i] = slices.Clone(parts[i])
		}
		f.strings[name] = append(f.strings[name], copyParts)
		if err := f.hit(name); err != nil {
			return nil, err
		}
		return legacy.TextFromString(fmt.Sprintf("%s%d", name, f.counts[name])), nil
	}
	f.steps.PageCount = func(total, size int64) (int64, error) {
		if err := f.hit("q"); err != nil {
			return 0, err
		}
		if total != f.in.Total || size != f.in.Size {
			t.Fatal("Q conversion inputs changed")
		}
		return f.q, nil
	}
	f.steps.Version = func() (legacy.Text, error) {
		if err := f.hit("version"); err != nil {
			return nil, err
		}
		return f.version, nil
	}
	return f
}

func cloneSigninRenderObjects(parts []any) []any {
	out := slices.Clone(parts)
	for i, value := range out {
		if text, ok := value.(legacy.Text); ok {
			out[i] = slices.Clone(text)
		}
	}
	return out
}

func (f *signinRenderFixture) hit(name string) error {
	f.counts[name]++
	label := fmt.Sprintf("%s%d", name, f.counts[name])
	f.trace = append(f.trace, label)
	if label == f.fail {
		return f.marker
	}
	return nil
}

func (f *signinRenderFixture) run(feng bool) (*WAPSigninRenderState, error) {
	f.modelOrder = slices.Clone(f.in.Models)
	f.modelValues = make([]WAPSigninModel, len(f.in.Models))
	f.modelBase = nil
	if len(f.in.Models) > 0 {
		f.modelBase = &f.in.Models[0]
	}
	for i, model := range f.in.Models {
		if model != nil {
			f.modelValues[i] = *model
			f.modelValues[i].Content = slices.Clone(model.Content)
		}
	}
	defer func() { f.assertModels(f.in.Models) }()
	if feng {
		return RenderWAPSigninFengYunPage(f.ctx, f.in, f.steps)
	}
	return RenderWAPSigninNewPage(f.ctx, f.in, f.steps)
}

func (f *signinRenderFixture) assertModels(models []*WAPSigninModel) {
	f.t.Helper()
	if (models == nil) != (f.modelOrder == nil) || len(models) != len(f.modelOrder) || (len(models) > 0 && &models[0] != f.modelBase) {
		f.t.Fatal("list identity/null-domain differs from independent snapshot")
	}
	for i, model := range models {
		if model != f.modelOrder[i] || (model != nil && !reflect.DeepEqual(*model, f.modelValues[i])) {
			f.t.Fatal("input model order/fields mutated", i)
		}
	}
}

func TestWAPSigninRenderRoles(t *testing.T) {
	for _, branch := range []string{"New", "FengYun"} {
		for _, shape := range []string{"null", "empty"} {
			for _, test := range []struct {
				name, first, second string
				reads               int
			}{{"00", "00", "unused", 1}, {"01", "01", "01", 2}, {"fresh01", "02", "01", 2}, {"freshNot01", "01", "00", 2},
				{"other", "02", "02", 2}, {"empty", "", "", 2}, {"null", "null", "null", 2}, {"case", "00 ", "01 ", 2}} {
				t.Run(branch+"-"+shape+"-"+test.name, func(t *testing.T) {
					f := newSigninRenderFixture(t)
					f.in.Models = nil
					if shape == "empty" {
						f.in.Models = []*WAPSigninModel{}
					}
					f.levels = []legacy.Text{legacy.TextFromString(test.first), legacy.TextFromString(test.second)}
					if test.name == "null" {
						f.levels = []legacy.Text{nil, nil}
					}
					out, err := f.run(branch == "FengYun")
					if err != nil || out.PageCount != 3 || f.counts["role"] != test.reads {
						t.Fatal("role/null qualification differs", err)
					}
					want := []string{"role1"}
					if test.reads == 2 {
						want = append(want, "role2")
					}
					if shape == "empty" {
						want = append(want, "count1")
					} else if !slices.Equal(out.Rows, legacy.TextFromString("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br />")) {
						t.Fatal("null message missing")
					}
					want = append(want, "q1")
					if shape == "empty" && out.Rows.String() != "oldRows" {
						t.Fatal("empty list manufactured no-records row")
					}
					want = append(want, "header1", "next1", "prev1", "version1", "jump1")
					if !slices.Equal(f.trace, want) {
						t.Fatal("role/Count/Q/null-message order differs", f.trace, want)
					}
				})
			}
		}
	}
}

func TestWAPSigninRenderRows(t *testing.T) {
	for _, test := range []struct {
		name          string
		feng, admin   bool
		first, second string
	}{{"New-ordinary", false, false, "02", "02"}, {"New-00", false, true, "00", "unused"}, {"New-fresh01", false, true, "02", "01"},
		{"New-freshNot01", false, false, "01", "00"}, {"FengYun-00", true, true, "00", "unused"}, {"FengYun-ordinary", true, false, "02", "02"}} {
		t.Run(test.name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			f.in.Models = []*WAPSigninModel{{}, {}}
			f.levels = []legacy.Text{legacy.TextFromString(test.first), legacy.TextFromString(test.second)}
			before := cloneSigninRenderObjects([]any{f.in.SiteID, f.in.SID, f.in.Action, f.in.Mod})
			out, err := f.run(test.feng)
			if err != nil || out.Rows.String() != "rowconcat2" || f.counts["count"] != 3 {
				t.Fatal("rows did not commit/count freshly", err)
			}
			group, width, fresh := "NewOrdinary", 16, 5
			if test.admin && !test.feng {
				group, width, fresh = "NewManager", 26, 6
			}
			if test.feng {
				group, width, fresh = "Feng", 14, 3
			}
			if f.counts["item"] != 2*fresh || len(f.objects[group]) != 2 {
				t.Fatal("fresh item count/role branch differs")
			}
			for row, got := range f.objects[group] {
				want := make([]any, width)
				for i, text := range f.lits[group] {
					want[i] = slices.Clone(text)
				}
				want[0] = legacy.TextFromString("oldRows")
				if row == 1 {
					want[0] = legacy.TextFromString("rowconcat1")
				}
				base := int64(row * fresh)
				if test.feng {
					want[2], want[4], want[6], want[8] = int64(4+row), before[0], int64(201)+base, before[1]
					want[10], want[12] = legacy.TextFromString(fmt.Sprintf("nick%d", 202+base)), int64(303)+base
				} else {
					want[2], want[4], want[6] = before[0], int64(201)+base, before[1]
					want[8], want[10] = legacy.TextFromString(fmt.Sprintf("nick%d", 202+base)), int64(1203)+base
					contentSlot, dateSlot, contentRead := 12, 14, int64(4)
					if test.admin {
						want[12], want[14], want[16], want[18], want[20] = before[2], before[3], legacy.TextFromString(fmt.Sprintf("ID%d", 104+base)), before[0], before[1]
						contentSlot, dateSlot, contentRead = 22, 24, 5
					}
					want[contentSlot] = append(legacy.TextFromString("img"), uint16(400+base+contentRead), 0xd800)
					dateRead := base + int64(fresh)
					want[dateSlot] = legacy.CLRDateTimeValue{Ticks: 500 + dateRead, Kind: int32(dateRead % 3)}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("row%d slots/boxed types/order differs\ngot=%#v\nwant=%#v", row, got, want)
				}
			}
			wantTrace := []string{"role1"}
			if test.first != "00" {
				wantTrace = append(wantTrace, "role2")
			}
			for row := 0; row < 2; row++ {
				base := row * fresh
				wantTrace = append(wantTrace, fmt.Sprintf("count%d", row+1), fmt.Sprintf("item%d", base+1), fmt.Sprintf("item%d", base+2), fmt.Sprintf("user%d", row+1), fmt.Sprintf("item%d", base+3))
				if !test.feng {
					wantTrace = append(wantTrace, fmt.Sprintf("total%d", row+1), fmt.Sprintf("item%d", base+4))
					if test.admin {
						wantTrace = append(wantTrace, fmt.Sprintf("idtext%d", row+1), fmt.Sprintf("item%d", base+5))
					}
					wantTrace = append(wantTrace, fmt.Sprintf("img%d", row+1), fmt.Sprintf("item%d", base+fresh))
				}
				wantTrace = append(wantTrace, fmt.Sprintf("rowconcat%d", row+1))
			}
			wantTrace = append(wantTrace, "count3", "q1", "header1", "next1", "prev1", "version1", "jump1")
			if !slices.Equal(f.trace, wantTrace) || !reflect.DeepEqual(before, cloneSigninRenderObjects([]any{f.in.SiteID, f.in.SID, f.in.Action, f.in.Mod})) {
				t.Fatal("fresh row trace/input snapshot differs", f.trace, wantTrace)
			}
		})
	}
}

func TestWAPSigninRenderPager(t *testing.T) {
	for _, test := range []struct {
		name                 string
		page, q, total, size int64
		version              legacy.Text
		next, prev, jump     bool
	}{{"first-WML", 1, 3, 7, 3, legacy.TextFromString("1"), true, false, true},
		{"middle-HTML", 2, 3, 7, 3, legacy.TextFromString("2"), true, true, true},
		{"last-nullversion", 3, 3, 7, 3, nil, false, true, true}, {"zero-Q", 1, 0, 0, 3, nil, true, false, false},
		{"one-Q", 1, 1, 1, 3, nil, false, false, false}, {"negative-Q", -2, -3, -7, 0, nil, true, false, false},
		{"page-after-Q", 5, 3, 7, -3, legacy.Text{}, true, true, true},
		{"max-next-wrap", math.MaxInt64, 3, math.MinInt64, 0, legacy.TextFromString("11"), true, true, true},
		{"min-next", math.MinInt64, 3, math.MaxInt64, math.MinInt64, legacy.Text{0xd800}, true, false, true}} {
		t.Run(test.name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			f.in.Models = []*WAPSigninModel{}
			f.in.Page, f.in.Total, f.in.Size = test.page, test.total, test.size
			f.q, f.version = test.q, test.version
			snapshot := cloneSigninRenderObjects([]any{f.in.Action, f.in.Mod, f.in.SiteID, f.in.SID})
			out, err := f.run(false)
			if err != nil || out.PageCount != test.q {
				t.Fatal("Q unexpectedly normalized", err)
			}
			wantHeader := make([]any, 7)
			for i, text := range f.lits["PagerHeader"] {
				wantHeader[i] = text
			}
			wantHeader[1], wantHeader[3], wantHeader[5] = test.total, test.page, test.q
			if !reflect.DeepEqual(f.objects["PagerHeader"][0], wantHeader) {
				t.Fatal("header boxes/oldPager replacement differs")
			}
			old := legacy.TextFromString("header1")
			trace := []string{"role1", "role2", "count1", "q1", "header1"}
			for _, link := range []struct {
				group, name string
				enabled     bool
				page        int64
			}{{"PagerNext", "next", test.next, test.page + 1}, {"PagerPrev", "prev", test.prev, test.page - 1}} {
				if !link.enabled {
					if len(f.objects[link.group]) != 0 {
						t.Fatal("unexpected page link")
					}
					continue
				}
				want := make([]any, 12)
				for i, text := range f.lits[link.group] {
					want[i] = text
				}
				want[0], want[2], want[4], want[6], want[8], want[10] = old, snapshot[0], snapshot[1], link.page, snapshot[2], snapshot[3]
				if !reflect.DeepEqual(f.objects[link.group][0], want) {
					t.Fatal("raw page-link slots/wrap differs")
				}
				old = legacy.TextFromString(link.name + "1")
				trace = append(trace, link.name+"1")
			}
			if test.jump {
				group := "HTMLJump"
				if slices.Equal(test.version, legacy.TextFromString("1")) {
					group = "WMLJump"
				}
				want := make([]legacy.Text, 10)
				for i, text := range f.lits[group] {
					want[i] = text
				}
				want[0], want[2], want[4], want[6], want[8] = old, snapshot[0].(legacy.Text), snapshot[1].(legacy.Text), snapshot[2].(legacy.Text), snapshot[3].(legacy.Text)
				if len(f.strings["jump"]) != 1 || !reflect.DeepEqual(f.strings["jump"][0], want) {
					t.Fatal("jump/version/raw literals differ")
				}
				trace = append(trace, "version1", "jump1")
				old = legacy.TextFromString("jump1")
			} else if f.counts["version"] != 0 || f.counts["jump"] != 0 {
				t.Fatal("Q<=1 read version/jump")
			}
			if !slices.Equal(f.trace, trace) || !slices.Equal(out.Pager, old) {
				t.Fatal("next-before-prev/state differs", f.trace, trace)
			}
		})
	}
}

func TestWAPSigninRenderRank(t *testing.T) {
	for _, test := range []struct {
		name             string
		page, size, want int64
	}{{"first", 1, math.MaxInt64, 1}, {"second", 2, 3, 4}, {"zero-page", 0, 3, -2},
		{"negative-size", 3, -2, -3}, {"multiply-wrap", math.MaxInt64, math.MaxInt64, math.MinInt64 + 3}, {"subtract-wrap", math.MinInt64, 1, math.MinInt64}} {
		t.Run(test.name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			f.in.Page, f.in.Size = test.page, test.size
			if _, err := f.run(true); err != nil {
				t.Fatal(err)
			}
			if got := f.objects["Feng"][0][2]; got != test.want {
				t.Fatal("unchecked rank differs", got, test.want)
			}
		})
	}
}

func TestWAPSigninRenderFailures(t *testing.T) {
	for _, branch := range []string{"New", "FengYun"} {
		stages := []string{"role1", "role2", "count1", "item1", "item2", "user1", "item3", "rowconcat1", "count2", "q1", "header1", "next1", "prev1", "version1", "jump1"}
		if branch == "New" {
			stages = append(stages, "total1", "item4", "idtext1", "item5", "img1", "item6")
		}
		for _, stage := range stages {
			t.Run(branch+"-"+stage, func(t *testing.T) {
				f := newSigninRenderFixture(t)
				f.levels = []legacy.Text{legacy.TextFromString("02"), legacy.TextFromString("01")}
				f.fail = stage
				out, err := f.run(branch == "FengYun")
				if err != f.marker || len(f.trace) == 0 || f.trace[len(f.trace)-1] != stage {
					t.Fatal("error identity/short-circuit differs", err, f.trace)
				}
				full := []string{"role1", "role2", "count1", "item1", "item2", "user1", "item3"}
				if branch == "New" {
					full = append(full, "total1", "item4", "idtext1", "item5", "img1", "item6")
				}
				full = append(full, "rowconcat1", "count2", "q1", "header1", "next1", "prev1", "version1", "jump1")
				index := slices.Index(full, stage)
				if index < 0 || !slices.Equal(f.trace, full[:index+1]) {
					t.Fatal("failure exact prefix differs", f.trace, full)
				}
				rows, pager, q := "oldRows", "oldPager", int64(0)
				if slices.Index(full, "rowconcat1") >= 0 && index > slices.Index(full, "rowconcat1") {
					rows = "rowconcat1"
				}
				if index > slices.Index(full, "q1") && slices.Index(full, "q1") >= 0 {
					q = 3
				}
				for _, commit := range []string{"header1", "next1", "prev1"} {
					if k := slices.Index(full, commit); k >= 0 && index > k {
						pager = commit
					}
				}
				if out.Rows.String() != rows || out.Pager.String() != pager || out.PageCount != q {
					t.Fatal("failed assignment leaked/earlier commit lost", out, rows, pager, q)
				}
			})
		}
	}
}

func TestWAPSigninRenderNullModels(t *testing.T) {
	for _, test := range []struct {
		name, nilAt string
		feng        bool
	}{{"New-item", "item1", false}, {"New-user", "user1", false}, {"New-total", "total1", false}, {"FengYun-item", "item1", true}, {"FengYun-user", "user1", true}} {
		t.Run(test.name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			f.nilAt = test.nilAt
			out, err := f.run(test.feng)
			if !errors.Is(err, legacy.ErrCLRNullString) || out.Rows.String() != "oldRows" || out.Pager.String() != "oldPager" || f.counts["q"] != 0 || f.counts["rowconcat"] != 0 || f.trace[len(f.trace)-1] != test.nilAt {
				t.Fatal("nil model fallback/stop differs", err, f.trace)
			}
		})
	}
}

func TestWAPSigninRenderDependencies(t *testing.T) {
	for _, name := range []string{"role", "count", "item", "user", "total", "img", "idtext", "objects", "unused-null-string-concat", "q", "version", "strings-jump", "unused-New-dependencies"} {
		t.Run(name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			feng := false
			switch name {
			case "role":
				f.in.Models, f.steps.ManagerLevel = nil, nil
			case "count":
				f.in.Models, f.steps.ListCount = []*WAPSigninModel{}, nil
			case "item":
				f.steps.ListItem = nil
			case "user":
				f.steps.Duser = nil
			case "total":
				f.steps.TotalSignins2 = nil
			case "img":
				f.steps.ImgUBB = nil
			case "idtext":
				f.levels[0], f.steps.Int64Text = legacy.TextFromString("00"), nil
			case "objects":
				f.steps.ObjectConcat = nil
			case "unused-null-string-concat":
				f.in.Models, f.steps.StringConcat = nil, nil
				f.in.Page, f.q = 1, 1
			case "q":
				f.in.Models, f.steps.PageCount = []*WAPSigninModel{}, nil
			case "version":
				f.in.Models, f.steps.Version = []*WAPSigninModel{}, nil
			case "strings-jump":
				f.in.Models, f.steps.StringConcat = []*WAPSigninModel{}, nil
			case "unused-New-dependencies":
				feng = true
				f.steps.TotalSignins2, f.steps.ImgUBB, f.steps.Int64Text = nil, nil, nil
			}
			out, err := f.run(feng)
			if name == "unused-null-string-concat" {
				if err != nil || !slices.Equal(out.Rows, legacy.TextFromString("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br />")) || !slices.Equal(f.trace, []string{"role1", "role2", "q1", "header1"}) {
					t.Fatal("direct nil-prompt assignment required unused StringConcat", err, f.trace)
				}
				return
			}
			if name == "unused-New-dependencies" {
				if err != nil || out.Rows.String() != "rowconcat1" {
					t.Fatal("Feng used unreachable New-only dependencies", err)
				}
				return
			}
			if err != ErrWAPSigninRenderPending {
				t.Fatal("missing dependency defaulted", err)
			}
			prefix := map[string][]string{
				"role": nil, "count": {"role1", "role2"}, "item": {"role1", "role2", "count1"},
				"user":         {"role1", "role2", "count1", "item1", "item2"},
				"total":        {"role1", "role2", "count1", "item1", "item2", "user1", "item3"},
				"img":          {"role1", "role2", "count1", "item1", "item2", "user1", "item3", "total1", "item4"},
				"idtext":       {"role1", "count1", "item1", "item2", "user1", "item3", "total1", "item4"},
				"objects":      {"role1", "role2", "count1", "item1", "item2", "user1", "item3", "total1", "item4", "img1", "item5"},
				"q":            {"role1", "role2", "count1"},
				"version":      {"role1", "role2", "count1", "q1", "header1", "next1", "prev1"},
				"strings-jump": {"role1", "role2", "count1", "q1", "header1", "next1", "prev1", "version1"},
			}
			if !slices.Equal(f.trace, prefix[name]) {
				t.Fatal("missing dependency prevalidated/out-of-order", f.trace, prefix[name])
			}
		})
	}
}

func TestWAPSigninRenderChangingCount(t *testing.T) {
	for _, name := range []string{"drops-to-zero", "final-count-error", "initial-negative", "initial-error"} {
		t.Run(name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			f.in.Models = []*WAPSigninModel{{}, {}}
			f.steps.ListCount = func(models []*WAPSigninModel) (int32, error) {
				if err := f.hit("count"); err != nil {
					return 0, err
				}
				f.assertModels(models)
				if name == "initial-negative" {
					return -1, nil
				}
				if f.counts["count"] == 2 {
					return 0, nil
				}
				return 2, nil
			}
			if name == "final-count-error" {
				f.fail = "count2"
			} else if name == "initial-error" {
				f.fail = "count1"
			}
			out, err := f.run(false)
			want := []string{"role1", "role2", "count1"}
			rows := "oldRows"
			if name == "drops-to-zero" || name == "final-count-error" {
				want = append(want, "item1", "item2", "user1", "item3", "total1", "item4", "img1", "item5", "rowconcat1", "count2")
				rows = "rowconcat1"
			}
			if f.fail == "" {
				if err != nil {
					t.Fatal(err)
				}
				want = append(want, "q1", "header1", "next1", "prev1", "version1", "jump1")
			} else if err != f.marker || out.Pager.String() != "oldPager" || out.PageCount != 0 {
				t.Fatal("Count failure continued or lost error/previous state", err)
			}
			if !slices.Equal(f.trace, want) || out.Rows.String() != rows {
				t.Fatal("fresh Count/committed row differs", f.trace, want, out)
			}
		})
	}
}

func TestWAPSigninRenderBoxTiming(t *testing.T) {
	for _, test := range []struct {
		name        string
		feng, admin bool
		slot        int
	}{{"New-userid", false, false, 4}, {"New-total", false, false, 10}, {"New-date", false, false, 14},
		{"New-admin-date", false, true, 24}, {"FengYun-rank", true, false, 2}, {"FengYun-idnum", true, false, 12}} {
		t.Run(test.name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			if test.admin {
				f.levels[0] = legacy.TextFromString("00")
			}
			original := f.steps.ObjectConcat
			f.steps.ObjectConcat = func(parts []any) (legacy.Text, error) {
				if _, err := original(parts); err != nil {
					return nil, err
				}
				for i, value := range parts {
					switch value.(type) {
					case int64, legacy.CLRDateTimeValue:
						f.trace = append(f.trace, fmt.Sprintf("box%d", i))
						if i == test.slot {
							return nil, f.marker
						}
					}
				}
				return nil, errors.New("missing target box")
			}
			out, err := f.run(test.feng)
			if err != f.marker || out.Rows.String() != "oldRows" || out.Pager.String() != "oldPager" || f.counts["q"] != 0 {
				t.Fatal("boxed-format failure continued/stored partial row", err)
			}
			boxStart := slices.Index(f.trace, "rowconcat1")
			if boxStart < 0 || f.trace[len(f.trace)-1] != fmt.Sprintf("box%d", test.slot) {
				t.Fatal("format not delayed until complete array", f.trace)
			}
			items := 5
			if test.admin {
				items = 6
			}
			if test.feng {
				items = 3
			}
			if slices.Index(f.trace, fmt.Sprintf("item%d", items)) > boxStart || f.counts["item"] != items {
				t.Fatal("default-format began before final slot acquisition")
			}
			if test.admin && (f.counts["idtext"] != 1 || slices.Index(f.trace, "idtext1") > slices.Index(f.trace, "img1")) {
				t.Fatal("explicit ID.ToString was delayed with boxed formats")
			}
		})
	}
}

func TestWAPSigninRenderExternalPanic(t *testing.T) {
	for _, name := range []string{"role", "rowconcat", "q"} {
		t.Run(name, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			marker := &struct{ name string }{name}
			switch name {
			case "role":
				f.steps.ManagerLevel = func() (legacy.Text, error) { panic(marker) }
			case "rowconcat":
				f.steps.ObjectConcat = func([]any) (legacy.Text, error) { panic(marker) }
			case "q":
				f.steps.PageCount = func(int64, int64) (int64, error) { panic(marker) }
			}
			defer func() {
				if got := recover(); got != marker {
					t.Fatal("external panic converted/caught", got)
				}
			}()
			_, _ = f.run(false)
		})
	}
}

func TestWAPSigninRenderOrdinaryFailures(t *testing.T) {
	for _, stage := range []string{"item4", "img1", "item5", "rowconcat1", "count2"} {
		t.Run(stage, func(t *testing.T) {
			f := newSigninRenderFixture(t)
			f.fail = stage
			out, err := f.run(false)
			full := []string{"role1", "role2", "count1", "item1", "item2", "user1", "item3", "total1", "item4", "img1", "item5", "rowconcat1", "count2"}
			index := slices.Index(full, stage)
			if err != f.marker || !slices.Equal(f.trace, full[:index+1]) || f.counts["idtext"] != 0 || f.counts["q"] != 0 {
				t.Fatal("ordinary failure exact-prefix/identity differs", err, f.trace)
			}
			rows := "oldRows"
			if stage == "count2" {
				rows = "rowconcat1"
			}
			if out.Rows.String() != rows || out.Pager.String() != "oldPager" || out.PageCount != 0 {
				t.Fatal("ordinary row partial-commit differs", out)
			}
		})
	}
}

func TestWAPSigninRenderNullPrompt(t *testing.T) {
	for _, branch := range []string{"New", "FengYun"} {
		for _, profile := range []string{"overwrite-seed", "q-error", "header-error", "unused-string-panic"} {
			t.Run(branch+"-"+profile, func(t *testing.T) {
				f := newSigninRenderFixture(t)
				f.in.Models = nil
				f.in.Page, f.q = 1, 1
				seed := slices.Clone(f.in.Rows)
				if profile == "q-error" {
					f.fail = "q1"
				}
				if profile == "header-error" {
					f.fail = "header1"
				}
				if profile == "unused-string-panic" {
					f.steps.StringConcat = func([]legacy.Text) (legacy.Text, error) { panic("unused StringConcat called") }
				}
				out, err := f.run(branch == "FengYun")
				wantTrace := []string{"role1", "role2", "q1"}
				wantRows, wantQ, wantPager := seed, int64(0), "oldPager"
				if profile != "q-error" {
					wantTrace = append(wantTrace, "header1")
					wantRows = legacy.TextFromString("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br />")
					wantQ = 1
					if profile != "header-error" {
						wantPager = "header1"
					}
				}
				if f.fail != "" {
					if err != f.marker {
						t.Fatal("nil-list assignment failure identity differs", err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(out.Rows, wantRows) || out.PageCount != wantQ || out.Pager.String() != wantPager || !slices.Equal(f.trace, wantTrace) || f.counts["jump"] != 0 || !slices.Equal(seed, f.in.Rows) {
					t.Fatal("direct prompt store/Q/header/seed order differs", out, f.trace)
				}
			})
		}
	}
}
