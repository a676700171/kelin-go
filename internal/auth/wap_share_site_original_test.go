package auth

import (
	"bytes"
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
	"time"

	"kelin-go/internal/legacy"
)

const shareSiteOriginalGzipSHA = "3B6D1D3ADFC9A78C489B8E8E96782941088A6D6D2C826083B124FAA8657F472C"
const shareSiteOriginalReceiptSHA = "3615DF89BE98A6578EE88F6541A83A5F673C684268EB4377C99BC99D82AB368F"

// This compares derived-page order/state against the closed IL capture, not
// the real base lifecycle, domain DAL, database, HTTP, or arbitrary DataColumns.
type shareSiteOriginalValue struct {
	Kind, Number string
	Text         legacy.Text
}

type shareSiteOriginalMutation struct {
	Stage        string
	Occurrence   int
	Texts        map[string]legacy.Text
	FirstCell    *shareSiteOriginalValue `json:"first_cell"`
	ReplaceTable bool                    `json:"replace_table"`
	ClearTables  bool                    `json:"clear_tables"`
	ClearRows    bool                    `json:"clear_rows"`
	SwapDomain   bool                    `json:"swap_domain"`
}

type shareSiteOriginalInput struct {
	Name                       string
	SourcePrefix               *string `json:"source_prefix"`
	Instance, Host, Connection legacy.Text
	Site, User, SID, Query     legacy.Text
	HTTPStart                  legacy.Text `json:"http_start"`
	Columns                    []string
	Cells                      []shareSiteOriginalValue
	DatasetNull                bool    `json:"dataset_null"`
	NoTables                   bool    `json:"no_tables"`
	RequestNull                bool    `json:"request_null"`
	VariablesNull              bool    `json:"variables_null"`
	BLLNull                    bool    `json:"bll_null"`
	DomainNull                 bool    `json:"domain_null"`
	ConstructorDomainNull      bool    `json:"constructor_domain_null"`
	ReturnNullStage            *string `json:"return_null_stage"`
	ReturnNullOccurrence       int     `json:"return_null_occurrence"`
	FailAt                     int     `json:"fail_at"`
	FailStage                  *string `json:"fail_stage"`
	FailOccurrence             int     `json:"fail_occurrence"`
	Mutations                  []shareSiteOriginalMutation
}

type shareSiteOriginalSnapshot struct {
	Texts      map[string]legacy.Text
	DomainRef  *string `json:"domain_ref"`
	BaseCalled bool    `json:"base_called"`
}

type shareSiteOriginalEvent struct {
	Stage           string
	Owner           *string
	ResultKind      *string `json:"result_kind"`
	Occurrence      int
	Values          []legacy.Text
	State           shareSiteOriginalSnapshot
	Result          legacy.Text
	Returned        bool
	InjectedFailure bool `json:"injected_failure"`
}

type shareSiteOriginalRow struct {
	Input           shareSiteOriginalInput
	Events          []*shareSiteOriginalEvent
	State           shareSiteOriginalSnapshot
	Exception       *string
	FailureInjected bool `json:"failure_injected"`
}

type shareSiteOriginalReceipt struct {
	Complete                   bool
	Framework, Culture         string
	UICulture                  string `json:"ui_culture"`
	AuditSHA                   string `json:"audit_sha256"`
	WebsiteCopySHA             string `json:"website_copy_sha256"`
	ManagerCopySHA             string `json:"manager_copy_sha256"`
	Constructors, Pages        []shareSiteOriginalRow
	BaseProfiles               int            `json:"base_profiles"`
	FailurePrefixCounts        map[string]int `json:"failure_prefix_counts"`
	NoDatabase                 bool           `json:"no_database"`
	NoHTTP                     bool           `json:"no_http"`
	BaseConstructorExecuted    bool           `json:"base_constructor_executed"`
	StaticInitializersExecuted bool           `json:"original_static_initializers_executed"`
	DomainMethodsExecuted      bool           `json:"original_domain_methods_executed"`
	DBHelperExecuted           bool           `json:"original_dbhelper_executed"`
	NativeDataset              bool           `json:"native_in_memory_dataset_operations"`
	NativeCellString           bool           `json:"native_cell_to_string"`
	NativeURLEncode            bool           `json:"native_url_encode"`
	ExplicitNullChecks         bool           `json:"callvirt_null_checks_explicit_shim"`
	OldCaptureReplayed         bool           `json:"old_capture_replayed"`
	FixturePromoted            bool           `json:"fixture_promoted"`
	Scope                      string
}

