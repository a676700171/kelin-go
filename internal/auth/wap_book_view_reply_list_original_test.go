package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const replyListOriginalRawSHA = "711908612BAAD86B2E4FD5C58C3C0D642392C8F4C9BD25447959072C83219E50"

type replyListOriginalInput struct {
	Name, SiteID, ID, Failure legacy.Text
	OpenCache                 legacy.Text `json:"open_cache"`
	ClassFirst                int64       `json:"class_first"`
	ClassSecond               int64       `json:"class_second"`
	SiteMax                   int64       `json:"site_max"`
	Total                     int64
	TopCount                  int `json:"top_count"`
	OrdinaryCount             int `json:"ordinary_count"`
	InitialCount              int `json:"initial_count"`
	InitialTopCount           int `json:"initial_top_count"`
	FailureN                  int `json:"failure_n"`
	BoundCount                int `json:"bound_count"`
	Alias                     bool
	CacheNull                 bool        `json:"cache_null"`
	CacheDuplicate            bool        `json:"cache_duplicate"`
	ClassNull                 bool        `json:"class_null"`
	SiteNull                  bool        `json:"site_null"`
	BookNull                  bool        `json:"book_null"`
	NullItem                  bool        `json:"null_item"`
	ExpectedException         legacy.Text `json:"expected_exception"`
}

type replyListOriginalState struct {
	viewChargeOriginalState
	BookSame     bool `json:"book_same"`
	ReplyInitial bool `json:"reply_initial"`
	TopInitial   bool `json:"top_initial"`
	ReplyQuery   bool `json:"reply_query"`
	TopQuery     bool `json:"top_query"`
	ReplyTop     bool `json:"reply_top"`
	Cache        json.RawMessage
}

type replyListOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   replyListOriginalState
}

type replyListOriginalCase struct {
	Name  string
	Input replyListOriginalInput
	Error struct {
		Exception string
		Cause     string `json:"cause_exception"`
		Terminal  string `json:"terminal_stage"`
		Message   legacy.Text
	}
	Terminals int  `json:"terminal_boundaries"`
	Catches   int  `json:"original_outer_catch_entries"`
	Forbidden int  `json:"forbidden_suffix_entries"`
	Completed bool `json:"full_page_completed"`
	Queries   int
	Counts    int `json:"loop_counts"`
	Events    []replyListOriginalEvent
	State     replyListOriginalState
}

