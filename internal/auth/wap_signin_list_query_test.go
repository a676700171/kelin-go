package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type signinQueryTestConnection struct {
	query  func(context.Context, int32, legacy.Text, []*WAPSigninListParameter) (*WAPCounterDataset, error)
	scalar func(context.Context, int32, legacy.Text) (any, error)
}

type signinQueryTestQueryOnly struct{}

func (*signinQueryTestQueryOnly) QueryWAPSigninList(context.Context, int32, legacy.Text, []*WAPSigninListParameter) (*WAPCounterDataset, error) {
	return nil, errors.New("count must not execute dataset")
}

var signinQueryCountParseError = errors.New("injected count Int32 parser marker")

func (c *signinQueryTestConnection) QueryWAPSigninList(ctx context.Context, typ int32, sql legacy.Text, params []*WAPSigninListParameter) (*WAPCounterDataset, error) {
	return c.query(ctx, typ, sql, params)
}
func (c *signinQueryTestConnection) ScalarWAPSignin(ctx context.Context, typ int32, sql legacy.Text) (any, error) {
	return c.scalar(ctx, typ, sql)
}

type signinQueryTestHarness struct {
	list    *signinListTestHarness
	dal     *WAPSigninListDAL
	bll     *WAPSigninListBLL
	options WAPSigninListQueryOptions
	events  []*WAPSigninListQueryEvent
	trace   []string
	buffer  *WAPSigninListBuffer
	queryN  int
	scalarN int
	sql     legacy.Text
	params  []*WAPSigninListParameter
	observe func(*WAPSigninListQueryEvent) error
	topN    int
	trimN   int
}

func newSigninQueryTestHarness(t *testing.T) *signinQueryTestHarness {
	t.Helper()
	h := &signinQueryTestHarness{list: newSigninListTestHarness(t, signinListTestRow(0))}
	h.list.events = nil
	h.options.Dataset = h.list.options
	oldObserve := h.options.Dataset.Observe
	h.options.Dataset.Observe = func(e *WAPBBSListDatasetEvent) error {
		h.trace = append(h.trace, "d:"+e.Stage)
		return oldObserve(e)
	}
	h.options.Observe = func(e *WAPSigninListQueryEvent) error {
		h.events = append(h.events, e)
		h.trace = append(h.trace, "q:"+e.Stage)
		if h.observe != nil {
			return h.observe(e)
		}
		return nil
	}
	h.options.BufferCreated = func(b *WAPSigninListBuffer) {
		if b == nil || b.Models == nil || len(b.Models) != 0 {
			t.Fatal("query did not construct fresh buffer")
		}
		h.buffer = b
	}
	h.options.TopText = func(n int64) (legacy.Text, error) {
		h.topN++
		return legacy.TextFromString(strconv.FormatInt(n, 10)), nil
	}
	// Controlled predicate only, not Go unicode.IsSpace or a CLR2 Trim oracle.
	h.options.TrimEmpty = func(text legacy.Text) (bool, error) {
		h.trimN++
		for _, unit := range text {
			if unit != 32 && unit != 9 {
				return false, nil
			}
		}
		return true, nil
	}
	c := &signinQueryTestConnection{}
	c.query = func(_ context.Context, typ int32, sql legacy.Text, params []*WAPSigninListParameter) (*WAPCounterDataset, error) {
		if typ != 1 {
			t.Fatal("not CommandType.Text")
		}
		h.queryN++
		h.sql, h.params = slices.Clone(sql), params
		return h.list.data, nil
	}
	h.dal = &WAPSigninListDAL{Connection: c}
	h.bll = &WAPSigninListBLL{DAL: h.dal}
	return h
}

func signinQueryTestListCall(h *signinQueryTestHarness, method string, top int64, where, order legacy.Text) ([]*WAPSigninModel, error) {
	switch method {
	case "list":
		return h.bll.GetList(context.Background(), top, where, order, h.options)
	case "hot":
		return h.bll.GetListHot(context.Background(), top, where, order, h.options)
	case "vo":
		return h.bll.GetListVo(context.Background(), 7, 2, where, legacy.TextFromString("*"), order, 19, 1, h.options)
	default:
		return h.bll.GetListVo2(context.Background(), 7, 2, where, legacy.TextFromString("*"), order, 19, 1, h.options)
	}
}