func readShareSiteOriginal(t *testing.T) shareSiteOriginalReceipt {
	t.Helper()
	compressed, err := os.ReadFile("testdata/csharp_wap_share_site_page.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(compressed)); got != shareSiteOriginalGzipSHA {
		t.Fatalf("closed shareSite gzip hash: %s", got)
	}
	z, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(io.LimitReader(z, 64<<20))
	closeErr := z.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != shareSiteOriginalReceiptSHA {
		t.Fatalf("closed shareSite raw receipt hash: %s", got)
	}
	var r shareSiteOriginalReceipt
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if !r.Complete || r.Framework != "4.0.30319.42000" || r.Culture != "zh-CN" || r.UICulture != "en-US" ||
		r.AuditSHA != "C590228C2E92592B1ADFE39195F6403186315ED91ABAD880C7A37F9CB9778839" ||
		r.WebsiteCopySHA != "31E0674F77FD9C32AE5F6CFDA0082C3A0797391B10EB13245759765C8163191E" ||
		r.ManagerCopySHA != "956F19189867BAB2B83B9A4D21A70FD616541B0CA71A754CEA412C25FFC7B3F0" {
		t.Fatal("shareSite original receipt identity differs")
	}
	if !r.NoDatabase || !r.NoHTTP || r.BaseConstructorExecuted || r.StaticInitializersExecuted ||
		r.DomainMethodsExecuted || r.DBHelperExecuted || !r.NativeDataset || !r.NativeCellString ||
		!r.NativeURLEncode || !r.ExplicitNullChecks || r.OldCaptureReplayed || r.FixturePromoted ||
		!strings.Contains(r.Scope, "not DB, base lifecycle, or HTTP evidence.") {
		t.Fatal("shareSite original receipt boundary scope differs")
	}
	if r.BaseProfiles != 50 || len(r.Constructors) != 12 || len(r.Pages) != 93 ||
		!reflect.DeepEqual(r.FailurePrefixCounts, map[string]int{"single": 25, "dataset-null": 7, "no-rows": 11}) {
		t.Fatal("shareSite original receipt case accounting differs")
	}
	names, baselineCount := map[string]bool{}, 0
	prefixes := map[string]map[int]bool{}
	for _, row := range r.Pages {
		if names[row.Input.Name] {
			t.Fatalf("duplicate page name %q", row.Input.Name)
		}
		names[row.Input.Name] = true
		if row.Input.SourcePrefix == nil {
			baselineCount++
			continue
		}
		prefix := *row.Input.SourcePrefix
		if row.Input.FailAt < 1 || row.Input.FailAt > r.FailurePrefixCounts[prefix] ||
			row.Input.Name != fmt.Sprintf("%s-fail-%d", prefix, row.Input.FailAt) || !row.FailureInjected {
			t.Fatalf("invalid original failure prefix: %s", row.Input.Name)
		}
		if prefixes[prefix] == nil {
			prefixes[prefix] = map[int]bool{}
		}
		prefixes[prefix][row.Input.FailAt] = true
	}
	if baselineCount != r.BaseProfiles {
		t.Fatal("missing original base profile")
	}
	for prefix, n := range r.FailurePrefixCounts {
		if len(prefixes[prefix]) != n {
			t.Fatalf("incomplete failure prefixes for %s", prefix)
		}
	}
	return r
}

type shareSiteOriginalFailure string

func (e shareSiteOriginalFailure) Error() string   { return string(e) }
func (e shareSiteOriginalFailure) CLRType() string { return string(e) }

type shareSiteOriginalIdentity struct{ name string }
type shareSiteOriginalBox struct{ value shareSiteOriginalValue }

