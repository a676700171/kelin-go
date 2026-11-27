package auth

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type signinPageFixture struct {
	t                  *testing.T
	input              WAPSigninPageInput
	inputBefore        WAPSigninPageInput
	whereBefore        legacy.Text
	query, form, total []legacy.Text
	qi, fi, ti         int
	trace              []string
	parseStage, fail   string
	marker, invalid    error
	parsed             []struct {
		stage string
		text  legacy.Text
	}
	htmInput, htmOutput        legacy.Text
	htmOverride, checkOverride bool
	checkedPage                int64
	count                      int32
	countKind, listKind        string
	countWhere                 legacy.Text
	checkArgs                  [3]int64
	listArgs                   [4]int64
	listText                   [3]legacy.Text
	models                     []*WAPSigninModel
	modelOrder                 []*WAPSigninModel
	modelIDs                   []int64
	ctx                        context.Context
}

func newSigninPageFixture(t *testing.T) *signinPageFixture {
	return &signinPageFixture{t: t, input: WAPSigninPageInput{SiteID: legacy.TextFromString("1000"), Size: 5},
		query: []legacy.Text{{}}, form: []legacy.Text{nil}, total: []legacy.Text{{}}, count: 12,
		marker: errors.New("owned Page stage failure"), invalid: errors.New("owned parser rejection"),
		models: []*WAPSigninModel{{ID: 88}, {ID: 77}}, ctx: context.WithValue(context.Background(), struct{}{}, t.Name())}
}

func (f *signinPageFixture) event(stage string) error {
	f.trace = append(f.trace, stage)
	if stage == f.fail {
		return f.marker
	}
	return nil
}

func (f *signinPageFixture) steps() WAPSigninPageSteps {
	read := func(values []legacy.Text, index *int, prefix, parseStage string) (legacy.Text, error) {
		f.t.Helper()
		*index++
		stage := prefix + strconv.Itoa(*index)
		if err := f.event(stage); err != nil {
			return nil, err
		}
		if *index > len(values) {
			f.t.Fatalf("unexpected extra %s read", prefix)
		}
		f.parseStage = parseStage
		return values[*index-1], nil
	}
	count := func(kind string) func(context.Context, legacy.Text) (int32, error) {
		return func(ctx context.Context, where legacy.Text) (int32, error) {
			if ctx != f.ctx {
				f.t.Fatal("count changed context")
			}
			f.countKind, f.countWhere = kind, where
			if err := f.event("count"); err != nil {
				return 99, err
			}
			return f.count, nil
		}
	}
	list := func(kind string) func(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPSigninModel, error) {
		return func(ctx context.Context, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*WAPSigninModel, error) {
			if ctx != f.ctx {
				f.t.Fatal("list changed context")
			}
			f.listKind, f.listArgs, f.listText = kind, [4]int64{size, page, total, int64(direction)}, [3]legacy.Text{where, fields, order}
			if err := f.event("list"); err != nil {
				return f.models, err
			}
			return f.models, nil
		}
	}
	return WAPSigninPageSteps{
		GetRequestValue: func(key string) (legacy.Text, error) {
			if key == "page" {
				return read(f.query, &f.qi, "q", "qparse")
			}
			if key == "getTotal" {
				return read(f.total, &f.ti, "t", "tparse")
			}
			f.t.Fatal("unexpected request key")
			return nil, nil
		},
		FormGet: func(key string) (legacy.Text, error) {
			if key != "page" {
				f.t.Fatal("unexpected Form key")
			}
			return read(f.form, &f.fi, "f", "fparse")
		},
		ToHtm: func(text legacy.Text) (legacy.Text, error) {
			f.htmInput = text
			if err := f.event("htm"); err != nil {
				return nil, err
			}
			if f.htmOverride {
				return f.htmOutput, nil
			}
			return text, nil
		},
		ParseInt64: func(text legacy.Text) (int64, error) {
			f.parsed = append(f.parsed, struct {
				stage string
				text  legacy.Text
			}{f.parseStage, text})
			if err := f.event(f.parseStage); err != nil {
				return 999, err
			}
			if text == nil || len(text) == 0 {
				return 0, f.invalid
			}
			n, err := strconv.ParseInt(text.String(), 10, 64)
			if err != nil {
				return 0, f.invalid
			}
			return n, nil
		},
		GetListCount: count("count"), GetListCount2: count("count2"),
		CheckCurrpage: func(total, size, page int64) (int64, error) {
			f.checkArgs = [3]int64{total, size, page}
			if err := f.event("check"); err != nil {
				return 999, err
			}
			if f.checkOverride {
				return f.checkedPage, nil
			}
			return page, nil
		},
		GetListVo: list("vo"), GetListVo2: list("vo2"),
	}
}