func readReplyListOriginal(t *testing.T) []replyListOriginalCase {
	t.Helper()
	raw := replyCacheFrozenRaw(t, "testdata/csharp_wap_bbs_view_reply_list_v1.json.gz", replyListOriginalRawSHA)
	var receipt struct {
		Version         int
		WebsiteSHA      string `json:"website_sha256"`
		ClassSHA        string `json:"class_sha256"`
		Cases           []replyListOriginalCase
		Scope, Boundary string
		Audit           struct {
			Shapes []struct {
				Instructions int
				IL           []string
				SHA          string `json:"il_sha256_utf8"`
			}
			Allowed []int                      `json:"allowed_original_offsets"`
			States  []int                      `json:"retained_dispatch_states"`
			Targets []replyCacheOriginalTarget `json:"retained_dispatch_targets"`
			Hooks   []struct {
				Offset         int
				Original, Hook string
			}
			Stores []struct {
				Offset int `json:"original_offset"`
				Field  string
			} `json:"field_store_edges"`
			Guards     int `json:"guarded_suffix_instructions"`
			Entry      int
			Terminals  []int `json:"terminal_offsets"`
			Probe      int   `json:"bounded_loop_probe"`
			CacheCatch int   `json:"cache_catch"`
			Rethrow    int   `json:"terminal_only_inner_rethrow"`
			Catch      int   `json:"outer_catch"`
		}
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(receipt.Cases) != 77 {
		t.Fatal("reply-list original receipt/DLL/case identity differs")
	}
	a := receipt.Audit
	states := []int{34, 45, 52, 99, 116, 147, 205, 223, 240, 259, 263, 283, 302, 305, 310, 324, 332, 336, 347, 349, 352}
	if len(a.Shapes) != 2 || len(a.Allowed) != 279 || !reflect.DeepEqual(a.States, states) || len(a.Targets) != len(states) || len(a.Hooks) != 18 || len(a.Stores) != 3 || a.Guards != 6158 || a.Entry != 0x233d || a.Probe != 0x3273 || a.CacheCatch != 0x4589 || a.Rethrow != 0x2cc5 || a.Catch != 0x55c3 || !reflect.DeepEqual(a.Terminals, []int{0x2b29}) {
		t.Fatal("reply-list original retained graph accounting differs")
	}
	for i, shape := range a.Shapes {
		counts := []int{6715, 93}
		hashes := []string{"B8ED8D579F21CEAC31FD5620BDFBC606C9811F51F4CA19D7BCBB046512E2FE8F", "FFA07CCC066CED7E2ADCBED121D11BC0579DE774FF5E821833E70038BAD1EA65"}
		body := sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))
		if shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.SHA != hashes[i] || fmt.Sprintf("%X", body) != hashes[i] {
			t.Fatal("reply-list full original IL identity differs")
		}
	}
	allowed := map[int]bool{}
	for _, offset := range a.Allowed {
		if allowed[offset] {
			t.Fatal("duplicate original reply-list retained coordinate")
		}
		allowed[offset] = true
	}
	dispatch := replyCacheOriginalDispatchTargets(t, a.Shapes[0].IL)
	for i, target := range a.Targets {
		if target.State != states[i] || target.State >= len(dispatch) || target.Target != dispatch[target.State] || !allowed[target.Target] {
			t.Fatal("reply-list dispatcher escaped original coordinates")
		}
	}
	storeNames := map[int]string{0x1704: "relistVo", 0x239d: "relistVoTop", 0x24da: "relistVo"}
	for _, store := range a.Stores {
		if !allowed[store.Offset] || store.Field != "System.Collections.Generic.List`1<KeLin.ClassManager.Model.wap_bbsre_Model> KeLin.WebSite.bbs.Book_View::"+storeNames[store.Offset] {
			t.Fatal("reply-list original field store differs")
		}
		delete(storeNames, store.Offset)
	}
	if len(storeNames) != 0 || !strings.Contains(receipt.Scope, "Convert.ToInt32") || !strings.Contains(receipt.Boundary, "bounded instrumentation") || !strings.Contains(receipt.Boundary, "opaque identity") {
		t.Fatal("reply-list original store/scope incomplete")
	}
	return receipt.Cases
}

func TestWAPBookViewReplyListOriginalFrozenEvidence(t *testing.T) {
	counts, bounded := map[string]int{}, 0
	for _, c := range readReplyListOriginal(t) {
		if c.Name != c.Input.Name.String() || c.Completed || c.Forbidden != 0 || c.Catches != 1 || len(c.Events) < 2 || c.Error.Exception != "LegacyWapBBSViewReplyListOracle+CatchBoundary" {
			t.Fatal("reply-list original boundary escaped", c.Name)
		}
		last := c.Events[len(c.Events)-1]
		var caught struct {
			Offset    int `json:"original_offset"`
			Exception string
			Message   legacy.Text
		}
		if err := json.Unmarshal(last.Details, &caught); err != nil {
			t.Fatal(err)
		}
		if last.Stage != "original-outer-catch-entry" || caught.Offset != 0x55c3 || caught.Exception != c.Error.Cause || !reflect.DeepEqual(caught.Message, c.Error.Message) || !reflect.DeepEqual(last.State, c.State) {
			t.Fatal("reply-list original outer catch/final frame differs", c.Name)
		}
		for _, event := range c.Events {
			if len(event.State.Fields) != 31 || len(event.State.Inputs) != 7 || !event.State.MainSame || !event.State.BookSame {
				t.Fatal("reply-list complete frame missing", c.Name, event.Stage)
			}
		}
		if c.Input.BoundCount != 0 {
			bounded++
			if c.Counts != 8 || c.Queries != 2 || c.Error.Terminal != "merge-count" || !c.State.ReplyTop {
				t.Fatal("original alias growth was not a bounded non-returning trace", c.Name)
			}
			reads, completions := 0, 0
			for _, event := range c.Events {
				if event.Stage == "merge-count" {
					var detail struct{ Index int }
					if err := json.Unmarshal(event.Details, &detail); err != nil {
						t.Fatal(err)
					}
					if detail.Index != reads {
						t.Fatal("original alias loop counter trace differs", c.Name)
					}
					reads++
				}
				if event.Stage == "merge-count-completed" {
					var detail struct{ Result int }
					if err := json.Unmarshal(event.Details, &detail); err != nil {
						t.Fatal(err)
					}
					want := c.Input.TopCount + completions
					if !c.Input.Alias && completions > 0 {
						want--
					}
					if detail.Result != want {
						t.Fatal("native alias Count did not grow dynamically", c.Name, completions, detail.Result, want)
					}
					completions++
				}
				if event.Stage == "open-cache" || event.Stage == "face-getter-terminal" {
					t.Fatal("bounded alias trace falsely reached successful suffix", c.Name)
				}
			}
			if reads != 8 || completions != 7 {
				t.Fatal("bounded alias trace lost its pre-operation terminal", c.Name)
			}
		}
		counts[c.Error.Cause]++
	}
	if bounded != 5 || !reflect.DeepEqual(counts, map[string]int{"LegacyWapBBSViewReplyListOracle+Terminal": 43, "System.InvalidOperationException": 27, "System.NullReferenceException": 3, "System.OverflowException": 4}) {
		t.Fatal("reply-list original exact outcome partition differs", counts, bounded)
	}
}

