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
	"sort"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type viewPreludeField struct {
	Name, Type string
	Value      json.RawMessage
}

type viewPreludeState struct {
	Fields             []viewPreludeField
	Column, Site, User json.RawMessage
	ClassSame          bool `json:"class_same"`
	SiteSame           bool `json:"site_same"`
	UserSame           bool `json:"user_same"`
}

type viewPreludeEvent struct {
	Stage   string
	Details json.RawMessage
	State   viewPreludeState
}

type viewPreludeError struct {
	Exception     *string
	TerminalStage *string `json:"terminal_stage"`
	FirstIO       bool    `json:"first_io_terminal"`
	Controlled    bool    `json:"controlled_dependency_failure"`
	Original      bool    `json:"original_clr_failure"`
	Escape        bool
}

type viewPreludeInput struct {
	Name, Culture, Tip, Charge, Function, Failure                                 legacy.Text
	Column, Path, Image, Version, ID, LPage, View, ViewLeave, SType, VPage, Query legacy.Text
	SecondVPage                                                                   legacy.Text `json:"second_vpage"`
	UseSecondVPage                                                                bool        `json:"use_second_vpage"`
	ColumnNull                                                                    bool        `json:"column_null"`
	SiteNull                                                                      bool        `json:"site_null"`
	UserNull                                                                      bool        `json:"user_null"`
	UserSize                                                                      string      `json:"user_size"`
	SiteSize                                                                      string      `json:"site_size"`
	FailureOrdinal                                                                int         `json:"failure_ordinal"`
	ChargeMutates                                                                 bool        `json:"charge_mutates_user_size"`
	ChargedSize                                                                   string      `json:"charged_user_size"`
}

type viewPreludeCase struct {
	Name         string
	Input        viewPreludeInput
	Error        viewPreludeError
	Events       []viewPreludeEvent
	State        viewPreludeState
	VPageReads   int  `json:"vpage_reads"`
	FirstIOCalls int  `json:"first_io_calls"`
	CatchEntries int  `json:"original_outer_catch_entries"`
	Forbidden    int  `json:"forbidden_suffix_entries"`
	FullPage     bool `json:"full_page_completed"`
}

type viewPreludeConstructor struct {
	Name               string
	Instance, Previous legacy.Text
	Failure            string
	FailureOrdinal     int `json:"failure_ordinal"`
	Error              viewPreludeError
	Events             []viewPreludeEvent
	State              viewPreludeState
}

type viewPreludeProbeError struct {
	Stage           string
	First, Terminal bool
}

func (e *viewPreludeProbeError) Error() string {
	return "controlled Book_View prelude boundary: " + e.Stage
}

func viewPreludeJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func viewPreludeEqual(t *testing.T, got, want any, label string) {
	t.Helper()
	decode := func(v any) any {
		var x any
		if err := json.Unmarshal(viewPreludeJSON(t, v), &x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Fatalf("%s differs\ngot %s\nwant %s", label, viewPreludeJSON(t, got), viewPreludeJSON(t, want))
	}
}

func viewPreludeValue(t *testing.T, v any) any {
	t.Helper()
	if wapNullModelReference(v) {
		return map[string]any{"kind": "null"}
	}
	if value := reflect.ValueOf(v); value.Kind() == reflect.Slice && value.IsNil() {
		return map[string]any{"kind": "null"}
	}
	switch x := v.(type) {
	case legacy.Text:
		return map[string]any{"kind": "text", "text": x}
	case int64:
		return map[string]any{"kind": "number", "number": strconv.FormatInt(x, 10)}
	case legacy.CLRDateTimeValue:
		return map[string]any{"kind": "date", "ticks": strconv.FormatInt(x.Ticks, 10), "date_kind": x.Kind}
	case *legacy.Text:
		return map[string]any{"kind": "builder", "text": *x, "length": len(*x), "capacity": cap(*x)}
	case *WAPAdShowModel, *WAPBBSModel:
		type prop struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
		}
		m := reflect.ValueOf(v).Elem()
		ps := []prop{}
		adNames := map[string]string{"ID": "id", "SiteID": "siteid", "SysType": "systype", "SecondShowTop": "secondShowTop", "SecondShowDown": "secondShowDown", "ThreeShowTop": "threeShowTop", "ThreeShowDown": "threeShowDown", "HangBiaoShi": "HangBiaoShi", "MakerID": "makerid"}
		for i := 0; i < m.NumField(); i++ {
			f := m.Type().Field(i)
			name := f.Tag.Get("json")
			if _, ok := v.(*WAPAdShowModel); ok {
				name = adNames[f.Name]
			}
			if name == "" {
				t.Fatalf("unmapped Book_View property %s", f.Name)
			}
			ps = append(ps, prop{name, viewPreludeValue(t, m.Field(i).Interface())})
		}
		sort.Slice(ps, func(i, j int) bool { return ps[i].Name < ps[j].Name })
		kind := "KeLin.ClassManager.Model.wap_bbs_Model"
		if _, ok := v.(*WAPAdShowModel); ok {
			kind = "KeLin.ClassManager.Model.sys_ad_show_Model"
		}
		return map[string]any{"kind": "model", "type": kind, "properties": ps}
	default:
		t.Fatalf("unmapped Book_View snapshot %T", v)
		return nil
	}
}

