package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type viewContentInput struct {
	Name, Content, View, ViewLeave, ID, Ver, Lang, BaseURL, Failure legacy.Text
	ShowAllError                                                    legacy.Text `json:"showallerror"`
	PageSize                                                        int32       `json:"pagesize"`
	Page, Total                                                     int32
	FailureOrdinal                                                  int  `json:"failure_ordinal"`
	BookNull                                                        bool `json:"book_null"`
	WMLNull                                                         bool `json:"wml_null"`
	AdNull                                                          bool `json:"ad_null"`
}
type viewContentState struct {
	viewTitleState
	AdSame bool `json:"ad_same"`
}
type viewContentEvent struct {
	Stage   string
	Details json.RawMessage
	State   viewContentState
}
type viewContentCase struct {
	Name  string
	Input viewContentInput
	Error struct {
		Exception  string
		Cause      string `json:"cause_exception"`
		Terminal   bool   `json:"isdown_terminal"`
		Controlled bool   `json:"controlled_dependency_failure"`
		Original   bool   `json:"original_clr_failure"`
	}
	TerminalCalls     int              `json:"isdown_terminal_calls"`
	LocalCatchEntries int              `json:"local_catch_entries"`
	OuterCatchEntries int              `json:"original_outer_catch_entries"`
	LinkCalls         int              `json:"page_link_calls"`
	ParseCalls        int              `json:"parse_calls"`
	ConvertCalls      int              `json:"convert_calls"`
	Forbidden         int              `json:"forbidden_suffix_entries"`
	Completed         bool             `json:"full_page_completed"`
	Initial           viewContentState `json:"initial_state"`
	Events            []viewContentEvent
	State             viewContentState
}
type viewContentProbeError struct {
	Stage    string
	Terminal bool
}

func (e *viewContentProbeError) Error() string { return "controlled original content: " + e.Stage }

func viewContentErrorType(err error) string {
	if err == nil {
		return ""
	}
	var probe *viewContentProbeError
	if errors.As(err, &probe) {
		if probe.Terminal {
			return "LegacyWapBBSViewContentGateOracle+EndBoundary"
		}
		return "System.InvalidOperationException"
	}
	var clr interface{ CLRType() string }
	if errors.As(err, &clr) {
		return clr.CLRType()
	}
	switch {
	case errors.Is(err, legacy.ErrCLRNullString):
		return "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		return "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLROverflow):
		return "System.OverflowException"
	case errors.Is(err, legacy.ErrCLRFormat):
		return "System.FormatException"
	}
	return "unmapped:" + err.Error()
}