type shareSiteOriginalHarness struct {
	t                      *testing.T
	input                  shareSiteOriginalInput
	state                  *WAPShareSiteState
	events                 []*shareSiteOriginalEvent
	stages                 map[string]int
	labels                 map[any]string
	data                   *WAPCountDataset
	dbnull                 *WAPCountDBNull
	domainCtor, domainLoad *shareSiteOriginalIdentity
	domainSwap, bll        *shareSiteOriginalIdentity
	request                *WAPLoadInputRequest
	variables              *WAPLoadInputVariables
	tableGeneration        int
	baseCalled, injected   bool
}

func shareSiteOriginalClone(v legacy.Text) legacy.Text {
	if v == nil {
		return nil
	}
	r := make(legacy.Text, len(v))
	copy(r, v)
	return r
}

func (h *shareSiteOriginalHarness) track(v any, label string) {
	if !wapNullModelReference(v) {
		if _, exists := h.labels[v]; !exists {
			h.labels[v] = label
		}
	}
}

func (h *shareSiteOriginalHarness) label(v any) *string {
	if wapNullModelReference(v) {
		return nil
	}
	label, ok := h.labels[v]
	if !ok {
		h.t.Fatalf("untracked shareSite receiver %T", v)
	}
	return &label
}

func (h *shareSiteOriginalHarness) snapshot() shareSiteOriginalSnapshot {
	s := h.state
	texts := map[string]legacy.Text{
		"a": s.InstanceName, "INFO": s.INFO, "ERROR": s.ERROR,
		"backurl": s.BackURL, "whoTelMe": s.WhoTelMe,
		"http_start": nil, "siteid": nil, "userid": nil, "sid": nil,
	}
	if s.WAPLoadBodyState != nil {
		texts["http_start"], texts["sid"] = s.HTTPStart, s.SID
		if s.SIDReadState != nil {
			texts["siteid"], texts["userid"] = s.SiteID, s.UserID
		}
	}
	for key, value := range texts {
		texts[key] = shareSiteOriginalClone(value)
	}
	return shareSiteOriginalSnapshot{Texts: texts, DomainRef: h.label(s.Domain), BaseCalled: h.baseCalled}
}

func (h *shareSiteOriginalHarness) setText(name string, value legacy.Text) {
	v := shareSiteOriginalClone(value)
	switch name {
	case "a":
		h.state.InstanceName = v
	case "INFO":
		h.state.INFO = v
	case "ERROR":
		h.state.ERROR = v
	case "backurl":
		h.state.BackURL = v
	case "whoTelMe":
		h.state.WhoTelMe = v
	case "http_start":
		h.state.HTTPStart = v
	case "siteid":
		h.state.SiteID = v
	case "userid":
		h.state.UserID = v
	case "sid":
		h.state.SID = v
	default:
		h.t.Fatalf("unknown shareSite mutation field %q", name)
	}
}

func (h *shareSiteOriginalHarness) record(stage string, owner any, values ...legacy.Text) (*shareSiteOriginalEvent, error) {
	h.stages[stage]++
	e := &shareSiteOriginalEvent{Stage: stage, Owner: h.label(owner), Occurrence: h.stages[stage],
		Values: make([]legacy.Text, len(values)), State: h.snapshot()}
	for i, value := range values {
		e.Values[i] = shareSiteOriginalClone(value)
	}
	h.events = append(h.events, e)
	if len(h.events) == h.input.FailAt || (h.input.FailStage != nil && *h.input.FailStage == stage && e.Occurrence == h.input.FailOccurrence) {
		e.InjectedFailure, h.injected = true, true
		return e, shareSiteOriginalFailure("LegacyWAPShareSitePageIL+BoundaryFailure")
	}
	for _, m := range h.input.Mutations {
		if m.Stage != stage || m.Occurrence != e.Occurrence {
			continue
		}
		for field, value := range m.Texts {
			h.setText(field, value)
		}
		if m.SwapDomain {
			h.state.Domain = h.domainSwap
		}
		if m.ClearTables {
			h.data.Tables.Values = nil
		}
		if m.ReplaceTable {
			cell := shareSiteOriginalValue{Kind: "int64", Number: "91"}
			if m.FirstCell != nil {
				cell = *m.FirstCell
			}
			h.data.Tables.Values = []*WAPCountTable{h.makeTable([]shareSiteOriginalValue{cell})}
		} else if m.FirstCell != nil {
			row := h.data.Tables.Values[0].Rows.Values[0]
			row.Cells[h.input.Columns[0]] = h.makeValue(*m.FirstCell, fmt.Sprintf("cell-mutated-%s-%d", stage, e.Occurrence))
		}
		if m.ClearRows {
			h.data.Tables.Values[0].Rows.Values = nil
		}
	}
	return e, nil
}