func (f *signinPageFixture) load(mode string) (*WAPSigninPageState, error) {
	f.inputBefore = WAPSigninPageInput{SiteID: slices.Clone(f.input.SiteID), Size: f.input.Size}
	f.whereBefore = append(legacy.TextFromString(" siteid="), f.inputBefore.SiteID...)
	f.modelOrder = slices.Clone(f.models)
	for _, model := range f.models {
		f.modelIDs = append(f.modelIDs, model.ID)
	}
	if mode == "New" {
		return LoadWAPSigninNewPage(f.ctx, f.input, f.steps())
	}
	return LoadWAPSigninFengYunPage(f.ctx, f.input, f.steps())
}

func (f *signinPageFixture) success(mode string, state *WAPSigninPageState, err error, page, total int64, trace []string) {
	f.t.Helper()
	where := f.whereBefore
	if f.input.Size != f.inputBefore.Size || (f.input.SiteID == nil) != (f.inputBefore.SiteID == nil) || !slices.Equal(f.input.SiteID, f.inputBefore.SiteID) {
		f.t.Fatal("Page changed its original input")
	}
	if err != nil || state == nil || state.Page != page || state.Total != total || state.Size != f.input.Size || !slices.Equal(state.Where, where) || !slices.Equal(f.trace, trace) {
		f.t.Fatal("Page values or exact call trace differ", err, f.trace, trace)
	}
	kind, order := "vo", "id"
	if mode == "FengYun" {
		kind, order = "vo2", "Total"
	}
	if f.listKind != kind || f.listArgs != [4]int64{f.input.Size, page, total, 1} || !slices.Equal(f.listText[0], where) ||
		!slices.Equal(f.listText[1], legacy.TextFromString("*")) || !slices.Equal(f.listText[2], legacy.TextFromString(order)) {
		f.t.Fatal("original seven-argument branch tuple differs")
	}
	countCalls := 0
	for _, event := range f.trace {
		if event == "count" {
			countCalls++
		}
	}
	if countCalls == 1 {
		kind := "count"
		if mode == "FengYun" {
			kind = "count2"
		}
		if f.countKind != kind || !slices.Equal(f.countWhere, where) {
			f.t.Fatal("count branch/where differs")
		}
	} else if countCalls != 0 || f.countKind != "" {
		f.t.Fatal("unexpected count/fallback")
	}
	if (state.Models == nil) != (f.models == nil) || len(state.Models) != len(f.models) {
		f.t.Fatal("nil/empty list changed")
	}
	if len(f.models) != 0 && (&state.Models[0] != &f.models[0] || state.Models[0] != f.models[0]) {
		f.t.Fatal("list identity/order changed")
	}
	for i, model := range state.Models {
		if model != f.modelOrder[i] || model.ID != f.modelIDs[i] {
			f.t.Fatal("Page mutated original list order or model values")
		}
	}
}