func (h *signinQueryTestHarness) count(stage string) int {
	n := 0
	for _, e := range h.events {
		if e.Stage == stage {
			n++
		}
	}
	return n
}

func TestWAPSigninListQueryPipeline(t *testing.T) {
	for _, method := range []string{"list", "hot", "vo", "vo2"} {
		t.Run(method, func(t *testing.T) {
			h := newSigninQueryTestHarness(t)
			got, err := signinQueryTestListCall(h, method, 3, legacy.TextFromString("siteid=1000"), legacy.TextFromString("id desc"))
			want := signinListTestExpected(method, 0)
			if err != nil || len(got) != 1 || !reflect.DeepEqual(*got[0], want) || h.buffer == nil || got[0] != h.buffer.Models[0] || h.queryN != 1 {
				t.Fatal("input -> BLL -> query -> mapper chain differs", err)
			}
			if len(h.trace) < 3 || h.trace[0] != "q:new-builder" || h.trace[1] != "d:new-list" || h.trace[2] != "q:append" {
				t.Fatal("builder/List/query order differs", h.trace)
			}
			execute := slices.Index(h.trace, "q:execute-dataset")
			if execute < 0 || h.trace[execute+1] != "d:tables" || h.list.count("new-list") != 1 || h.list.disposable.calls != 1 || !slices.Equal(h.list.vector(), []int{3, 2, 2, 1, 1, 0}) {
				t.Fatal("query result was reconstructed or mapped early", h.trace)
			}
			for _, e := range h.events {
				if !e.Completed {
					t.Fatal("successful query event incomplete", e)
				}
			}
		})
	}
}

func TestWAPSigninListQueryDirect(t *testing.T) {
	for _, method := range []string{"list", "hot"} {
		for _, state := range []string{"zero-empty", "positive-empty", "negative-empty", "max-empty", "raw-utf16", "trim-skips"} {
			t.Run(method+"-"+state, func(t *testing.T) {
				h := newSigninQueryTestHarness(t)
				h.list.data = nil
				top, where, order := int64(0), legacy.Text{}, legacy.Text{}
				prefix := "select  * "
				switch state {
				case "positive-empty":
					top, prefix = 5, "select  top 5 * "
				case "negative-empty":
					top = math.MinInt64
				case "max-empty":
					top, prefix = math.MaxInt64, "select  top 9223372036854775807 * "
				case "raw-utf16":
					where, order = legacy.Text{32, 0xd800, 0, 39, 32}, legacy.Text{9, 0xdc00, 32}
				case "trim-skips":
					where, order = legacy.Text{9, 32}, legacy.Text{32, 9, 32}
				}
				table := " FROM wap_qiandao "
				if method == "hot" {
					table = " FROM wap_qiandao_total "
				}
				want := legacy.TextFromString(prefix + table)
				if state == "raw-utf16" {
					want = append(want, legacy.TextFromString(" where ")...)
					want = append(want, slices.Clone(where)...)
					want = append(want, legacy.TextFromString(" order by ")...)
					want = append(want, slices.Clone(order)...)
				}
				got, err := signinQueryTestListCall(h, method, top, where, order)
				if err != nil || got != nil || !slices.Equal(h.sql, want) || len(h.params) != 0 || h.queryN != 1 || h.trimN != 2 || h.count("new-parameter") != 0 {
					t.Fatal("direct exact SQL/raw/empty behavior differs", err, h.sql, want)
				}
				wantTop := 0
				if top > 0 {
					wantTop = 1
				}
				if h.topN != wantTop || h.count("format-top") != wantTop {
					t.Fatal("nonpositive Top formatted or positive Top repeated")
				}
				if h.list.count("tables") != 0 {
					t.Fatal("nil dataset performed row reads")
				}
			})
		}
	}
}