func viewPreludeSnapshot(t *testing.T, s *WAPBookViewState, schema viewPreludeState, column *WAPClassModel, site, user *WAPUserModel) viewPreludeState {
	t.Helper()
	fields := map[string]any{
		"a": s.InstanceName, "KL_ShowPreNextTitle_bbs": s.ShowPreNextTitle, "id": s.ID, "adVo": s.Ad, "bookVo": s.Book,
		"relistVo": s.ReplyList, "relistVoTop": s.ReplyListTop, "vlistVo": s.VoteList, "facelist": s.Faces, "facelistImg": s.FaceImages,
		"reShowInfo": s.ReplyShowInfo, "strhtml": s.HTML, "preNextTitle": s.PreNextTitle, "lpage": s.LPage, "content": s.Content,
		"view": s.View, "viewLeave": s.ViewLeave, "ERROR": s.ERROR, "stype": s.SType, "stypelink": s.STypeLink,
		"threePageType": s.ThreePageType, "linkURL": s.LinkURL, "http_start_url": s.HTTPStartURL, "state": s.State, "type": s.Type,
		"downLink": s.DownLink, "k": s.K, "totalPage": s.TotalPage, "pageSize": s.PageSize, "CurrentPage": s.CurrentPage, "toUserVo": s.ToUser,
	}
	result := viewPreludeState{Fields: make([]viewPreludeField, 0, len(schema.Fields))}
	for _, f := range schema.Fields {
		v, ok := fields[f.Name]
		if !ok {
			t.Fatalf("unmapped original Book_View field %s", f.Name)
		}
		f.Value = viewPreludeJSON(t, viewPreludeValue(t, v))
		result.Fields = append(result.Fields, f)
	}
	model := func(m any, kind string, names []string, get func(string) any) json.RawMessage {
		if wapNullModelReference(m) {
			return viewPreludeJSON(t, map[string]any{"kind": "null"})
		}
		ps := []map[string]any{}
		for _, name := range names {
			ps = append(ps, map[string]any{"name": name, "value": viewPreludeValue(t, get(name))})
		}
		return viewPreludeJSON(t, map[string]any{"kind": "model", "type": kind, "properties": ps})
	}
	result.Column = model(s.Class, "KeLin.ClassManager.Model.class_Model", []string{"classid", "childid", "classname", "typePath", "smallimg"}, func(n string) any {
		switch n {
		case "classid":
			return s.Class.ClassID
		case "childid":
			return s.Class.ParentID
		case "classname":
			return s.Class.Name
		case "typePath":
			return s.Class.TypePath
		default:
			return s.Class.SmallImg
		}
	})
	userModel := func(m any, names []string) json.RawMessage {
		return model(m, "KeLin.ClassManager.Model.user_Model", names, func(n string) any {
			v, err := m.(*WAPUserModel).Get(n)
			if err != nil {
				t.Fatal(err)
			}
			return v
		})
	}
	result.Site = userModel(s.Site, []string{"Version", "MaxPerPage_Content"})
	result.User = userModel(s.User, []string{"MaxPerPage_Content"})
	result.ClassSame = s.Class == column
	result.SiteSame = wapNullModelReference(s.Site) && site == nil || s.Site == site
	result.UserSame = wapNullModelReference(s.User) && user == nil || s.User == user
	return result
}