func TestWAPSigninPageReads(t *testing.T) {
	names := []string{"default_qempty_fnull", "query_second_fresh", "query_then_form_override", "form_first_null", "form_first_empty_second_empty",
		"form_first_nonempty_second_empty", "form_first_empty_second_nonempty", "form_third_fresh_tohtm", "query_empty_form_override",
		"query_first_nonempty_second_empty", "query_second_null_forwarded", "form_third_null_forwarded", "invalid_query_valid_form_never_read", "query_not_tohtm",
		"query_first_null", "form_second_null"}
	for _, mode := range []string{"New", "FengYun"} {
		for _, name := range names {
			t.Run(mode+"-"+name, func(t *testing.T) {
				f := newSigninPageFixture(t)
				page, invalid := int64(1), false
				prefix := []string{"q1", "f1"}
				switch name {
				case "query_second_fresh", "query_not_tohtm":
					f.query = []legacy.Text{legacy.TextFromString("3"), legacy.TextFromString("7")}
					page = 7
					prefix = []string{"q1", "q2", "qparse", "f1"}
				case "query_then_form_override":
					f.query = []legacy.Text{legacy.TextFromString("3"), legacy.TextFromString("7")}
					f.form = []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("2"), legacy.TextFromString("9")}
					page = 9
					prefix = []string{"q1", "q2", "qparse", "f1", "f2", "f3", "htm", "fparse"}
				case "form_first_empty_second_empty":
					f.form = []legacy.Text{{}, {}}
					prefix = []string{"q1", "f1", "f2"}
				case "form_first_nonempty_second_empty":
					f.form = []legacy.Text{legacy.TextFromString("8"), {}}
					prefix = []string{"q1", "f1", "f2"}
				case "form_first_empty_second_nonempty", "query_empty_form_override":
					f.form = []legacy.Text{{}, legacy.TextFromString("2"), legacy.TextFromString("9")}
					page = 9
					prefix = []string{"q1", "f1", "f2", "f3", "htm", "fparse"}
				case "form_third_fresh_tohtm":
					f.form = []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("2"), legacy.TextFromString("raw")}
					f.htmOverride, f.htmOutput = true, legacy.TextFromString("11")
					page = 11
					prefix = []string{"q1", "f1", "f2", "f3", "htm", "fparse"}
				case "query_first_nonempty_second_empty", "query_second_null_forwarded", "invalid_query_valid_form_never_read":
					second := legacy.Text{}
					if name == "query_second_null_forwarded" {
						second = nil
					}
					if name == "invalid_query_valid_form_never_read" {
						second = legacy.TextFromString("bad")
						f.form = []legacy.Text{legacy.TextFromString("9"), legacy.TextFromString("9"), legacy.TextFromString("9")}
					}
					f.query = []legacy.Text{legacy.TextFromString("1"), second}
					invalid = true
					prefix = []string{"q1", "q2", "qparse"}
				case "form_third_null_forwarded":
					f.form = []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("2"), nil}
					f.htmOverride, f.htmOutput = true, legacy.TextFromString("9")
					page = 9
					prefix = []string{"q1", "f1", "f2", "f3", "htm", "fparse"}
				case "query_first_null":
					f.query = []legacy.Text{nil, legacy.TextFromString("7")}
					page = 7
					prefix = []string{"q1", "q2", "qparse", "f1"}
				case "form_second_null":
					f.form = []legacy.Text{{}, nil, legacy.TextFromString("9")}
					page = 9
					prefix = []string{"q1", "f1", "f2", "f3", "htm", "fparse"}
				}
				state, err := f.load(mode)
				if invalid {
					if err != f.invalid || state.Page != 1 || state.Total != 0 || state.Models != nil || !slices.Equal(f.trace, prefix) {
						t.Fatal("query parse failure fell through or changed state", err, f.trace)
					}
					if name == "query_second_null_forwarded" && f.parsed[0].text != nil {
						t.Fatal("query null was normalized")
					}
					return
				}
				f.success(mode, state, err, page, 12, append(prefix, "t1", "count", "check", "list"))
				if f.checkArgs != [3]int64{12, 5, page} {
					t.Fatal("Check input differs")
				}
				if name == "form_third_fresh_tohtm" && (!slices.Equal(f.htmInput, legacy.TextFromString("raw")) || !slices.Equal(f.parsed[0].text, legacy.TextFromString("11"))) {
					t.Fatal("ToHtm/Parse did not consume their fresh results")
				}
				if name == "form_third_null_forwarded" && f.htmInput != nil {
					t.Fatal("third Form null was normalized")
				}
			})
		}
	}
}

func TestWAPSigninPageTotals(t *testing.T) {
	names := []string{"gettotal_empty_count", "gettotal_second_fresh", "gettotal_second_empty_forwarded", "gettotal_second_null_forwarded", "gettotal_zero_no_count",
		"gettotal_negative_unclamped", "gettotal_max_int64", "gettotal_min_int64", "count_max_int32_widen", "count_min_int32_widen", "count_zero_not_defaulted", "gettotal_first_null"}
	for _, mode := range []string{"New", "FengYun"} {
		for _, name := range names {
			t.Run(mode+"-"+name, func(t *testing.T) {
				f := newSigninPageFixture(t)
				want, invalid := int64(12), false
				trace := []string{"q1", "f1", "t1", "count", "check", "list"}
				switch name {
				case "gettotal_second_fresh", "gettotal_first_null":
					f.total = []legacy.Text{legacy.TextFromString("3"), legacy.TextFromString("9")}
					want = 9
					if name == "gettotal_first_null" {
						f.total[0] = nil
					}
				case "gettotal_second_empty_forwarded", "gettotal_second_null_forwarded":
					second := legacy.Text{}
					if name == "gettotal_second_null_forwarded" {
						second = nil
					}
					f.total = []legacy.Text{legacy.TextFromString("3"), second}
					invalid = true
				case "gettotal_zero_no_count":
					want = 0
				case "gettotal_negative_unclamped":
					want = -7
				case "gettotal_max_int64":
					want = math.MaxInt64
				case "gettotal_min_int64":
					want = math.MinInt64
				case "count_max_int32_widen":
					f.count, want = math.MaxInt32, math.MaxInt32
				case "count_min_int32_widen":
					f.count, want = math.MinInt32, math.MinInt32
				case "count_zero_not_defaulted":
					f.count, want = 0, 0
				}
				if name == "gettotal_zero_no_count" || name == "gettotal_negative_unclamped" || name == "gettotal_max_int64" || name == "gettotal_min_int64" {
					f.total = []legacy.Text{legacy.TextFromString("3"), legacy.TextFromString(strconv.FormatInt(want, 10))}
				}
				if len(f.total) == 2 {
					trace = []string{"q1", "f1", "t1", "t2", "tparse", "check", "list"}
				}
				state, err := f.load(mode)
				if invalid {
					if err != f.invalid || state.Page != 1 || state.Total != 0 || state.Models != nil || f.countKind != "" || !slices.Equal(f.trace, trace[:5]) {
						t.Fatal("invalid getTotal used count fallback or committed result", err, f.trace)
					}
					if name == "gettotal_second_null_forwarded" && f.parsed[0].text != nil {
						t.Fatal("getTotal null was normalized")
					}
					return
				}
				f.success(mode, state, err, 1, want, trace)
				if f.checkArgs != [3]int64{want, 5, 1} {
					t.Fatal("count was narrowed/clamped before Check")
				}
			})
		}
	}
}