func shareSiteOriginalReturned(e *shareSiteOriginalEvent, kind string, value legacy.Text) {
	e.Returned, e.ResultKind, e.Result = true, &kind, shareSiteOriginalClone(value)
}

func (h *shareSiteOriginalHarness) returnRef(e *shareSiteOriginalEvent, v any) any {
	var result legacy.Text
	if label := h.label(v); label != nil {
		result = legacy.TextFromString(*label)
	}
	shareSiteOriginalReturned(e, "reference", result)
	return v
}

func (h *shareSiteOriginalHarness) makeValue(spec shareSiteOriginalValue, label string) any {
	var value any
	switch spec.Kind {
	case "int64":
		n, err := strconv.ParseInt(spec.Number, 10, 64)
		if err != nil {
			h.t.Fatal(err)
		}
		value = &WAPCountInt64{Value: n}
	case "string":
		if spec.Text == nil {
			value = h.dbnull
		} else {
			value = &WAPCountString{Value: shareSiteOriginalClone(spec.Text)}
		}
	case "dbnull":
		value = h.dbnull
	case "int32", "decimal", "datetime", "probe", "probe-failure":
		value = &shareSiteOriginalBox{value: spec}
	default:
		h.t.Fatalf("unsupported captured boxed kind %q", spec.Kind)
	}
	h.track(value, label)
	return value
}

func (h *shareSiteOriginalHarness) makeTable(cells []shareSiteOriginalValue) *WAPCountTable {
	h.tableGeneration++
	generation := h.tableGeneration
	table := &WAPCountTable{Rows: &WAPCountRows{}}
	h.track(table, fmt.Sprintf("table-%d", generation))
	h.track(table.Rows, fmt.Sprintf("rows-%d", generation))
	for i, cell := range cells {
		row := &WAPCountRow{Cells: map[string]any{}}
		h.track(row, fmt.Sprintf("row-%d-%d", generation, i))
		for _, column := range h.input.Columns {
			row.Cells[column] = h.dbnull
		}
		if len(h.input.Columns) > 0 {
			row.Cells[h.input.Columns[0]] = h.makeValue(cell, fmt.Sprintf("cell-%d-%d", generation, i))
		}
		table.Rows.Values = append(table.Rows.Values, row)
	}
	return table
}

func newShareSiteOriginalHarness(t *testing.T, input shareSiteOriginalInput) *shareSiteOriginalHarness {
	h := &shareSiteOriginalHarness{t: t, input: input, state: &WAPShareSiteState{},
		events: []*shareSiteOriginalEvent{}, stages: map[string]int{}, labels: map[any]string{}, dbnull: &WAPCountDBNull{},
		domainCtor: &shareSiteOriginalIdentity{"ctor"}, domainLoad: &shareSiteOriginalIdentity{"loaded"},
		domainSwap: &shareSiteOriginalIdentity{"swapped"}, bll: &shareSiteOriginalIdentity{"bll"},
		request: &WAPLoadInputRequest{}, variables: &WAPLoadInputVariables{},
		data: &WAPCountDataset{Tables: &WAPCountTables{}},
	}
	h.track(h.state, "page")
	h.track(h.dbnull, "dbnull")
	h.track(h.domainCtor, "domain-ctor")
	h.track(h.domainLoad, "domain-loaded")
	h.track(h.domainSwap, "domain-swapped")
	h.track(h.bll, "domain-bll")
	h.track(h.request, "request")
	h.track(h.variables, "server-variables")
	h.track(h.data, "dataset")
	h.track(h.data.Tables, "tables")
	if !input.NoTables {
		h.data.Tables.Values = []*WAPCountTable{h.makeTable(input.Cells)}
	}
	return h
}

