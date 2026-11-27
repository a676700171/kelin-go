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
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const (
	replyCacheOriginalV1RawSHA = "13424874CC0EFD87E1ABE520488B9D3CB9C89EEC3E79AD300940C5ABEED19235"
	replyCacheOriginalRawSHA   = "16A32EDA28BCC57A794C360B0E9224BED881C0D5B6EABE4EDE9668FBE307B472"
)

type replyCacheOriginalTarget struct {
	State  int
	Target int `json:"original_target"`
}

type replyCacheOriginalInput struct {
	Name, Entry, SiteID, ID, Title, Failure legacy.Text
	OpenCache                               legacy.Text `json:"open_cache"`
	InitialReply                            int         `json:"initial_reply"`
	CachedReply                             int         `json:"cached_reply"`
	TitleCapacity                           int         `json:"title_capacity"`
	CacheHit                                bool        `json:"cache_hit"`
	CacheNull                               bool        `json:"cache_null"`
	TitleNull                               bool        `json:"title_null"`
	ClassNull                               bool        `json:"class_null"`
	ExpectedTerminal                        legacy.Text `json:"expected_terminal"`
	ExpectedException                       legacy.Text `json:"expected_exception"`
}

type replyCacheOriginalState struct {
	viewChargeOriginalState
	BookSame     bool `json:"book_same"`
	TitleInitial bool `json:"title_initial"`
	TitleResult  bool `json:"title_result"`
	ReplyInitial bool `json:"reply_initial"`
	ReplyCached  bool `json:"reply_cached"`
}

type replyCacheOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   replyCacheOriginalState
}

type replyCacheOriginalCase struct {
	Name  string
	Input replyCacheOriginalInput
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
	Events    []replyCacheOriginalEvent
	State     replyCacheOriginalState
}

func readReplyCacheOriginal(t *testing.T) []replyCacheOriginalCase {
	t.Helper()
	f, err := os.Open("testdata/csharp_wap_bbs_view_reply_cache_v2.json.gz")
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
	var receipt struct {
		Version         int
		WebsiteSHA      string `json:"website_sha256"`
		ClassSHA        string `json:"class_sha256"`
		Cases           []replyCacheOriginalCase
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
			OutStore        int   `json:"out_store_offset"`
			Guards          int   `json:"guarded_suffix_instructions"`
			StoreEntry      int   `json:"prepared_store_entry"`
			CacheEntry      int   `json:"prepared_cache_entry"`
			TerminalOffsets []int `json:"terminal_offsets"`
			Rethrow         int   `json:"terminal_only_inner_rethrow"`
			Catch           int   `json:"outer_catch"`
		}
	}
	if err := d.Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	var trailing any
	if err := d.Decode(&trailing); err != io.EOF {
		t.Fatal("reply cache trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", h.Sum(nil)) != replyCacheOriginalRawSHA || receipt.Version != 2 || receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(receipt.Cases) != 54 {
		t.Fatal("reply cache original raw/DLL/case identity differs")
	}
	a := receipt.Audit
	if len(a.Shapes) != 2 || len(a.Allowed) != 72 || len(a.States) != 6 || len(a.Targets) != 6 || len(a.Hooks) != 6 || len(a.Stores) != 1 || a.Stores[0].Offset != 0x546a || a.Stores[0].Field != "System.Text.StringBuilder KeLin.WebSite.bbs.Book_View::preNextTitle" || a.OutStore != 0x3e8f || a.Guards != 6365 || a.StoreEntry != 0x546a || a.CacheEntry != 0x0d96 || a.Rethrow != 0x2cc5 || a.Catch != 0x55c3 || !reflect.DeepEqual(a.TerminalOffsets, []int{0x233d, 0x2b29}) {
		t.Fatal("reply cache original retained dispatcher/store/guard accounting differs")
	}
	for i, shape := range a.Shapes {
		counts := []int{6715, 93}
		hashes := []string{"B8ED8D579F21CEAC31FD5620BDFBC606C9811F51F4CA19D7BCBB046512E2FE8F", "FFA07CCC066CED7E2ADCBED121D11BC0579DE774FF5E821833E70038BAD1EA65"}
		body := sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))
		if shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.SHA != hashes[i] || fmt.Sprintf("%X", body) != hashes[i] {
			t.Fatal("reply cache original IL identity differs")
		}
	}
	allowed := map[int]bool{}
	for _, offset := range a.Allowed {
		if allowed[offset] {
			t.Fatal("duplicate retained IL offset")
		}
		allowed[offset] = true
	}
	if !reflect.DeepEqual(a.States, []int{6, 35, 217, 236, 264, 278}) {
		t.Fatal("reply cache retained dispatcher states differ")
	}
	dispatch := replyCacheOriginalDispatchTargets(t, a.Shapes[0].IL)
	for i, target := range a.Targets {
		if target.State != a.States[i] || target.State >= len(dispatch) || target.Target != dispatch[target.State] || !allowed[target.Target] {
			t.Fatal("reply cache dispatcher target escaped")
		}
	}
	if !strings.Contains(receipt.Scope, "Dictionary.TryGetValue") || !strings.Contains(receipt.Boundary, "No GetPreNextTitle") || !strings.Contains(receipt.Boundary, "Terminal alone") {
		t.Fatal("reply cache original narrow scope differs")
	}
	return receipt.Cases
}