func TestWAPSigninListQueryParameters(t *testing.T) {
	for _, method := range []string{"vo", "vo2"} {
		for _, state := range []string{"normal", "extreme-boxes", "null-strings"} {
			t.Run(method+"-"+state, func(t *testing.T) {
				h := newSigninQueryTestHarness(t)
				h.list.data = nil
				size, index, total, direction := int64(7), int64(2), int64(19), int32(1)
				where, fields, order := legacy.Text{32, 39, 0, 0xd800}, legacy.TextFromString("*"), legacy.TextFromString("id")
				if state == "extreme-boxes" {
					size, index, total, direction = math.MaxInt64, math.MinInt64, 2147483648, -7
				}
				if state == "null-strings" {
					where, fields, order = nil, nil, legacy.Text{}
				}
				table := "wap_qiandao"
				if method == "vo2" {
					table = "wap_qiandao_total"
				}
				stringValues := map[int]legacy.Text{0: legacy.TextFromString(table), 1: slices.Clone(fields), 2: slices.Clone(order), 3: legacy.Text{}, 9: slices.Clone(where)}
				h.observe = func(e *WAPSigninListQueryEvent) error {
					if e.Stage == "set-value" && e.Index == 0 {
						if h.count("new-parameter") != 10 {
							t.Fatal("Value assigned before all constructors")
						}
						for _, earlier := range h.events {
							if earlier.Stage == "new-parameter" && (!earlier.Completed || earlier.Parameter == nil || earlier.Parameter.Value != nil) {
								t.Fatal("constructor did not leave Value null")
							}
						}
					}
					return nil
				}
				var got []*WAPSigninModel
				var err error
				if method == "vo" {
					got, err = h.bll.GetListVo(context.Background(), size, index, where, fields, order, total, direction, h.options)
				} else {
					got, err = h.bll.GetListVo2(context.Background(), size, index, where, fields, order, total, direction, h.options)
				}
				if err != nil || got != nil || !slices.Equal(h.sql, legacy.TextFromString("exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere")) || len(h.params) != 10 || h.topN != 0 || h.trimN != 0 {
					t.Fatal("paged call altered raw parameters", err)
				}
				wantNames := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
				wantTypes := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
				seen := map[*WAPSigninListParameter]bool{}
				for slot, p := range h.params {
					if p == nil || seen[p] || !slices.Equal(p.Name, legacy.TextFromString(wantNames[slot])) || p.Type != wantTypes[slot] {
						t.Fatal("parameter identity/name/type differs", slot)
					}
					seen[p] = true
					if text, ok := stringValues[slot]; ok {
						if text == nil {
							if p.Value != nil {
								t.Fatal("null became empty/DBNull")
							}
						} else {
							actual, ok := p.Value.(legacy.Text)
							if !ok || actual == nil || !slices.Equal(actual, text) {
								t.Fatal("raw String Value changed", slot)
							}
						}
					}
				}
				for slot, n := range map[int]int64{4: total, 5: size, 6: index} {
					box, ok := h.params[slot].Value.(*WAPCountInt64)
					if !ok || box.Value != n {
						t.Fatal("Int64 box converted/clamped", slot)
					}
				}
				for slot, n := range map[int]int32{7: 0, 8: direction} {
					box, ok := h.params[slot].Value.(*WAPCounterInt32)
					if !ok || box.Value != n {
						t.Fatal("Int32/Bit box changed", slot)
					}
				}
				var stages []string
				for _, e := range h.events {
					stages = append(stages, e.Stage)
				}
				wantStages := []string{"new-builder", "append"}
				for i := 0; i < 10; i++ {
					wantStages = append(wantStages, "new-parameter")
				}
				for i := 0; i < 10; i++ {
					wantStages = append(wantStages, "set-value")
				}
				wantStages = append(wantStages, "execute-dataset")
				if !slices.Equal(stages, wantStages) {
					t.Fatal("ten ctor/ten Value/query ordering differs", stages)
				}
			})
		}
	}
}