func TestWAPBookViewReplyListOriginalGate(t *testing.T) {
	for _, c := range readReplyListOriginal(t) {
		t.Run(c.Name, func(t *testing.T) { replayReplyListOriginal(t, c) })
	}
}

func replayReplyListOriginal(t *testing.T, c replyListOriginalCase) {
	t.Helper()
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
	s.User, s.Site, s.Class = NewWAPUserModel(), NewWAPUserModel(), NewWAPClassModel()
	s.Class.IsModel = in.ClassFirst
	s.Site.(*WAPUserModel).MaxPerPageDefault = in.SiteMax
	s.Book.BookRe = in.Total
	if in.ClassNull {
		s.Class = nil
	}
	if in.SiteNull {
		s.Site = (*WAPUserModel)(nil)
	}
	if in.BookNull {
		s.Book = nil
	}
	s.SiteID, s.ID, s.ClassID, s.UserID = in.SiteID, in.ID, legacy.TextFromString("42"), legacy.TextFromString("23")
	s.IP, s.UA, s.SID, s.HTTPStart = legacy.TextFromString("127.0.0.8"), legacy.TextFromString("fixture-UA"), legacy.TextFromString("fixture-sid"), legacy.TextFromString("/fixture/")
	main, bbs, user, ad, reply := &struct{ Tag string }{"main"}, &struct{ Tag string }{"bbs"}, &struct{ Tag string }{"user"}, &struct{ Tag string }{"ad"}, &struct{ Tag string }{"reply"}
	s.BLL = main
	book := s.Book
	tokens := map[*WAPBBSReplyModel]string{}
	list := func(n int, prefix string, nullItem bool) *WAPBBSReplyList {
		if n < 0 {
			return nil
		}
		out := &WAPBBSReplyList{Rows: make([]*WAPBBSReplyModel, n)}
		for i := range out.Rows {
			if !nullItem || i != 0 {
				row := &WAPBBSReplyModel{}
				tokens[row] = fmt.Sprintf("%s%d", prefix, i)
				out.Rows[i] = row
			}
		}
		return out
	}
	initial, initialTop := list(in.InitialCount, "I", false), list(in.InitialTopCount, "IT", false)
	top := list(in.TopCount, "T", in.NullItem)
	ordinary := top
	if !in.Alias {
		ordinary = list(in.OrdinaryCount, "R", in.NullItem)
	}
	s.ReplyList, s.ReplyListTop = initial, initialTop
	var value func(any) any
	value = func(v any) any {
		if wapNullModelReference(v) {
			return map[string]any{"kind": "null"}
		}
		switch v := v.(type) {
		case *WAPBBSReplyList:
			items := make([]any, len(v.Rows))
			for i, row := range v.Rows {
				items[i] = value(row)
			}
			return map[string]any{"kind": "list", "items": items}
		case *WAPBBSReplyModel:
			token, ok := tokens[v]
			if !ok {
				t.Fatal("reply identity not independently prepared")
			}
			return map[string]any{"kind": "reply", "token": token}
		}
		return viewChargeGateValue(t, v)
	}
	type dictionary struct{ Rows map[string]*WAPBBSReplyList }
	var cache *dictionary
	key := concatWAPGateText(legacy.TextFromString("bbsRe"), in.SiteID, in.ID).String()
	if !in.CacheNull {
		cache = &dictionary{Rows: map[string]*WAPBBSReplyList{}}
		if in.CacheDuplicate {
			cache.Rows[key] = initial
		}
	}
	same := func(a, b any) bool { return wapNullModelReference(a) && wapNullModelReference(b) || a == b }
	snapshot := func() replyListOriginalState {
		copyState := *s
		copyState.ReplyList, copyState.ReplyListTop = nil, nil
		state := viewChargeGateSnapshot(t, &copyState, c.State.viewChargeOriginalState, main)
		for i := range state.Fields {
			if state.Fields[i].Name == "relistVo" {
				state.Fields[i].Value = viewPreludeJSON(t, value(s.ReplyList))
			}
			if state.Fields[i].Name == "relistVoTop" {
				state.Fields[i].Value = viewPreludeJSON(t, value(s.ReplyListTop))
			}
		}
		var entries any
		if cache != nil {
			keys := make([]string, 0, len(cache.Rows))
			for k := range cache.Rows {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			rows := make([]map[string]any, 0, len(keys))
			for _, k := range keys {
				rows = append(rows, map[string]any{"key": legacy.TextFromString(k), "value": value(cache.Rows[k]), "same_reply": same(cache.Rows[k], s.ReplyList)})
			}
			entries = rows
		}
		return replyListOriginalState{viewChargeOriginalState: state, BookSame: s.Book == book, ReplyInitial: same(s.ReplyList, initial), TopInitial: same(s.ReplyListTop, initialTop), ReplyQuery: same(s.ReplyList, ordinary), TopQuery: same(s.ReplyListTop, top), ReplyTop: same(s.ReplyList, s.ReplyListTop), Cache: viewPreludeJSON(t, entries)}
	}
	events := []replyListOriginalEvent{}
	failures, terminals, queries, classReads, counts := 0, 0, 0, 0, 0
	probe := func(stage string, details any) error {
		events = append(events, replyListOriginalEvent{Stage: stage, Details: viewPreludeJSON(t, details), State: snapshot()})
		if stage == in.Failure.String() {
			failures++
			if failures == in.FailureN {
				return &viewChargeGateProbeError{Stage: stage}
			}
		}
		return nil
	}
	errorDetails := func(err error) (string, legacy.Text) {
		var probe *viewChargeGateProbeError
		if errors.As(err, &probe) {
			return "System.InvalidOperationException", legacy.TextFromString("controlled:" + probe.Stage)
		}
		if errors.Is(err, legacy.ErrCLRNullString) {
			return "System.NullReferenceException", legacy.TextFromString("\u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002")
		}
		if errors.Is(err, ErrWAPContentCacheDuplicate) {
			return "System.ArgumentException", legacy.TextFromString("\u5df2\u6dfb\u52a0\u4e86\u5177\u6709\u76f8\u540c\u952e\u7684\u9879\u3002")
		}
		t.Fatal("unmapped native cache catch", err)
		return "", nil
	}
	p := WAPBookViewReplyListSteps{}
	p.NewReply = func(instance legacy.Text) (any, error) { return reply, nil }
	p.GetListVo = func(receiver any, size, index int64, where, projection, order legacy.Text, total int64, kind int32) (*WAPBBSReplyList, error) {
		if receiver != reply {
			t.Fatal("reply query saved receiver lost")
		}
		if queries == 1 {
			return top, nil
		}
		if queries == 2 {
			return ordinary, nil
		}
		t.Fatal("unexpected reply query count", queries)
		return nil, nil
	}
	p.ClassNumber = func(column *WAPClassModel, name string) (int64, error) {
		if column != s.Class || name != "ismodel" {
			t.Fatal("reply class getter receiver/name changed")
		}
		result := in.ClassSecond
		if classReads == 0 {
			result = in.ClassFirst
		}
		classReads++
		return result, nil
	}
	p.SiteNumber = func(site any, name string) (int64, error) {
		if site != s.Site || name != "MaxPerPage_Default" {
			t.Fatal("reply site getter changed")
		}
		return in.SiteMax, nil
	}
	p.BookNumber = func(b *WAPBBSModel, name string) (int64, error) {
		if b != book || name != "book_re" {
			t.Fatal("reply total getter changed")
		}
		return in.Total, nil
	}
	p.OpenCache = func() (legacy.Text, error) { return in.OpenCache, nil }
	p.CacheDictionary = func() (any, error) { return cache, nil }
	p.CacheAdd = func(receiver any, k legacy.Text, v any) error {
		if receiver != cache {
			t.Fatal("cache Add receiver lost")
		}
		if _, exists := cache.Rows[k.String()]; exists {
			return ErrWAPContentCacheDuplicate
		}
		cache.Rows[k.String()] = wapBookViewMust(wapBookViewReplyListReference(v))
		return nil
	}
	p.MergeContinue = func(index int32, ordinary, top *WAPBBSReplyList) error {
		if ordinary != top {
			t.Fatal("self insertion continuation on independent holders")
		}
		return nil
	}
	p.Observe = func(e *WAPBookViewEvent) error {
		switch e.Stage {
		case "reply-constructor":
			return probe(e.Stage, map[string]any{"instance": e.Args[0], "original_offset": 0x233d})
		case "top-query", "ordinary-query":
			queries++
			offset := 0x16ff
			if e.Stage == "top-query" {
				offset = 0x2398
			}
			return probe(e.Stage, map[string]any{"reply_same": e.Args[0] == reply, "size": fmt.Sprint(e.Args[1]), "index": fmt.Sprint(e.Args[2]), "where": e.Args[3], "projection": e.Args[4], "order": e.Args[5], "total": fmt.Sprint(e.Args[6]), "order_type": e.Args[7], "original_offset": offset})
		case "class-number":
			offset := 0x1686
			if classReads == 0 {
				offset = 0x23ad
			}
			return probe(e.Stage, map[string]any{"name": e.Name, "column_null": wapNullModelReference(e.Args[0]), "column_same": e.Args[0] == s.Class, "original_offset": offset})
		case "site-number":
			return probe(e.Stage, map[string]any{"name": e.Name, "site_null": wapNullModelReference(e.Args[0]), "site_same": e.Args[0] == s.Site, "original_offset": 0x22c8})
		case "book-number":
			return probe(e.Stage, map[string]any{"name": e.Name, "book_null": wapNullModelReference(e.Args[0]), "book_same": e.Args[0] == book, "original_offset": 0x16f9})
		case "checked-int32":
			return probe(e.Stage, map[string]any{"value": fmt.Sprint(e.Args[0]), "original_offset": e.Args[1]})
		case "merge-count":
			if err := probe(e.Stage, map[string]any{"index": e.Args[1], "top_same": e.Args[0] == top, "original_offset": 0x3273}); err != nil {
				return err
			}
			if in.BoundCount != 0 {
				counts++
				if counts == in.BoundCount {
					terminals++
					return &viewChargeGateProbeError{Stage: "merge-count", Terminal: true}
				}
			}
			return nil
		case "merge-item":
			return probe(e.Stage, map[string]any{"index": e.Args[1], "top_same": e.Args[0] == top, "original_offset": 0x0f8a})
		case "merge-insert":
			return probe(e.Stage, map[string]any{"index": e.Args[1], "reply_same": same(e.Args[0], s.ReplyList), "item": value(e.Args[2]), "original_offset": 0x0f8f})
		case "open-cache":
			return probe(e.Stage, map[string]any{"original_offset": 0x3f79})
		case "cache-dictionary":
			return probe(e.Stage, map[string]any{"original_offset": 0x455c})
		case "cache-add":
			return probe(e.Stage, map[string]any{"dictionary_null": wapNullModelReference(e.Args[0]), "dictionary_same": e.Args[0] == cache, "key": e.Args[1], "value": value(e.Args[2]), "reply_same": same(e.Args[2], s.ReplyList), "original_offset": 0x457d})
		case "cache-add-catch":
			kind, message := errorDetails(e.Args[0].(error))
			return probe(e.Stage, map[string]any{"exception": kind, "message": message, "original_offset": 0x4589})
		case "face-getter":
			terminals++
			return probe("face-getter-terminal", map[string]any{"column_null": wapNullModelReference(e.Args[0]), "column_same": e.Args[0] == s.Class, "bbs_same": e.Args[1] == bbs, "original_offset": 0x2b29})
		}
		t.Fatal("unmapped reply-list operation", e.Stage)
		return nil
	}
	p.AfterOperation = func(e *WAPBookViewEvent) error {
		if !e.Completed {
			t.Fatal("reply-list completion before native action")
		}
		stage := e.Stage + "-completed"
		switch e.Stage {
		case "reply-constructor":
			return probe(stage, map[string]any{"reply_same": e.Value == reply})
		case "top-query", "ordinary-query":
			return probe(stage, map[string]any{"value": value(e.Value), "top_same": same(e.Value, top), "ordinary_same": same(e.Value, ordinary)})
		case "class-number", "site-number", "book-number", "checked-int32":
			return probe(stage, map[string]any{"result": fmt.Sprint(e.Value)})
		case "merge-count":
			return probe(stage, map[string]any{"result": e.Value})
		case "merge-item":
			return probe(stage, map[string]any{"value": value(e.Value)})
		case "merge-insert":
			return probe(stage, map[string]any{"value": value(e.Args[0])})
		case "open-cache":
			return probe(stage, map[string]any{"result": e.Value})
		case "cache-dictionary":
			return probe(stage, map[string]any{"dictionary_null": wapNullModelReference(e.Value)})
		case "cache-add":
			return probe(stage, map[string]any{"value": value(e.Args[2])})
		}
		t.Fatal("unexpected reply-list completed operation", e.Stage)
		return nil
	}
	p.AfterStore = func(frame *WAPBookViewState, name string, v any, offset int) error {
		if frame != s {
			t.Fatal("reply store lost same frame")
		}
		return probe("store", map[string]any{"name": name, "original_offset": offset, "value": value(v)})
	}
	p.FaceGetter = func(frame *WAPBookViewState, u, a, b any, column *WAPClassModel) error {
		if frame != s || u != user || a != ad || b != bbs || column != s.Class {
			t.Fatal("reply-list continuation lost saved frame/user/ad/BBS/class")
		}
		return &viewChargeGateProbeError{Stage: "face-getter", Terminal: true}
	}
	err = LoadWAPBookViewReplyList(s, user, ad, bbs, p)
	cause := viewChargeGateErrorType(err)
	var terminal *viewChargeGateProbeError
	if errors.As(err, &terminal) && terminal.Terminal {
		cause = "LegacyWapBBSViewReplyListOracle+Terminal"
	}
	if cause != c.Error.Cause || terminals != c.Terminals || queries != c.Queries || counts != c.Counts {
		t.Fatalf("reply-list outcome differs: %s %d/%d/%d want %s %d/%d/%d", cause, terminals, queries, counts, c.Error.Cause, c.Terminals, c.Queries, c.Counts)
	}
	want := c.Events[:len(c.Events)-1]
	if len(events) != len(want) {
		t.Fatalf("reply-list event count got %d want %d", len(events), len(want))
	}
	for i := range events {
		viewPreludeEqual(t, events[i], want[i], fmt.Sprintf("reply-list event %d %s", i, want[i].Stage))
	}
	viewPreludeEqual(t, snapshot(), c.State, "reply-list complete final frame/cache/identity")
}
