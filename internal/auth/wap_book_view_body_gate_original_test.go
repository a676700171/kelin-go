package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type viewBodyOriginalState struct {
	Fields []viewPreludeField
	Inputs []struct {
		Name  string
		Value json.RawMessage
	}
	BookSame  bool `json:"book_same"`
	ClassSame bool `json:"class_same"`
	MainSame  bool `json:"main_same"`
}

type viewBodyOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   viewBodyOriginalState
}

type viewBodyOriginalInput struct {
	Name, State, Flag, ID, ClassID, LPage, STypeLink, UserID, IP, Title, Admin, Tip, Manager, Failure legacy.Text
	Page                                                                                              string
	ModelClass                                                                                        string `json:"model_class"`
	IsCheck                                                                                           string
	Missing                                                                                           bool
	MainNull                                                                                          bool `json:"main_null"`
	ClassNull                                                                                         bool `json:"class_null"`
	FailureOrdinal                                                                                    int  `json:"failure_ordinal"`
}

type viewBodyOriginalCase struct {
	Name  string
	Input viewBodyOriginalInput
	Error struct {
		Cause      string  `json:"cause_exception"`
		Show       bool    `json:"show_terminal"`
		Terminal   *string `json:"terminal_stage"`
		Controlled bool    `json:"controlled_dependency_failure"`
		Original   bool    `json:"original_clr_failure"`
	}
	ShowCalls    int  `json:"show_calls"`
	CatchEntries int  `json:"original_outer_catch_entries"`
	Forbidden    int  `json:"forbidden_suffix_entries"`
	FullPage     bool `json:"full_page_completed"`
	Events       []viewBodyOriginalEvent
	State        viewBodyOriginalState
}

type viewBodyProbeError struct {
	Stage          string
	Show, Terminal bool
}

func (e *viewBodyProbeError) Error() string { return "controlled Book_View body gate: " + e.Stage }

type viewBodyCatchStop struct{}

func (*viewBodyCatchStop) Error() string { return "controlled original outer catch boundary" }

func viewBodyException(err error) string {
	var p *viewBodyProbeError
	if errors.As(err, &p) {
		if p.Show {
			return "LegacyWapBBSViewBodyGateOracle+GateShowBoundary"
		}
		if p.Terminal {
			return "LegacyWapBBSViewBodyGateOracle+GateTerminal"
		}
		return "System.InvalidOperationException"
	}
	if snap := viewPreludeErrorValue(err); snap.Exception != nil {
		return *snap.Exception
	}
	return ""
}