func TestWAPSigninListQueryParamFailure(t *testing.T) {
	for _, method := range []string{"vo", "vo2"} {
		for _, phase := range []string{"new-parameter", "set-value"} {
			for slot := 0; slot < 10; slot++ {
				t.Run(method+"-"+phase+"-"+strconv.Itoa(slot), func(t *testing.T) {
					h := newSigninQueryTestHarness(t)
					marker := errors.New("parameter stage marker")
					var failed *WAPSigninListQueryEvent
					h.observe = func(e *WAPSigninListQueryEvent) error {
						if e.Stage == phase && e.Index == slot {
							failed = e
							return marker
						}
						return nil
					}
					got, err := signinQueryTestListCall(h, method, 0, legacy.TextFromString("siteid=1000"), legacy.TextFromString("id"))
					if got != nil || err != marker || failed == nil || failed.Completed || h.queryN != 0 || h.list.count("tables") != 0 || h.list.count("is-disposable") != 0 || h.buffer == nil {
						t.Fatal("parameter error normalized or entered query/mapper")
					}
					wantCtors, wantSets := slot+1, 0
					if phase == "set-value" {
						wantCtors, wantSets = 10, slot+1
					}
					if h.count("new-parameter") != wantCtors || h.count("set-value") != wantSets {
						t.Fatal("continued after failed parameter stage")
					}
					for _, e := range h.events {
						if e.Stage == "new-parameter" && e.Completed && phase == "new-parameter" && e.Parameter.Value != nil {
							t.Fatal("Value assigned during constructor phase")
						}
					}
					if phase == "set-value" {
						for _, e := range h.events {
							if e.Stage == "new-parameter" && e.Index >= slot && e.Parameter.Value != nil {
								t.Fatal("failed/later Value assigned")
							}
						}
					}
				})
			}
		}
	}
}

func TestWAPSigninListQueryLifecycle(t *testing.T) {
	for _, method := range []string{"list", "hot", "vo", "vo2"} {
		for _, stage := range []string{"builder", "transport-error", "append", "execute", "missing-transport", "mapper", "new-list-observer", "enumerator"} {
			t.Run(method+"-"+stage, func(t *testing.T) {
				h := newSigninQueryTestHarness(t)
				marker := errors.New("lifecycle marker")
				wantErr := marker
				switch stage {
				case "builder", "append", "execute":
					failStage := map[string]string{"builder": "new-builder", "append": "append", "execute": "execute-dataset"}[stage]
					h.observe = func(e *WAPSigninListQueryEvent) error {
						if e.Stage == failStage {
							return marker
						}
						return nil
					}
				case "transport-error":
					h.dal.Connection.(*signinQueryTestConnection).query = func(context.Context, int32, legacy.Text, []*WAPSigninListParameter) (*WAPCounterDataset, error) {
						h.queryN++
						return nil, marker
					}
				case "new-list-observer":
					old := h.options.Dataset.Observe
					h.options.Dataset.Observe = func(e *WAPBBSListDatasetEvent) error {
						if e.Stage == "new-list" {
							return marker
						}
						return old(e)
					}
				case "missing-transport":
					h.dal.Connection = nil
					wantErr = ErrWAPSigninListQueryPending
				case "mapper":
					h.list.observe = func(e *WAPBBSListDatasetEvent) error {
						if e.Stage == "parse-number" {
							return marker
						}
						return nil
					}
				case "enumerator":
					h.options.Dataset.GetEnumerator = func(*WAPCounterRows) (WAPSigninListEnumerator, error) { return nil, marker }
				}
				got, err := signinQueryTestListCall(h, method, 1, legacy.TextFromString("siteid=1000"), legacy.TextFromString("id"))
				if got != nil || err != wantErr {
					t.Fatal("stage error identity changed", err, wantErr)
				}
				wantQueries := 0
				if stage == "transport-error" {
					wantQueries = 1
				}
				if stage != "mapper" && stage != "enumerator" && (h.queryN != wantQueries || h.list.count("tables") != 0 || h.list.count("is-disposable") != 0) {
					t.Fatal("pre-result failure performed mapping/finally")
				}
				if stage == "mapper" && (h.queryN != 1 || h.list.disposable.calls != 1 || len(h.buffer.Models) != 0) {
					t.Fatal("mapper failure boundary differs")
				}
				if stage == "enumerator" && (h.queryN != 1 || h.list.count("is-disposable") != 0) {
					t.Fatal("GetEnumerator failure entered finally")
				}
				if stage == "builder" && (h.buffer != nil || len(h.list.events) != 0) {
					t.Fatal("builder failure still constructed list")
				}
			})
		}
	}
}