func replyCacheOriginalDispatchTargets(t *testing.T, il []string) []int {
	t.Helper()
	var targets []int
	for _, line := range il {
		const prefix = "IL_0410: switch "
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		if targets != nil {
			t.Fatal("duplicate original reply cache dispatcher")
		}
		for _, label := range strings.Split(strings.TrimPrefix(line, prefix), ",") {
			if !strings.HasPrefix(label, "IL_") {
				t.Fatal("invalid original dispatcher target", label)
			}
			offset, err := strconv.ParseInt(strings.TrimPrefix(label, "IL_"), 16, 32)
			if err != nil {
				t.Fatal("invalid original dispatcher coordinate", err)
			}
			targets = append(targets, int(offset))
		}
	}
	if len(targets) <= 278 {
		t.Fatal("original reply cache dispatcher missing retained states")
	}
	return targets
}

func replyCacheFrozenRaw(t *testing.T, path, expectedSHA string) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != expectedSHA {
		t.Fatal("preserved reply cache raw evidence identity differs", path)
	}
	return raw
}

func TestWAPBookViewReplyCacheOriginalV1MetadataCorrection(t *testing.T) {
	readReplyCacheOriginal(t)
	oldRaw := replyCacheFrozenRaw(t, "testdata/csharp_wap_bbs_view_reply_cache_v1.json.gz", replyCacheOriginalV1RawSHA)
	newRaw := replyCacheFrozenRaw(t, "testdata/csharp_wap_bbs_view_reply_cache_v2.json.gz", replyCacheOriginalRawSHA)
	decode := func(raw []byte) map[string]json.RawMessage {
		var value map[string]json.RawMessage
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	old, current := decode(oldRaw), decode(newRaw)
	if string(old["version"]) != "1" || string(current["version"]) != "2" {
		t.Fatal("reply cache correction version identity differs")
	}
	oldAudit, currentAudit := decode(old["audit"]), decode(current["audit"])
	var oldTargets []replyCacheOriginalTarget
	if err := json.Unmarshal(oldAudit["retained_dispatch_targets"], &oldTargets); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(oldTargets, []replyCacheOriginalTarget{{6, 5875}, {35, 82219}, {217, 58980}, {236, 5896}, {264, 73294}, {278, 73273}}) {
		t.Fatal("preserved v1 Cecil-derived coordinate defect changed")
	}
	// v1 wrote offsets after Cecil emitted the derived DLL; no business cases changed.
	oldAudit["retained_dispatch_targets"] = currentAudit["retained_dispatch_targets"]
	if !reflect.DeepEqual(oldAudit, currentAudit) {
		t.Fatal("reply cache correction changed original shapes or other audit data")
	}
	old["audit"] = current["audit"]
	old["version"] = current["version"]
	if !reflect.DeepEqual(old, current) {
		t.Fatal("reply cache correction changed original cases or non-metadata evidence")
	}
}

func TestWAPBookViewReplyCacheOriginalFrozenEvidence(t *testing.T) {
	counts := map[string]int{}
	for _, c := range readReplyCacheOriginal(t) {
		if c.Name != c.Input.Name.String() || c.Completed || c.Forbidden != 0 || c.Catches != 1 || len(c.Events) < 2 || c.Error.Exception != "LegacyWapBBSViewReplyCacheOracle+CatchBoundary" {
			t.Fatal("reply cache original escaped", c.Name)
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
			t.Fatal("reply cache original catch/state differs", c.Name)
		}
		for _, e := range c.Events {
			if len(e.State.Fields) != 31 || len(e.State.Inputs) != 7 || !e.State.MainSame || !e.State.BookSame {
				t.Fatal("reply cache full original frame missing", c.Name, e.Stage)
			}
		}
		counts[c.Error.Cause]++
	}
	if !reflect.DeepEqual(counts, map[string]int{"LegacyWapBBSViewReplyCacheOracle+Terminal": 37, "System.NullReferenceException": 2, "System.InvalidOperationException": 15}) {
		t.Fatal("reply cache exact original outcome partition differs", counts)
	}
}

func replyCacheValue(t *testing.T, value any) any {
	if list, ok := value.(*[]any); ok && list != nil {
		items := make([]any, len(*list))
		for i, item := range *list {
			items[i] = replyCacheValue(t, item)
		}
		return map[string]any{"kind": "list", "items": items}
	}
	return viewChargeGateValue(t, value)
}

func TestWAPBookViewReplyCacheOriginalGate(t *testing.T) {
	for _, c := range readReplyCacheOriginal(t) {
		t.Run(c.Name, func(t *testing.T) { replayReplyCacheOriginal(t, c) })
	}
}

func replayReplyCacheOriginal(t *testing.T, c replyCacheOriginalCase) {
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
	if in.ClassNull {
		s.Class = nil
	}
	s.SiteID, s.ID, s.ClassID, s.UserID = in.SiteID, in.ID, legacy.TextFromString("42"), legacy.TextFromString("23")
	s.IP, s.UA, s.SID, s.HTTPStart = legacy.TextFromString("127.0.0.8"), legacy.TextFromString("fixture-UA"), legacy.TextFromString("fixture-sid"), legacy.TextFromString("/fixture/")
	main, bbs, user, ad := &struct{ Tag string }{"main"}, &struct{ Tag string }{"bbs"}, &struct{ Tag string }{"user"}, &struct{ Tag string }{"ad"}
	s.BLL = main
	book := s.Book
	old := make(legacy.Text, 0, 24)
	old = append(old, legacy.TextFromString("old-next")...)
	s.PreNextTitle = &old
	var title *legacy.Text
	if !in.TitleNull {
		next := make(legacy.Text, 0, in.TitleCapacity)
		next = append(next, in.Title...)
		title = &next
	}
	list := func(n int) any {
		if n < 0 {
			return nil
		}
		values := make([]any, n)
		return &values
	}
	initial, cached := list(in.InitialReply), list(in.CachedReply)
	s.ReplyList = initial
	type cache struct {
		Key   legacy.Text
		Value any
		Hit   bool
	}
	var dictionary *cache
	if !in.CacheNull {
		dictionary = &cache{Key: concatWAPGateText(legacy.TextFromString("bbsRe"), in.SiteID, in.ID), Value: cached, Hit: in.CacheHit}
	}
	snapshot := func() replyCacheOriginalState {
		copyState := *s
		copyState.ReplyList = nil
		state := viewChargeGateSnapshot(t, &copyState, c.State.viewChargeOriginalState, main)
		for i := range state.Fields {
			if state.Fields[i].Name == "relistVo" {
				state.Fields[i].Value = viewPreludeJSON(t, replyCacheValue(t, s.ReplyList))
			}
		}
		same := func(a, b any) bool { return wapNullModelReference(a) && wapNullModelReference(b) || a == b }
		return replyCacheOriginalState{viewChargeOriginalState: state, BookSame: s.Book == book, TitleInitial: s.PreNextTitle == &old, TitleResult: s.PreNextTitle == title, ReplyInitial: same(s.ReplyList, initial), ReplyCached: same(s.ReplyList, cached)}
	}
	events := []replyCacheOriginalEvent{}
	probe := func(stage string, details any) error {
		events = append(events, replyCacheOriginalEvent{Stage: stage, Details: viewPreludeJSON(t, details), State: snapshot()})
		if in.Failure.String() == stage {
			return &viewChargeGateProbeError{Stage: stage}
		}
		return nil
	}
	p := WAPBookViewReplyCacheSteps{}
	p.OpenCache = func() (legacy.Text, error) { return in.OpenCache, nil }
	p.CacheDictionary = func() (any, error) { return dictionary, nil }
	p.TryGetValue = func(receiver any, key legacy.Text) (WAPBookViewReplyCacheLookup, error) {
		if receiver != dictionary {
			t.Fatal("reply cache dictionary receiver changed")
		}
		if dictionary.Hit && reflect.DeepEqual(dictionary.Key, key) {
			return WAPBookViewReplyCacheLookup{Found: true, List: dictionary.Value}, nil
		}
		return WAPBookViewReplyCacheLookup{}, nil
	}
	p.Observe = func(e *WAPBookViewEvent) error {
		switch e.Stage {
		case "open-cache":
			return probe(e.Stage, map[string]any{"original_offset": 0x0d96})
		case "cache-dictionary":
			return probe(e.Stage, map[string]any{"original_offset": 0x3e6e})
		case "cache-try-get":
			return probe(e.Stage, map[string]any{"key": e.Args[1], "dictionary_null": wapNullModelReference(e.Args[0]), "dictionary_same": e.Args[0] == dictionary, "original_offset": 0x3e8f})
		case "reply-constructor":
			return probe(e.Stage+"-terminal", map[string]any{"instance": e.Args[0], "bbs_same": e.Args[1] == bbs, "original_offset": 0x233d})
		case "face-getter":
			return probe(e.Stage+"-terminal", map[string]any{"column_null": wapNullModelReference(e.Args[0]), "column_same": e.Args[0] == s.Class, "bbs_same": e.Args[1] == bbs, "original_offset": 0x2b29})
		}
		t.Fatal("unmapped reply cache operation", e.Stage)
		return nil
	}
	p.AfterOperation = func(e *WAPBookViewEvent) error {
		if !e.Completed {
			t.Fatal("reply cache completed hook before action")
		}
		switch e.Stage {
		case "open-cache":
			return probe(e.Stage+"-completed", map[string]any{"result": e.Value})
		case "cache-dictionary":
			return probe(e.Stage+"-completed", map[string]any{"dictionary_null": wapNullModelReference(e.Value)})
		case "cache-try-get":
			value := e.Value.(WAPBookViewReplyCacheLookup)
			return probe(e.Stage+"-completed", map[string]any{"found": value.Found, "value": replyCacheValue(t, value.List)})
		}
		t.Fatal("reply cache unexpected completed terminal")
		return nil
	}
	p.AfterStore = func(frame *WAPBookViewState, name string, value any, offset int) error {
		if frame != s {
			t.Fatal("reply cache store lost frame")
		}
		stage := "store"
		if name == "relistVo" && offset == 0x3e8f {
			stage = "out-store"
		} else if name != "preNextTitle" || offset != 0x546a {
			t.Fatal("reply cache extra mutation")
		}
		return probe(stage, map[string]any{"name": name, "original_offset": offset, "value": replyCacheValue(t, value)})
	}
	terminals := 0
	caller := func(frame *WAPBookViewState, u, a, b any, stage string) error {
		if frame != s || u != user || a != ad || b != bbs {
			t.Fatal("reply cache continuation lost frame/captured BLL/context")
		}
		terminals++
		return &viewChargeGateProbeError{Stage: stage, Terminal: true}
	}
	p.ReplyConstructor = func(frame *WAPBookViewState, u, a, b any, instance legacy.Text) error {
		if !reflect.DeepEqual(instance, s.InstanceName) {
			t.Fatal("reply constructor instance changed")
		}
		return caller(frame, u, a, b, "reply-constructor")
	}
	p.FaceGetter = func(frame *WAPBookViewState, u, a, b any, column *WAPClassModel) error {
		if column != s.Class {
			t.Fatal("reply face getter receiver changed")
		}
		return caller(frame, u, a, b, "face-getter")
	}
	if in.Entry.String() == "after-next" {
		err = LoadWAPBookViewReplyCacheAfterPreNext(s, user, ad, bbs, title, p)
	} else {
		err = LoadWAPBookViewReplyCache(s, user, ad, bbs, p)
	}
	cause := viewChargeGateErrorType(err)
	if probeError := new(viewChargeGateProbeError); errors.As(err, &probeError) && probeError.Terminal {
		cause = "LegacyWapBBSViewReplyCacheOracle+Terminal"
	}
	if cause != c.Error.Cause || terminals != c.Terminals {
		t.Fatalf("reply cache original cause/boundary differs: %s %d", cause, terminals)
	}
	want := c.Events[:len(c.Events)-1]
	if len(events) != len(want) {
		t.Fatalf("reply cache event count got %d want %d", len(events), len(want))
	}
	for i := range events {
		viewPreludeEqual(t, events[i], want[i], fmt.Sprintf("reply cache event %d %s", i, want[i].Stage))
	}
	viewPreludeEqual(t, snapshot(), c.State, "reply cache complete final frame/model/identity")
}