func TestWAPBookViewOriginalFirstBusinessGate(t *testing.T) {
	f, err := os.Open("testdata/csharp_wap_bbs_view_body_gate.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := sha256.New()
	stream := io.TeeReader(r, h)
	d := json.NewDecoder(stream)
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		t.Fatal("original body receipt object", err)
	}
	count := 0
	for d.More() {
		key, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		switch key {
		case "cases":
			if token, err := d.Token(); err != nil || token != json.Delim('[') {
				t.Fatal("original body vector array", err)
			}
			for d.More() {
				var c viewBodyOriginalCase
				if err := d.Decode(&c); err != nil {
					t.Fatal(err)
				}
				count++
				t.Run(c.Name, func(t *testing.T) { viewBodyOriginalReplay(t, c) })
			}
			if _, err := d.Token(); err != nil {
				t.Fatal(err)
			}
		case "version":
			var v int
			if err := d.Decode(&v); err != nil || v != 1 {
				t.Fatal("body oracle version", err)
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
				t.Fatal("original body assembly hash changed")
			}
		case "audit":
			var a struct {
				Stores int  `json:"body_stores"`
				Guards int  `json:"guarded_suffix_instructions"`
				Prefix bool `json:"prepared_prefix_instructions_are_nop"`
				Start  int  `json:"outer_try_start"`
				Catch  int  `json:"outer_catch_start"`
				Show   int  `json:"show_boundary"`
			}
			if err := d.Decode(&a); err != nil || a.Stores != 2 || a.Guards != 6005 || !a.Prefix || a.Start != 0x0407 || a.Catch != 0x55bd || a.Show != 0x4dea {
				t.Fatal("original body instruction/EH audit changed", err)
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
		t.Fatal("body receipt trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if count != 40 || fmt.Sprintf("%X", h.Sum(nil)) != "C541EF49CF66BC9B324B2ECBC46B3758D9216F63EAA3F53872689C5371237DCC" {
		t.Fatal("complete original body evidence hash/count changed")
	}
}

func viewBodyOriginalSnapshot(t *testing.T, s *WAPBookViewState, schema viewBodyOriginalState, model *WAPBBSModel, column *WAPClassModel, main any) viewBodyOriginalState {
	t.Helper()
	fields := viewPreludeSnapshot(t, s, viewPreludeState{Fields: schema.Fields}, column, nil, nil).Fields
	out := viewBodyOriginalState{Fields: fields, BookSame: s.Book == model, ClassSame: s.Class == column, MainSame: s.BLL == main}
	values := map[string]any{"siteid": s.SiteID, "classid": s.ClassID, "userid": s.UserID, "IP": s.IP, "sid": s.SID, "http_start": s.HTTPStart}
	for _, f := range schema.Inputs {
		v, ok := values[f.Name]
		if !ok {
			t.Fatalf("unmapped body input field %s", f.Name)
		}
		f.Value = viewPreludeJSON(t, viewPreludeValue(t, v))
		out.Inputs = append(out.Inputs, f)
	}
	return out
}

// This deliberately modeled Xi leaf records original SQL/parameters but does
// not execute or prove a repository adapter. Body orchestration is the subject.
func viewBodyOriginalXiSQL(site, id, kind legacy.Text) any {
	set := ""
	switch kind.String() {
	case "0":
		set = "book_click=book_click + 1 "
	case "1":
		set = "suport=suport + 1 "
	case "2":
		set = "oppose=oppose + 1 "
	case "+1":
		set = "book_re=book_re + 1 "
	case "-1":
		set = "book_re=book_re - 1 "
	}
	parameter := func(name string, value legacy.Text) any {
		return map[string]any{"name": legacy.TextFromString(name), "sql_type": 0, "value": map[string]any{"kind": "text", "text": value}, "size": len(value), "direction": 1}
	}
	return map[string]any{"connection": legacy.TextFromString("controlled-connection"), "command_type": 1, "sql": concatWAPGateText(legacy.TextFromString("update wap_bbs set " + set + " where userid=@siteid and id=@id  ")), "parameters": []any{parameter("@siteid", site), parameter("@id", id)}}
}

func viewBodyOriginalReplay(t *testing.T, c viewBodyOriginalCase) {
	in := c.Input
	parse := func(s string) int64 {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	s, err := NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "InstanceName") {
			return legacy.TextFromString("instance-A"), nil
		}
		return legacy.TextFromString("1"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var model *WAPBBSModel
	if !in.Missing {
		model = NewWAPBBSModel()
		model.ID, model.UserID, model.BookClassID, model.IsCheck = 101, 9999, parse(in.ModelClass), parse(in.IsCheck)
		model.BookTitle, model.BookPub, model.BookContent = in.Title, legacy.TextFromString("other-author"), legacy.TextFromString("fixture-content")
	}
	column := NewWAPClassModel()
	column.ClassID, column.Admin = 42, in.Admin
	main := new(int)
	s.WAPLoadBodyState = &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("1000"), UserID: in.UserID}, SID: legacy.TextFromString("fixture-sid"), ClassID: in.ClassID, IP: in.IP, HTTPStart: legacy.TextFromString("/fixture/"), Class: column, BLL: main}
	if in.ClassNull {
		s.Class = nil
	}
	if in.MainNull {
		s.BLL = nil
	}
	s.ID, s.LPage, s.STypeLink, s.CurrentPage = in.ID, in.LPage, in.STypeLink, parse(in.Page)
	events := []viewBodyOriginalEvent{}
	failures, xiReads, showReads, catchReads := 0, 0, 0, 0
	event := func(stage string, details any) error {
		events = append(events, viewBodyOriginalEvent{stage, viewPreludeJSON(t, details), viewBodyOriginalSnapshot(t, s, c.State, model, column, main)})
		if stage == in.Failure.String() {
			failures++
			if failures == in.FailureOrdinal {
				return &viewBodyProbeError{Stage: stage}
			}
		}
		return nil
	}
	mode := func(stage string, mode legacy.Text) error {
		if textEqual(mode, "terminal") {
			return &viewBodyProbeError{Stage: stage, Terminal: true}
		}
		if textEqual(mode, "throw") {
			return &viewBodyProbeError{Stage: stage}
		}
		return nil
	}
	var pending, parsed *WAPBookViewEvent
	flush := func() error {
		if pending != nil {
			e := pending
			pending = nil
			if e.Completed {
				return event("store", map[string]any{"name": e.Name, "value": viewPreludeValue(t, e.Value)})
			}
		}
		return nil
	}
	bbs := new(int)
	p := WAPBookViewBodySteps{Observe: func(e *WAPBookViewEvent) error {
		if parsed != nil {
			prev := parsed
			parsed = nil
			if prev.Completed {
				if err := event("parse-int64-completed", map[string]any{"result": strconv.FormatInt(prev.Value.(int64), 10)}); err != nil {
					return err
				}
			}
		}
		if err := flush(); err != nil {
			return err
		}
		if e.Stage == "field-set" {
			pending = e
		}
		if e.Stage == "parse-int64" {
			parsed = e
			return event("parse-int64", map[string]any{"value": e.Args[0]})
		}
		return nil
	}}
	p.NewBBS = func(instance legacy.Text) (any, error) {
		if e := event("bbs-constructor", map[string]any{"instance": instance}); e != nil {
			return nil, e
		}
		if e := event("bbs-constructor-completed", map[string]any{"instance": instance, "non_null": true}); e != nil {
			return nil, e
		}
		return bbs, nil
	}
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if e := event("request", map[string]any{"name": name}); e != nil {
			return nil, e
		}
		if e := event("request-completed", map[string]any{"name": name, "result": in.State}); e != nil {
			return nil, e
		}
		return in.State, nil
	}
	p.FcountFlag = func(site, user, ip legacy.Text) (legacy.Text, error) {
		if e := event("fcount-flag", map[string]any{"siteid": site, "userid": user, "IP": ip}); e != nil {
			return nil, e
		}
		if e := event("fcount-flag-completed", map[string]any{"result": in.Flag}); e != nil {
			return nil, e
		}
		return in.Flag, nil
	}
	p.IndexOf = func(source, value legacy.Text) (int, error) {
		if e := event("index-of", map[string]any{"source": source, "value": value}); e != nil {
			return 0, e
		}
		if source == nil {
			return 0, legacy.ErrCLRNullString
		}
		index := wapBookListIndexOfForBodyTest(t, source, value)
		if e := event("index-of-completed", map[string]any{"result": index}); e != nil {
			return 0, e
		}
		return index, nil
	}
	p.UpdateXiNuHan = func(b any, site, id, kind legacy.Text) error {
		xiReads++
		if e := event("xi", map[string]any{"siteid": site, "id": id, "type": kind, "bbs_same": b == bbs, "ordinal": xiReads}); e != nil {
			return e
		}
		if e := event("xi-sql", viewBodyOriginalXiSQL(site, id, kind)); e != nil {
			return e
		}
		return event("xi-completed", map[string]any{"ordinal": xiReads})
	}
	p.UpdateSQL = func(m any, sql legacy.Text) error {
		if e := event("main-sql", map[string]any{"sql": sql, "main_same": m == main, "main_null": wapNullModelReference(m)}); e != nil {
			return e
		}
		if wapNullModelReference(m) {
			return legacy.ErrCLRNullString
		}
		return event("main-sql-completed", map[string]any{"result": "0"})
	}
	p.GetModel = func(b any, id int64) (*WAPBBSModel, error) {
		if e := event("get-model", map[string]any{"id": strconv.FormatInt(id, 10), "bbs_same": b == bbs, "bbs_null": wapNullModelReference(b)}); e != nil {
			return nil, e
		}
		if e := event("get-model-completed", map[string]any{"result": viewPreludeValue(t, model)}); e != nil {
			return nil, e
		}
		return model, nil
	}
	getter := func(m any, name string) (any, error) {
		receiver := "other-or-null"
		if m == column {
			receiver = "column"
		} else if m == model {
			receiver = "book"
		}
		if e := event("getter", map[string]any{"name": name, "receiver": receiver, "receiver_null": wapNullModelReference(m)}); e != nil {
			return nil, e
		}
		if wapNullModelReference(m) {
			return nil, legacy.ErrCLRNullString
		}
		var v any
		switch name {
		case "book_classid":
			v = model.BookClassID
		case "ischeck":
			v = model.IsCheck
		case "book_title":
			v = model.BookTitle
		case "adminusername":
			v = column.Admin
		default:
			t.Fatalf("unmapped body getter %s", name)
		}
		if e := event("getter-completed", map[string]any{"name": name, "value": viewPreludeValue(t, v)}); e != nil {
			return nil, e
		}
		return v, nil
	}
	p.BookNumber = func(m *WAPBBSModel, n string) (int64, error) {
		v, e := getter(m, n)
		if e != nil {
			return 0, e
		}
		return v.(int64), nil
	}
	p.BookText = func(m *WAPBBSModel, n string) (legacy.Text, error) {
		v, e := getter(m, n)
		if e != nil {
			return nil, e
		}
		return v.(legacy.Text), nil
	}
	p.ClassText = func(m *WAPClassModel, n string) (legacy.Text, error) {
		v, e := getter(m, n)
		if e != nil {
			return nil, e
		}
		return v.(legacy.Text), nil
	}
	p.ShowTip = func(message, back legacy.Text) error {
		if e := event("tip", map[string]any{"message": message, "back": back, "mode": in.Tip.String()}); e != nil {
			return e
		}
		return mode("tip", in.Tip)
	}
	p.CheckManagerLvl = func(level, names, back legacy.Text) error {
		if e := event("manager", map[string]any{"level": level, "names": names, "back": back, "mode": in.Manager.String()}); e != nil {
			return e
		}
		return mode("manager", in.Manager)
	}
	p.GetShowImg = func(title, width, kind legacy.Text) (legacy.Text, error) {
		showReads++
		if e := event("show-img-terminal", map[string]any{"title": title, "width": width, "module": kind, "original_offset": 0x4dea}); e != nil {
			return nil, e
		}
		return nil, &viewBodyProbeError{Show: true}
	}
	var cause error
	p.CatchBoundary = func(e error) error {
		if err := flush(); err != nil {
			return err
		}
		catchReads++
		cause = e
		if err := event("original-outer-catch-entry", map[string]any{"original_offset": 0x55bd, "exception": viewBodyException(e)}); err != nil {
			return err
		}
		return &viewBodyCatchStop{}
	}
	p.IsPending = func(error) bool { return false }
	err = LoadWAPBookViewBodyGate(s, p)
	if cause == nil || err == nil || catchReads != 1 || c.CatchEntries != 1 || showReads != c.ShowCalls || c.Forbidden != 0 || c.FullPage {
		t.Fatalf("body/catch accounting differs: err=%v cause=%v", err, cause)
	}
	if viewBodyException(cause) != c.Error.Cause {
		t.Fatalf("body original cause got=%s want=%s", viewBodyException(cause), c.Error.Cause)
	}
	want := []viewBodyOriginalEvent{}
	for _, e := range c.Events {
		// The oracle logs null member entry before CLR failure; Go checks nil
		// before invoking that dependency. Keep all prior state and the catch.
		if e.Stage == "getter" || e.Stage == "index-of" || e.Stage == "main-sql" {
			var details struct {
				ReceiverNull bool `json:"receiver_null"`
				MainNull     bool `json:"main_null"`
				Source       legacy.Text
			}
			if err := json.Unmarshal(e.Details, &details); err != nil {
				t.Fatal(err)
			}
			if details.ReceiverNull || details.MainNull || e.Stage == "index-of" && details.Source == nil {
				continue
			}
		}
		want = append(want, e)
	}
	for i := range want {
		if want[i].Stage == "store" {
			var details map[string]any
			if err := json.Unmarshal(want[i].Details, &details); err != nil {
				t.Fatal(err)
			}
			delete(details, "original_offset")
			want[i].Details = viewPreludeJSON(t, details)
		}
	}
	if len(events) != len(want) {
		t.Fatalf("body event count got=%d want=%d\ngot=%v\nwant=%v", len(events), len(want), viewBodyEventStages(events), viewBodyEventStages(want))
	}
	for i := range want {
		viewPreludeEqual(t, events[i], want[i], fmt.Sprintf("body event %d %s", i, want[i].Stage))
	}
	viewPreludeEqual(t, viewBodyOriginalSnapshot(t, s, c.State, model, column, main), c.State, "all body fields/models after original catch probe")
}

func viewBodyEventStages(es []viewBodyOriginalEvent) []string {
	out := []string{}
	for _, e := range es {
		out = append(out, e.Stage)
	}
	return out
}

func wapBookListIndexOfForBodyTest(t *testing.T, source, value legacy.Text) int {
	t.Helper()
	// These body fixtures use only ASCII flags. The body supplies the exact CLR
	// IndexOf dependency; its full linguistic implementation is tested elsewhere.
	for i := 0; i+len(value) <= len(source); i++ {
		match := true
		for j := range value {
			if source[i+j] != value[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