func TestWAPSigninListQueryDirectDependencies(t *testing.T) {
	for _, method := range []string{"list", "hot"} {
		for _, state := range []string{"no-format", "format-error", "where-null", "order-null", "no-trim", "trim-error"} {
			t.Run(method+"-"+state, func(t *testing.T) {
				h := newSigninQueryTestHarness(t)
				marker := errors.New("direct dependency marker")
				wantErr := marker
				where, order := legacy.TextFromString("siteid=1000"), legacy.TextFromString("id")
				switch state {
				case "no-format":
					h.options.TopText = nil
					wantErr = ErrWAPSigninListQueryPending
				case "format-error":
					h.options.TopText = func(int64) (legacy.Text, error) { return nil, marker }
				case "where-null":
					where = nil
					wantErr = legacy.ErrCLRNullString
				case "order-null":
					order = nil
					wantErr = legacy.ErrCLRNullString
				case "no-trim":
					h.options.TrimEmpty = nil
					wantErr = ErrWAPSigninListQueryPending
				case "trim-error":
					h.options.TrimEmpty = func(legacy.Text) (bool, error) { return false, marker }
				}
				got, err := signinQueryTestListCall(h, method, 1, where, order)
				if got != nil || err != wantErr || h.queryN != 0 || h.buffer == nil || h.list.count("tables") != 0 {
					t.Fatal("direct dependency failure was delayed or normalized", err)
				}
				wantTrim := 1
				if state == "no-format" || state == "format-error" {
					wantTrim = 0
				}
				if state == "order-null" {
					wantTrim = 2
				}
				if h.count("trim-empty") != wantTrim {
					t.Fatal("Top/where/order failure precedence changed")
				}
			})
		}
	}
}

type signinQueryTestDALReader struct {
	call func(string, context.Context, []any, WAPSigninListQueryOptions) ([]*WAPSigninModel, int32, error)
}

func (d *signinQueryTestDALReader) GetList(c context.Context, n int64, w, o legacy.Text, p WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	v, _, e := d.call("list", c, []any{n, w, o}, p)
	return v, e
}
func (d *signinQueryTestDALReader) GetListHot(c context.Context, n int64, w, o legacy.Text, p WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	v, _, e := d.call("hot", c, []any{n, w, o}, p)
	return v, e
}
func (d *signinQueryTestDALReader) GetListVo(c context.Context, s, i int64, w, f, o legacy.Text, n int64, dir int32, p WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	v, _, e := d.call("vo", c, []any{s, i, w, f, o, n, dir}, p)
	return v, e
}
func (d *signinQueryTestDALReader) GetListVo2(c context.Context, s, i int64, w, f, o legacy.Text, n int64, dir int32, p WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	v, _, e := d.call("vo2", c, []any{s, i, w, f, o, n, dir}, p)
	return v, e
}
func (d *signinQueryTestDALReader) GetListCount(c context.Context, w legacy.Text, p WAPSigninListQueryOptions) (int32, error) {
	_, v, e := d.call("count", c, []any{w}, p)
	return v, e
}
func (d *signinQueryTestDALReader) GetListCount2(c context.Context, w legacy.Text, p WAPSigninListQueryOptions) (int32, error) {
	_, v, e := d.call("count2", c, []any{w}, p)
	return v, e
}