func (h *shareSiteOriginalHarness) construct() error {
	s, err := newWAPShareSiteState(&wapShareSiteConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			e, err := h.record("config", nil, name)
			if err != nil {
				return nil, err
			}
			value := shareSiteOriginalClone(h.input.Instance)
			shareSiteOriginalReturned(e, "text", value)
			return value, nil
		},
		Store: func(s *WAPShareSiteState, name string, _ any) error {
			h.state = s
			h.track(s, "page")
			e, err := h.record("store", s, legacy.TextFromString(name))
			if err == nil {
				shareSiteOriginalReturned(e, "void", nil)
			}
			return err
		},
		NewDomainModel: func() (any, error) {
			e, err := h.record("new-domain-model", nil)
			if err != nil {
				return nil, err
			}
			var value any = h.domainCtor
			if h.input.ConstructorDomainNull {
				value = nil
			}
			return h.returnRef(e, value), nil
		},
		Base: func(s *WAPShareSiteState) (*WAPLoadBodyState, error) {
			e, err := h.record("base", s)
			if err != nil {
				return nil, err
			}
			h.baseCalled = true
			shareSiteOriginalReturned(e, "void", nil)
			return &WAPLoadBodyState{SIDReadState: &SIDReadState{}}, nil
		},
	})
	h.state = s
	h.track(s, "page")
	return err
}

// Nonproduction columns/boxed values below are controlled test boundaries.
// Expected events/results are never used to compute any actual output.
func (h *shareSiteOriginalHarness) boxedText(v any, native WAPCountSteps) (legacy.Text, error) {
	box, ok := v.(*shareSiteOriginalBox)
	if !ok {
		return native.ToString(v)
	}
	spec := box.value
	switch spec.Kind {
	case "int32":
		n, err := strconv.ParseInt(spec.Number, 10, 32)
		if err != nil {
			return nil, err
		}
		return legacy.FormatCLRVisitInt32ZhCN(int32(n))
	case "decimal":
		n, err := legacy.ParseDecimal(spec.Number)
		if err != nil {
			return nil, err
		}
		return legacy.TextFromString(n.String()), nil
	case "datetime":
		date, err := time.ParseInLocation("2006-01-02T15:04:05.0000000", spec.Number, legacy.Shanghai())
		if err != nil {
			return nil, err
		}
		value, err := legacy.CLRBusinessDateTime(date, 2)
		if err != nil {
			return nil, err
		}
		return legacy.FormatCLRVisitGeneralDateZhCN(value)
	case "probe":
		return shareSiteOriginalClone(spec.Text), nil
	case "probe-failure":
		return nil, shareSiteOriginalFailure("LegacyWAPShareSitePageIL+NativeValueFailure")
	default:
		return nil, fmt.Errorf("unknown captured boxed type %q", spec.Kind)
	}
}

func (h *shareSiteOriginalHarness) referenceCall(stage string, owner any, values []legacy.Text, get func() (any, error)) (any, error) {
	// The CLR callvirt receiver check precedes the shim's observable event.
	if wapNullModelReference(owner) {
		return nil, legacy.ErrCLRNullString
	}
	e, err := h.record(stage, owner, values...)
	if err != nil {
		return nil, err
	}
	value, err := get()
	if err != nil {
		return nil, err
	}
	if h.input.ReturnNullStage != nil && *h.input.ReturnNullStage == stage && h.input.ReturnNullOccurrence == e.Occurrence {
		value = nil
	}
	return h.returnRef(e, value), nil
}