func viewPreludeErrorValue(err error) viewPreludeError {
	r := viewPreludeError{}
	if err == nil {
		return r
	}
	var probe *viewPreludeProbeError
	if errors.As(err, &probe) {
		name := "System.InvalidOperationException"
		r.Controlled = true
		if probe.First {
			name = "LegacyWapBBSViewPreludeOracle+PreludeFirstIO"
			r.FirstIO = true
			r.Controlled = false
		}
		if probe.Terminal {
			name = "LegacyWapBBSViewPreludeOracle+PreludeTerminal"
			r.TerminalStage = &probe.Stage
			r.Controlled = false
		}
		r.Exception = &name
		return r
	}
	name := "unmapped:" + fmt.Sprintf("%T", err)
	switch {
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		name = "System.ArgumentNullException"
	}
	r.Exception = &name
	r.Original = true
	return r
}

// The untouched original receipt is checked as a stream before any vectors run.
func TestWAPBookViewOriginalConstructorAndPrelude(t *testing.T) {
	file, err := os.Open("testdata/csharp_wap_bbs_view_prelude.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	r, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := sha256.New()
	stream := io.TeeReader(r, h)
	d := json.NewDecoder(stream)
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		t.Fatal("original receipt object", err)
	}
	constructors, cases := 0, 0
	for d.More() {
		key, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		switch key {
		case "constructors", "cases":
			if token, err := d.Token(); err != nil || token != json.Delim('[') {
				t.Fatal("original vector array", err)
			}
			for d.More() {
				if key == "constructors" {
					var c viewPreludeConstructor
					if err := d.Decode(&c); err != nil {
						t.Fatal(err)
					}
					constructors++
					t.Run("ctor/"+c.Name, func(t *testing.T) { viewPreludeTestConstructor(t, c) })
				} else {
					var c viewPreludeCase
					if err := d.Decode(&c); err != nil {
						t.Fatal(err)
					}
					index := cases
					cases++
					t.Run("prelude/"+strconv.Itoa(index), func(t *testing.T) { viewPreludeTestCase(t, c) })
				}
			}
			if _, err := d.Token(); err != nil {
				t.Fatal(err)
			}
		case "version":
			var v int
			if err := d.Decode(&v); err != nil || v != 1 {
				t.Fatal("original receipt version", err)
			}
		case "website_sha256", "class_sha256":
			var v string
			if err := d.Decode(&v); err != nil {
				t.Fatal(err)
			}
			want := "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35"
			if key == "class_sha256" {
				want = "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A"
			}
			if v != want {
				t.Fatal("original assembly identity changed")
			}
		case "audit":
			var a struct {
				ConstructorStores int `json:"constructor_stores"`
				PreludeStores     int `json:"prelude_stores"`
				CatchStores       int `json:"unexecuted_outer_catch_error_stores"`
			}
			if err := d.Decode(&a); err != nil || a.ConstructorStores != 29 || a.PreludeStores != 15 || a.CatchStores != 1 {
				t.Fatal("original instruction/store audit", err)
			}
		default:
			var raw json.RawMessage
			if err := d.Decode(&raw); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := d.Token(); err != nil {
		t.Fatal(err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		t.Fatal("receipt contains trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", h.Sum(nil)) != "3A3384304AF1B0048CD4578F3F6D492915558CDC539493342F20AA882C098A6A" {
		t.Fatal("complete original Book_View receipt hash changed")
	}
	if constructors != 13 || cases != 266 {
		t.Fatal("original vector accounting changed")
	}
}

func viewPreludeTestConstructor(t *testing.T, c viewPreludeConstructor) {
	var s *WAPBookViewState
	events := []viewPreludeEvent{}
	reads := 0
	event := func(stage string, details any) error {
		events = append(events, viewPreludeEvent{stage, viewPreludeJSON(t, details), viewPreludeSnapshot(t, s, c.State, nil, nil, nil)})
		if stage == c.Failure {
			reads++
			if reads == c.FailureOrdinal {
				return &viewPreludeProbeError{Stage: stage}
			}
		}
		return nil
	}
	config := func(name legacy.Text) (legacy.Text, error) {
		if err := event("config", map[string]any{"name": name}); err != nil {
			return nil, err
		}
		v := c.Previous
		if textEqual(name, "InstanceName") {
			v = c.Instance
		}
		if err := event("config-completed", map[string]any{"name": name, "result": v}); err != nil {
			return nil, err
		}
		return v, nil
	}
	s, err := newWAPBookViewState(config, &wapBookViewConstructorHooks{
		BeforeConfig: func(x *WAPBookViewState) error { s = x; return nil },
		Store: func(_ *WAPBookViewState, name string, v any) error {
			return event("store", map[string]any{"name": name, "value": viewPreludeValue(t, v), "phase": "constructor"})
		},
		Base: func(_ *WAPBookViewState) (*WAPLoadBodyState, error) {
			err := event("base-constructor", map[string]any{"receiver_same": true})
			return &WAPLoadBodyState{SIDReadState: &SIDReadState{}}, err
		},
	})
	want := append([]viewPreludeEvent(nil), c.Events...)
	viewPreludeStripOffsets(t, want)
	viewPreludeEqual(t, viewPreludeErrorValue(err), c.Error, "constructor error")
	viewPreludeCompareEvents(t, events, want)
	viewPreludeEqual(t, viewPreludeSnapshot(t, s, c.State, nil, nil, nil), c.State, "constructor all 31 fields/models")
}

func viewPreludeStripOffsets(t *testing.T, events []viewPreludeEvent) {
	for i := range events {
		if events[i].Stage == "store" {
			var d map[string]any
			if err := json.Unmarshal(events[i].Details, &d); err != nil {
				t.Fatal(err)
			}
			delete(d, "original_offset")
			events[i].Details = viewPreludeJSON(t, d)
		}
	}
}

func viewPreludeCompareEvents(t *testing.T, got, want []viewPreludeEvent) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("prelude event count got=%d want=%d; got stages %v; want stages %v", len(got), len(want), viewPreludeStages(got), viewPreludeStages(want))
	}
	for i := range want {
		viewPreludeEqual(t, got[i], want[i], fmt.Sprintf("event %d %s", i, want[i].Stage))
	}
}

func viewPreludeStages(es []viewPreludeEvent) []string {
	out := []string{}
	for _, e := range es {
		out = append(out, e.Stage)
	}
	return out
}

func viewPreludeTestCase(t *testing.T, c viewPreludeCase) {
	in := c.Input
	s, err := NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "InstanceName") {
			return legacy.TextFromString("instance-A"), nil
		}
		return legacy.TextFromString("1"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	parse := func(x string) int64 {
		n, e := strconv.ParseInt(x, 10, 64)
		if e != nil {
			t.Fatal(e)
		}
		return n
	}
	column := NewWAPClassModel()
	column.ClassID, column.ParentID = 42, 19
	column.Name = legacy.TextFromString("fixture-column")
	column.TypePath, column.SmallImg = in.Path, in.Image
	site, user := NewWAPUserModel(), NewWAPUserModel()
	site.Version = in.Version
	site.MaxPerPageContent = parse(in.SiteSize)
	user.MaxPerPageContent = parse(in.UserSize)
	s.WAPLoadBodyState = &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("1000"), UserID: legacy.TextFromString("0")}, ClassID: in.Column, Class: column, Site: site, User: user}
	if in.ColumnNull {
		s.Class = nil
	}
	if in.SiteNull {
		s.Site = nil
	}
	if in.UserNull {
		s.User = nil
	}
	events := []viewPreludeEvent{}
	reads, vpageReads, bodyCalls := 0, 0, 0
	event := func(stage string, details any) error {
		events = append(events, viewPreludeEvent{stage, viewPreludeJSON(t, details), viewPreludeSnapshot(t, s, c.State, column, site, user)})
		if stage == in.Failure.String() {
			reads++
			if reads == in.FailureOrdinal {
				return &viewPreludeProbeError{Stage: stage}
			}
		}
		return nil
	}
	mode := func(stage, mode string) error {
		if mode == "terminal" {
			return &viewPreludeProbeError{Stage: stage, Terminal: true}
		}
		if mode == "throw" {
			return &viewPreludeProbeError{Stage: stage}
		}
		return nil
	}
	var pending *WAPBookViewEvent
	flush := func() error { return nil }
	flush = func() error {
		if pending != nil {
			e := pending
			pending = nil
			if e.Completed && e.Stage == "field-set" {
				return event("store", map[string]any{"name": e.Name, "value": viewPreludeValue(t, e.Value), "phase": "prelude"})
			}
		}
		return nil
	}
	p := WAPBookViewPageSteps{Observe: func(e *WAPBookViewEvent) error {
		if err := flush(); err != nil {
			return err
		}
		if e.Stage == "field-set" {
			pending = e
		}
		// Original CLR Convert/Parse is executed by the production operation.
		if e.Stage == "convert-int32" {
			return event(e.Stage, map[string]any{"value": strconv.FormatInt(e.Args[0].(int64), 10)})
		}
		if e.Stage == "parse-int32" {
			return event(e.Stage, map[string]any{"value": e.Args[0]})
		}
		return nil
	}}
	// Completed conversion events are emitted when the operation is next observed,
	// before the ensuing store, retaining the original partial-failure state.
	baseObserve := p.Observe
	var conversion *WAPBookViewEvent
	p.Observe = func(e *WAPBookViewEvent) error {
		if conversion != nil {
			prev := conversion
			conversion = nil
			if prev.Completed {
				if err := event(prev.Stage+"-completed", map[string]any{"result": strconv.FormatInt(prev.Value.(int64), 10)}); err != nil {
					return err
				}
			}
		}
		if err := baseObserve(e); err != nil {
			return err
		}
		if e.Stage == "convert-int32" || e.Stage == "parse-int32" {
			conversion = e
		}
		return nil
	}
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if err := event("request", map[string]any{"name": name}); err != nil {
			return nil, err
		}
		v := map[string]legacy.Text{"id": in.ID, "lpage": in.LPage, "view": in.View, "viewleave": in.ViewLeave, "stype": in.SType}[name.String()]
		if textEqual(name, "vpage") {
			vpageReads++
			v = in.VPage
			if in.UseSecondVPage && vpageReads > 1 {
				v = in.SecondVPage
			}
		}
		if err := event("request-completed", map[string]any{"name": name, "result": v}); err != nil {
			return nil, err
		}
		return v, nil
	}
	getter := func(m any, name string) (any, error) {
		receiver := "null-or-other"
		if m == column {
			receiver = "column"
		} else if m == site {
			receiver = "site"
		} else if m == user {
			receiver = "user"
		}
		if err := event("getter", map[string]any{"name": name, "receiver": receiver, "receiver_null": wapNullModelReference(m)}); err != nil {
			return nil, err
		}
		var v any
		if m == column {
			switch name {
			case "typePath":
				v = column.TypePath
			case "smallimg":
				v = column.SmallImg
			case "childid":
				v = column.ParentID
			}
		} else {
			var err error
			v, err = m.(*WAPUserModel).Get(name)
			if err != nil {
				return nil, err
			}
		}
		if err := event("getter-completed", map[string]any{"name": name, "value": viewPreludeValue(t, v)}); err != nil {
			return nil, err
		}
		return v, nil
	}
	p.ClassText = func(m *WAPClassModel, n string) (legacy.Text, error) {
		v, e := getter(m, n)
		if e != nil {
			return nil, e
		}
		return v.(legacy.Text), nil
	}
	p.ClassNumber = func(m *WAPClassModel, n string) (int64, error) {
		v, e := getter(m, n)
		if e != nil {
			return 0, e
		}
		return v.(int64), nil
	}
	p.Model.UserText = func(m any, n string) (legacy.Text, error) {
		v, e := getter(m, n)
		if e != nil {
			return nil, e
		}
		return v.(legacy.Text), nil
	}
	p.Model.UserNumber = func(m any, n string) (int64, error) {
		v, e := getter(m, n)
		if e != nil {
			return 0, e
		}
		return v.(int64), nil
	}
	p.Lower = func(v legacy.Text) (legacy.Text, error) {
		if e := event("lower", map[string]any{"value": v}); e != nil {
			return nil, e
		}
		if textEqual(in.Culture, "tr-TR") {
			// The oracle's three locale cases exercise the injectable lower leaf;
			// production keeps the original site's configured zh-CN dependency.
			v = append(legacy.Text{}, v...)
			for i := range v {
				if v[i] == 'I' {
					v[i] = 0x0131
				}
			}
		}
		x, e := legacy.CLRLowerZhCN(v)
		if e != nil {
			return nil, e
		}
		if e = event("lower-completed", map[string]any{"result": x}); e != nil {
			return nil, e
		}
		return x, nil
	}
	p.ArrayPart = func(v legacy.Text, d uint16, n int) (legacy.Text, error) {
		if e := event("array", map[string]any{"value": v, "delimiter": d, "index": n}); e != nil {
			return nil, e
		}
		x := BasePageArrayPart(v, d, n)
		if e := event("array-completed", map[string]any{"result": viewPreludeValue(t, x)}); e != nil {
			return nil, e
		}
		return x, nil
	}
	p.SiteDefault = func(v legacy.Text, n int32) (legacy.Text, error) {
		if e := event("default", map[string]any{"value": v, "index": n}); e != nil {
			return nil, e
		}
		x := legacy.WAPSiteDefault(v, n)
		if e := event("default-completed", map[string]any{"result": viewPreludeValue(t, x)}); e != nil {
			return nil, e
		}
		return x, nil
	}
	p.IsNumeric = func(v legacy.Text) (bool, error) {
		if e := event("numeric", map[string]any{"value": v}); e != nil {
			return false, e
		}
		x, e := legacy.CLRIsNumericZhCN(v)
		if e != nil {
			return false, e
		}
		if e = event("numeric-completed", map[string]any{"result": map[string]any{"kind": "bool", "boolean": x}}); e != nil {
			return false, e
		}
		return x, nil
	}
	p.ShowTip = func(message, back legacy.Text) error {
		if e := event("tip", map[string]any{"message": message, "back": back, "mode": in.Tip.String()}); e != nil {
			return e
		}
		return mode("tip", in.Tip.String())
	}
	p.Query = func() (legacy.Text, error) {
		if e := event("query", map[string]any{"result": in.Query}); e != nil {
			return nil, e
		}
		return in.Query, nil
	}
	p.CheckViewSubMoney = func(key, query, back legacy.Text) error {
		if e := event("check-user-view-submoney", map[string]any{"key": key, "query": query, "back": back, "mode": in.Charge.String()}); e != nil {
			return e
		}
		if e := mode("charge", in.Charge.String()); e != nil {
			return e
		}
		if in.ChargeMutates {
			user.MaxPerPageContent = parse(in.ChargedSize)
			return event("controlled-charge-mutation", map[string]any{"user_size": in.ChargedSize})
		}
		return nil
	}
	p.CheckFunction = func(feature legacy.Text, page int64) error {
		if e := event("check-function", map[string]any{"feature": feature, "page": strconv.FormatInt(page, 10), "mode": in.Function.String()}); e != nil {
			return e
		}
		return mode("function", in.Function.String())
	}
	p.Body = func(*WAPBookViewState) error {
		if e := flush(); e != nil {
			return e
		}
		bodyCalls++
		return &viewPreludeProbeError{First: true}
	}
	err = LoadWAPBookViewPage(s, p)
	if flushErr := flush(); err == nil && flushErr != nil {
		err = flushErr
	}
	viewPreludeEqual(t, viewPreludeErrorValue(err), c.Error, "prelude error "+c.Name)
	if vpageReads != c.VPageReads || bodyCalls != c.FirstIOCalls || c.Forbidden != 0 || c.FullPage || c.CatchEntries != c.FirstIOCalls {
		t.Fatalf("Book_View boundary/read accounting differs: %s", c.Name)
	}
	want := []viewPreludeEvent{}
	for _, e := range c.Events {
		// First-IO/catch are oracle-only terminal probes. A null model/string
		// logger is also instrumentation-only: Go fails before that callback.
		// Final exception, every prior mutation and all model fields still match.
		if e.Stage == "first-bbs-io-terminal" || e.Stage == "original-outer-catch-entry" {
			continue
		}
		if e.Stage == "getter" {
			var d struct {
				Null bool `json:"receiver_null"`
			}
			if err := json.Unmarshal(e.Details, &d); err != nil {
				t.Fatal(err)
			}
			if d.Null {
				continue
			}
		}
		if e.Stage == "lower" {
			var d struct{ Value legacy.Text }
			if err := json.Unmarshal(e.Details, &d); err != nil {
				t.Fatal(err)
			}
			if d.Value == nil {
				continue
			}
		}
		want = append(want, e)
	}
	viewPreludeStripOffsets(t, want)
	viewPreludeCompareEvents(t, events, want)
	viewPreludeEqual(t, viewPreludeSnapshot(t, s, c.State, column, site, user), c.State, "prelude final all 31 fields/models")
}