func TestWAPSigninListQueryBLL(t *testing.T) {
	for _, method := range []string{"list", "hot", "vo", "vo2", "count", "count2"} {
		for _, state := range []string{"success", "error-with-value"} {
			t.Run(method+"-"+state, func(t *testing.T) {
				h := newSigninQueryTestHarness(t)
				ctx := context.WithValue(context.Background(), struct{}{}, "context marker")
				where, fields, order := legacy.Text{32, 0xd800, 0}, legacy.Text(nil), legacy.Text{}
				wantArgs := []any{int64(math.MinInt64), slices.Clone(where), slices.Clone(order)}
				if method == "vo" || method == "vo2" {
					wantArgs = []any{int64(math.MaxInt64), int64(-8), slices.Clone(where), slices.Clone(fields), slices.Clone(order), int64(2147483648), int32(-3)}
				}
				if method == "count" || method == "count2" {
					wantArgs = []any{slices.Clone(where)}
				}
				result := []*WAPSigninModel{{ID: 99}}
				var marker error
				if state == "error-with-value" {
					marker = errors.New("forwarding marker")
				}
				calls := 0
				h.bll.DAL = &signinQueryTestDALReader{call: func(name string, actual context.Context, args []any, options WAPSigninListQueryOptions) ([]*WAPSigninModel, int32, error) {
					calls++
					if name != method || actual != ctx || !reflect.DeepEqual(args, wantArgs) || reflect.ValueOf(options.Observe).Pointer() != reflect.ValueOf(h.options.Observe).Pointer() {
						t.Fatal("BLL changed argument order/type/options")
					}
					return result, math.MinInt32, marker
				}}
				var got []*WAPSigninModel
				var count int32
				var err error
				switch method {
				case "list":
					got, err = h.bll.GetList(ctx, math.MinInt64, where, order, h.options)
				case "hot":
					got, err = h.bll.GetListHot(ctx, math.MinInt64, where, order, h.options)
				case "vo":
					got, err = h.bll.GetListVo(ctx, math.MaxInt64, -8, where, fields, order, 2147483648, -3, h.options)
				case "vo2":
					got, err = h.bll.GetListVo2(ctx, math.MaxInt64, -8, where, fields, order, 2147483648, -3, h.options)
				case "count":
					count, err = h.bll.GetListCount(ctx, where, h.options)
				case "count2":
					count, err = h.bll.GetListCount2(ctx, where, h.options)
				}
				if err != marker || calls != 1 || len(h.trace) != 0 {
					t.Fatal("BLL normalized error or built another query/list")
				}
				if method == "count" || method == "count2" {
					if count != math.MinInt32 {
						t.Fatal("BLL changed scalar return")
					}
				} else {
					if len(got) != 1 || &got[0] != &result[0] || got[0] != result[0] {
						t.Fatal("BLL cloned or cleared result")
					}
				}
			})
		}
	}
}

func TestWAPSigninListQueryNil(t *testing.T) {
	for _, method := range []string{"list", "hot", "vo", "vo2", "count", "count2"} {
		for _, receiver := range []string{"dal", "bll", "reader", "direct-dal"} {
			t.Run(method+"-"+receiver, func(t *testing.T) {
				h := newSigninQueryTestHarness(t)
				var dal *WAPSigninListDAL
				if receiver == "dal" {
					h.bll.DAL = dal
				}
				if receiver == "bll" {
					h.bll = nil
				}
				if receiver == "reader" {
					h.bll.DAL = nil
				}
				var err error
				if receiver == "direct-dal" {
					switch method {
					case "list":
						_, err = dal.GetList(context.Background(), 0, nil, nil, h.options)
					case "hot":
						_, err = dal.GetListHot(context.Background(), 0, nil, nil, h.options)
					case "vo":
						_, err = dal.GetListVo(context.Background(), 0, 0, nil, nil, nil, 0, 0, h.options)
					case "vo2":
						_, err = dal.GetListVo2(context.Background(), 0, 0, nil, nil, nil, 0, 0, h.options)
					case "count":
						_, err = dal.GetListCount(context.Background(), nil, h.options)
					case "count2":
						_, err = dal.GetListCount2(context.Background(), nil, h.options)
					}
				} else if method == "count" {
					_, err = h.bll.GetListCount(context.Background(), nil, h.options)
				} else if method == "count2" {
					_, err = h.bll.GetListCount2(context.Background(), nil, h.options)
				} else {
					_, err = signinQueryTestListCall(h, method, 0, nil, nil)
				}
				if err != legacy.ErrCLRNullString || len(h.trace) != 0 || h.queryN != 0 {
					t.Fatal("nil receiver reached constructor/query", err)
				}
			})
		}
	}
}