func (h *shareSiteOriginalHarness) pageSteps() WAPShareSitePageSteps {
	x := legacy.TextFromString
	number := func(n int64) legacy.Text { return x(strconv.FormatInt(n, 10)) }
	h.variables.Get = func(key legacy.Text) (legacy.Text, error) {
		e, err := h.record("server-variable", h.variables, key)
		if err != nil {
			return nil, err
		}
		var value legacy.Text
		if strings.EqualFold(key.String(), "HTTP_HOST") {
			value = shareSiteOriginalClone(h.input.Host)
		}
		shareSiteOriginalReturned(e, "text", value)
		return value, nil
	}
	h.request.ServerVariables = func() (*WAPLoadInputVariables, error) {
		e, err := h.record("server-variables", h.request)
		if err != nil {
			return nil, err
		}
		value := h.variables
		if h.input.VariablesNull {
			value = nil
		}
		h.returnRef(e, value)
		return value, nil
	}
	p := WAPShareSitePageSteps{
		Request: func() (*WAPLoadInputRequest, error) {
			e, err := h.record("request", h.state)
			if err != nil {
				return nil, err
			}
			value := h.request
			if h.input.RequestNull {
				value = nil
			}
			h.returnRef(e, value)
			return value, nil
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			e, err := h.record("new-bll", nil, instance)
			if err != nil {
				return nil, err
			}
			var value any = h.bll
			if h.input.BLLNull {
				value = nil
			}
			return h.returnRef(e, value), nil
		},
		GetModelID: func(owner any, id int64) (any, error) {
			if wapNullModelReference(owner) {
				return nil, legacy.ErrCLRNullString
			}
			if owner != h.bll {
				h.t.Fatal("saved domain BLL receiver differs")
			}
			e, err := h.record("get-model", owner, number(id))
			if err != nil {
				return nil, err
			}
			var value any = h.domainLoad
			if h.input.DomainNull {
				value = nil
			}
			return h.returnRef(e, value), nil
		},
		Connection: func() (any, error) {
			e, err := h.record("connection", nil)
			if err != nil {
				return nil, err
			}
			value := shareSiteOriginalClone(h.input.Connection)
			shareSiteOriginalReturned(e, "text", value)
			return value, nil
		},
		ExecuteDataset: func(connection any, command int32, query legacy.Text) (any, error) {
			text, ok := connection.(legacy.Text)
			if !ok {
				h.t.Fatalf("saved connection type %T", connection)
			}
			e, err := h.record("execute-dataset", nil, text, number(int64(command)), query)
			if err != nil {
				return nil, err
			}
			var value any = h.data
			if h.input.DatasetNull {
				value = nil
			}
			return h.returnRef(e, value), nil
		},
		QueryURL: func() (legacy.Text, error) {
			e, err := h.record("query-url", h.state)
			if err != nil {
				return nil, err
			}
			value := shareSiteOriginalClone(h.input.Query)
			shareSiteOriginalReturned(e, "text", value)
			return value, nil
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			e, err := h.record("url-encode", nil, value)
			if err != nil {
				return nil, err
			}
			var result legacy.Text
			if value != nil {
				result = x(legacy.URLEncode(value))
			}
			shareSiteOriginalReturned(e, "text", result)
			return result, nil
		},
	}
	d := WAPShareSiteDatasetSteps(legacy.FormatCLRMembershipInt64ZhCN)
	p.Dataset = WAPCountSteps{
		Tables: func(v any) (any, error) {
			return h.referenceCall("tables", v, nil, func() (any, error) { return d.Tables(v) })
		},
		Table: func(v any, index int32) (any, error) {
			return h.referenceCall("table", v, []legacy.Text{number(int64(index))}, func() (any, error) { return d.Table(v, index) })
		},
		Rows: func(v any) (any, error) {
			return h.referenceCall("rows", v, nil, func() (any, error) { return d.Rows(v) })
		},
		Count: func(v any) (int32, error) {
			if wapNullModelReference(v) {
				return 0, legacy.ErrCLRNullString
			}
			e, err := h.record("count", v)
			if err != nil {
				return 0, err
			}
			value, err := d.Count(v)
			if err == nil {
				shareSiteOriginalReturned(e, "int32", number(int64(value)))
			}
			return value, err
		},
		Row: func(v any, index int32) (any, error) {
			return h.referenceCall("row", v, []legacy.Text{number(int64(index))}, func() (any, error) { return d.Row(v, index) })
		},
		Cell: func(v any, key legacy.Text) (any, error) {
			return h.referenceCall("cell", v, []legacy.Text{key}, func() (any, error) {
				row := v.(*WAPCountRow)
				if _, found := row.Cells[key.String()]; found {
					return d.Cell(v, key)
				}
				// Only the captured ASCII case/ambiguity fixture is emulated;
				// the production adapter still requires exact "userid".
				matches, column := 0, ""
				for _, name := range h.input.Columns {
					if strings.EqualFold(name, key.String()) {
						matches, column = matches+1, name
					}
				}
				if matches != 1 {
					return nil, &WAPCountDataColumnError{Name: key}
				}
				return row.Cells[column], nil
			})
		},
		ToString: func(v any) (legacy.Text, error) {
			if wapNullModelReference(v) {
				return nil, legacy.ErrCLRNullString
			}
			e, err := h.record("to-string", v)
			if err != nil {
				return nil, err
			}
			value, err := h.boxedText(v, d)
			if err == nil {
				shareSiteOriginalReturned(e, "text", value)
			}
			return value, err
		},
	}
	return p
}