func TestWAPSigninPageList(t *testing.T) {
	names := []string{"check_return_zero", "check_return_negative", "check_return_max_int64", "raw_siteid_where", "branch_seven_arg_tuple", "list_nil", "list_nonnil_empty", "list_order_pointer_identity"}
	for _, mode := range []string{"New", "FengYun"} {
		for _, name := range names {
			t.Run(mode+"-"+name, func(t *testing.T) {
				f := newSigninPageFixture(t)
				page := int64(1)
				switch name {
				case "check_return_zero":
					f.checkOverride, f.checkedPage, page = true, 0, 0
				case "check_return_negative":
					f.checkOverride, f.checkedPage, page = true, -7, -7
				case "check_return_max_int64":
					f.checkOverride, f.checkedPage, page = true, math.MaxInt64, math.MaxInt64
				case "raw_siteid_where":
					f.input.SiteID = legacy.Text{0x30, 0x30, 0x26, 0x20, 0xd800, 0xff}
					f.input.Size = -19
				case "branch_seven_arg_tuple":
					f.input.Size = math.MaxInt64
				case "list_nil":
					f.models = nil
				case "list_nonnil_empty":
					f.models = []*WAPSigninModel{}
				}
				state, err := f.load(mode)
				f.success(mode, state, err, page, 12, []string{"q1", "f1", "t1", "count", "check", "list"})
				if f.checkArgs != [3]int64{12, f.input.Size, 1} {
					t.Fatal("Check original tuple changed")
				}
			})
		}
	}
}

func TestWAPSigninPageFailures(t *testing.T) {
	stages := []string{"q1", "q2", "qparse", "f1", "f2", "f3", "htm", "fparse", "t1", "t2", "tparse", "count", "check", "list"}
	full := []string{"q1", "q2", "qparse", "f1", "f2", "f3", "htm", "fparse", "t1", "t2", "tparse", "check", "list"}
	for _, mode := range []string{"New", "FengYun"} {
		for _, stage := range stages {
			t.Run(mode+"-"+stage, func(t *testing.T) {
				f := newSigninPageFixture(t)
				f.fail = stage
				f.query = []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("7")}
				f.form = []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("2"), legacy.TextFromString("9")}
				f.total = []legacy.Text{legacy.TextFromString("1"), legacy.TextFromString("19")}
				trace := full
				if stage == "count" {
					f.total = []legacy.Text{{}}
					trace = append(slices.Clone(full[:9]), "count", "check", "list")
				}
				index := slices.Index(trace, stage)
				if index < 0 {
					t.Fatal("fixture stage absent")
				}
				state, err := f.load(mode)
				if err != f.marker || state == nil || state.Models != nil || !slices.Equal(f.trace, trace[:index+1]) {
					t.Fatal("failure identity/prefix/commit differs", err, f.trace)
				}
				page, total := int64(1), int64(0)
				if index > slices.Index(trace, "qparse") {
					page = 7
				}
				if index > slices.Index(trace, "fparse") {
					page = 9
				}
				if ti := slices.Index(trace, "tparse"); ti >= 0 && index > ti {
					total = 19
				}
				if state.Page != page || state.Total != total || state.Size != 5 || !slices.Equal(state.Where, legacy.TextFromString(" siteid=1000")) {
					t.Fatal("failed assignment changed successful prefix", state.Page, state.Total, page, total)
				}
			})
		}
	}
}