func newSigninQueryCountHarness(t *testing.T, value any) (*signinQueryTestHarness, *int, *int, *[]legacy.Text) {
	t.Helper()
	h := newSigninQueryTestHarness(t)
	textN, parseN := new(int), new(int)
	inputs := new([]legacy.Text)
	h.dal.Connection.(*signinQueryTestConnection).scalar = func(_ context.Context, typ int32, command legacy.Text) (any, error) {
		if typ != 1 {
			t.Fatal("scalar not Text")
		}
		h.scalarN++
		h.sql = slices.Clone(command)
		return value, nil
	}
	h.options.ScalarText = func(value any) (legacy.Text, error) {
		(*textN)++
		switch v := value.(type) {
		case *WAPCounterInt32:
			return legacy.TextFromString(strconv.FormatInt(int64(v.Value), 10)), nil
		case *WAPCountDBNull:
			return legacy.Text{}, nil
		case legacy.Text:
			return v, nil
		default:
			return nil, nil
		}
	}
	h.options.ParseInt32 = func(text legacy.Text) (int32, error) {
		(*parseN)++
		*inputs = append(*inputs, slices.Clone(text))
		if text == nil || len(text) == 0 {
			return 0, signinQueryCountParseError
		}
		n, e := strconv.ParseInt(text.String(), 10, 32)
		return int32(n), e
	}
	return h, textN, parseN, inputs
}

func TestWAPSigninListQueryCount(t *testing.T) {
	for _, method := range []string{"count", "count2"} {
		for _, state := range []string{"zero", "min", "max", "dbnull", "empty", "returned-null", "raw-null", "overflow", "malformed"} {
			t.Run(method+"-"+state, func(t *testing.T) {
				var value any = &WAPCounterInt32{Value: 0}
				want, wantError := int32(0), false
				switch state {
				case "min":
					value, want = &WAPCounterInt32{Value: math.MinInt32}, math.MinInt32
				case "max":
					value, want = &WAPCounterInt32{Value: math.MaxInt32}, math.MaxInt32
				case "dbnull":
					value, wantError = &WAPCountDBNull{}, true
				case "empty":
					value, wantError = legacy.Text{}, true
				case "returned-null":
					value, wantError = struct{}{}, true
				case "raw-null":
					value, wantError = nil, true
				case "overflow":
					value, wantError = legacy.TextFromString("2147483648"), true
				case "malformed":
					value, wantError = legacy.TextFromString("bad"), true
				}
				h, textN, parseN, inputs := newSigninQueryCountHarness(t, value)
				where := legacy.Text{32, 0xd800, 0, 32}
				table := " FROM wap_qiandao "
				if method == "count2" {
					table = " FROM wap_qiandao_total "
				}
				wantSQL := append(legacy.TextFromString("select count(*)"+table+" where "), slices.Clone(where)...)
				var got int32
				var err error
				if method == "count" {
					got, err = h.bll.GetListCount(context.Background(), where, h.options)
				} else {
					got, err = h.bll.GetListCount2(context.Background(), where, h.options)
				}
				if (err != nil) != wantError || got != want || h.scalarN != 1 || h.queryN != 0 || h.buffer != nil || len(h.list.events) != 0 {
					t.Fatal("scalar count acquired Dataset/List/fallback", err)
				}
				if !slices.Equal(h.sql, wantSQL) || h.count("new-parameter") != 0 || h.count("set-value") != 0 {
					t.Fatal("count exact SQL/raw/no-parameter changed")
				}
				if state == "raw-null" {
					if err != legacy.ErrCLRNullString || *textN != 0 || *parseN != 0 {
						t.Fatal("null receiver skipped to parser")
					}
				} else {
					if *textN != 1 || *parseN != 1 {
						t.Fatal("scalar was re-read/skipped")
					}
				}
				if !wantError {
					var stages []string
					for _, e := range h.events {
						if !e.Completed {
							t.Fatal("successful scalar event incomplete")
						}
						stages = append(stages, e.Stage)
					}
					if !slices.Equal(stages, []string{"new-builder", "append", "append", "trim-empty", "append", "execute-scalar", "scalar-to-string", "parse-int32"}) {
						t.Fatal("scalar count order changed", stages)
					}
				}
				if (state == "dbnull" || state == "empty" || state == "returned-null") && err != signinQueryCountParseError {
					t.Fatal("count parser error identity changed", err)
				}
				if state == "returned-null" && (len(*inputs) != 1 || (*inputs)[0] != nil) {
					t.Fatal("returned null became empty")
				}
				if (state == "dbnull" || state == "empty") && (len(*inputs) != 1 || (*inputs)[0] == nil || len((*inputs)[0]) != 0) {
					t.Fatal("DBNull/empty lost nonnil empty")
				}
			})
		}
	}
}