func (h *shareSiteOriginalHarness) compare(want shareSiteOriginalRow, err error) {
	h.t.Helper()
	var exception *string
	if err != nil {
		name := ""
		var typed interface{ CLRType() string }
		switch {
		case errors.Is(err, legacy.ErrCLRNullString):
			name = "System.NullReferenceException"
		case errors.As(err, &typed):
			name = typed.CLRType()
		default:
			h.t.Fatalf("unmapped shareSite exception %T: %v", err, err)
		}
		exception = &name
	}
	if len(h.events) != len(want.Events) {
		h.t.Fatalf("event count got %d want %d; error=%v", len(h.events), len(want.Events), err)
	}
	for i, event := range h.events {
		if !reflect.DeepEqual(event, want.Events[i]) {
			gotJSON, _ := json.Marshal(event)
			wantJSON, _ := json.Marshal(want.Events[i])
			h.t.Fatalf("event %d differs\ngot  %s\nwant %s", i+1, gotJSON, wantJSON)
		}
	}
	if state := h.snapshot(); !reflect.DeepEqual(state, want.State) {
		gotJSON, _ := json.Marshal(state)
		wantJSON, _ := json.Marshal(want.State)
		h.t.Fatalf("final state differs\ngot  %s\nwant %s", gotJSON, wantJSON)
	}
	if !reflect.DeepEqual(exception, want.Exception) || h.injected != want.FailureInjected {
		gotJSON, _ := json.Marshal(exception)
		wantJSON, _ := json.Marshal(want.Exception)
		h.t.Fatalf("exception got %s want %s; injected got %v want %v", gotJSON, wantJSON, h.injected, want.FailureInjected)
	}
}

func TestWAPShareSiteConstructorOriginalIL(t *testing.T) {
	r := readShareSiteOriginal(t)
	names := map[string]bool{}
	for _, row := range r.Constructors {
		if names[row.Input.Name] {
			t.Fatalf("duplicate constructor name %q", row.Input.Name)
		}
		names[row.Input.Name] = true
		t.Run(row.Input.Name, func(t *testing.T) {
			h := newShareSiteOriginalHarness(t, row.Input)
			h.compare(row, h.construct())
		})
	}
}

func TestWAPShareSitePageOriginalIL(t *testing.T) {
	r := readShareSiteOriginal(t)
	for _, row := range r.Pages {
		t.Run(row.Input.Name, func(t *testing.T) {
			h := newShareSiteOriginalHarness(t, row.Input)
			h.input.FailAt, h.input.FailStage, h.input.Mutations = 0, nil, nil
			if err := h.construct(); err != nil {
				t.Fatalf("controlled page preconstructor: %v", err)
			}
			h.input = row.Input
			h.events, h.stages = []*shareSiteOriginalEvent{}, map[string]int{}
			h.state.HTTPStart = shareSiteOriginalClone(row.Input.HTTPStart)
			h.state.SiteID = shareSiteOriginalClone(row.Input.Site)
			h.state.UserID = shareSiteOriginalClone(row.Input.User)
			h.state.SID = shareSiteOriginalClone(row.Input.SID)
			h.compare(row, LoadWAPShareSitePage(h.state, h.pageSteps()))
		})
	}
}