func TestWAPBookViewContentOriginalPreparedGate(t *testing.T) {
	culture := WAPCultureSteps{}
	if os.Getenv("KELIN_TEST_NLS_TABLE") != "" {
		culture = testRuntimeWAPCulture(t)
	}
	f, err := os.Open("testdata/csharp_wap_bbs_view_content.json.gz")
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
		t.Fatal("content receipt object", err)
	}
	count := 0
	for d.More() {
		key, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		switch key {
		case "version":
			var v int
			if err := d.Decode(&v); err != nil || v != 1 {
				t.Fatal("content receipt version", err)
			}
		case "website_sha256", "class_sha256", "ubb_sha256":
			var v string
			if err := d.Decode(&v); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"website_sha256": "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35", "class_sha256": "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A", "ubb_sha256": "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD"}[key.(string)]
			if v != want {
				t.Fatal("original content DLL identity")
			}
		case "audit":
			var a struct {
				Stores     int   `json:"body_stores"`
				Guards     int   `json:"guarded_suffix_instructions"`
				Allowed    []int `json:"allowed_original_offsets"`
				CFG        int   `json:"cfg_constant_dispatch_states"`
				Entry      int   `json:"prepared_entry_branch_target"`
				End        int   `json:"terminal_before_isdown"`
				LocalTry   int   `json:"local_try_start"`
				LocalCatch int   `json:"local_catch_start"`
				OuterTry   int   `json:"outer_try_start"`
				OuterCatch int   `json:"outer_catch_start"`
				NOP        bool  `json:"prepared_prefix_instructions_are_nop"`
				AdPrepared bool  `json:"ad_store_is_prepared_not_executed"`
				Shapes     []struct {
					Method       string
					Instructions int
					SHA          string `json:"il_sha256_utf8"`
					Handlers     []struct {
						TryStart     int `json:"try_start"`
						TryEnd       int `json:"try_end"`
						HandlerStart int `json:"handler_start"`
						HandlerEnd   int `json:"handler_end"`
					}
				}
			}
			if err := d.Decode(&a); err != nil {
				t.Fatal(err)
			}
			if a.Stores != 15 || a.Guards != 5915 || len(a.Allowed) != 522 || a.CFG != 687 || a.Entry != 0x4f70 || a.End != 0x255f || a.LocalTry != 0x188c || a.LocalCatch != 0x1c30 || a.OuterTry != 0x407 || a.OuterCatch != 0x55bd || !a.NOP || !a.AdPrepared || len(a.Shapes) != 5 {
				t.Fatal("original content CFG/guard/entry shape")
			}
			if a.Shapes[0].Instructions != 620 || a.Shapes[0].SHA != "801D18EC6E03219EA46B65D9F6E0521EB8ACF470B3B16BC2E87DBF86AA75D440" || a.Shapes[1].Instructions != 85 || a.Shapes[1].SHA != "2B928C5075EB53926BECE1E44807535F3E0C46FD73CF40B3C1872F94A6106456" || a.Shapes[3].Instructions != 6715 || a.Shapes[3].SHA != "B8ED8D579F21CEAC31FD5620BDFBC606C9811F51F4CA19D7BCBB046512E2FE8F" || len(a.Shapes[3].Handlers) != 4 {
				t.Fatal("original content provider/body IL identity")
			}
			local := a.Shapes[3].Handlers[0]
			if local.TryStart != 0x188c || local.TryEnd != 0x1c30 || local.HandlerStart != 0x1c30 || local.HandlerEnd != 0x1c56 {
				t.Fatal("original ordinary pagination local EH")
			}
		case "cases":
			if token, err := d.Token(); err != nil || token != json.Delim('[') {
				t.Fatal(err)
			}
			for d.More() {
				var c viewContentCase
				if err := d.Decode(&c); err != nil {
					t.Fatal(err)
				}
				count++
				t.Run(c.Name, func(t *testing.T) {
					if culture.IndexOf == nil && strings.Contains(c.Input.Content.String(), "\u00ad") {
						t.Skip("linguistic original case needs private CLR resource")
					}
					viewContentReplay(t, c, culture)
				})
			}
			if _, err := d.Token(); err != nil {
				t.Fatal(err)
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
		t.Fatal("content trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if count != 110 || fmt.Sprintf("%X", h.Sum(nil)) != "C2A85FB7FF127FEA263B1AEB3A6E4FB89738B74BDDD6D29F6EEAF072657435ED" {
		t.Fatal("complete original content receipt hash/count")
	}
}

func viewContentSnapshot(t *testing.T, s *WAPBookViewState, schema viewContentState, book *WAPBBSModel, ad *WAPAdShowModel, author *WAPUserModel, wml *WAPWMLContext) viewContentState {
	base := schema.viewTitleState
	base.Inputs = base.Inputs[:6]
	out := viewContentState{viewTitleState: viewTitleSnapshot(t, s, base, book, author, wml), AdSame: s.Ad == ad}
	for _, f := range schema.Inputs[6:] {
		var v legacy.Text
		switch f.Name {
		case "ver":
			v = s.Ver
		case "lang":
			v = s.Lang
		default:
			t.Fatalf("unknown original content input %s", f.Name)
		}
		f.Value = viewPreludeJSON(t, viewTitleValue(t, v))
		out.Inputs = append(out.Inputs, f)
	}
	return out
}

func viewContentReplay(t *testing.T, c viewContentCase, culture WAPCultureSteps) {
	in := c.Input
	if c.Completed || c.Forbidden != 0 || c.OuterCatchEntries != 1 || c.Error.Exception != "LegacyWapBBSViewContentGateOracle+CatchBoundary" || len(c.State.Fields) != 31 || len(c.State.Inputs) != 8 || len(c.Events) == 0 || c.Events[len(c.Events)-1].Stage != "original-outer-catch-entry" {
		t.Fatal("original content prepared scope/accounting")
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
	book := NewWAPBBSModel()
	book.ID = 101
	book.BookContent = in.Content
	book.BookTitle = legacy.TextFromString("processed-title")
	if in.BookNull {
		book = nil
	}
	ad := NewWAPAdShowModel()
	if in.AdNull {
		ad = nil
	}
	author := NewWAPUserModel()
	author.UserID = 23
	wml := &WAPWMLContext{Title: legacy.TextFromString("prepared-wml-title"), ID: 101}
	if in.WMLNull {
		wml = nil
	}
	s.Book = book
	s.Ad = ad
	s.ToUser = author
	s.WML = wml
	s.ID = in.ID
	s.View = in.View
	s.ViewLeave = in.ViewLeave
	s.PageSize = int64(in.PageSize)
	s.CurrentPage = int64(in.Page)
	s.TotalPage = int64(in.Total)
	s.HTTPStartURL = in.BaseURL
	s.SiteID = legacy.TextFromString("1000")
	s.ClassID = legacy.TextFromString("42")
	s.UserID = legacy.TextFromString("request-user")
	s.IP = legacy.TextFromString("127.0.0.8")
	s.SID = legacy.TextFromString("fixture-sid")
	s.HTTPStart = legacy.TextFromString("/fixture/")
	s.Ver = in.Ver
	s.Lang = in.Lang
	snapshot := func() viewContentState { return viewContentSnapshot(t, s, c.State, book, ad, author, wml) }
	viewPreludeEqual(t, snapshot(), c.Initial, "content independent prepared initial frame")
	events := []viewContentEvent{}
	failures, parseCalls, convertCalls, linkCalls, localCalls, terminalCalls := 0, 0, 0, 0, 0, 0
	event := func(stage string, details any) error {
		events = append(events, viewContentEvent{stage, viewPreludeJSON(t, details), snapshot()})
		if stage == in.Failure.String() {
			failures++
			if failures == in.FailureOrdinal {
				return &viewContentProbeError{Stage: stage}
			}
		}
		return nil
	}
	var localRecord *viewContentEvent
	var localString legacy.Text
	for i := range c.Events {
		e := &c.Events[i]
		if e.Stage == "original-local-catch-entry" {
			localRecord = e
		}
		if e.Stage == "local-exception-string-completed" {
			var detail struct{ Result legacy.Text }
			if err := json.Unmarshal(e.Details, &detail); err != nil {
				t.Fatal(err)
			}
			localString = detail.Result
		}
	}
	latestStage, latestPattern := "", ""
	marker := false
	contentStores, totalStores := 0, 0
	clamped := false
	p := WAPBookViewContentSteps{}
	p.Observe = func(e *WAPBookViewEvent) error {
		switch e.Stage {
		case "model-get":
			if e.Name != "book_content" {
				t.Fatalf("unexpected content getter %s", e.Name)
			}
			return event("getter", map[string]any{"name": e.Name, "receiver_null": wapNullModelReference(e.Args[0])})
		case "replace":
			return event("replace", map[string]any{"source": e.Args[0], "from": e.Args[1], "to": e.Args[2]})
		case "index":
			return event("index", map[string]any{"source": e.Args[0], "value": e.Args[1]})
		case "split":
			return event("split", map[string]any{"source": e.Args[0], "chars": []uint16{e.Args[1].(uint16)}})
		case "substring":
			return event("substring", map[string]any{"source": e.Args[0], "start": e.Args[1], "length": e.Args[2]})
		case "parse-int32":
			parseCalls++
			return event(e.Stage, map[string]any{"source": e.Args[0], "ordinal": parseCalls})
		case "convert-int32":
			convertCalls++
			return event(e.Stage, map[string]any{"source": e.Args[0], "ordinal": convertCalls})
		case "page-link":
			linkCalls++
			return event(e.Stage, map[string]any{"ver": e.Args[0], "lang": e.Args[1], "total": fmt.Sprint(e.Args[2]), "size": fmt.Sprint(e.Args[3]), "page": fmt.Sprint(e.Args[4]), "url": e.Args[5]})
		case "error-to-string":
			return event("error-text", map[string]any{"source": e.Args[0]})
		}
		return nil
	}
	p.AfterOperation = func(e *WAPBookViewEvent) error {
		if !e.Completed {
			t.Fatal("content AfterOperation before completion")
		}
		latestStage = e.Stage
		switch e.Stage {
		case "model-get":
			return event("getter-completed", map[string]any{"name": e.Name, "value": e.Value})
		case "replace":
			latestPattern = e.Args[1].(legacy.Text).String()
			return event("replace-completed", map[string]any{"result": e.Value})
		case "index":
			marker = e.Value.(int) > 0
			return event("index-completed", map[string]any{"result": e.Value})
		case "split":
			return event("split-completed", map[string]any{"result": e.Value})
		case "substring":
			return event("substring-completed", map[string]any{"result": e.Value})
		case "parse-int32", "convert-int32":
			return event(e.Stage+"-completed", map[string]any{"result": e.Value})
		case "page-link":
			return event("page-link-completed", map[string]any{"result": e.Value})
		case "exception-text":
			return event("local-exception-string-completed", map[string]any{"result": e.Value})
		case "error-to-string":
			return event("error-text-completed", map[string]any{"result": e.Value})
		default:
			t.Fatalf("unmapped content completed stage %s", e.Stage)
			return nil
		}
	}
	p.IndexOf = func(source, value legacy.Text) (int, error) {
		if culture.IndexOf != nil {
			return culture.IndexOf(source, value)
		}
		return wapBookListIndexOfForBodyTest(t, source, value), nil
	}
	// Parse/Convert/PageLink remain nil: their production default algorithms,
	// not fixture-produced return values, are compared with original native IO.
	p.LocalCatch = func(cause error) error {
		localCalls++
		if localRecord == nil {
			t.Fatalf("unexpected ordinary local catch: %v", cause)
		}
		var details struct {
			OriginalOffset int `json:"original_offset"`
			Exception      string
			Message        legacy.Text
		}
		if err := json.Unmarshal(localRecord.Details, &details); err != nil {
			t.Fatal(err)
		}
		if details.OriginalOffset != 0x1c30 || viewContentErrorType(cause) != details.Exception {
			t.Fatalf("local original cause differs: %s vs %s", viewContentErrorType(cause), details.Exception)
		}
		// Message/stack below are part of the explicitly controlled CLR
		// Exception.ToString provider, not a claim about Go error text.
		return event("original-local-catch-entry", map[string]any{"original_offset": 0x1c30, "exception": viewContentErrorType(cause), "message": details.Message})
	}
	p.ExceptionString = func(error) (legacy.Text, error) {
		if localString == nil {
			t.Fatal("missing captured CLR exception provider")
		}
		return localString, nil
	}
	p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
		return BasePageErrorToString(value, func(name legacy.Text) (legacy.Text, error) {
			if e := event("error-config", map[string]any{"name": name, "value": in.ShowAllError}); e != nil {
				return nil, e
			}
			return in.ShowAllError, nil
		})
	}
	p.AfterStore = func(_ *WAPBookViewState, name string, value any) error {
		offset := 0
		switch name {
		case "content":
			contentStores++
			switch {
			case contentStores == 1:
				offset = 0x4f7c
			case latestStage == "replace" && latestPattern == "[id]":
				offset = 0x4f98
			case latestStage == "replace" && latestPattern == "[next]":
				offset = 0x32e8
			case latestStage == "error-to-string":
				offset = 0x1c4b
			case latestStage == "substring":
				if !textEqual(in.ViewLeave, "") {
					offset = 0x1a4b
				} else if clamped {
					offset = 0x1b40
				} else {
					offset = 0x19ab
				}
			case marker:
				if textEqual(in.ViewLeave, "") {
					offset = 0x4518
				} else {
					offset = 0x10a7
				}
			default:
				t.Fatalf("unmapped original content store after %s", latestStage)
			}
		case "totalPage":
			totalStores++
			if marker {
				if totalStores == 1 {
					offset = 0x3312
				} else {
					offset = 0x2d87
				}
			} else {
				if totalStores == 1 {
					offset = 0x190f
				} else {
					offset = 0x1ae5
				}
			}
		case "CurrentPage":
			offset = 0x1b05
			clamped = true
		case "linkURL":
			offset = 0x2d65
		default:
			t.Fatalf("unmapped original content field store %s", name)
		}
		boxed := viewTitleValue(t, value)
		if name == "totalPage" || name == "CurrentPage" {
			boxed.(map[string]any)["number_type"] = "System.Int32"
		}
		return event("store", map[string]any{"name": name, "original_offset": offset, "value": boxed})
	}
	userBLL := &struct{ Name string }{"prepared-user-BLL"}
	adBLL := &struct{ Name string }{"prepared-ad-BLL"}
	p.Next = func(frame *WAPBookViewState, userRef, adRef any) error {
		if frame != s || userRef != userBLL || adRef != adBLL {
			t.Fatal("content continuation lost caller frame/BLL identity")
		}
		terminalCalls++
		if e := event("isdown-getter-terminal", map[string]any{"original_offset": 0x255f, "receiver_null": s.Book == nil}); e != nil {
			return e
		}
		return &viewContentProbeError{Terminal: true}
	}
	err = LoadWAPBookViewContent(s, userBLL, adBLL, p)
	if viewContentErrorType(err) != c.Error.Cause || terminalCalls != c.TerminalCalls || localCalls != c.LocalCatchEntries || linkCalls != c.LinkCalls || parseCalls != c.ParseCalls || convertCalls != c.ConvertCalls {
		t.Fatalf("content original boundary/accounting cause=%s terminal=%d local=%d link=%d parse=%d convert=%d", viewContentErrorType(err), terminalCalls, localCalls, linkCalls, parseCalls, convertCalls)
	}
	viewPreludeEqual(t, events, c.Events[:len(c.Events)-1], "content native operations/stores/local EH snapshots")
	viewPreludeEqual(t, snapshot(), c.State, "content all fields/inputs/context/identities final state")
}