func TestWAPSigninListQueryCountDependencies(t *testing.T) {
	for _, method := range []string{"count", "count2"} {
		for _, state := range []string{"empty-where", "null-where", "query-error", "text-error", "no-text", "no-parser", "missing-transport", "typednil-transport", "no-scalar", "no-trim", "trim-error", "parser-error"} {
			t.Run(method+"-"+state, func(t *testing.T) {
				h, _, _, _ := newSigninQueryCountHarness(t, &WAPCounterInt32{Value: 3})
				marker := errors.New("count dependency marker")
				where := legacy.TextFromString("siteid=1000")
				wantErr := marker
				switch state {
				case "empty-where":
					where, wantErr = legacy.Text{9, 32}, nil
				case "null-where":
					where, wantErr = nil, legacy.ErrCLRNullString
				case "query-error":
					h.dal.Connection.(*signinQueryTestConnection).scalar = func(context.Context, int32, legacy.Text) (any, error) { return nil, marker }
				case "text-error":
					h.options.ScalarText = func(any) (legacy.Text, error) { return nil, marker }
				case "no-text":
					h.options.ScalarText = nil
					wantErr = ErrWAPSigninListQueryPending
				case "no-parser":
					h.options.ParseInt32 = nil
					wantErr = ErrWAPSigninListQueryPending
				case "missing-transport":
					h.dal.Connection = nil
					wantErr = ErrWAPSigninListQueryPending
				case "typednil-transport":
					h.dal.Connection = (*signinQueryTestConnection)(nil)
					wantErr = ErrWAPSigninListQueryPending
				case "no-scalar":
					h.dal.Connection = &signinQueryTestQueryOnly{}
					wantErr = ErrWAPSigninListQueryPending
				case "no-trim":
					h.options.TrimEmpty = nil
					wantErr = ErrWAPSigninListQueryPending
				case "trim-error":
					h.options.TrimEmpty = func(legacy.Text) (bool, error) { return false, marker }
				case "parser-error":
					h.options.ParseInt32 = func(legacy.Text) (int32, error) { return 0, marker }
				}
				var n int32
				var err error
				if method == "count" {
					n, err = h.bll.GetListCount(context.Background(), where, h.options)
				} else {
					n, err = h.bll.GetListCount2(context.Background(), where, h.options)
				}
				if err != wantErr || h.queryN != 0 || len(h.list.events) != 0 {
					t.Fatal("count dependency lost/no-List policy changed", err)
				}
				if state == "empty-where" {
					table := " FROM wap_qiandao "
					if method == "count2" {
						table = " FROM wap_qiandao_total "
					}
					if n != 3 || !slices.Equal(h.sql, legacy.TextFromString("select count(*)"+table)) {
						t.Fatal("empty count SQL changed")
					}
				}
				if state == "null-where" && h.scalarN != 0 {
					t.Fatal("nil where reached scalar")
				}
			})
		}
	}
}
